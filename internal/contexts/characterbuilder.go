package contexts

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/dice"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// builder makes or changes a character step by step: the steps on the
// left, the step's choices beside them, and the card of the one under the
// cursor. Steps can be taken in any order and each choice is saved when
// it's made. It warns (character.Sheet.Todo) but refuses nothing.
type builder struct {
	c         *Characters
	fromPlay  bool // opened from the tracker, where it goes back to
	at        int  // step
	steps     tui.Menu
	choices   tui.Menu
	rows      []buildRow // nil: to be listed again
	filter    string
	filtering bool
	older     bool // list the other edition's entries too
	all       bool // spells of every class
	col       int  // of the ability grid
	sort      int  // of equipment, in gearSorts

	sub     *buildStep // a list opened from a step, shown in its place
	subFrom int        // the step's row it was opened from

	pager  tui.Pager
	doc    render.Doc
	docFor string
}

// buildRow is a choice. A row without an action is only text.
type buildRow struct {
	head  string
	cells []string
	id    catalog.EntityID
	has   bool                   // id is set: there's a card
	top   bool                   // among what's chosen, above the choices
	stays bool                   // listed only there, so a search looks at it too
	card  func(w int) render.Doc // in place of the entry's; named by its cells
	pick  func() tea.Cmd
	keys  map[string]func() tea.Cmd
}

type buildStep struct {
	key, title string
	// one is a step with a single answer: choosing goes to the next step.
	one   bool
	value func(b *builder) string
	rows  func(b *builder) []buildRow
	help  func(b *builder) string
	hint  string // its keys
}

// maxChoices is the most rows drawn: beyond it, searching is quicker than
// scrolling, and drawing thousands of items would be slow.
const maxChoices = 300

func builderKeys() []key.Binding {
	b := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	return []key.Binding{b("n / N", "next / previous step"), b("enter", "choose (and go on, where there's one answer)"),
		b("space", "turn a choice on or off"), b("/", "search the choices"), b("o", "also list the other edition's entries"),
		b("a", "spells: every class's · abilities: the standard array"), b("r", "abilities: roll 4d6 six times, without the lowest die"), b("h / l, - / +", "abilities: which column, and change it"),
		b("p", "spells: prepared or not"), b("R", "hit points: roll every level that has the average"),
		b("x", "clear, or remove an item"),
		b("esc", "back to the steps, then to the sheet; everything is saved already")}
}

func newBuilder(c *Characters, step string) *builder {
	b := &builder{c: c}
	b.steps.Columns = []tui.Column{{Title: "", Width: 1}, {Title: "", Width: 12}, {Title: "", Min: 6, Hide: 22}}
	for i, s := range buildSteps {
		if s.key == step {
			b.at = i
		}
	}
	b.load()
	return b
}

func (b *builder) ch() *character.Character { return b.c.entry.C }
func (b *builder) sheet() *character.Sheet  { return b.c.sheet }
func (b *builder) step() buildStep {
	if b.sub != nil {
		return *b.sub
	}
	return buildSteps[b.at]
}
func (b *builder) cat() *catalog.Catalog { return b.c.env.Catalog }

// changed lists the step again after the character changed.
func (b *builder) changed() { b.rows, b.docFor = nil, "" }

// goTo opens a step.
func (b *builder) goTo(i int) {
	b.at = max(min(i, len(buildSteps)-1), 0)
	b.filter, b.filtering, b.choices.Cursor, b.rows, b.sub = "", false, 0, nil, nil
	if b.step().key != "equipment" {
		b.sort = 0
	}
	b.pager.Top()
	b.load()
	b.toChosen()
}

// next goes to the next step, or back, past Features when there are none to
// pick.
func (b *builder) next(d int) {
	to := b.at + d
	if to > 0 && to < len(buildSteps) && buildSteps[to].key == "features" && len(b.sheet().Choices)+len(b.sheet().Unused()) == 0 {
		to += d
	}
	b.goTo(to)
}

const (
	markOn     = "●"
	markOff    = " "
	markHalf   = "○" // a spell not prepared
	markExpert = "◆"
	markTodo   = "!" // a step with something still to choose
)

func mark(on bool) string {
	if on {
		return markOn
	}
	return markOff
}

// load lists the step's choices, filtered.
func (b *builder) load() {
	if b.rows != nil {
		return
	}
	rows := b.step().rows(b)
	if f := strings.ToLower(strings.TrimSpace(b.filter)); f != "" {
		var starts, rest []buildRow
		listed := map[string]bool{}
		for _, r := range rows {
			if !r.top && len(r.cells) > 1 {
				listed[r.cells[1]] = true
			}
		}
		for _, r := range rows {
			if r.top && !r.stays && listed[r.cells[1]] { // it's marked among the choices
				continue
			}
			text := strings.ToLower(strings.Join(r.cells, " "))
			name := ""
			if len(r.cells) > 1 {
				name = strings.ToLower(r.cells[1])
			}
			r.head = ""
			if strings.HasPrefix(name, f) {
				starts = append(starts, r)
			} else if !slices.ContainsFunc(strings.Fields(f), func(w string) bool { return !strings.Contains(text, w) }) {
				rest = append(rest, r)
			}
		}
		rows = append(starts, rest...)
	}
	if n := len(rows); n > maxChoices {
		rows = append(rows[:maxChoices:maxChoices], buildRow{cells: []string{"", fmt.Sprintf("… and %d more: / searches", n-maxChoices)}})
	}
	if rows == nil {
		rows = []buildRow{}
	}
	b.rows = rows
	b.choices.Cursor = max(min(b.choices.Cursor, len(rows)-1), 0)
}

func (b *builder) layout() tui.Node {
	b.load()
	st := b.step()
	title := st.title
	if b.older {
		title += " (both editions)"
	}
	card := "Card"
	if r, ok := b.row(); ok && r.card != nil {
		card = r.cells[1]
	} else if ok && r.has {
		row := &b.cat().Entity(r.id).Row
		card = row.Name + " · " + b.cat().SourceBadge(row.Source)
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 24}, Node: tui.Pane{ID: "steps", Title: b.ch().Name}},
		tui.Item{Size: tui.Size{Weight: 3, Min: 34}, Node: tui.Pane{ID: "choices", Title: title}},
		tui.Item{Size: tui.Size{Weight: 3, Min: 20}, Node: tui.Pane{ID: "detail", Title: card}},
	)
}

func (b *builder) row() (buildRow, bool) {
	b.load()
	if b.choices.Cursor < len(b.rows) {
		return b.rows[b.choices.Cursor], true
	}
	return buildRow{}, false
}

func (b *builder) moveTo(i int) {
	b.choices.Cursor = max(min(i, len(b.rows)-1), 0)
	b.pager.Top()
}

