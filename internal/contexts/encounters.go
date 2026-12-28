package contexts

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Encounters is the screen to run encounters from (T89): the list by
// location, the chosen one's notes and creatures, and the stat block of
// the creature highlighted in it. It tracks nothing: dice, hit points and
// positions are handled outside the app (PLAN D26).
type Encounters struct {
	env      *Env
	b        *tui.Browser // the list; its detail is unused
	query    search.Query
	queryErr string
	grouped  bool // the list is by location, not by how well names match

	monsters *encounter.Monsters
	infos    map[catalog.EntityID]encounterInfo

	// The shown encounter.
	id    catalog.EntityID
	has   bool
	enc   encounterInfo
	sel   int // the creature chosen in it
	card  tui.Pager
	cards map[int]cardDoc // by width
	cardW int             // the card's size when last drawn
	cardH int

	blocks statBlocks
	rollBox
}

type encounterInfo struct {
	e    *body.Encounter
	info encounter.Info
}

type cardDoc struct {
	doc   render.Doc
	plain []string
	rows  []int
}

// EncounterKeys are the encounters context's own bindings.
var EncounterKeys = struct{ In, Out, Creature, Next, Prev, Printing key.Binding }{
	In:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "list → encounter → the highlighted creature's stat block")),
	Out:      key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back one pane")),
	Creature: key.NewBinding(key.WithKeys("j", "k"), key.WithHelp("j / k", "in the encounter: its creatures, whose stat block is beside them, then the notes")),
	Next:     key.NewBinding(key.WithKeys("n", "}"), key.WithHelp("n / N", "next / previous creature's stat block")),
	Prev:     key.NewBinding(key.WithKeys("N", "{")),
	Printing: key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "another printing of the creature, until you quit")),
}

// NewEncounters returns the encounters context.
func NewEncounters(env *Env) *Encounters {
	c := &Encounters{env: env, monsters: encounter.NewMonsters(env.Catalog), infos: map[catalog.EntityID]encounterInfo{}}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Encounter", Min: 10},
			{Title: "Difficulty", Width: 10, Hide: 28},
			{Title: "XP", Width: 7, Right: true, Hide: 40},
			{Title: "Rules", Width: 5, Hide: 48},
		},
		Cells:   c.cells,
		Query:   c.search,
		Heading: c.heading,
	}
	c.b = tui.NewBrowser(env.Catalog, list, nil)
	c.blocks = newStatBlocks(env, func() (blockContent, bool) {
		cr, ok := c.creature()
		return blockContent{key: c.sel, refs: []model.Ref{cr.Monster}, bare: true}, ok
	})
	return c
}

// creature is the one highlighted.
func (c *Encounters) creature() (body.EncounterCreature, bool) {
	if c.enc.e == nil || c.sel >= len(c.enc.e.Creatures) {
		return body.EncounterCreature{}, false
	}
	cr := c.enc.e.Creatures[c.sel]
	cr.Monster.Kind = model.KindMonster
	return cr, true
}

// creatureTitle titles the stat block: "Goblin ×11 · MM'14 p166 · 2 of 3",
// and without the book where there's no room.
func (c *Encounters) creatureTitle() (title, short string) {
	cr, ok := c.creature()
	if !ok {
		return "Stat block", ""
	}
	_, name, badge := c.env.creatureShown(cr.Monster, c.blocks.printing)
	if cr.Count != "" && cr.Count != "1" {
		name += " ×" + cr.Count
	}
	of := ""
	if n := len(c.enc.e.Creatures); n > 1 {
		of = fmt.Sprintf(" · %d of %d", c.sel+1, n)
	}
	return name + " · " + badge + of, name + of
}

func (c *Encounters) Name() string      { return "encounters" }
func (c *Encounters) Aliases() []string { return []string{"enc"} }

func (c *Encounters) Keys() []key.Binding {
	return []key.Binding{EncounterKeys.In, EncounterKeys.Out, EncounterKeys.Creature, rollKey, EncounterKeys.Next, EncounterKeys.Printing,
		tui.BrowserKeys.Filter, tui.ListKeys.Accept, tui.ListKeys.ClearFilter, tui.ListKeys.Up, tui.ListKeys.Down,
		tui.ListKeys.Top, tui.ListKeys.Bottom, tui.ListKeys.HalfDown, tui.ListKeys.HalfUp, tui.LinkKeys.Next, tui.LinkKeys.Follow}
}

