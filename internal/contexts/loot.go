package contexts

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Loot is the loot tables screen (T95): the tables, the chosen one's rows,
// and the chosen row's text with the card of every item in it. As on
// :tables, a number typed on the table goes to the row holding it, and a
// row's links to other tables lead on to the next roll.
type Loot struct {
	env      *Env
	b        *tui.Browser // the list; its detail is unused
	query    search.Query
	queryErr string

	// The shown table; its renders are kept by width.
	id    catalog.EntityID
	has   bool
	table *body.LootTable
	// lookups: the table links items or other tables, so there are cards
	// to show beside it. Without, it shows alone.
	lookups bool
	rows    map[int]rowsDoc
	rowPicker

	cards statBlocks // the row's text and items' cards
}

// LootKeys are the loot context's own bindings.
var LootKeys = struct{ Next, Printing key.Binding }{
	Next:     key.NewBinding(key.WithKeys("n", "}"), key.WithHelp("n / N", "next / previous item's card")),
	Printing: key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "another printing: of the item, or in the list, of the table")),
}

// NewLoot returns the loot tables context.
func NewLoot(env *Env) *Loot {
	l := &Loot{env: env}
	l.now, l.moved = time.Now, func() { l.cards.top() }
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Table", Min: 10},
			{Title: "Kind", Width: 7, Hide: 34},
			{Title: "CR", Width: 5}, // the only difference between some tables
			{Title: "Source", Width: 8, Hide: 30},
		},
		Cells: l.cells,
		Query: l.search,
	}
	l.b = tui.NewBrowser(env.Catalog, list, nil)
	l.cards = newStatBlocks(env, func() (blockContent, bool) {
		if l.table == nil {
			return blockContent{}, false
		}
		if len(l.table.Rows) == 0 { // what it always holds is on the left already
			return blockContent{refs: lootLinks(strings.Join(l.table.Always, " "))}, true
		}
		text := l.table.Rows[l.row].Text
		c := blockContent{key: l.row, refs: lootLinks(text),
			text: func(w int) []render.Line { return env.Renderer.LootRowText(l.table, l.row, w) }}
		if justALink(text) {
			c.text = nil // the card's bar names it
		}
		return c, true
	})
	l.cards.card = l.card
	return l
}

// lootLinks are the items and tables s links to, which have cards.
func lootLinks(s string) []model.Ref {
	return markup.RefsOf(s, model.KindItem, model.KindLootTable)
}

// card renders an item's card, or a linked table.
func (l *Loot) card(id catalog.EntityID, w int) render.Doc {
	if l.env.Catalog.Entity(id).Row.Kind != model.KindLootTable {
		return l.env.itemCard(id, w)
	}
	var t body.LootTable
	if err := l.env.Catalog.Body(id, &t); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return l.env.Renderer.LootCard(&t, l.env.edition(id), w)
}

func (l *Loot) Name() string      { return "loot" }
func (l *Loot) Aliases() []string { return []string{"treasure", "hoard"} }

func (l *Loot) Keys() []key.Binding {
	return []key.Binding{TableKeys.In, TableKeys.Out, TableKeys.Digit, TableKeys.Roll, LootKeys.Next, LootKeys.Printing,
		treasureKeys.Add, treasureKeys.Other,
		tui.BrowserKeys.Filter, tui.ListKeys.Accept, tui.ListKeys.ClearFilter, tui.ListKeys.Up, tui.ListKeys.Down,
		tui.ListKeys.Top, tui.ListKeys.Bottom, tui.ListKeys.HalfDown, tui.ListKeys.HalfUp, tui.LinkKeys.Next, tui.LinkKeys.Follow}
}