func (b *builder) key(k tea.KeyPressMsg, focus string) tea.Cmd {
	b.load()
	if b.filtering {
		return b.filterKey(k)
	}
	s := k.String()
	switch s {
	case "n":
		b.next(1)
		return tui.FocusPane("choices")
	case "N":
		b.next(-1)
		return tui.FocusPane("choices")
	case "q":
		return b.leave()
	case "/":
		b.filtering = true
		return tui.FocusPane("choices")
	case "o":
		b.older = !b.older
		b.rows = nil
		b.moveTo(0)
		return nil
	}
	switch focus {
	case "steps":
		switch {
		case s == "esc":
			return b.leave()
		case s == "enter" || s == "l":
			return tui.FocusPane("choices")
		case key.Matches(k, tui.ListKeys.Down):
			b.goTo(b.at + 1)
		case key.Matches(k, tui.ListKeys.Up):
			b.goTo(b.at - 1)
		}
		return nil
	case "detail":
		if s == "esc" {
			return tui.FocusPane("choices")
		}
		return b.pager.Update(k)
	}
	r, ok := b.row()
	if ok {
		if s == "=" {
			s = "+"
		}
		if do := r.keys[s]; do != nil {
			return do()
		}
	}
	switch {
	case s == "esc" && b.filter != "":
		b.filter, b.rows = "", nil
		b.moveTo(0)
	case s == "esc" && b.sub != nil:
		b.closeSub()
	case s == "esc":
		return tui.FocusPane("steps")
	case s == "f" && b.step().key == "equipment":
		b.sort, b.rows = (b.sort+1)%len(gearSorts), nil
		b.moveTo(0)
	case key.Matches(k, tui.ListKeys.Down):
		b.moveTo(b.choices.Cursor + 1)
	case key.Matches(k, tui.ListKeys.Up):
		b.moveTo(b.choices.Cursor - 1)
	case key.Matches(k, tui.ListKeys.Top), s == "g":
		b.moveTo(0)
	case key.Matches(k, tui.ListKeys.Bottom):
		b.moveTo(len(b.rows) - 1)
	case key.Matches(k, tui.ListKeys.HalfDown), key.Matches(k, tui.ListKeys.PageDown):
		b.moveTo(b.choices.Cursor + 10)
	case key.Matches(k, tui.ListKeys.HalfUp), key.Matches(k, tui.ListKeys.PageUp):
		b.moveTo(b.choices.Cursor - 10)
	case (s == "enter" || s == "space") && ok && r.pick != nil:
		at, sub := b.at, b.sub
		cmd := r.pick()
		if b.sub == sub && b.step().one && s == "enter" && b.c.build == b && b.at == at {
			b.next(1)
		}
		return cmd
	case s == "a" && b.step().key == "spells":
		b.all, b.rows = !b.all, nil
		b.moveTo(0)
	}
	return nil
}

func (b *builder) filterKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter", "down", "up":
		b.filtering = false
		return nil
	case "esc":
		b.filter, b.filtering = "", false
	case "backspace":
		if b.filter == "" {
			b.filtering = false
			return nil
		}
		r := []rune(b.filter)
		b.filter = string(r[:len(r)-1])
	case "ctrl+u":
		b.filter = ""
	default:
		if k.Text == "" {
			return nil
		}
		b.filter += k.Text
	}
	b.rows = nil
	b.moveTo(0)
	b.load()
	return nil
}

// leave closes the builder; there's nothing to save.
func (b *builder) leave() tea.Cmd {
	b.c.build = nil
	b.c.docW = 0
	if b.fromPlay {
		for i, r := range b.c.rows { // on the last companion
			if r.friend != nil {
				b.c.play.Cursor = i
			}
		}
		return tui.FocusPane("play")
	}
	return tui.FocusPane("detail")
}

func (b *builder) view(pane string, w, h int, focused bool) string {
	b.load()
	switch pane {
	case "steps":
		b.steps.Rows, b.steps.Cursor = nil, b.at
		for _, s := range buildSteps {
			v := s.value(b)
			m := mark(v != "")
			if slices.ContainsFunc(b.sheet().Todo, func(t character.Todo) bool { return t.Step == s.key }) {
				m = markTodo
			}
			b.steps.Rows = append(b.steps.Rows, []string{m, s.title, v})
		}
		list := b.steps.View(w, min(h, len(buildSteps)), focused)
		if todo := b.sheet().Todo; len(todo) > 0 && h > len(buildSteps)+2 {
			list += "\n\n" + pickTitle.Render("Still to do")
			for _, t := range todo { // in full in its step
				list += "\n" + filterLabel.Render(ansi.Truncate("· "+t.Short, w, "…"))
			}
		}
		return list
	case "choices":
		st := b.step()
		var top []string
		if t := st.help(b); t != "" {
			top = strings.Split(ansi.Wrap(t, w, ""), "\n")
		}
		for _, t := range b.sheet().Todo {
			if t.Step == st.key {
				for _, l := range strings.Split(ansi.Wrap(markTodo+" "+t.Text, w, ""), "\n") {
					top = append(top, pickTitle.Render(l))
				}
			}
		}
		if b.filtering || b.filter != "" {
			f := "/" + b.filter
			if b.filtering {
				f += "█"
			}
			top = append(top, f)
		}
		if len(top) > 0 {
			top = append(top, "")
		}
		hint := filterLabel.Render(ansi.Truncate(st.hint, w, "…"))
		if b.sub == nil {
			hint = filterLabel.Render(ansi.Truncate(st.hint+" · n next step", w, "…"))
		}
		room := h - len(top) - 2
		if room < 3 {
			top, room = nil, h-2
		}
		body := filterLabel.Render("nothing here")
		if len(b.rows) > 0 {
			b.choices.Columns = []tui.Column{{Title: "", Width: 1}, {Title: "", Min: 14}, {Title: "", Width: 10, Hide: 38}, {Title: "", Width: 10, Hide: 48}}
			if st.key == "abilities" {
				b.choices.Columns = []tui.Column{{Width: 1}, {Min: 4}, {Width: 5, Right: true}, {Width: 6, Right: true}, {Width: 6, Right: true}, {Width: 9, Right: true}}
			} else if st.key == "details" || st.key == "hp" {
				b.choices.Columns = []tui.Column{{Width: 1}, {Width: 20}, {Min: 8}}
			} else if st.key == "start-option" {
				b.choices.Columns = []tui.Column{{Width: 1}, {Min: 14}}
			} else if st.key == "level" {
				b.choices.Columns = []tui.Column{{Width: 1}, {Width: 8}, {Min: 8}}
			}
			b.choices.Rows, b.choices.Headings = nil, map[int]string{}
			for i, r := range b.rows {
				b.choices.Rows = append(b.choices.Rows, r.cells)
				if r.head != "" {
					b.choices.Headings[i] = r.head
				}
			}
			body = b.choices.View(w, room, focused)
		}
		out := strings.Join(append(top, body), "\n")
		if n := strings.Count(out, "\n") + 1; n < h-1 {
			out += strings.Repeat("\n", h-1-n)
		}
		return out + "\n" + hint
	case "detail":
		r, ok := b.row()
		if ok && r.card != nil {
			if want := fmt.Sprint(b.step().key, "|", r.cells[1], "|", w); b.docFor != want {
				b.doc, b.docFor = r.card(w), want
			}
			return b.pager.View(b.doc, h)
		}
		if !ok || !r.has {
			return ""
		}
		if want := fmt.Sprint(r.id, "|", w); b.docFor != want {
			b.doc, b.docFor = b.c.env.card(r.id, w), want
		}
		return b.pager.View(b.doc, h)
	}
	return ""
}

