package contexts

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Tables is the encounter tables screen (T88): the tables, the chosen
// one's rows, and the chosen row's text with the stat block of every
// creature in it. A number typed on the table goes to the row
// holding it, and r then enter rolls one.
type Tables struct {
	env      *Env
	b        *tui.Browser // the list; its detail is unused
	query    search.Query
	queryErr string

	// The shown table; its renders are kept by width.
	id    catalog.EntityID
	has   bool
	table *body.EncounterTable
	rows  map[int]rowsDoc
	rowPicker

	blocks statBlocks // the row's text and creatures
	rollBox
}

// TableKeys are the tables context's own bindings.
var TableKeys = struct{ In, Out, Digit, Roll, Creature, Next, Prev, Printing, Encounter key.Binding }{
	In:        key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "list → table → stat blocks")),
	Out:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back one pane")),
	Digit:     key.NewBinding(key.WithKeys("0", "1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("0-9", "in the table: go to the row for what you rolled")),
	Roll:      key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "type a roll, or enter rolls the dice; from any pane")),
	Creature:  key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "roll for the creature: attacks, damage, saves, checks")),
	Next:      key.NewBinding(key.WithKeys("n", "}"), key.WithHelp("n / N", "next / previous creature's stat block")),
	Prev:      key.NewBinding(key.WithKeys("N", "{")),
	Printing:  key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "another printing: of the creature, or in the list, of the table")),
	Encounter: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "make an encounter from the row")),
}

// NewTables returns the encounter tables context.
func NewTables(env *Env) *Tables {
	t := &Tables{env: env}
	t.now, t.moved = time.Now, func() { t.blocks.top() }
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Table", Min: 10},
			{Title: "Levels", Width: 6}, // the only difference between some tables
			{Title: "Source", Width: 8, Hide: 30},
		},
		Cells: t.cells,
		Query: t.search,
	}
	t.b = tui.NewBrowser(env.Catalog, list, nil)
	t.blocks = newStatBlocks(env, func() (blockContent, bool) {
		if t.table == nil {
			return blockContent{}, false
		}
		row := t.table.Rows[t.row]
		return blockContent{key: t.row, refs: markup.Refs(row.Text, model.KindMonster),
			text: func(w int) []render.Line { return env.Renderer.EncounterRowText(row, w) }}, true
	})
	return t
}

func (t *Tables) Name() string      { return "tables" }
func (t *Tables) Aliases() []string { return []string{"tab", "random"} }

func (t *Tables) Keys() []key.Binding {
	return []key.Binding{TableKeys.In, TableKeys.Out, TableKeys.Digit, TableKeys.Roll, TableKeys.Creature, TableKeys.Next, TableKeys.Printing, TableKeys.Encounter,
		tui.BrowserKeys.Filter, tui.ListKeys.Accept, tui.ListKeys.ClearFilter, tui.ListKeys.Up, tui.ListKeys.Down,
		tui.ListKeys.Top, tui.ListKeys.Bottom, tui.ListKeys.HalfDown, tui.ListKeys.HalfUp, tui.LinkKeys.Next, tui.LinkKeys.Follow}
}

