package contexts

import (
	"sort"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// Home is the screen the app opens on (T84): a menu of the other screens,
// each with a letter that opens it, and the details of the row chosen:
// what the screen is for, what it holds in the sources in use, and how to
// search it. Below them, a few tools.
type Home struct {
	env  *Env
	reg  *tui.Registry // for the screens' aliases
	menu tui.Menu
	rows []homeRow // shown, after the filter
	cur  string    // the chosen row's name, kept across filters

	stats  map[string]*homeStats // by row name; nil until drawn
	pager  tui.Pager
	doc    render.Doc
	docFor string // row name and width the doc was drawn for
}

// homeRow is one row of the menu: a screen, or a tool (a command).
type homeRow struct {
	key     string // the letter that opens it; "" for tools
	name    string // the context, or the command a tool runs
	title   string
	summary string
	kinds   []model.Kind
	noun    string // what it counts: "monsters"
	about   string
	filters string // search examples
	keys    string // keys of note
	tool    bool
	prefill bool // a tool that opens the command bar to finish
}

var homeRows = []homeRow{
	{key: "m", name: "monsters", title: "Monsters", noun: "monsters",
		summary: "Stat blocks: creatures, NPCs and templates",
		kinds:   []model.Kind{model.KindMonster, model.KindMonsterTemplate},
		about:   "Every creature's stat block, with its lair and its lore. Links in a stat block (spells, conditions, items) open where they're described, and esc comes back.",
		filters: "cr:5 · cr:1-4 type:undead · env:swamp · is:legendary · size:L",
		keys:    "/ search · v next version · V pick a version · l lair · L lore · a add to an encounter · ctrl+e edit or copy"},
	{key: "s", name: "spells", title: "Spells", noun: "spells",
		summary: "Spells by level, school and class",
		kinds:   []model.Kind{model.KindSpell},
		about:   "Every spell, with its higher-level casting and the classes that have it.",
		filters: "lvl:3 class:wizard · is:ritual school:div · comp:!m · time:reaction",
		keys:    "/ search · v next version · ctrl+e edit or copy"},
	{key: "i", name: "items", title: "Items", noun: "items",
		summary: "Magic items, gear, variants and weapon properties",
		kinds:   itemKinds,
		about:   "Magic items and mundane gear, the generic magic variants (+1 Weapon) with every specific item they make, and the weapon properties and masteries cards link to.",
		filters: "rarity:legendary type:weapon · is:attune rarity:very · value:<50",
		keys:    "/ search · v next version · a add to an encounter's treasure · ctrl+e edit or copy"},
	{key: "c", name: "classes", title: "Classes", noun: "classes",
		summary: "Classes, subclasses and their level tables",
		kinds:   []model.Kind{model.KindClass, model.KindSubclass},
		about:   "A class's level table with its subclass's features merged in, the overview, and each feature's text. Pick a subclass in the second pane; enter on a level shows its features.",
		filters: "/fighter finds the class by name; then pick a subclass in the second pane",
		keys:    "tab moves between the list, subclasses, table and text · ctrl+e edits the subclass chosen, or the class"},
	{key: "f", name: "feats", title: "Feats", noun: "feats",
		summary: "Feats by category, level and prerequisite",
		kinds:   []model.Kind{model.KindFeat},
		about:   "Every feat, with its prerequisite in the list.",
		filters: "cat:general ability:dex level:4 · requires:none ed:2024",
		keys:    "/ search · ctrl+e edit or copy"},
	{key: "p", name: "species", title: "Species", noun: "species and races",
		summary: "Species, races and subraces",
		kinds:   []model.Kind{model.KindSpecies},
		about:   "2024 species and 2014 races, each subrace its own entry with its race's traits merged in.",
		filters: "size:small · is:fly · darkvision:>60 · resist:fire",
		keys:    "/ search · ctrl+e edit or copy"},
	{key: "b", name: "backgrounds", title: "Backgrounds", noun: "backgrounds",
		summary: "Backgrounds with their skills and feats",
		kinds:   []model.Kind{model.KindBackground},
		about:   "Every background, listing its skills and, for 2024 ones, its origin feat.",
		filters: "skill:stealth · feat:alert · ability:int",
		keys:    "/ search · ctrl+e edit or copy"},
	{key: "o", name: "options", title: "Options", noun: "options",
		summary: "Invocations, maneuvers, metamagic and more",
		kinds:   []model.Kind{model.KindOptionalFeature},
		about:   "The optional features classes choose from as they level: invocations, maneuvers, metamagic, infusions, arcane shots, fighting styles, runes.",
		filters: "type:invocation level:<=5 · type:maneuver · consumes:\"sorcery point\"",
		keys:    "/ search · ctrl+e edit or copy"},
	{key: "n", name: "conditions", title: "Conditions", noun: "conditions, diseases and statuses",
		summary: "Conditions, diseases and statuses",
		kinds:   conditionKinds,
		about:   "Conditions (poisoned, prone), diseases and statuses (concentration, surprised).",
		filters: "k:disease · -k:status",
		keys:    "/ search"},
	{key: "r", name: "rules", title: "Rules", noun: "rules, actions, senses and skills",
		summary: "Variant rules, actions, senses and skills",
		kinds:   ruleKinds,
		about:   "Variant and optional rules, the actions in combat, senses and skills.",
		filters: "k:action time:bonus · ruletype:optional · ability:dex",
		keys:    "/ search"},
	{key: "C", name: "characters", title: "Characters",
		summary: "Your characters: sheet, builder and tracker",
		about:   "Player characters, made step by step with either edition's rules and kept one to a file, so they're easy to share. The tracker keeps hit points, spell slots, limited uses and conditions; the sheet links to every spell, feature and item. :new character makes one.",
		keys:    "n new · ctrl+e builder · U level up · - damage · + heal · s / S short and long rest · space uses one in the tracker"},
	{key: "E", name: "encounters", title: "Encounters", noun: "encounters",
		summary: "Your encounters, with every stat block",
		kinds:   []model.Kind{model.KindEncounter},
		about:   "The encounters you've prepared, by location: creatures, XP and difficulty, setup, tactics and treasure, with the stat block of the creature highlighted beside them. :new encounter makes one.",
		filters: "loc:cave level:5 · difficulty:high · has:goblin #undead",
		keys:    "enter into the encounter · j / k or n / N its creatures, with their stat blocks · enter again to scroll one · ctrl+e edit"},
	{key: "t", name: "tables", title: "Tables", noun: "encounter tables",
		summary: "Random encounter tables, with stat blocks",
		kinds:   []model.Kind{model.KindEncounterTable},
		about:   "The books' random encounter tables. Roll your own dice, type the number on the table, and the stat block of every creature in that row is beside it.",
		filters: "level:5 env:forest · sigil · has:goblin ed:2014",
		keys:    "enter into the table · 0-9 the number you rolled · r a new roll · n / N next / previous creature · v another printing · a make an encounter from the row"},
	{key: "l", name: "loot", title: "Loot", noun: "loot tables",
		summary: "Treasure tables, with item cards",
		kinds:   []model.Kind{model.KindLootTable},
		about:   "The books' treasure tables: hoards and individual treasure by challenge, magic item tables, gems, art objects, dragon hoards and trinkets. Roll your own dice, type the number, and the card of every item in that row is beside it; a hoard's row leads to the tables to roll on next. :new loot makes your own.",
		filters: "group:hoard cr:7 · table b · has:bag of holding ed:2024",
		keys:    "enter into the table · 0-9 the number you rolled · r a new roll · ] then enter to follow a row's table · n / N next / previous item · v another printing · a add to an encounter's treasure"},
	{key: "d", name: "screen", title: "DM Screen", noun: "sections",
		summary: "Quick reference for running the table",
		kinds:   []model.Kind{model.KindReference},
		about:   "The DM screen's quick-reference sections: travel pace, cover, light, damage by level, and the rest. /7 goes to section 7.",
		filters: "/7 goes to section 7 · /cover searches the sections",
		keys:    "j/k move · tab reads the section"},
	{name: "new ", title: "New homebrew", tool: true, prefill: true,
		summary: "Make a spell, monster, item… (:new)",
		about:   "Opens the command bar at :new. Tab completes the kind (spell, monster, item, class, lair, …) and the pack. :new pack makes a pack to put them in. Ctrl-e on a book's card makes your own version of it, or a new entry based on it."},
	{name: "sources", title: "Sources", tool: true,
		summary: "Pick the books in use (:sources)",
		about:   "Turns books on and off; every screen and the counts here follow at once. e (anywhere) switches the edition: 2014 & 2024, 2024 only, 2014 only."},
}

// homeStats is what a screen holds in the sources in use.
type homeStats struct {
	shown     int // entries listed: one per version group
	printings int
	byKind    map[model.Kind]int // groups
	byEdition map[model.Edition]int
	bySource  map[string]int
	yours     map[string]int // pack ID → entries, in your own packs
}

// NewHome returns the home context.
func NewHome(env *Env) *Home {
	h := &Home{env: env}
	h.menu.Columns = []tui.Column{
		{Title: "", Width: 1},
		{Title: "", Width: 13},
		{Title: "", Width: 7, Right: true},
		{Title: "", Min: 10, Hide: 36},
	}
	h.filterRows()
	return h
}

func (h *Home) Name() string      { return "home" }
func (h *Home) Aliases() []string { return []string{"welcome"} }

var homeKeys = struct{ Open, Letter, Filter key.Binding }{
	Open:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open the screen chosen")),
	Letter: key.NewBinding(key.WithKeys("m"), key.WithHelp("m s i c f p b o n r C E t l d", "open that screen at once (the letters in the menu)")),
	Filter: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter the menu")),
}

func (h *Home) Keys() []key.Binding {
	return []key.Binding{homeKeys.Open, homeKeys.Letter, homeKeys.Filter, tui.ListKeys.Up, tui.ListKeys.Down}
}

func (h *Home) Layout() tui.Node {
	title := "Home"
	if h.menu.Filter != "" {
		title += " /" + h.menu.Filter
	}
	detail := "About"
	if r, ok := h.chosen(); ok {
		detail = r.title
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 1, Min: 30}, Node: tui.Pane{ID: "menu", Title: title}},
		tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "detail", Title: detail}},
	)
}