func (l *Loot) Layout() tui.Node {
	l.sync()
	listTitle := "Loot tables"
	if f, _ := l.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	items := []tui.Item{
		{Size: tui.Size{Weight: 2, Min: 22}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		{Size: tui.Size{Weight: 3, Min: 30}, Node: tui.Pane{ID: "table", Title: l.b.DetailTitle(), Short: l.b.DetailShortTitle()}},
	}
	if l.lookups || l.table == nil {
		items = append(items, tui.Item{Size: tui.Size{Weight: 3, Min: 30}, Node: tui.Pane{ID: "detail", Title: l.rowTitle()}})
	}
	return tui.Slide{All: allColumns, Items: items}
}

// Path is the table, then the roll (tui.Pather).
func (l *Loot) Path(focus string) []string {
	if l.table == nil || focus != "table" && focus != "detail" {
		return nil
	}
	name := lootName(l.table.Name)
	if c := l.table.Challenge(); c != "" {
		name += " " + c
	}
	if focus == "detail" {
		return []string{name, l.rowTitle()}
	}
	return []string{name}
}

func (l *Loot) rowTitle() string {
	switch {
	case l.table == nil:
		return ""
	case len(l.table.Rows) == 0:
		return "Tables to roll on"
	}
	r := l.table.Rows[l.row]
	return "Roll " + render.RollRange(r.Min, r.Max)
}

func (l *Loot) CapturesInput() bool { return l.b.CapturesInput() || l.env.Editor.Choosing() }

// Overlay draws the version picker, or asks which encounter.
func (l *Loot) Overlay(w, h int) string {
	if l.env.Editor.Choosing() {
		return l.env.Editor.Chooser(w, h)
	}
	return l.b.Overlay(w, h)
}
func (l *Loot) SetFilter(f string)    { l.b.SetFilter(f); l.sync() }
func (l *Loot) TakeJump() bool        { return l.b.TakeJump() }
func (l *Loot) Refresh()              { l.b.Refresh(); l.cards.drop(); l.sync() }
func (l *Loot) browser() *tui.Browser { return l.b }

// BacksFrom lets Esc on the table go back to where a link to it was
// followed from, unless it's closing the roll prompt (tui.BackPaner).
func (l *Loot) BacksFrom(focus string) bool { return focus == "table" && !l.asking }

// TakesKey claims the digits on the table, which would otherwise choose a
// pane, for the roll (tui.KeyTaker).
func (l *Loot) TakesKey(k tea.KeyPressMsg, focus string) bool {
	return focus == "table" && len(l.ranges) > 0 && key.Matches(k, TableKeys.Digit)
}

func (l *Loot) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return l, nil
	}
	l.sync()
	l.env.foundOn = nil
	var cmd tea.Cmd
	inTable := l.table != nil && (focus == "table" || focus == "detail")
	switch {
	case l.env.Editor.Choosing():
		return l, l.env.Editor.ChooserKey(k)
	case l.b.CapturesInput():
		cmd = l.b.Update(k, focus, "list", "")
	case l.TakesKey(k, focus):
		l.typeRoll(k.String())
		return l, nil
	case key.Matches(k, TableKeys.Roll) && len(l.ranges) > 0:
		l.roll, l.asking = "", true
		return l, tui.FocusPane("table")
	case inTable && key.Matches(k, LootKeys.Next):
		l.cards.move(1)
	case inTable && key.Matches(k, TableKeys.Prev):
		l.cards.move(-1)
	case focus == "list" || focus == "filters" || key.Matches(k, tui.BrowserKeys.Filter):
		if key.Matches(k, TableKeys.In) && l.table != nil {
			cmd = tui.FocusPane("table")
		} else {
			cmd = l.b.Update(k, focus, "list", "")
		}
	case inTable && key.Matches(k, addKeys.Add, addKeys.Other):
		cmd = l.addTreasure(focus, key.Matches(k, addKeys.Other))
	case key.Matches(k, LootKeys.Printing):
		cmd = l.cards.nextPrinting()
	case focus == "table":
		switch {
		case l.asking && key.Matches(k, TableKeys.Out): // only closes the prompt
		case l.asking && l.roll == "" && key.Matches(k, TableKeys.In):
			cmd = l.rollTable(l.env, l.table.Dice)
		case key.Matches(k, TableKeys.In) && !l.lookups:
			cmd = tui.Status("nothing in this table to look up: it's all on the table")
		case key.Matches(k, TableKeys.In):
			cmd = tui.FocusPane("detail")
		case key.Matches(k, TableKeys.Out):
			cmd = tui.FocusPane("list")
		default:
			l.moveRow(k)
		}
	case key.Matches(k, TableKeys.Out):
		cmd = tui.FocusPane("table")
	default:
		if key.Matches(k, tui.LinkKeys.Follow) { // a card's "Found On:" opens its table at this item
			if ref, ok := l.cardItem(); ok && ref.Kind != model.KindLootTable {
				l.env.foundOn = &ref
			}
		}
		cmd = l.cards.update(k)
	}
	l.roll, l.asking = "", false
	l.sync()
	return l, cmd
}

// treasureKeys are addKeys as :loot and :items show them (T96).
var treasureKeys = struct{ Add, Other key.Binding }{
	Add:   key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add to an encounter's treasure: the row, or on a card its item; asks which the first time")),
	Other: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "add to another encounter's treasure, or a new one")),
}

// addTreasure adds the row to an encounter's treasure, or on the cards the
// item shown (T96).
func (l *Loot) addTreasure(focus string, choose bool) tea.Cmd {
	if focus == "detail" {
		if ref, ok := l.cardItem(); ok && ref.Kind == model.KindItem {
			return l.env.Editor.AddTreasure(ref.Name, itemTag(ref), choose)
		}
	}
	if len(l.table.Rows) == 0 {
		return tui.Status("choose a row first: this table has none")
	}
	text := l.table.Rows[l.row].Text
	return l.env.Editor.AddTreasure(markup.Plain(text), text, choose)
}

