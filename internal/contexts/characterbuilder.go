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
	at        int // step
	steps     tui.Menu
	choices   tui.Menu
	rows      []buildRow // nil: to be listed again
	filter    string
	filtering bool
	older     bool // list the other edition's entries too
	all       bool // spells of every class
	col       int  // of the ability grid

	pager  tui.Pager
	doc    render.Doc
	docFor string
}

// buildRow is a choice. A row without an action is only text.
type buildRow struct {
	head  string
	cells []string
	id    catalog.EntityID
	has   bool // id is set: there's a card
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
		b("a", "spells: every class's · abilities: the standard array"), b("h / l, - / +", "abilities: which column, and change it"),
		b("p", "spells: prepared or not"), b("x", "clear, or remove an item"),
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
func (b *builder) step() buildStep          { return buildSteps[b.at] }
func (b *builder) cat() *catalog.Catalog    { return b.c.env.Catalog }

// changed lists the step again after the character changed.
func (b *builder) changed() { b.rows, b.docFor = nil, "" }

// goTo opens a step.
func (b *builder) goTo(i int) {
	b.at = max(min(i, len(buildSteps)-1), 0)
	b.filter, b.filtering, b.choices.Cursor, b.rows = "", false, 0, nil
	b.pager.Top()
	b.load()
	for i, r := range b.rows { // on what's chosen, in steps with one answer
		if b.step().one && len(r.cells) > 0 && r.cells[0] == markOn {
			b.choices.Cursor = i
			break
		}
	}
}

const (
	markOn     = "●"
	markOff    = " "
	markHalf   = "○" // a spell not prepared
	markExpert = "◆"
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
		for _, r := range rows {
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
	if r, ok := b.row(); ok && r.has {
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
		b.goTo(b.at + 1)
		return tui.FocusPane("choices")
	case "N":
		b.goTo(b.at - 1)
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
	case s == "esc":
		return tui.FocusPane("steps")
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
		at := b.at
		cmd := r.pick()
		if b.step().one && s == "enter" && b.c.build == b && b.at == at {
			b.goTo(b.at + 1)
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
	return tui.FocusPane("detail")
}

func (b *builder) view(pane string, w, h int, focused bool) string {
	b.load()
	switch pane {
	case "steps":
		b.steps.Rows, b.steps.Cursor = nil, b.at
		for _, s := range buildSteps {
			v := s.value(b)
			b.steps.Rows = append(b.steps.Rows, []string{mark(v != ""), s.title, v})
		}
		list := b.steps.View(w, min(h, len(buildSteps)), focused)
		if todo := b.sheet().Todo; len(todo) > 0 && h > len(buildSteps)+2 {
			list += "\n\n" + pickTitle.Render("Still to do")
			for _, t := range todo {
				for _, l := range strings.Split(ansi.Wrap("· "+t, w, ""), "\n") {
					list += "\n" + filterLabel.Render(l)
				}
			}
		}
		return list
	case "choices":
		st := b.step()
		var top []string
		if t := st.help(b); t != "" {
			top = strings.Split(ansi.Wrap(t, w, ""), "\n")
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
		hint := filterLabel.Render(ansi.Truncate(st.hint+" · n next step", w, "…"))
		room := h - len(top) - 2
		if room < 3 {
			top, room = nil, h-2
		}
		body := filterLabel.Render("nothing here")
		if len(b.rows) > 0 {
			b.choices.Columns = []tui.Column{{Title: "", Width: 1}, {Title: "", Min: 14}, {Title: "", Width: 9, Hide: 36}, {Title: "", Width: 9, Hide: 46}}
			if st.key == "abilities" {
				b.choices.Columns = []tui.Column{{Width: 1}, {Min: 4}, {Width: 5, Right: true}, {Width: 6, Right: true}, {Width: 6, Right: true}, {Width: 9, Right: true}}
			} else if st.key == "details" || st.key == "hp" {
				b.choices.Columns = []tui.Column{{Width: 1}, {Width: 20}, {Min: 8}}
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

// commit saves a change.
func (b *builder) commit() tea.Cmd { return b.c.save() }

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
		{key: "hp", title: "Hit points", hint: "enter types a roll · x takes the average", help: func(b *builder) string {
			return "Each level gives the average unless you type what you rolled. Constitution is added for you."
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
			}
			return ""
		}, value: func(b *builder) string { cl, _ := b.firstClass(); return character.RefName(cl.Subclass) }, rows: subclassRows},
		{key: "species", title: "Species", one: true, hint: "enter chooses · / searches", help: noHelp,
			value: func(b *builder) string { return character.RefName(b.ch().Species) }, rows: speciesRows},
		{key: "background", title: "Background", one: true, hint: "enter chooses · / searches", help: func(b *builder) string {
			return "Its skills, tools and feat are added for you."
		}, value: func(b *builder) string { return character.RefName(b.ch().Background) }, rows: backgroundRows},
		{key: "abilities", title: "Abilities", hint: "h/l column · -/+ change · enter types · a standard array · J/K swap", help: abilityHelp,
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
		{key: "feats", title: "Feats", hint: "space on/off · / searches", help: func(b *builder) string {
			if n := b.improvements(); n > 0 {
				return fmt.Sprintf("Its levels have given %d ability score improvement(s): for each, a feat here or +2 under Abilities.", n)
			}
			return "A feat's ability increase goes in the Levels column under Abilities."
		}, value: func(b *builder) string { return names(b.ch().Feats) }, rows: func(b *builder) []buildRow {
			return b.toggles(model.KindFeat, b.options(model.KindFeat), &b.ch().Feats, func(id catalog.EntityID) string {
				if v := b.cat().Entity(id).Row.Facet("category"); len(v) > 0 && v[0] != "other" {
					return v[0]
				}
				return ""
			})
		}},
		{key: "options", title: "Options", hint: "space on/off · / searches", help: func(b *builder) string {
			if len(b.ch().OptionChoices(b.cat())) == 0 {
				return "Nothing to choose at this level: invocations, maneuvers, metamagic and the like show up here."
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
		{key: "equipment", title: "Equipment", hint: "enter adds, or equips ● · -/+ how many · t attune · x remove", help: func(b *builder) string {
			return "/ finds something to add. Armor and weapons count once they're equipped."
		}, value: func(b *builder) string {
			var out []string
			for _, it := range b.ch().Equipment {
				out = append(out, it.Label())
			}
			return strings.Join(out, ", ")
		}, rows: equipmentRows},
		{key: "details", title: "Details", hint: "enter edits · x clears", help: func(*builder) string {
			return "For the numbers at the end, +1 adds to what's worked out and 15 replaces it."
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
	return b.single(model.KindClass, ids, cl.Class, func(id catalog.EntityID) {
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
			// The old class's skills go; the background's stay.
			c.Skills, c.Expertise = character.BackgroundSkills(b.cat(), c.Background), nil
		}
	})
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
		out = append(out, buildRow{cells: []string{mark(c.Classes[0].Level == lv), "Level " + strconv.Itoa(lv), strings.Join(gains, ", ")},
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

func hpRows(b *builder) []buildRow {
	c := b.ch()
	var out []buildRow
	for i := range c.Classes {
		cl := &c.Classes[i]
		die := cl.HitDie
		if die == 0 {
			die = 8
		}
		for lv := 1; lv <= cl.Level; lv++ {
			label := character.RefName(cl.Class) + " " + strconv.Itoa(lv)
			if i == 0 && lv == 1 {
				out = append(out, buildRow{cells: []string{markOn, label, fmt.Sprintf("%d (all of the d%d)", die, die)}})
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
			out = append(out, buildRow{cells: []string{mark(rolled), label, text},
				keys: map[string]func() tea.Cmd{"x": func() tea.Cmd { return set(0) }},
				pick: func() tea.Cmd {
					b.c.prompt = &linePrompt{title: label + ": rolled on the d" + strconv.Itoa(die), help: "empty takes the average", then: func(s string) tea.Cmd {
						if s == "" {
							return set(0)
						}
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
	return out
}

func speciesRows(b *builder) []buildRow {
	ids := slices.DeleteFunc(b.options(model.KindSpecies), func(id catalog.EntityID) bool { return b.facetHas(id, "flag", "base") })
	return b.single(model.KindSpecies, ids, b.ch().Species, func(id catalog.EntityID) {
		b.ch().Species = b.ref(id)
		if b.ch().Rules == "2014" {
			b.originIncreases()
		}
	})
}

func backgroundRows(b *builder) []buildRow {
	return b.single(model.KindBackground, b.options(model.KindBackground), b.ch().Background, func(id catalog.EntityID) {
		c := b.ch()
		old := c.Background
		oldTools, oldFeats := b.backgroundGives(old)
		for _, s := range character.BackgroundSkills(b.cat(), old) {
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
		r := buildRow{cells: cells, keys: map[string]func() tea.Cmd{
			"h": side(-1), "left": side(-1), "l": side(1), "right": side(1),
			"-": func() tea.Cmd { return set(cols[b.col][i] - 1) }, "+": func() tea.Cmd { return set(cols[b.col][i] + 1) },
			"J": swap(1), "K": swap(-1),
			"a": func() tea.Cmd { c.Abilities = character.Scores{15, 14, 13, 12, 10, 8}; return b.commit() },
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
	t := fmt.Sprintf("%s: choose %d from %s.", cb.Name, r.SkillCount, from)
	if bg := character.BackgroundSkills(b.cat(), b.ch().Background); len(bg) > 0 {
		t += " Background: " + strings.Join(bg, ", ") + "."
	}
	return t
}

func skillRows(b *builder) []buildRow {
	c := b.ch()
	var from []string
	if _, cb := b.firstClass(); cb != nil {
		from = character.ReadClass(cb, true).SkillFrom
	}
	bg := character.BackgroundSkills(b.cat(), c.Background)
	var out []buildRow
	for i, k := range character.Skills {
		lv := c.SkillLevel(k.Name)
		src := ""
		if slices.Contains(bg, k.Name) {
			src = "backgr."
		} else if slices.Contains(from, k.Name) {
			src = "class"
		}
		out = append(out, buildRow{cells: []string{[]string{markOff, markOn, markExpert}[lv], k.Name,
			fmt.Sprintf("%s %+d", strings.ToUpper(character.Abilities[k.Ability]), b.sheet().Skills[i].Bonus), src},
			pick: func() tea.Cmd {
				switch lv {
				case 0:
					c.Skills = append(c.Skills, k.Name)
				case 1:
					c.Expertise = append(c.Expertise, k.Name)
				default:
					c.Skills, c.Expertise = without(c.Skills, k.Name), without(c.Expertise, k.Name)
				}
				return b.commit()
			}})
	}
	return out
}

func optionRows(b *builder) []buildRow {
	var out []buildRow
	all := b.options(model.KindOptionalFeature)
	for _, o := range b.ch().OptionChoices(b.cat()) {
		var ids []catalog.EntityID
		for _, id := range all {
			row := &b.cat().Entity(id).Row
			if lv := row.Facet("level"); len(lv) > 0 && atoi(lv[0]) > o.Level {
				continue
			}
			if slices.ContainsFunc(o.Types, func(t string) bool { return slices.Contains(row.Facet("ftype"), strings.ToLower(t)) }) {
				ids = append(ids, id)
			}
		}
		rows := b.toggles(model.KindOptionalFeature, ids, &b.ch().Options, nil)
		n := 0
		for _, r := range rows {
			if r.cells[0] == markOn {
				n++
			}
		}
		if len(rows) > 0 {
			rows[0].head = fmt.Sprintf("%s: %d of %d", o.Name, n, o.Known)
		}
		out = append(out, rows...)
	}
	return out
}

func spellHelp(b *builder) string {
	var out []string
	for _, ca := range b.sheet().Casting {
		t := ca.Class + ":"
		if ca.Cantrips > 0 {
			t += fmt.Sprintf(" %d cantrips,", ca.Cantrips)
		}
		if ca.MaxSpell > 0 {
			t += fmt.Sprintf(" %d %s, up to level %d.", ca.Prepared, ca.Label, ca.MaxSpell)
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
	seen := map[catalog.GroupID]bool{}
	for _, id := range b.options(model.KindSpell) {
		row := &cat.Entity(id).Row
		on := slices.ContainsFunc(row.Facet("class"), func(v string) bool { return slices.Contains(lists, v) }) ||
			slices.ContainsFunc(row.Facet("subclass"), func(v string) bool { return slices.Contains(subs, v) })
		if b.all || on && level(id) <= most || find(id) >= 0 {
			ids = append(ids, id)
			seen[cat.GroupOf(id)] = true
		}
	}
	for _, s := range c.Spells { // chosen from books or an edition not listed now
		if r, err := model.ParseRef(model.KindSpell, s.Spell); err == nil {
			if id, ok := cat.Resolve(r); ok && !seen[cat.GroupOf(id)] {
				ids = append(ids, id)
			}
		}
	}
	slices.SortStableFunc(ids, func(x, y catalog.EntityID) int { return level(x) - level(y) })
	var out []buildRow
	last := -1
	for _, id := range ids {
		row := &cat.Entity(id).Row
		i := find(id)
		m := markOff
		if i >= 0 {
			m = markOn
			if c.Spells[i].Unprepared {
				m = markHalf
			}
		}
		school := ""
		if v := row.Facet("school"); len(v) > 0 {
			school = v[0]
		}
		r := buildRow{id: id, has: true, cells: []string{m, row.Name, school, b.badge(id)}, pick: func() tea.Cmd {
			if i >= 0 {
				c.Spells = slices.Delete(c.Spells, i, i+1)
			} else {
				c.Spells = append(c.Spells, character.Spell{Spell: b.ref(id)})
			}
			return b.commit()
		}, keys: map[string]func() tea.Cmd{"p": func() tea.Cmd {
			if i < 0 {
				c.Spells = append(c.Spells, character.Spell{Spell: b.ref(id), Unprepared: true})
			} else {
				c.Spells[i].Unprepared = !c.Spells[i].Unprepared
			}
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

func equipmentRows(b *builder) []buildRow {
	c, cat := b.ch(), b.cat()
	var out []buildRow
	for i := range c.Equipment {
		it := &c.Equipment[i]
		note := ""
		if it.Quantity() > 1 {
			note = "×" + strconv.Itoa(it.Count)
		}
		attuned := ""
		if it.Attuned {
			attuned = "attuned"
		}
		r := buildRow{cells: []string{mark(it.Equipped), it.Label(), note, attuned}, pick: func() tea.Cmd { it.Equipped = !it.Equipped; return b.commit() }}
		if ref, err := model.ParseRef(model.KindItem, it.Item); err == nil {
			r.id, r.has = cat.Resolve(ref)
		}
		remove := func() tea.Cmd { c.Equipment = slices.Delete(c.Equipment, i, i+1); return b.commit() }
		r.keys = map[string]func() tea.Cmd{
			"x": remove,
			"t": func() tea.Cmd { it.Attuned = !it.Attuned; return b.commit() },
			"+": func() tea.Cmd { it.Count = it.Quantity() + 1; return b.commit() },
			"-": func() tea.Cmd {
				if it.Quantity() == 1 {
					return tui.Status("x removes it")
				}
				if it.Count--; it.Count == 1 {
					it.Count = 0
				}
				return b.commit()
			},
		}
		if i == 0 {
			r.head = "Carried"
		}
		out = append(out, r)
	}
	other := buildRow{head: "Add", cells: []string{"+", "Something not in the books…"}, pick: func() tea.Cmd {
		b.c.prompt = &linePrompt{title: "Item", then: func(s string) tea.Cmd {
			if s == "" {
				return nil
			}
			c.Equipment = append(c.Equipment, character.Item{Name: s})
			return b.commit()
		}}
		return nil
	}}
	out = append(out, other)
	ids := b.options(model.KindBaseItem, model.KindItem)
	slices.SortStableFunc(ids, func(x, y catalog.EntityID) int { // mundane gear first
		return int(cat.Entity(y).Row.Kind) - int(cat.Entity(x).Row.Kind)
	})
	for _, id := range ids {
		row := &cat.Entity(id).Row
		rarity := ""
		if v := row.Facet("rarity"); len(v) > 0 && v[0] != "none" {
			rarity = v[0]
		}
		out = append(out, buildRow{id: id, has: true, cells: []string{"+", row.Name, rarity, b.badge(id)}, pick: func() tea.Cmd {
			ref := b.ref(id)
			if i := slices.IndexFunc(c.Equipment, func(it character.Item) bool { return it.Item == ref }); i >= 0 {
				c.Equipment[i].Count = c.Equipment[i].Quantity() + 1
			} else {
				c.Equipment = append(c.Equipment, character.Item{Item: ref})
			}
			return tea.Batch(b.commit(), tui.Status("added "+row.Name))
		}})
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
	list := func(head, label string, v *[]string) {
		field(head, label, strings.Join(*v, ", "), "separated by commas", func(s string) error { *v = splitList(s); return nil })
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
	list("Proficiencies besides the class's", "Languages", &p.Languages)
	list("", "Tools", &p.Tools)
	list("", "Armor", &p.Armor)
	list("", "Weapons", &p.Weapons)
	field("", "Saving throws", strings.Join(c.Saves, ", "), "e.g. wis, con", func(s string) error {
		v := splitList(strings.ToLower(s))
		for i, a := range v {
			v[i] = a[:min(len(a), 3)]
			if !slices.Contains(character.Abilities[:], v[i]) {
				return fmt.Errorf("%q isn't an ability", a)
			}
		}
		c.Saves = v
		return nil
	})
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
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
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