func (h *Home) CapturesInput() bool { return h.menu.Filtering }
func (h *Home) Refresh()            { h.stats, h.docFor = nil, "" }

func (h *Home) Snapshot() tui.Snapshot { return tui.Snapshot{Title: "home", State: h.cur} }
func (h *Home) Restore(s tui.Snapshot) {
	if name, ok := s.State.(string); ok {
		h.cur = name
		h.filterRows()
	}
}

func (h *Home) Focus(model.Ref) (tui.Context, tea.Cmd, bool) { return h, nil, false }

// chosen is the row under the cursor.
func (h *Home) chosen() (homeRow, bool) {
	if h.menu.Cursor < 0 || h.menu.Cursor >= len(h.rows) {
		return homeRow{}, false
	}
	return h.rows[h.menu.Cursor], true
}

// filterRows lists the rows matching the filter, keeping the chosen one.
func (h *Home) filterRows() {
	f := strings.ToLower(strings.TrimSpace(h.menu.Filter))
	h.rows = h.rows[:0]
	h.menu.Rows, h.menu.Headings = nil, map[int]string{}
	h.menu.Cursor = 0
	tools := false
	for _, r := range homeRows {
		if f != "" && !strings.Contains(strings.ToLower(r.title+" "+r.summary+" "+r.name), f) {
			continue
		}
		if r.tool && !tools {
			tools = true
			h.menu.Headings[len(h.rows)] = "Tools"
		}
		if r.name == h.cur {
			h.menu.Cursor = len(h.rows)
		}
		h.rows = append(h.rows, r)
		h.menu.Rows = append(h.menu.Rows, nil) // cells are filled when drawn
	}
	if r, ok := h.chosen(); ok {
		h.cur = r.name
	}
}