// itemTag links an item: "{@item Bag of Holding|DMG}".
func itemTag(ref model.Ref) string { return "{@item " + ref.Name + "|" + ref.Source + "}" }

// justALink reports whether s is a link and nothing more:
// "{@item Bag of Holding}".
func justALink(s string) bool {
	segs := markup.Parse(s)
	if len(segs) != 1 {
		return false
	}
	t, ok := segs[0].(markup.Tag)
	return ok && t.Class() == markup.ClassLink
}

// cardItem is the item whose card is at the top of the detail pane.
func (l *Loot) cardItem() (model.Ref, bool) {
	ids := l.cards.now().ids
	i := max(l.cards.cur, 0)
	if i >= len(ids) || ids[i] == noEntity {
		return model.Ref{}, false
	}
	return l.env.Catalog.Entity(ids[i]).Row.Ref(), true
}

// sync follows the list's selection.
func (l *Loot) sync() {
	id, ok := l.b.Current()
	if ok == l.has && id == l.id && (l.table != nil || !ok) {
		return
	}
	l.id, l.has, l.table, l.lookups = id, ok, nil, false
	l.pick(nil)
	l.rows = map[int]rowsDoc{}
	l.cards.drop()
	l.cards.top()
	if ok {
		var b body.LootTable
		if l.env.Catalog.Body(id, &b) == nil && (len(b.Rows) > 0 || len(b.Always) > 0) {
			l.table = &b
			l.lookups = len(lootLinks(strings.Join(b.Always, " "))) > 0
			ranges := make([][2]int, len(b.Rows))
			for i, r := range b.Rows {
				ranges[i] = [2]int{r.Min, r.Max}
				l.lookups = l.lookups || len(lootLinks(r.Text)) > 0
			}
			l.pick(ranges)
		}
	}
}

// Focus shows a table. Followed from an item's "Found On:", it chooses the
// item's row.
func (l *Loot) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	from := l.env.foundOn
	l.env.foundOn = nil
	if !l.b.Focus(ref) {
		return l, nil, false
	}
	l.sync()
	if from != nil && l.table != nil {
		if i := lootRowOf(l.env.Catalog, l.table, *from); i >= 0 {
			l.setRow(i)
		}
	}
	return l, tui.FocusPane("table"), true
}

// lootRowOf is the first row of t that links to item (any printing of
// it), or -1.
func lootRowOf(cat *catalog.Catalog, t *body.LootTable, item model.Ref) int {
	want, ok := cat.Linked(item)
	for i, r := range t.Rows {
		for _, ref := range markup.Refs(r.Text, model.KindItem) {
			if strings.EqualFold(ref.Name, item.Name) {
				return i
			}
			if id, found := cat.Linked(ref); ok && found && cat.GroupOf(id) == cat.GroupOf(want) {
				return i
			}
		}
	}
	return -1
}

type lootState struct {
	browser tui.Snapshot
	row     int
	cards   blocksPlace
}

// Snapshot saves the table, its row and the cards' position.
func (l *Loot) Snapshot() tui.Snapshot {
	st := lootState{browser: l.b.Snapshot(), row: l.row, cards: l.cards.place()}
	title := st.browser.Title
	if l.table != nil && len(l.table.Rows) > 0 && title != "" {
		r := l.table.Rows[l.row]
		title += " " + render.RollRange(r.Min, r.Max)
	}
	return tui.Snapshot{Title: title, State: st}
}

// Restore returns to a Snapshot.
func (l *Loot) Restore(s tui.Snapshot) {
	st, ok := s.State.(lootState)
	if !ok || st.browser.Unused() {
		return
	}
	l.b.Restore(st.browser)
	l.sync()
	l.setRow(st.row)
	l.cards.restore(st.cards)
}

func (l *Loot) View(pane string, w, h int, focused bool) string {
	l.sync()
	switch pane {
	case "list":
		return l.b.ListView(w, h, focused)
	case "filters":
		return filtersView(l.query, l.queryErr, []string{"group", "cr", "item"}, l.env.tagsOf(model.KindLootTable), w)
	case "table":
		if l.table == nil && l.has && w > 0 {
			return filterLabel.Render(ansi.Truncate("No rows yet: ctrl+e, then enter on Rows", w, "…"))
		}
		if l.table == nil || w < 1 || h < 1 {
			return ""
		}
		d, ok := l.rows[w]
		if !ok {
			d.doc, d.starts = l.env.Renderer.LootRows(l.table, w)
			d.plain = strings.Split(d.doc.Plain(), "\n")
			l.rows[w] = d
		}
		return l.rowsView(d, filterLabel.Render(l.about()), w, h, focused)
	case "detail":
		return l.cards.view(w, h)
	}
	return ""
}