func (c *Encounters) Layout() tui.Node {
	c.sync()
	listTitle := "Encounters"
	if f, _ := c.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	title, short := c.creatureTitle()
	return tui.Slide{All: allColumns, Items: []tui.Item{
		{Size: tui.Size{Weight: 2, Min: 22}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		{Size: tui.Size{Weight: 3, Min: 30}, Node: tui.Pane{ID: "encounter", Title: c.b.DetailTitle(), Short: c.b.DetailShortTitle()}},
		{Size: tui.Size{Weight: 3, Min: 30}, Node: tui.Pane{ID: "detail", Title: title, Short: short}},
	}}
}

// Path is the encounter, then the creature (tui.Pather).
func (c *Encounters) Path(focus string) []string {
	if c.enc.e == nil || focus != "encounter" && focus != "detail" {
		return nil
	}
	path := []string{c.enc.e.Name}
	if cr, ok := c.creature(); ok && focus == "detail" {
		_, name, _ := c.env.creatureShown(cr.Monster, c.blocks.printing)
		path = append(path, name)
	}
	return path
}

func (c *Encounters) CapturesInput() bool { return c.b.CapturesInput() || c.roller != nil }
func (c *Encounters) Overlay(w, h int) string {
	if c.roller != nil {
		return c.roller.view(w, h)
	}
	return c.b.Overlay(w, h)
}
func (c *Encounters) SetFilter(f string)    { c.b.SetFilter(f); c.sync() }
func (c *Encounters) TakeJump() bool        { return c.b.TakeJump() }
func (c *Encounters) browser() *tui.Browser { return c.b }

// Refresh follows a change of editions, sources, or whose versions come
// first, which can change the monsters and so the XP.
func (c *Encounters) Refresh() {
	c.infos = map[catalog.EntityID]encounterInfo{}
	c.b.Refresh()
	c.blocks.drop()
	if c.has {
		c.enc, c.cards = c.info(c.id), map[int]cardDoc{}
	}
	c.sync()
}

func (c *Encounters) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return c, nil
	}
	c.sync()
	var cmd tea.Cmd
	inside := c.enc.e != nil && (focus == "encounter" || focus == "detail")
	switch {
	case c.roller != nil:
		return c, c.press(k)
	case c.b.CapturesInput():
		cmd = c.b.Update(k, focus, "list", "")
	case key.Matches(k, rollKey):
		cr, ok := c.creature()
		if !ok {
			return c, tui.Status("no creature to roll for here")
		}
		id, _, _ := c.env.creatureShown(cr.Monster, c.blocks.printing)
		return c, c.openFor(c.env, id)
	case inside && key.Matches(k, EncounterKeys.Next):
		c.cycle(1)
	case inside && key.Matches(k, EncounterKeys.Prev):
		c.cycle(-1)
	case inside && key.Matches(k, EncounterKeys.Printing):
		cmd = c.blocks.nextPrinting()
		c.blocks.top()
	case focus == "list" || focus == "filters" || key.Matches(k, tui.BrowserKeys.Filter):
		if key.Matches(k, EncounterKeys.In) && c.enc.e != nil {
			cmd = tui.FocusPane("encounter")
		} else {
			cmd = c.b.Update(k, focus, "list", "")
		}
	case focus == "encounter":
		cmd = c.updateCard(k)
	case key.Matches(k, EncounterKeys.Out):
		cmd = tui.FocusPane("encounter")
	default:
		cmd = c.blocks.update(k)
	}
	c.sync()
	return c, cmd
}

// updateCard handles a key in the encounter's pane: j and k choose a
// creature, and past the last one scroll the notes under them.
func (c *Encounters) updateCard(k tea.KeyPressMsg) tea.Cmd {
	_, linked := c.card.Link()
	switch {
	case key.Matches(k, EncounterKeys.Out):
		return tui.FocusPane("list")
	case key.Matches(k, EncounterKeys.In) && !linked:
		return tui.FocusPane("detail")
	case key.Matches(k, tui.ListKeys.Down) && c.enc.e != nil && c.sel < len(c.enc.e.Creatures)-1:
		c.choose(c.sel + 1)
	case key.Matches(k, tui.ListKeys.Up) && c.sel > 0 && !c.rowAbove():
		c.choose(c.sel - 1)
	default:
		return c.card.Update(k)
	}
	return nil
}