// commit saves a change, and keeps the cursor on the row it's on though
// rows may have come or gone above it.
func (b *builder) commit() tea.Cmd {
	var was buildRow
	if b.choices.Cursor < len(b.rows) {
		was = b.rows[b.choices.Cursor]
	}
	cmd := b.c.save()
	if b.c.build != b || len(was.cells) < 2 {
		return cmd
	}
	b.load()
	same := func(r buildRow) bool {
		return r.top == was.top && r.has == was.has && r.id == was.id && len(r.cells) > 1 && r.cells[1] == was.cells[1]
	}
	if b.choices.Cursor < len(b.rows) && same(b.rows[b.choices.Cursor]) {
		return cmd
	}
	if at := slices.IndexFunc(b.rows, same); at >= 0 {
		b.choices.Cursor = at
	}
	return cmd
}

// ref is an entry's reference as files keep it.
func (b *builder) ref(id catalog.EntityID) string {
	return character.RefTo(character.BookRef(b.cat(), id))
}

// same reports whether a reference names the entry, in any printing.
func (b *builder) same(id catalog.EntityID, k model.Kind, ref string) bool {
	r, err := model.ParseRef(k, ref)
	if err != nil {
		return false
	}
	got, ok := b.cat().Resolve(r)
	return ok && b.cat().GroupOf(got) == b.cat().GroupOf(id)
}

func (b *builder) badge(id catalog.EntityID) string {
	return b.cat().SourceBadge(b.cat().Entity(id).Row.Source)
}

// single lists a kind's entries, of which one is chosen.
func (b *builder) single(k model.Kind, ids []catalog.EntityID, now string, set func(id catalog.EntityID)) []buildRow {
	var out []buildRow
	for _, id := range ids {
		row := &b.cat().Entity(id).Row
		out = append(out, buildRow{id: id, has: true, cells: []string{mark(b.same(id, k, now)), row.Name, b.badge(id)},
			pick: func() tea.Cmd {
				if !b.same(id, k, now) {
					set(id)
				}
				return b.commit()
			}})
	}
	return out
}

// toggles lists entries that can each be on or off in refs.
func (b *builder) toggles(k model.Kind, ids []catalog.EntityID, refs *[]string, extra func(id catalog.EntityID) string) []buildRow {
	var out []buildRow
	for _, id := range ids {
		is := func(s string) bool { return b.same(id, k, s) }
		cells := []string{mark(slices.ContainsFunc(*refs, is)), b.cat().Entity(id).Row.Name, "", b.badge(id)}
		if extra != nil {
			cells[2] = extra(id)
		}
		out = append(out, buildRow{id: id, has: true, cells: cells, pick: func() tea.Cmd {
			if slices.ContainsFunc(*refs, is) {
				*refs = slices.DeleteFunc(*refs, is)
			} else {
				*refs = append(*refs, b.ref(id))
			}
			return b.commit()
		}})
	}
	return out
}

func names(refs []string) string {
	var out []string
	for _, r := range refs {
		out = append(out, character.RefName(r))
	}
	return strings.Join(out, ", ")
}

func noHelp(*builder) string { return "" }

func (b *builder) firstClass() (character.Class, *body.Class) {
	if len(b.ch().Classes) == 0 {
		return character.Class{}, nil
	}
	cl := b.ch().Classes[0]
	r, err := model.ParseRef(model.KindClass, cl.Class)
	if err != nil {
		return cl, nil
	}
	cb, _ := character.Lookup[body.Class](b.cat(), r)
	return cl, cb
}

// facetHas reports whether an entry's facet has a value.
func (b *builder) facetHas(id catalog.EntityID, facet, value string) bool {
	return slices.Contains(b.cat().Entity(id).Row.Facet(facet), value)
}

var buildSteps []buildStep

func init() { // the steps refer to the builder, which lists them
	buildSteps = []buildStep{
		{key: "rules", title: "Rules", one: true, hint: "enter chooses", help: func(*builder) string {
			return "The rules the character is made with. They decide which books' entries are offered; o in any step offers the others too."
		}, value: func(b *builder) string { return b.ch().Rules }, rows: rulesRows},
		{key: "class", title: "Class", one: true, hint: "enter chooses · / searches", help: noHelp,
			value: func(b *builder) string { cl, _ := b.firstClass(); return character.RefName(cl.Class) }, rows: classRows},
		{key: "level", title: "Level", one: true, hint: "enter chooses", help: func(b *builder) string {
			if len(b.ch().Classes) == 0 {
				return "Choose a class first."
			}
			return "Start at level 1, or at any level."
		}, value: func(b *builder) string {
			if n := b.ch().TotalLevel(); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		}, rows: levelRows},
		{key: "hp", title: "Hit points", hint: "R rolls all · enter one · x average", help: func(b *builder) string {
			t := "Each level gives the average unless you roll, or type what you rolled. Constitution is added for you."
			if g := b.gains(); g != "" {
				t += fmt.Sprintf(" Level %d brings: %s.", b.ch().Classes[0].Level, g)
			}
			return t
		}, value: func(b *builder) string {
			if len(b.ch().Classes) == 0 {
				return ""
			}
			return strconv.Itoa(b.sheet().MaxHP)
		}, rows: hpRows},
		{key: "subclass", title: "Subclass", one: true, hint: "enter chooses · x clears", help: func(b *builder) string {
			cl, cb := b.firstClass()
			if cb == nil {
				return "Choose a class first."
			}
			if lv := character.ReadClass(cb, true).SubclassLevel; lv > cl.Level {
				return fmt.Sprintf("%ss choose one at level %d.", cb.Name, lv)
			} else {
				return b.olderSubclass(cl, lv)
			}
		}, value: func(b *builder) string { cl, _ := b.firstClass(); return character.RefName(cl.Subclass) }, rows: subclassRows},
		{key: "species", title: "Species", one: true, hint: "enter chooses · / searches", help: noHelp,
			value: func(b *builder) string { return character.RefName(b.ch().Species) }, rows: grouped("species", speciesRows)},
		{key: "background", title: "Background", one: true, hint: "enter chooses · / searches", help: func(b *builder) string {
			return "Its skills, tools and feat are added for you."
		}, value: func(b *builder) string { return character.RefName(b.ch().Background) }, rows: grouped("background", backgroundRows)},
		{key: "features", title: "Features", hint: "space picks · / searches", help: featureHelp, value: featureValue, rows: featureRows},
		{key: "abilities", title: "Abilities", hint: "r roll · a array · J/K swap · -/+ change · h/l column · enter types", help: abilityHelp,
			value: func(b *builder) string {
				if b.ch().Abilities == (character.Scores{10, 10, 10, 10, 10, 10}) {
					return ""
				}
				var out []string
				for i := range 6 {
					out = append(out, strconv.Itoa(b.ch().Score(i)))
				}
				return strings.Join(out, " ")
			}, rows: abilityRows},
		{key: "skills", title: "Skills", hint: "space: proficient ●, expertise ◆, neither", help: skillHelp,
			value: func(b *builder) string { return strings.Join(b.ch().Skills, ", ") }, rows: skillRows},
		{key: "feats", title: "Feats", hint: "space on/off · + again · / searches", help: featHelp,
			value: func(b *builder) string { return names(b.ch().Feats) }, rows: featRows},
		{key: "options", title: "Options", hint: "space on/off · + again · / searches", help: func(b *builder) string {
			if len(b.ch().OptionChoices(b.cat())) == 0 {
				return "Nothing to choose at this level: invocations, maneuvers, metamagic and the like show up here."
			}
			if cl, _ := b.firstClass(); b.ch().Rules != "2014" && strings.EqualFold(character.RefName(cl.Class), "warlock") {
				return "In the 2024 rules a pact, such as Pact of the Blade, is an invocation. In 2014 it's a choice of its own at level 3."
			}
			return ""
		}, value: func(b *builder) string { return names(b.ch().Options) }, rows: optionRows},
		{key: "spells", title: "Spells", hint: "space on/off · p prepared · a every class's · / searches", help: spellHelp,
			value: func(b *builder) string {
				var out []string
				for _, s := range b.ch().Spells {
					out = append(out, character.RefName(s.Spell))
				}
				return strings.Join(out, ", ")
			}, rows: spellRows},
		{key: "equipment", title: "Equipment", hint: "enter adds, or equips ● · f kind · -/+ how many · t attune · x remove", help: equipmentHelp, value: func(b *builder) string {
			var out []string
			for _, it := range b.ch().Equipment {
				out = append(out, it.Label())
			}
			return strings.Join(out, ", ")
		}, rows: equipmentRows},
		{key: "companions", title: "Companions", hint: "enter adds, or names · h hit points · l spell level · x remove", help: func(*builder) string {
			return "Familiars, beasts, mounts and summoned spirits. The tracker keeps their hit points."
		}, value: companionValue, rows: companionRows},
		{key: "details", title: "Details", hint: "enter edits · x clears", help: func(*builder) string {
			return "Enter opens a list or asks for text. For the numbers at the end, +1 adds to what's worked out and 15 replaces it."
		}, value: func(b *builder) string { return b.ch().Alignment }, rows: detailRows},
	}
}