func (t *Tables) Layout() tui.Node {
	t.sync()
	listTitle := "Encounter tables"
	if f, _ := t.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Slide{All: allColumns, Items: []tui.Item{
		{Size: tui.Size{Weight: 2, Min: 22}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		{Size: tui.Size{Weight: 3, Min: 30}, Node: tui.Pane{ID: "table", Title: t.b.DetailTitle(), Short: t.b.DetailShortTitle()}},
		{Size: tui.Size{Weight: 3, Min: 30}, Node: tui.Pane{ID: "detail", Title: t.rowTitle()}},
	}}
}

// Path is the table, then the roll (tui.Pather).
func (t *Tables) Path(focus string) []string {
	if t.table == nil || focus != "table" && focus != "detail" {
		return nil
	}
	name := baseName(t.table.Name)
	if lo, hi := t.table.LevelMin, t.table.LevelMax; lo > 0 {
		name += " " + render.RollRange(lo, hi)
	}
	if focus == "detail" {
		return []string{name, t.rowTitle()}
	}
	return []string{name}
}

func (t *Tables) rowTitle() string {
	if t.table == nil {
		return ""
	}
	r := t.table.Rows[t.row]
	return "Roll " + render.RollRange(r.Min, r.Max)
}

func (t *Tables) CapturesInput() bool {
	return t.b.CapturesInput() || t.env.Editor.Choosing() || t.roller != nil
}
func (t *Tables) Overlay(w, h int) string {
	if t.env.Editor.Choosing() {
		return t.env.Editor.Chooser(w, h)
	}
	if t.roller != nil {
		return t.roller.view(w, h)
	}
	return t.b.Overlay(w, h)
}
func (t *Tables) SetFilter(f string)    { t.b.SetFilter(f); t.sync() }
func (t *Tables) TakeJump() bool        { return t.b.TakeJump() }
func (t *Tables) Refresh()              { t.b.Refresh(); t.blocks.drop(); t.sync() }
func (t *Tables) browser() *tui.Browser { return t.b }

// BacksFrom lets Esc on the table go back to where a link to it was
// followed from, unless it's closing the roll prompt (tui.BackPaner, T95).
func (t *Tables) BacksFrom(focus string) bool { return focus == "table" && !t.asking }

// TakesKey claims the digits on the table, which would otherwise choose a
// pane, for the roll (tui.KeyTaker).
func (t *Tables) TakesKey(k tea.KeyPressMsg, focus string) bool {
	return focus == "table" && t.table != nil && key.Matches(k, TableKeys.Digit)
}

func (t *Tables) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil
	}
	t.sync()
	var cmd tea.Cmd
	inTable := t.table != nil && (focus == "table" || focus == "detail")
	switch {
	case t.env.Editor.Choosing():
		return t, t.env.Editor.ChooserKey(k)
	case t.roller != nil:
		return t, t.press(k)
	case t.b.CapturesInput():
		cmd = t.b.Update(k, focus, "list", "")
	case key.Matches(k, TableKeys.Encounter):
		if !inTable {
			return t, tui.Status("enter moves into the table; then a makes an encounter from the row chosen")
		}
		cmd = t.newEncounter()
	case t.TakesKey(k, focus):
		t.typeRoll(k.String())
		return t, nil
	case key.Matches(k, TableKeys.Roll) && t.table != nil:
		t.roll, t.asking = "", true
		return t, tui.FocusPane("table")
	case inTable && key.Matches(k, TableKeys.Creature):
		ids := t.blocks.now().ids
		if len(ids) == 0 {
			return t, tui.Status("no creature in this row")
		}
		return t, t.openFor(t.env, ids[max(t.blocks.cur, 0)])
	case inTable && key.Matches(k, TableKeys.Next):
		t.blocks.move(1)
	case inTable && key.Matches(k, TableKeys.Prev):
		t.blocks.move(-1)
	case focus == "list" || focus == "filters" || key.Matches(k, tui.BrowserKeys.Filter):
		if key.Matches(k, TableKeys.In) && t.table != nil {
			cmd = tui.FocusPane("table")
		} else {
			cmd = t.b.Update(k, focus, "list", "")
		}
	case key.Matches(k, TableKeys.Printing):
		cmd = t.blocks.nextPrinting()
	case focus == "table":
		switch {
		case t.asking && key.Matches(k, TableKeys.Out): // only closes the prompt
		case t.asking && t.roll == "" && key.Matches(k, TableKeys.In):
			cmd = t.rollTable(t.env, t.table.Dice)
		case key.Matches(k, TableKeys.In):
			cmd = tui.FocusPane("detail")
		case key.Matches(k, TableKeys.Out):
			cmd = tui.FocusPane("list")
		default:
			t.moveRow(k)
		}
	case key.Matches(k, TableKeys.Out):
		cmd = tui.FocusPane("table")
	default:
		cmd = t.blocks.update(k)
	}
	t.roll, t.asking = "", false
	t.sync()
	return t, cmd
}

// sync follows the list's selection.
func (t *Tables) sync() {
	id, ok := t.b.Current()
	if ok == t.has && id == t.id && (t.table != nil || !ok) {
		return
	}
	t.id, t.has, t.table = id, ok, nil
	t.pick(nil)
	t.rows = map[int]rowsDoc{}
	t.blocks.drop()
	t.blocks.top()
	if ok {
		var b body.EncounterTable
		if t.env.Catalog.Body(id, &b) == nil && len(b.Rows) > 0 {
			t.table = &b
			ranges := make([][2]int, len(b.Rows))
			for i, r := range b.Rows {
				ranges[i] = [2]int{r.Min, r.Max}
			}
			t.pick(ranges)
		}
	}
}