// cycle highlights the next or previous creature, around the ends.
func (c *Encounters) cycle(d int) {
	if n := len(c.enc.e.Creatures); n > 1 {
		c.choose((c.sel + d + n) % n)
	}
}

// choose highlights creature i, brings its row into view, and shows its
// stat block from the top.
func (c *Encounters) choose(i int) {
	c.sel = i
	c.blocks.top()
	d := c.cardDoc(max(c.cardW, 1))
	if i+1 >= len(d.rows) {
		return
	}
	first, last, top := d.rows[i], d.rows[i+1]-1, c.card.Offset()
	if i == 0 {
		first = 0 // with the heading over it
	}
	if last >= top+c.cardH {
		top = last - c.cardH + 1
	}
	if first < top {
		top = first
	}
	if top != c.card.Offset() {
		c.card.ScrollTo(top)
	}
}

// rowAbove is whether the chosen creature has scrolled off the top: k then
// scrolls back to it first.
func (c *Encounters) rowAbove() bool {
	d := c.cardDoc(max(c.cardW, 1))
	return c.sel < len(d.rows) && d.rows[c.sel] < c.card.Offset()
}

// sync follows the list's selection.
func (c *Encounters) sync() {
	id, ok := c.b.Current()
	if ok == c.has && id == c.id {
		return
	}
	c.id, c.has, c.enc = id, ok, encounterInfo{}
	if ok {
		c.enc = c.info(id)
	}
	c.sel, c.cards = 0, map[int]cardDoc{}
	c.card.Top()
	c.blocks.drop()
	c.blocks.top()
}

// info reads encounter id and works out its XP, once.
func (c *Encounters) info(id catalog.EntityID) encounterInfo {
	if i, ok := c.infos[id]; ok {
		return i
	}
	var i encounterInfo
	var e body.Encounter
	if c.env.Catalog.Body(id, &e) == nil {
		src, _ := c.env.Catalog.Source(c.env.Catalog.Entity(id).Row.Source)
		i = encounterInfo{e: &e, info: c.monsters.Info(&e, src.Edition)}
	}
	c.infos[id] = i
	return i
}

func (c *Encounters) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !c.b.Focus(ref) {
		return c, nil, false
	}
	c.sync()
	return c, tui.FocusPane("encounter"), true
}

type encountersState struct {
	browser      tui.Snapshot
	sel          int
	scroll, link int
	blocks       blocksPlace
}

// Snapshot saves the encounter, the creature and both panes' positions.
func (c *Encounters) Snapshot() tui.Snapshot {
	b := c.b.Snapshot()
	return tui.Snapshot{Title: b.Title, State: encountersState{browser: b, sel: c.sel, scroll: c.card.Offset(),
		link: c.card.LinkIndex(), blocks: c.blocks.place()}}
}

// Restore returns to a Snapshot.
func (c *Encounters) Restore(s tui.Snapshot) {
	st, ok := s.State.(encountersState)
	if !ok || st.browser.Unused() {
		return
	}
	c.b.Restore(st.browser)
	c.sync()
	if c.enc.e == nil || c.b.Snapshot().Title != s.Title { // gone: what's there now, from the top
		return
	}
	c.sel = max(min(st.sel, len(c.enc.e.Creatures)-1), 0)
	c.card.ScrollTo(st.scroll)
	c.card.SetLinkIndex(st.link)
	c.blocks.restore(st.blocks)
}

func (c *Encounters) View(pane string, w, h int, focused bool) string {
	c.sync()
	switch pane {
	case "list":
		return c.b.ListView(w, h, focused)
	case "filters":
		return filtersView(c.query, c.queryErr, []string{"location", "level", "difficulty", "creature"}, c.env.tagsOf(model.KindEncounter), w)
	case "encounter":
		return c.cardView(w, h, focused)
	case "detail":
		if c.enc.e != nil && len(c.enc.e.Creatures) == 0 {
			return filterLabel.Render(ansi.Truncate("No creatures in it yet: ctrl+e adds them.", w, "…"))
		}
		return c.blocks.view(w, h)
	}
	return ""
}

func (c *Encounters) cardDoc(w int) cardDoc {
	d, ok := c.cards[w]
	if !ok && c.enc.e != nil {
		d.doc, d.rows = c.env.Renderer.EncounterCard(c.enc.e, c.enc.info, w)
		d.plain = strings.Split(d.doc.Plain(), "\n")
		c.cards[w] = d
	}
	return d
}