func (b *builder) options(k ...model.Kind) []catalog.EntityID {
	return b.c.env.optionsFor(b.ch().Edition(), b.older, k...)
}

func rulesRows(b *builder) []buildRow {
	var out []buildRow
	for _, r := range []struct{ rules, name string }{{"2024", "2024 rules"}, {"2014", "2014 rules"}} {
		out = append(out, buildRow{cells: []string{mark(b.ch().Rules == r.rules), r.name}, pick: func() tea.Cmd {
			if b.ch().Rules != r.rules {
				b.ch().Rules = r.rules
				b.toEdition()
				b.originIncreases()
			}
			return b.commit()
		}})
	}
	return out
}

// originIncreases starts the increases from the character's origin again:
// a 2014 race's fixed ones, or none, for the player to share out.
func (b *builder) originIncreases() {
	c := b.ch()
	c.Origin = character.Scores{}
	if c.Rules != "2014" {
		return
	}
	if sp, ok := b.species(); ok {
		c.Origin, _ = character.SpeciesIncreases(sp)
	}
}

func (b *builder) species() (*body.Species, bool) {
	r, err := model.ParseRef(model.KindSpecies, b.ch().Species)
	if err != nil {
		return nil, false
	}
	return character.Lookup[body.Species](b.cat(), r)
}

func classRows(b *builder) []buildRow {
	ids := slices.DeleteFunc(b.options(model.KindClass), func(id catalog.EntityID) bool { return b.facetHas(id, "flag", "sidekick") })
	cl, _ := b.firstClass()
	rows := b.single(model.KindClass, ids, cl.Class, func(id catalog.EntityID) {
		c := b.ch()
		hd := 0
		if v := b.cat().Entity(id).Row.Facet("hd"); len(v) > 0 {
			hd = atoi(strings.TrimPrefix(v[0], "d"))
		}
		next := character.Class{Class: b.ref(id), Level: max(cl.Level, 1), HitDie: hd}
		if len(c.Classes) == 0 {
			c.Classes = []character.Class{next}
		} else {
			c.Classes[0] = next
			for id := range c.Choices { // so does what its features let it pick
				if strings.HasPrefix(id, character.RefName(cl.Class)+"/") && character.RefName(next.Class) != character.RefName(cl.Class) {
					delete(c.Choices, id)
				}
			}
			// The old class's skills go; the background's stay.
			c.Skills, c.Expertise = character.BackgroundSkills(b.cat(), c.Background), nil
			for _, s := range b.speciesSkills(c.Species) {
				if !slices.Contains(c.Skills, s) {
					c.Skills = append(c.Skills, s)
				}
			}
		}
	})
	return b.withNow(model.KindClass, cl.Class, rows, func() { b.ch().Classes = b.ch().Classes[1:] })
}

func levelRows(b *builder) []buildRow {
	c := b.ch()
	if len(c.Classes) == 0 {
		return nil
	}
	_, cb := b.firstClass()
	var others int
	for _, cl := range c.Classes[1:] {
		others += cl.Level
	}
	var out []buildRow
	for lv := 1; lv+others <= 20; lv++ {
		var gains []string
		if cb != nil {
			for _, f := range cb.Features {
				if f.Level == lv {
					gains = append(gains, f.Name)
				}
			}
		}
		out = append(out, buildRow{card: b.levelCard(c.Classes[0], lv), cells: []string{mark(c.Classes[0].Level == lv), "Level " + strconv.Itoa(lv), strings.Join(gains, ", ")},
			pick: func() tea.Cmd {
				c.Classes[0].Level = lv
				if cb != nil && lv < character.ReadClass(cb, true).SubclassLevel {
					c.Classes[0].Subclass = ""
				}
				return b.commit()
			}})
	}
	return out
}

// hitDie is the faces of a class's hit die.
func (b *builder) hitDie(cl *character.Class) int {
	if cl.HitDie > 0 {
		return cl.HitDie
	}
	if r, err := model.ParseRef(model.KindClass, cl.Class); err == nil { // a file that doesn't say
		if cb, ok := character.Lookup[body.Class](b.cat(), r); ok && cb.HitDie > 0 {
			return cb.HitDie
		}
	}
	return 8
}

// rollHP rolls every level that still has the average.
func (b *builder) rollHP() tea.Cmd {
	c := b.ch()
	var rolled []string
	for i := range c.Classes {
		cl := &c.Classes[i]
		die := b.hitDie(cl)
		for lv := 1; lv <= cl.Level; lv++ {
			if i == 0 && lv == 1 || lv <= len(cl.HP) && cl.HP[lv-1] > 0 {
				continue
			}
			for len(cl.HP) < lv {
				cl.HP = append(cl.HP, 0)
			}
			r, _ := b.c.env.rolls.roll(character.RefName(cl.Class)+" "+strconv.Itoa(lv)+" hit points",
				dice.Dice{Terms: []dice.Term{{N: 1, Faces: die}}})
			cl.HP[lv-1] = r.Total
			rolled = append(rolled, strconv.Itoa(r.Total))
		}
	}
	switch len(rolled) {
	case 0:
		return tui.Status("no level has the average to roll for · x on one takes it back")
	case 1:
		b.c.tell("Rolled 1 level: " + rolled[0])
	default:
		b.c.tell(fmt.Sprintf("Rolled %d levels, lowest first: %s", len(rolled), strings.Join(rolled, ", ")))
	}
	return b.commit()
}