func (h *Home) move(d int) {
	if len(h.rows) == 0 {
		return
	}
	h.menu.Cursor = max(min(h.menu.Cursor+d, len(h.rows)-1), 0)
	h.cur = h.rows[h.menu.Cursor].name
}

// open runs the row: a screen opens as if typed in the command bar (a
// jump, so Ctrl-o comes back here); a tool runs its command.
func (h *Home) open(r homeRow) tea.Cmd {
	h.cur = r.name
	if h.menu.Filter != "" { // coming back shows the whole menu, on this row
		h.menu.Filter = ""
		h.filterRows()
	}
	if r.prefill {
		return func() tea.Msg { return tui.CommandMsg{Text: r.name} }
	}
	return tui.RunCommand(r.name)
}

func (h *Home) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return h, nil
	}
	if h.menu.Filtering {
		switch k.String() {
		case "esc":
			h.menu.Filter, h.menu.Filtering = "", false
		case "enter":
			h.menu.Filtering = false
			if len(h.rows) == 1 { // the only match: open it
				return h, h.open(h.rows[0])
			}
			return h, nil
		case "backspace":
			if n := len(h.menu.Filter); n > 0 {
				h.menu.Filter = h.menu.Filter[:n-1]
			} else {
				h.menu.Filtering = false
			}
		case "ctrl+u":
			h.menu.Filter = ""
		default:
			if k.Text == "" {
				return h, nil
			}
			h.menu.Filter += k.Text
		}
		h.filterRows()
		return h, nil
	}
	if focus == "detail" {
		if key.Matches(k, tui.ListKeys.Up, tui.ListKeys.Down, tui.ListKeys.Top, tui.ListKeys.Bottom,
			tui.ListKeys.HalfDown, tui.ListKeys.HalfUp, tui.ListKeys.PageDown, tui.ListKeys.PageUp) {
			return h, h.pager.Update(k)
		}
	}
	switch s := k.String(); {
	case key.Matches(k, tui.ListKeys.Down):
		h.move(1)
	case key.Matches(k, tui.ListKeys.Up):
		h.move(-1)
	case key.Matches(k, tui.ListKeys.Top):
		h.move(-len(h.rows))
	case key.Matches(k, tui.ListKeys.Bottom):
		h.move(len(h.rows))
	case s == "/":
		h.menu.Filtering = true
	case s == "esc" && h.menu.Filter != "":
		h.menu.Filter = ""
		h.filterRows()
	case s == "enter":
		if r, ok := h.chosen(); ok {
			return h, h.open(r)
		}
	default:
		for _, r := range homeRows {
			if r.key != "" && r.key == s {
				return h, h.open(r)
			}
		}
	}
	return h, nil
}