// about is the line over the rows: "d100 · challenge 0–4 · hoard · 2014".
func (l *Loot) about() string { return render.LootAbout(l.table, l.env.edition(l.id)) }

// search lists the tables by group (hoards first), then by name, with
// numbers and rarities in order: "10 gp" before "100 gp", "Common" before
// "Uncommon". Typed words list them by how well they match. has: is an
// item, on this screen.
func (l *Loot) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	l.queryErr = ""
	if err != nil {
		l.queryErr = err.Error() // the valid parts still apply
	}
	for i := range q.Facets {
		if q.Facets[i].Key == "creature" {
			q.Facets[i].Key = "item"
		}
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindLootTable}, false
	l.query = q
	rs := l.env.Index.Search(q)
	if q.Text == "" {
		keys := make(map[catalog.EntityID]lootKey, len(rs))
		for _, r := range rs {
			keys[r.Entity] = lootKeyOf(&l.env.Catalog.Entity(r.Entity).Row)
		}
		slices.SortStableFunc(rs, func(a, b search.Result) int { return keys[a.Entity].compare(keys[b.Entity]) })
	}
	return rs, ""
}

// lootKey orders the list.
type lootKey struct {
	group  int
	name   string // without the challenge, the rarity or the dragon's age
	rarity int
	age    int // Fizban's: "Wyrmling Dragon Hoard" before "Young …"
	value  int // a leading number: "1,000 gp Gemstones"
	cr     int
	source string
}

var (
	rarities = []string{"Common", "Uncommon", "Rare", "Very Rare", "Legendary"}
	ages     = []string{"Wyrmling", "Young", "Adult", "Ancient"}
)

func lootKeyOf(row *pack.IndexRow) lootKey {
	k := lootKey{name: lootName(row.Name), source: row.Source, group: len(body.LootGroups)}
	if g := row.Facet("group"); len(g) > 0 {
		if i := slices.Index(body.LootGroups, g[0]); i >= 0 {
			k.group = i
		}
	}
	if base, r, ok := strings.Cut(k.name, " - "); ok && slices.Contains(rarities, r) {
		k.name, k.rarity = base, slices.Index(rarities, r)
	}
	if first, rest, ok := strings.Cut(k.name, " "); ok && slices.Contains(ages, first) {
		k.name, k.age = rest, slices.Index(ages, first)
	}
	digits := strings.ReplaceAll(k.name, ",", "")
	end := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' })
	if end > 0 {
		k.value, _ = strconv.Atoi(digits[:end])
		k.name = strings.TrimSpace(digits[end:])
	}
	if cr := row.Facet("cr"); len(cr) > 0 {
		k.cr, _ = strconv.Atoi(cr[len(cr)-1])
	}
	return k
}

func (a lootKey) compare(b lootKey) int {
	switch {
	case a.group != b.group:
		return a.group - b.group
	case !strings.EqualFold(a.name, b.name):
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	case a.rarity != b.rarity:
		return a.rarity - b.rarity
	case a.age != b.age:
		return a.age - b.age
	case a.value != b.value:
		return a.value - b.value
	case a.cr != b.cr:
		return a.cr - b.cr
	}
	return strings.Compare(a.source, b.source)
}

// lootName is a table's name without its challenge, which has a column:
// "Treasure Hoard".
func lootName(name string) string {
	if base, _, ok := strings.Cut(name, ": Challenge "); ok {
		return base
	}
	return name
}

// lootKinds are the list's short words for the groups.
var lootKinds = map[string]string{"hoard": "hoard", "individual": "single", "magic items": "magic", "gems": "gems",
	"art objects": "art", "trinkets": "trinket", "other": "other"}

func (l *Loot) cells(r search.Result) []string {
	row := &l.env.Catalog.Entity(r.Entity).Row
	kind := ""
	if g := row.Facet("group"); len(g) > 0 {
		kind = lootKinds[g[0]]
	}
	cr := ""
	if v := row.Facet("cr"); len(v) > 0 {
		lo, hi := v[0], v[len(v)-1]
		switch {
		case hi == "30" && lo != "30":
			cr = lo + "+"
		case lo != hi:
			cr = lo + "–" + hi
		default:
			cr = lo
		}
	}
	return []string{lootName(row.Name), kind, cr, l.env.Catalog.SourceBadge(row.Source)}
}