func hpRows(b *builder) []buildRow {
	c := b.ch()
	var out []buildRow
	for i := range c.Classes {
		cl := &c.Classes[i]
		die := b.hitDie(cl)
		for lv := 1; lv <= cl.Level; lv++ {
			label := character.RefName(cl.Class) + " " + strconv.Itoa(lv)
			if i == 0 && lv == 1 {
				out = append(out, buildRow{card: b.levelCard(*cl, lv), cells: []string{markOn, label, fmt.Sprintf("%d (all of the d%d)", die, die)},
					keys: map[string]func() tea.Cmd{"R": b.rollHP}})
				continue
			}
			text, rolled := fmt.Sprintf("%d (average)", die/2+1), false
			if lv <= len(cl.HP) && cl.HP[lv-1] > 0 {
				text, rolled = fmt.Sprintf("%d (rolled on d%d)", cl.HP[lv-1], die), true
			}
			set := func(n int) tea.Cmd {
				for len(cl.HP) < lv {
					cl.HP = append(cl.HP, 0)
				}
				cl.HP[lv-1] = n
				if !slices.ContainsFunc(cl.HP, func(n int) bool { return n > 0 }) {
					cl.HP = nil
				}
				return b.commit()
			}
			out = append(out, buildRow{card: b.levelCard(*cl, lv), cells: []string{mark(rolled), label, text},
				keys: map[string]func() tea.Cmd{"x": func() tea.Cmd { return set(0) }, "R": b.rollHP},
				pick: func() tea.Cmd {
					d := "1d" + strconv.Itoa(die)
					b.c.prompt = &linePrompt{title: label + ": rolled on the d" + strconv.Itoa(die), help: rollHelp(d, "x on the list takes the average"), number: true, dice: d, then: func(s string) tea.Cmd {
						n, err := strconv.Atoi(s)
						if err != nil || n < 1 || n > die {
							return tui.Status(fmt.Sprintf("a d%d rolls 1 to %d", die, die))
						}
						return set(n)
					}}
					return nil
				}})
		}
	}
	// The newest level first: it's what levelling up asks about.
	slices.Reverse(out)
	return out
}

func subclassRows(b *builder) []buildRow {
	cl, cb := b.firstClass()
	if cb == nil {
		return nil
	}
	r, _ := model.ParseRef(model.KindClass, cl.Class)
	class, ok := b.cat().Resolve(r)
	if !ok {
		return nil
	}
	cat := b.cat()
	// What counts is the class it belongs to, whatever the book's edition:
	// the packs attach older subclasses to the 2024 classes themselves.
	best := map[catalog.GroupID]catalog.EntityID{}
	for i := range cat.Entities {
		row := &cat.Entities[i].Row
		if row.Kind != model.KindSubclass || len(row.Parents) == 0 || !cat.SourceEnabled(row.Source) {
			continue
		}
		id := catalog.EntityID(i)
		if p, ok := cat.Resolve(row.Parents[0]); !ok || p != class {
			continue
		}
		if src, _ := cat.Source(row.Source); !b.older && src.Edition != model.EditionUnknown && src.Edition != b.ch().Edition() && b.ch().Rules == "2014" {
			continue
		}
		if cur, ok := best[cat.GroupOf(id)]; !ok || cat.Prefer(id, cur) {
			best[cat.GroupOf(id)] = id
		}
	}
	var ids []catalog.EntityID
	for _, id := range best {
		ids = append(ids, id)
	}
	// Those of the character's own edition first.
	other := func(id catalog.EntityID) bool {
		src, _ := cat.Source(cat.Entity(id).Row.Source)
		return src.Edition != model.EditionUnknown && src.Edition != b.ch().Edition()
	}
	slices.SortFunc(ids, func(x, y catalog.EntityID) int {
		if ox, oy := other(x), other(y); ox != oy {
			if oy {
				return -1
			}
			return 1
		}
		return strings.Compare(cat.Entity(x).Row.Name, cat.Entity(y).Row.Name)
	})
	now, has := cl.SubclassRef()
	nowID, found := cat.Resolve(now)
	clear := func() tea.Cmd { b.ch().Classes[0].Subclass = ""; return b.commit() }
	var out []buildRow
	older := false
	for _, id := range ids {
		head := ""
		if other(id) && !older {
			older, head = true, "From the other edition's books"
		}
		on := has && found && cat.GroupOf(nowID) == cat.GroupOf(id)
		out = append(out, buildRow{head: head, id: id, has: true, cells: []string{mark(on), cat.Entity(id).Row.Name, b.badge(id)},
			keys: map[string]func() tea.Cmd{"x": clear},
			pick: func() tea.Cmd { b.ch().Classes[0].Subclass = b.ref(id); return b.commit() }})
	}
	return b.withSubclass(cl, out, clear)
}

// withSubclass puts the subclass first when the list lacks it.
func (b *builder) withSubclass(cl character.Class, rows []buildRow, clear func() tea.Cmd) []buildRow {
	rows = b.withNow(model.KindSubclass, cl.Subclass, rows, func() { clear() })
	if len(rows) > 0 && rows[0].top {
		if r, ok := cl.SubclassRef(); ok {
			if id, ok := b.cat().Resolve(r); ok {
				rows[0].id, rows[0].has, rows[0].cells[2] = id, true, b.badge(id)
			}
		}
	}
	return rows
}

func speciesRows(b *builder) []buildRow {
	ids := slices.DeleteFunc(b.options(model.KindSpecies), func(id catalog.EntityID) bool { return b.facetHas(id, "flag", "base") })
	rows := b.single(model.KindSpecies, ids, b.ch().Species, func(id catalog.EntityID) {
		c := b.ch()
		bg := character.BackgroundSkills(b.cat(), c.Background)
		for _, s := range b.speciesSkills(c.Species) {
			if !slices.Contains(bg, s) {
				c.Skills, c.Expertise = without(c.Skills, s), without(c.Expertise, s)
			}
		}
		c.Species = b.ref(id)
		for _, s := range b.speciesSkills(c.Species) {
			if !slices.Contains(c.Skills, s) {
				c.Skills = append(c.Skills, s)
			}
		}
		if b.ch().Rules == "2014" {
			b.originIncreases()
		}
	})
	return b.withNow(model.KindSpecies, b.ch().Species, rows, func() { b.ch().Species = "" })
}

func backgroundRows(b *builder) []buildRow {
	rows := b.single(model.KindBackground, b.options(model.KindBackground), b.ch().Background, func(id catalog.EntityID) {
		c := b.ch()
		old := c.Background
		oldTools, oldFeats := b.backgroundGives(old)
		sp := b.speciesSkills(c.Species)
		for _, s := range character.BackgroundSkills(b.cat(), old) {
			if slices.Contains(sp, s) {
				continue
			}
			c.Skills = without(c.Skills, s)
			c.Expertise = without(c.Expertise, s)
		}
		for _, t := range oldTools {
			c.Proficiencies.Tools = without(c.Proficiencies.Tools, t)
		}
		for _, f := range oldFeats {
			c.Feats = without(c.Feats, f)
		}
		c.Background = b.ref(id)
		tools, feats := b.backgroundGives(c.Background)
		add := func(to *[]string, vs []string) {
			for _, v := range vs {
				if !slices.Contains(*to, v) {
					*to = append(*to, v)
				}
			}
		}
		add(&c.Skills, character.BackgroundSkills(b.cat(), c.Background))
		add(&c.Proficiencies.Tools, tools)
		add(&c.Feats, feats)
		if c.Rules != "2014" {
			c.Origin = character.Scores{}
		}
	})
	return b.withNow(model.KindBackground, b.ch().Background, rows, func() { b.ch().Background = "" })
}