func (h *Home) View(pane string, w, ht int, focused bool) string {
	switch pane {
	case "menu":
		stats := h.allStats()
		for i, r := range h.rows {
			count := ""
			if st := stats[r.name]; st != nil {
				count = thousands(st.shown)
				if r.name == "classes" { // subclasses are within them
					count = thousands(st.byKind[model.KindClass])
				}
			}
			h.menu.Rows[i] = []string{r.key, r.title, count, r.summary}
		}
		return h.menu.View(w, ht, focused)
	case "detail":
		r, ok := h.chosen()
		if !ok {
			return ""
		}
		if want := r.name + "|" + strconv.Itoa(w); h.docFor != want {
			h.doc, h.docFor = h.details(r, w), want
			h.pager.Top()
		}
		return h.pager.View(h.doc, ht)
	}
	return ""
}

// allStats counts every screen's entries in one pass over the catalog,
// once until the sources change.
func (h *Home) allStats() map[string]*homeStats {
	if h.stats != nil {
		return h.stats
	}
	cat := h.env.Catalog
	h.stats = map[string]*homeStats{}
	byKind := map[model.Kind]*homeStats{}
	for _, r := range homeRows {
		if r.tool || r.kinds == nil {
			continue
		}
		st := &homeStats{byKind: map[model.Kind]int{}, byEdition: map[model.Edition]int{},
			bySource: map[string]int{}, yours: map[string]int{}}
		h.stats[r.name] = st
		for _, k := range r.kinds {
			byKind[k] = st
		}
	}
	editions := map[string]model.Edition{}
	seen := map[catalog.GroupID]bool{}
	for i := range cat.Entities {
		e := &cat.Entities[i]
		st := byKind[e.Row.Kind]
		if st == nil {
			continue
		}
		id := catalog.EntityID(i)
		if !cat.EntityEnabled(id) {
			continue
		}
		st.printings++
		if g := cat.GroupOf(id); !seen[g] {
			seen[g] = true
			st.shown++
			st.byKind[e.Row.Kind]++
		}
		ed := e.Row.Edition
		if ed == model.EditionUnknown {
			got, ok := editions[e.Row.Source]
			if !ok {
				info, _ := cat.Source(e.Row.Source)
				got = info.Edition
				editions[e.Row.Source] = got
			}
			ed = got
		}
		st.byEdition[ed]++
		st.bySource[e.Row.Source]++
		if cat.Mine(id) {
			st.yours[e.Pack.Manifest.ID]++
		}
	}
	return h.stats
}