// newEncounter opens the form of an encounter made from the row (T90): its
// creatures, as this screen shows them, and its text as the setup.
func (t *Tables) newEncounter() tea.Cmd {
	row := t.table.Rows[t.row]
	e := &body.Encounter{Level: t.table.LevelMin, Characters: encounter.DefaultCharacters}
	var guessed []int
	e.Creatures, guessed = encounter.FromText(row.Text)
	var names []string
	for i := range e.Creatures {
		c := &e.Creatures[i]
		id, name, _ := t.env.creatureShown(c.Monster, t.blocks.printing)
		if id != noEntity {
			c.Monster = t.env.Catalog.Entity(id).Row.Ref()
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	switch {
	case len(names) == 0:
		e.Name = baseName(t.table.Name) + " " + render.RollRange(row.Min, row.Max)
	case len(names) < 3:
		e.Name = strings.Join(names, " and ")
	default:
		e.Name = names[0] + ", " + names[1] + " and more"
	}
	e.Setup = entries.Nodes{entries.Text(footnoteRE.ReplaceAllString(row.Text, "}"))}
	if row.Attitude != "" {
		e.Setup = append(e.Setup, entries.Text("Attitude: "+row.Attitude))
	}
	return t.env.Editor.NewEncounter(e, t.env.edition(t.id), guessed, t.Name())
}

// footnoteRE is the marks after creatures in some books' tables, for
// footnotes the row leaves behind.
var footnoteRE = regexp.MustCompile(`\}[*†‡]+`)

func (t *Tables) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !t.b.Focus(ref) {
		return t, nil, false
	}
	t.sync()
	return t, tui.FocusPane("table"), true
}

type tablesState struct {
	browser tui.Snapshot
	row     int
	blocks  blocksPlace
}

// Snapshot saves the table, its row and the stat blocks' position.
func (t *Tables) Snapshot() tui.Snapshot {
	st := tablesState{browser: t.b.Snapshot(), row: t.row, blocks: t.blocks.place()}
	title := st.browser.Title
	if t.table != nil && title != "" {
		r := t.table.Rows[t.row]
		title += " " + render.RollRange(r.Min, r.Max)
	}
	return tui.Snapshot{Title: title, State: st}
}

// Restore returns to a Snapshot.
func (t *Tables) Restore(s tui.Snapshot) {
	st, ok := s.State.(tablesState)
	if !ok || st.browser.Unused() {
		return
	}
	t.b.Restore(st.browser)
	t.sync()
	t.setRow(st.row)
	t.blocks.restore(st.blocks)
}

func (t *Tables) View(pane string, w, h int, focused bool) string {
	t.sync()
	switch pane {
	case "list":
		return t.b.ListView(w, h, focused)
	case "filters":
		return filtersView(t.query, t.queryErr, []string{"level", "env", "creature"}, t.env.tagsOf(model.KindEncounterTable), w)
	case "table":
		return t.rowsView(w, h, focused)
	case "detail":
		return t.blocks.view(w, h)
	}
	return ""
}

// rowsView draws the dice (or the roll being typed), then the rows, with
// the chosen one highlighted and in view.
func (t *Tables) rowsView(w, h int, focused bool) string {
	if t.table == nil && t.has && w > 0 {
		return filterLabel.Render(ansi.Truncate("No rows yet: ctrl+e, then enter on Rows", w, "…"))
	}
	if t.table == nil || w < 1 || h < 1 {
		return ""
	}
	d, ok := t.rows[w]
	if !ok {
		d.doc, d.starts = t.env.Renderer.EncounterRows(t.table, w)
		d.plain = strings.Split(d.doc.Plain(), "\n")
		t.rows[w] = d
	}
	return t.rowPicker.rowsView(d, filterLabel.Render(t.about()), w, h, focused)
}

// about is the line over the rows: "d100 · levels 5–10 · forest · 2014 rules".
func (t *Tables) about() string {
	parts := []string{t.table.Dice}
	if lo, hi := t.table.LevelMin, t.table.LevelMax; lo > 0 {
		parts = append(parts, "levels "+render.RollRange(lo, hi))
	}
	if len(t.table.Environments) > 0 {
		parts = append(parts, strings.Join(t.table.Environments, ", "))
	}
	if ed := t.env.edition(t.id); ed != model.EditionUnknown {
		parts = append(parts, ed.Label()+" rules")
	}
	return strings.Join(parts, " · ")
}

// edition is the rules entry id follows: its own, or its source's.
func (env *Env) edition(id catalog.EntityID) model.Edition {
	row := &env.Catalog.Entity(id).Row
	if row.Edition != model.EditionUnknown {
		return row.Edition
	}
	info, _ := env.Catalog.Source(row.Source)
	return info.Edition
}

// search lists tables by name, then by level: "Levels 5–10" before
// "Levels 11–16", which the alphabet puts first.
func (t *Tables) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	t.queryErr = ""
	if err != nil {
		t.queryErr = err.Error() // the valid parts still apply
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindEncounterTable}, false
	t.query = q
	rs := t.env.Index.Search(q)
	row := func(r search.Result) (string, string, int) {
		e := &t.env.Catalog.Entity(r.Entity).Row
		lo := 0
		if v := e.Facet("level"); len(v) > 0 {
			lo, _ = strconv.Atoi(v[0])
		}
		return baseName(e.Name), e.Source, lo
	}
	for i := 0; i < len(rs); {
		name, _, _ := row(rs[i])
		j := i + 1
		for j < len(rs) {
			if n, _, _ := row(rs[j]); n != name {
				break
			}
			j++
		}
		slices.SortStableFunc(rs[i:j], func(a, b search.Result) int {
			_, sa, la := row(a)
			_, sb, lb := row(b)
			if sa != sb {
				return strings.Compare(sa, sb)
			}
			return la - lb
		})
		i = j
	}
	return rs, ""
}

// baseName is a table's name without its levels, which have a column, and
// without "Encounters" at its end, which on this screen goes without saying.
func baseName(name string) string {
	if i := strings.LastIndex(name, " (Levels "); i > 0 {
		name = name[:i]
	}
	return strings.TrimSuffix(name, " Encounters")
}

func (t *Tables) cells(r search.Result) []string {
	row := &t.env.Catalog.Entity(r.Entity).Row
	levels := ""
	if v := row.Facet("level"); len(v) > 0 {
		levels = v[0]
		if len(v) > 1 {
			levels += "–" + v[len(v)-1]
		}
	}
	return []string{baseName(row.Name), levels, t.env.Catalog.SourceBadge(row.Source)}
}