func without(list []string, v string) []string {
	return slices.DeleteFunc(list, func(s string) bool { return strings.EqualFold(s, v) })
}

// backgroundGives are the tools and feats a background gives.
func (b *builder) backgroundGives(ref string) (tools, feats []string) {
	r, err := model.ParseRef(model.KindBackground, ref)
	if err != nil {
		return nil, nil
	}
	bg, ok := character.Lookup[body.Background](b.cat(), r)
	if !ok {
		return nil, nil
	}
	for _, f := range bg.Feats { // "savage attacker", from the background's book
		if id, ok := b.cat().Resolve(model.Ref{Kind: model.KindFeat, Name: f, Source: r.Source}); ok {
			feats = append(feats, b.ref(id))
		}
	}
	return bg.Tools, feats
}

// improvements is how many Ability Score Improvements its levels gave.
func (b *builder) improvements() int {
	n := 0
	for _, f := range b.sheet().Features {
		if f.Name == "Ability Score Improvement" && f.Level > 0 {
			n++
		}
	}
	return n
}

// pointCosts are what a score costs with point buy, from 8 to 15.
var pointCosts = [...]int{0, 1, 2, 3, 4, 5, 7, 9}

func abilityHelp(b *builder) string {
	c := b.ch()
	spent, buys := 0, true
	for _, v := range c.Abilities {
		if v < 8 || v > 15 {
			buys = false
			break
		}
		spent += pointCosts[v-8]
	}
	var out []string
	if buys {
		out = append(out, fmt.Sprintf("Point buy: %d of 27 points.", spent))
	} else {
		out = append(out, "Point buy covers 8 to 15.")
	}
	if c.Rules == "2014" {
		if sp, ok := b.species(); ok {
			if _, choose := character.SpeciesIncreases(sp); choose != "" {
				out = append(out, "Origin: "+choose+".")
			}
		}
	} else if r, err := model.ParseRef(model.KindBackground, c.Background); err == nil {
		if bg, ok := character.Lookup[body.Background](b.cat(), r); ok && len(bg.Abilities) > 0 {
			var abs []string
			for _, a := range bg.Abilities {
				abs = append(abs, strings.ToUpper(a))
			}
			out = append(out, fmt.Sprintf("Origin: %s, +2 and +1 or +1 each (%d of 3 given).", strings.Join(abs, ", "), c.Origin.Total()))
		}
	}
	if n := b.improvements(); n > 0 {
		out = append(out, fmt.Sprintf("Levels: %d improvement(s) of +2, or feats instead (%d points given).", n, c.Increases.Total()))
	}
	return strings.Join(out, " ")
}

// standardArray is for who'd rather not roll: 27 points of point buy.
var standardArray = character.Scores{15, 14, 13, 12, 10, 8}

// rollAbilities rolls the six scores, 4d6 without the lowest die each, and
// puts the highest first, to swap from there.
func (b *builder) rollAbilities() tea.Cmd {
	d, err := dice.Parse("4d6kh3")
	if err != nil {
		return tui.Status(err.Error())
	}
	var got character.Scores
	var rolled []string
	for i := range got {
		r, _ := b.c.env.rolls.roll("Ability score", d)
		got[i] = r.Total
		rolled = append(rolled, strconv.Itoa(r.Total))
	}
	slices.SortFunc(got[:], func(x, y int) int { return y - x })
	b.ch().Abilities = got
	b.c.tell("Rolled " + strings.Join(rolled, ", ") + " (4d6 each, lowest dropped) · J/K swap")
	return b.commit()
}

// replaceScores runs do, which sets all six scores. It asks first if that
// loses some that were rolled or typed.
func (b *builder) replaceScores(what string, do func() tea.Cmd) tea.Cmd {
	now := b.ch().Abilities
	sorted := now
	slices.SortFunc(sorted[:], func(x, y int) int { return y - x })
	if now == (character.Scores{10, 10, 10, 10, 10, 10}) || sorted == standardArray {
		return do()
	}
	b.c.prompt = &linePrompt{title: what, help: fmt.Sprintf("enter replaces %s · esc keeps them", strings.Trim(fmt.Sprint(now), "[]")),
		then: func(string) tea.Cmd { return do() }}
	return nil
}

func abilityRows(b *builder) []buildRow {
	c := b.ch()
	cols := []*character.Scores{&c.Abilities, &c.Origin, &c.Increases}
	lims := [][2]int{{1, 30}, {0, 10}, {0, 20}}
	var out []buildRow
	for i, name := range character.AbilityNames {
		cells := []string{"", name}
		for j, col := range cols {
			t := strconv.Itoa(col[i])
			if j > 0 {
				t = fmt.Sprintf("%+d", col[i])
			}
			if j == b.col {
				t = "[" + t + "]"
			} else {
				t += " "
			}
			cells = append(cells, t)
		}
		cells = append(cells, fmt.Sprintf("%d (%+d)", c.Score(i), character.Mod(c.Score(i))))
		set := func(n int) tea.Cmd {
			cols[b.col][i] = max(min(n, lims[b.col][1]), lims[b.col][0])
			return b.commit()
		}
		side := func(d int) func() tea.Cmd {
			return func() tea.Cmd { b.col = (b.col + d + 3) % 3; b.rows = nil; return nil }
		}
		swap := func(d int) func() tea.Cmd {
			return func() tea.Cmd {
				j := i + d
				if j < 0 || j > 5 {
					return nil
				}
				c.Abilities[i], c.Abilities[j] = c.Abilities[j], c.Abilities[i]
				b.choices.Cursor = j
				return b.commit()
			}
		}
		r := buildRow{cells: cells, card: func(w int) render.Doc { return b.c.env.Renderer.AbilityCard(b.sheet(), i, w) }, keys: map[string]func() tea.Cmd{
			"h": side(-1), "left": side(-1), "l": side(1), "right": side(1),
			"-": func() tea.Cmd { return set(cols[b.col][i] - 1) }, "+": func() tea.Cmd { return set(cols[b.col][i] + 1) },
			"J": swap(1), "K": swap(-1),
			"a": func() tea.Cmd {
				return b.replaceScores("Use the standard array?", func() tea.Cmd { c.Abilities = standardArray; return b.commit() })
			},
			"r": func() tea.Cmd { return b.replaceScores("Roll all six scores again?", b.rollAbilities) },
		}, pick: func() tea.Cmd {
			b.c.prompt = &linePrompt{title: name, then: func(s string) tea.Cmd {
				n, err := strconv.Atoi(strings.TrimPrefix(s, "+"))
				if err != nil {
					return tui.Status("not a number: " + s)
				}
				return set(n)
			}}
			return nil
		}}
		if i == 0 {
			r.head = "Columns: score, origin, levels, total"
		}
		out = append(out, r)
	}
	return out
}