// details is the detail pane for row r.
func (h *Home) details(r homeRow, w int) render.Doc {
	cat := h.env.Catalog
	var out []render.Line
	para := func(text string, st render.Style) {
		out = append(out, render.Wrap([]render.Seg{{Text: text, Style: st}}, w)...)
	}
	heading := func(text string) {
		out = append(out, render.Line{}, render.TextLine(text, render.Accent|render.Bold))
	}
	out = append(out, render.TextLine(r.title, render.Accent|render.Bold))
	if r.tool {
		para(":"+strings.TrimSpace(r.name), render.Italic)
	} else {
		cmd := ":" + r.name
		if ctx, ok := h.envContext(r.name); ok && len(ctx.Aliases()) > 0 {
			cmd += " (:" + strings.Join(ctx.Aliases(), ", :") + ")"
		}
		para(cmd+" · "+r.key+" from here", render.Italic)
	}
	out = append(out, render.Line{})
	para(r.about, 0)
	if st := h.allStats()[r.name]; st != nil {
		heading("In your sources")
		line := thousands(st.shown) + " " + r.noun
		if r.name == "classes" {
			line = thousands(st.byKind[model.KindClass]) + " classes, " + thousands(st.byKind[model.KindSubclass]) + " subclasses"
		}
		if st.printings > st.shown {
			line += " (" + thousands(st.printings) + " printings across books)"
		}
		para(line, 0)
		var eds []string
		for _, e := range []struct {
			ed    model.Edition
			label string
		}{{model.EditionOne, "2024"}, {model.EditionClassic, "2014"}, {model.EditionUnknown, "no edition"}} {
			if n := st.byEdition[e.ed]; n > 0 {
				eds = append(eds, e.label+": "+thousands(n))
			}
		}
		if len(eds) > 0 {
			para("By edition: "+strings.Join(eds, " · "), 0)
		}
		type count struct {
			src string
			n   int
		}
		var srcs []count
		for s, n := range st.bySource {
			srcs = append(srcs, count{s, n})
		}
		sort.Slice(srcs, func(i, j int) bool {
			if srcs[i].n != srcs[j].n {
				return srcs[i].n > srcs[j].n
			}
			return srcs[i].src < srcs[j].src
		})
		var top []string
		for i, c := range srcs {
			if i == 5 {
				top = append(top, "and "+strconv.Itoa(len(srcs)-5)+" more")
				break
			}
			top = append(top, cat.SourceBadge(c.src)+" "+thousands(c.n))
		}
		if len(top) > 0 {
			para("By book: "+strings.Join(top, " · "), 0)
		}
		if len(st.yours) > 0 {
			var ps []string
			for id, n := range st.yours {
				ps = append(ps, thousands(n)+" in "+id)
			}
			sort.Strings(ps)
			para("Yours: "+strings.Join(ps, " · "), 0)
		} else {
			para("Yours: none yet (:new makes one)", render.Dim)
		}
	}
	if r.filters != "" {
		heading("Search")
		if strings.HasPrefix(r.filters, "/") {
			para(r.filters, 0)
		} else {
			para("/ then a name, or filters: "+r.filters, 0)
		}
	}
	if r.keys != "" {
		heading("Keys")
		para(r.keys+" · ? shows them all", 0)
	}
	heading("Getting around")
	para("enter or the letter opens a screen · :home comes back · ctrl+o jumps back · q quits", render.Dim)
	return render.Finish(out, h.env.Renderer.Theme)
}

// envContext is the context named name, for its aliases.
func (h *Home) envContext(name string) (tui.Context, bool) {
	if h.reg == nil {
		return nil, false
	}
	i, ok := h.reg.Lookup(name)
	if !ok {
		return nil, false
	}
	return h.reg.At(i), true
}

// thousands formats n with commas: 3,412.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