// cardView draws the encounter, its chosen creature highlighted.
func (c *Encounters) cardView(w, h int, focused bool) string {
	if w < 1 || h < 1 {
		return ""
	}
	if c.enc.e == nil {
		if f, _ := c.b.List.Filter(); f != "" || c.has {
			return ""
		}
		return strings.Join([]string{"No encounters yet.", "",
			filterLabel.Render(ansi.Truncate(":new encounter   makes one, in a homebrew pack", w, "…")),
			filterLabel.Render(ansi.Truncate(":new pack        makes a pack, if you have none", w, "…"))}, "\n")
	}
	d := c.cardDoc(w)
	c.cardW, c.cardH = w, h
	lines := strings.Split(c.card.View(d.doc, h), "\n")
	if c.sel+1 < len(d.rows) {
		style := tableBlur
		if focused {
			style = tableSel
		}
		for i := d.rows[c.sel]; i < d.rows[c.sel+1]; i++ {
			if at := i - c.card.Offset(); at >= 0 && at < len(lines) {
				lines[at] = style.Render(d.plain[i] + strings.Repeat(" ", max(w-ansi.StringWidth(d.plain[i]), 0)))
			}
		}
	}
	return strings.Join(lines, "\n")
}

// search lists encounters by location, then name; with text to match, by
// how well they match. The difficulty is worked out, so it's filtered here
// rather than by the index.
func (c *Encounters) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	c.queryErr = ""
	if err != nil {
		c.queryErr = err.Error() // the valid parts still apply
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindEncounter}, false
	c.query = q
	var rating []search.Predicate
	q.Facets = slices.DeleteFunc(slices.Clone(q.Facets), func(p search.Predicate) bool {
		if p.Key == "difficulty" {
			rating = append(rating, p)
			return true
		}
		return false
	})
	rs := slices.DeleteFunc(c.env.Index.Search(q), func(r search.Result) bool {
		i := c.info(r.Entity)
		return i.e == nil || slices.ContainsFunc(rating, func(p search.Predicate) bool { return !p.Matches(i.info.Rating(i.e)) })
	})
	if c.grouped = q.Text == ""; c.grouped {
		slices.SortStableFunc(rs, func(a, b search.Result) int {
			ea, eb := c.info(a.Entity).e, c.info(b.Entity).e
			if n := naturalCompare(ea.Location, eb.Location); n != 0 {
				return n
			}
			return naturalCompare(ea.Name, eb.Name)
		})
	}
	return rs, ""
}

func (c *Encounters) heading(r search.Result) string {
	if e := c.info(r.Entity).e; c.grouped && e != nil {
		return e.Location
	}
	return ""
}

func (c *Encounters) cells(r search.Result) []string {
	i := c.info(r.Entity)
	if i.e == nil {
		return []string{c.env.Catalog.Entity(r.Entity).Row.Name, "", "", ""}
	}
	rating := i.info.Rating(i.e)
	if rating != "" {
		rating = strings.ToUpper(rating[:1]) + rating[1:]
	}
	xp := ""
	if i.info.XP > 0 {
		xp = thousands(i.info.XP)
	}
	return []string{i.e.Name, rating, xp, i.info.Rules.Label()}
}

// naturalCompare orders text ignoring case, with numbers by value: "Chapter
// 2" before "Chapter 10".
func naturalCompare(a, b string) int {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	number := func(r []rune) (digits string, rest []rune) {
		n := 0
		for n < len(r) && unicode.IsDigit(r[n]) {
			n++
		}
		return strings.TrimLeft(string(r[:n]), "0"), r[n:]
	}
	for len(ra) > 0 && len(rb) > 0 {
		if unicode.IsDigit(ra[0]) && unicode.IsDigit(rb[0]) {
			var da, db string
			da, ra = number(ra)
			db, rb = number(rb)
			if len(da) != len(db) {
				return len(da) - len(db)
			}
			if n := strings.Compare(da, db); n != 0 {
				return n
			}
			continue
		}
		if ra[0] != rb[0] {
			return int(ra[0]) - int(rb[0])
		}
		ra, rb = ra[1:], rb[1:]
	}
	return len(ra) - len(rb)
}