func skillHelp(b *builder) string {
	_, cb := b.firstClass()
	if cb == nil {
		return ""
	}
	r := character.ReadClass(cb, true)
	from := "any"
	if len(r.SkillFrom) > 0 {
		from = strings.Join(r.SkillFrom, ", ")
	}
	n := b.sheet().SkillBudget(b.cat())
	t := fmt.Sprintf("%s in all. %s: choose %d from %s.", have(n), cb.Name, r.SkillCount, from)
	if bg := character.BackgroundSkills(b.cat(), b.ch().Background); len(bg) > 0 {
		t += " Background: " + strings.Join(bg, ", ") + "."
	}
	if sp := b.speciesSkills(b.ch().Species); len(sp) > 0 {
		t += " Species: " + strings.Join(sp, ", ") + "."
	}
	more := func(m character.SkillChoice) {
		t += fmt.Sprintf(" %s: %d", m.Name, m.Count)
		if len(m.From) > 0 && !slices.Equal(m.From, r.SkillFrom) {
			t += " from " + strings.Join(m.From, ", ")
		}
		t += "."
	}
	for _, m := range b.sheet().MoreSkills {
		more(m)
	}
	if e := b.sheet().ExpertiseBudget(); e.Want > 0 {
		t += " Expertise: " + have(e) + "."
		for _, m := range b.sheet().MoreExpertise {
			if len(m.From) > 0 {
				more(m)
			}
		}
	}
	return t
}

func skillRows(b *builder) []buildRow {
	c := b.ch()
	var from []string
	if _, cb := b.firstClass(); cb != nil {
		from = character.ReadClass(cb, true).SkillFrom
	}
	bg, sp := character.BackgroundSkills(b.cat(), c.Background), b.speciesSkills(c.Species)
	var out []buildRow
	for i, k := range character.Skills {
		lv := b.sheet().Skills[i].Prof
		src, given := "", b.sheet().Skills[i].From
		if given != "" {
			src = "given"
		} else if slices.Contains(bg, k.Name) {
			src = "backgr."
		} else if slices.Contains(sp, k.Name) {
			src = "species"
		} else if slices.Contains(from, k.Name) {
			src = "class"
		}
		book := "XPHB"
		if c.Rules == "2014" {
			book = "PHB"
		}
		id, has := b.cat().Resolve(model.Ref{Kind: model.KindSkill, Name: k.Name, Source: book})
		out = append(out, buildRow{id: id, has: has, cells: []string{[]string{markOff, markOn, markExpert}[lv], k.Name,
			fmt.Sprintf("%s %+d", strings.ToUpper(character.Abilities[k.Ability]), b.sheet().Skills[i].Bonus), src},
			pick: func() tea.Cmd {
				switch {
				case given != "" && lv == 2:
					c.Expertise = without(c.Expertise, k.Name)
				case lv == 0:
					c.Skills = append(c.Skills, k.Name)
				case lv == 1:
					c.Expertise = append(c.Expertise, k.Name)
				default:
					c.Skills, c.Expertise = without(c.Skills, k.Name), without(c.Expertise, k.Name)
				}
				return b.commit()
			}})
	}
	return out
}

func spellHelp(b *builder) string {
	var out []string
	for _, ca := range b.sheet().Casting {
		t := ca.Class + ":"
		cantrips, spells, _ := b.sheet().SpellBudget(b.cat(), ca)
		if len(b.sheet().Casting) > 1 { // which class a spell is from isn't kept
			cantrips.Have, spells.Have = 0, 0
		}
		if ca.Cantrips > 0 {
			t += " cantrips " + have(cantrips) + ","
		}
		if ca.MaxSpell > 0 {
			t += fmt.Sprintf(" %s %s, up to level %d.", ca.Label, have(spells), ca.MaxSpell)
		}
		for _, lv := range ca.Arcana {
			t += fmt.Sprintf(" One of level %d.", lv)
		}
		out = append(out, strings.TrimSuffix(t, ","))
	}
	if len(out) == 0 {
		out = append(out, "This class has no spells at this level; a lists every spell, for those a feat or species gives.")
	} else if b.all {
		out = append(out, "Every class's spells are listed.")
	}
	return strings.Join(out, " ")
}

func spellRows(b *builder) []buildRow {
	c, cat := b.ch(), b.cat()
	most := 0
	var lists []string
	for _, ca := range b.sheet().Casting {
		most = max(most, ca.MaxSpell)
		for _, lv := range ca.Arcana {
			most = max(most, lv)
		}
		switch n := strings.ToLower(ca.Class); n {
		case "fighter", "rogue": // third casters use the wizard's list
			lists = append(lists, "wizard")
		default:
			lists = append(lists, n)
		}
	}
	var subs []string
	for _, cl := range c.Classes {
		if cl.Subclass != "" {
			subs = append(subs, strings.ToLower(character.RefName(cl.Subclass)))
		}
	}
	find := func(id catalog.EntityID) int {
		return slices.IndexFunc(c.Spells, func(s character.Spell) bool { return b.same(id, model.KindSpell, s.Spell) })
	}
	level := func(id catalog.EntityID) int {
		if v := cat.Entity(id).Row.Facet("level"); len(v) > 0 {
			return atoi(v[0])
		}
		return 0
	}
	var ids []catalog.EntityID
	for _, id := range b.options(model.KindSpell) {
		row := &cat.Entity(id).Row
		on := slices.ContainsFunc(row.Facet("class"), func(v string) bool { return slices.Contains(lists, v) }) ||
			slices.ContainsFunc(row.Facet("subclass"), func(v string) bool { return slices.Contains(subs, v) })
		if b.all || on && level(id) <= most {
			ids = append(ids, id)
		}
	}
	slices.SortStableFunc(ids, func(x, y catalog.EntityID) int { return level(x) - level(y) })
	prepare := func(i int) func() tea.Cmd {
		return func() tea.Cmd {
			if character.SpellLevel(cat, c.Spells[i].Spell) == 0 {
				return tui.Status("cantrips are always ready")
			}
			c.Spells[i].Unprepared = !c.Spells[i].Unprepared
			return b.commit()
		}
	}
	marks := func(s character.Spell) string {
		if s.Unprepared {
			return markHalf
		}
		return markOn
	}

	// What it has: chosen, then given by the subclass.
	var mine []int
	for i := range c.Spells {
		mine = append(mine, i)
	}
	slices.SortStableFunc(mine, func(x, y int) int {
		a, z := c.Spells[x].Spell, c.Spells[y].Spell
		if n := character.SpellLevel(cat, a) - character.SpellLevel(cat, z); n != 0 {
			return n
		}
		return strings.Compare(a, z)
	})
	levelName := func(lv int) string {
		switch lv {
		case -1:
			return ""
		case 0:
			return "cantrip"
		}
		return "level " + strconv.Itoa(lv)
	}
	var out []buildRow
	for _, i := range mine {
		s := c.Spells[i]
		r := b.chosenRow(model.KindSpell, s.Spell, levelName(character.SpellLevel(cat, s.Spell)))
		r.cells[0] = marks(s)
		if r.has {
			if _, ok := b.sheet().Granted(cat, r.id); ok {
				r.cells[2] = "given too"
			}
		}
		r.pick = func() tea.Cmd { c.Spells = slices.Delete(c.Spells, i, i+1); return b.commit() }
		r.keys = map[string]func() tea.Cmd{"x": r.pick, "p": prepare(i)}
		out = append(out, r)
	}
	out = under("Chosen", out)
	var gifts []buildRow
	for _, g := range b.sheet().Grants {
		r := b.chosenRow(model.KindSpell, character.RefTo(g.Ref), levelName(g.Level))
		r.cells[0], r.cells[2], r.stays = markExpert, g.From, true
		gifts = append(gifts, r)
	}
	out = append(out, under("Always ready, from its features", gifts)...)

	last := -1
	for _, id := range ids {
		row := &cat.Entity(id).Row
		i := find(id)
		m := markOff
		if i >= 0 {
			m = marks(c.Spells[i])
		} else if _, ok := b.sheet().Granted(cat, id); ok {
			m = markExpert
		}
		school := ""
		if v := row.Facet("school"); len(v) > 0 {
			school = v[0]
		}
		r := buildRow{id: id, has: true, cells: []string{m, row.Name, school, b.badge(id)}, pick: func() tea.Cmd {
			switch {
			case i >= 0:
				c.Spells = slices.Delete(c.Spells, i, i+1)
			case m == markExpert:
				return tui.Status(row.Name + " is ready already, from the subclass")
			default:
				c.Spells = append(c.Spells, character.Spell{Spell: b.ref(id)})
			}
			return b.commit()
		}, keys: map[string]func() tea.Cmd{"p": func() tea.Cmd {
			if i >= 0 {
				return prepare(i)()
			}
			c.Spells = append(c.Spells, character.Spell{Spell: b.ref(id), Unprepared: level(id) > 0})
			return b.commit()
		}}}
		if lv := level(id); lv != last {
			last = lv
			if r.head = "Level " + strconv.Itoa(lv); lv == 0 {
				r.head = "Cantrips"
			}
		}
		out = append(out, r)
	}
	return out
}

func detailRows(b *builder) []buildRow {
	c := b.ch()
	var out []buildRow
	field := func(head, label, now, help string, set func(s string) error) {
		put := func(s string) tea.Cmd {
			if err := set(s); err != nil {
				return tui.Status(err.Error())
			}
			return b.commit()
		}
		out = append(out, buildRow{head: head, cells: []string{mark(now != ""), label, now},
			keys: map[string]func() tea.Cmd{"x": func() tea.Cmd { return put("") }},
			pick: func() tea.Cmd {
				b.c.prompt = &linePrompt{title: label, text: now, help: help, then: put}
				return nil
			}})
	}
	text := func(head, label string, v *string) {
		field(head, label, *v, "", func(s string) error { *v = s; return nil })
	}
	open := func(head, label, now string, st buildStep) {
		out = append(out, buildRow{head: head, cells: []string{mark(now != ""), label, now}, pick: func() tea.Cmd { return b.open(st) }})
	}
	field("", "Name", c.Name, "", func(s string) error {
		if s == "" {
			return fmt.Errorf("a character needs a name")
		}
		c.Name = s
		return nil
	})
	text("", "Player", &c.Player)
	text("", "Alignment", &c.Alignment)
	field("", "Notes", c.Notes, "longer notes are easier in the file itself", func(s string) error { c.Notes = s; return nil })
	field("", "Coins", render.CoinText(c.Coins), "e.g. 12 gp, 3 sp", func(s string) error {
		v, err := parseCoins(s)
		if err == nil {
			c.Coins = v
		}
		return err
	})
	p := &c.Proficiencies
	open("Equipped", "Armor", b.inUse(1), gearList("Armor", 1))
	open("", "Weapons", b.inUse(2), gearList("Weapons", 2))
	sh := b.sheet()
	all := func(f func(s *character.Sheet) []string, own *[]string) (string, func(b *builder) []string) {
		return strings.Join(f(sh), ", "), given(f, own)
	}
	now, from := all(func(s *character.Sheet) []string { return s.Languages }, &p.Languages)
	open("Proficiencies", "Languages", now, proficiencyList("Languages", from, &p.Languages, plainRows(languages...)))
	now, from = all(func(s *character.Sheet) []string { return s.Tools }, &p.Tools)
	open("", "Tools", now, proficiencyList("Tools", from, &p.Tools, toolRows))
	now, from = all(func(s *character.Sheet) []string { return s.Armor }, &p.Armor)
	open("", "Armor training", now, proficiencyList("Armor training", from, &p.Armor, plainRows("Light armor", "Medium armor", "Heavy armor", "Shields")))
	now, from = all(func(s *character.Sheet) []string { return s.Weapons }, &p.Weapons)
	open("", "Weapon training", now, proficiencyList("Weapon training", from, &p.Weapons, weaponRows))
	var saves []string
	for _, k := range sh.Saves {
		if k.Prof > 0 {
			saves = append(saves, k.Name)
		}
	}
	open("", "Saving throws", strings.Join(saves, ", "), saveList(b))
	worked := map[string]string{"ac": strconv.Itoa(sh.AC), "hp": strconv.Itoa(sh.MaxHP), "initiative": fmt.Sprintf("%+d", sh.Initiative),
		"speed": strconv.Itoa(sh.Speed), "passive-perception": strconv.Itoa(sh.Passive)}
	if len(sh.Casting) == 1 && sh.Casting[0].DC > 0 {
		worked["spell-dc"], worked["spell-attack"] = strconv.Itoa(sh.Casting[0].DC), fmt.Sprintf("%+d", sh.Casting[0].Hit)
	}
	for i, a := range character.Adjustable {
		now := ""
		if n, ok := c.Overrides[a.Key]; ok {
			now = strconv.Itoa(n)
		} else if n := c.Bonuses[a.Key]; n != 0 {
			now = fmt.Sprintf("%+d", n)
		}
		head := ""
		if i == 0 {
			head = "Adjust the numbers"
		}
		only := a.Key == "saves" || a.Key == "attack" || a.Key == "damage" // many numbers: only added to
		field(head, a.Label, now, "+1 adds, 15 replaces", func(s string) error {
			if s == "" {
				delete(c.Bonuses, a.Key)
				delete(c.Overrides, a.Key)
				return nil
			}
			n, err := strconv.Atoi(s)
			if err != nil || n < -999 || n > 999 {
				return fmt.Errorf("not a number: %s", s)
			}
			delete(c.Bonuses, a.Key)
			delete(c.Overrides, a.Key)
			to := &c.Overrides
			if only || s[0] == '+' || s[0] == '-' {
				to = &c.Bonuses
			}
			if *to == nil {
				*to = map[string]int{}
			}
			(*to)[a.Key] = n
			return nil
		})
		if v := worked[a.Key]; v != "" { // what it comes to, beside the change
			r := &out[len(out)-1]
			if now == "" {
				r.cells[2] = v
			} else if now[0] == '+' || now[0] == '-' {
				r.cells[2] = now + " = " + v
			} else {
				r.cells[2] = "set to " + v
			}
		}
	}
	return out
}

// parseCoins reads "12 gp, 3 sp".
func parseCoins(s string) (character.Coins, error) {
	var c character.Coins
	at := map[string]*int{"cp": &c.CP, "sp": &c.SP, "ep": &c.EP, "gp": &c.GP, "pp": &c.PP}
	s = strings.ToLower(strings.ReplaceAll(s, ",", " "))
	for name := range at {
		s = strings.ReplaceAll(s, name, " "+name+" ")
	}
	f := strings.Fields(s)
	for i := 0; i < len(f); i += 2 {
		n, err := strconv.Atoi(f[i])
		if err != nil || n < 0 || i+1 >= len(f) || at[f[i+1]] == nil {
			return c, fmt.Errorf("can't read those coins: write them like 12 gp, 3 sp")
		}
		*at[f[i+1]] = n
	}
	return c, nil
}
