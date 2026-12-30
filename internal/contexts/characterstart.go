package contexts

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// Starting equipment: what the class and the background give a new
// character. What there is to choose is asked in lists of the Equipment
// step, and nothing's added before the last answer.

// startRows offers it, and marks what was taken.
func (b *builder) startRows() []buildRow {
	c := b.ch()
	var out []buildRow
	add := func(from string, lines []string) {
		var choices [][][]character.Gear
		for _, l := range lines {
			if options := character.ReadGear(l); len(options) > 0 {
				choices = append(choices, options)
			}
		}
		if len(choices) == 0 {
			return
		}
		taken, note := slices.Contains(c.Started, from), ""
		if taken {
			note = "taken"
		}
		row := buildRow{cells: []string{mark(taken), from + "'s equipment…", note}, card: b.gearCard(from+"'s starting equipment", choices...)}
		row.pick = func() tea.Cmd {
			s := &starting{b: b, from: from, choices: choices, back: b.choices.Cursor}
			if !taken {
				return s.next()
			}
			b.c.prompt = &linePrompt{title: "Add " + from + "'s equipment again?", help: "enter adds it to what's carried · esc cancels",
				then: func(string) tea.Cmd { return s.next() }}
			return nil
		}
		out = append(out, row)
	}
	if cl, cb := b.firstClass(); cb != nil {
		add(character.RefName(cl.Class), cb.StartingEquipment)
	}
	if r, err := model.ParseRef(model.KindBackground, c.Background); err == nil {
		if bg, ok := character.Lookup[body.Background](b.cat(), r); ok {
			add(character.RefName(c.Background), bg.StartingEquipment)
		}
	}
	return under("Starting equipment", out)
}

// starting is the questions still to answer, and the answers so far.
type starting struct {
	b       *builder
	from    string // whose equipment it is: "Fighter"
	choices [][][]character.Gear
	at      int
	got     []character.Gear
	open    int // of got: the next that may leave a choice open
	back    int // the row it began at
}

// next asks the next question, or if there's none adds what was chosen.
// What an option leaves open is asked right after it.
func (s *starting) next() tea.Cmd {
	for {
		for ; s.open < len(s.got); s.open++ {
			g := s.got[s.open]
			if g.Kinds == nil {
				continue
			}
			ids := s.b.gearOfKinds(g.Kinds)
			if len(ids) == 0 { // no such items loaded: kept by name
				s.got[s.open].Kinds = nil
				continue
			}
			help := "Any " + g.Name + "."
			if g.Count > 1 {
				help = fmt.Sprintf("Any %s. %d to choose.", g.Name, g.Count)
			}
			return s.ask("start", "Which "+g.Name+"?", help, s.items(ids))
		}
		if s.at == len(s.choices) {
			return s.add()
		}
		if options := s.choices[s.at]; len(options) > 1 {
			nth, all := 0, 0
			for i, o := range s.choices {
				if len(o) > 1 {
					all++
					if i <= s.at {
						nth++
					}
				}
			}
			help := "One of these."
			if all > 1 {
				help = fmt.Sprintf("One of these. Choice %d of %d.", nth, all)
			}
			return s.ask("start-option", s.from+"'s equipment", help, s.options(options))
		}
		s.got = append(s.got, s.choices[s.at][0]...)
		s.at++
	}
}

// ask lists rows in place of the step's; esc there leaves it all.
func (s *starting) ask(key, title, help string, rows func(b *builder) []buildRow) tea.Cmd {
	cmd := s.b.open(buildStep{key: key, title: title, hint: "enter chooses · / searches · esc cancels", rows: rows,
		value: func(*builder) string { return "" }, help: func(*builder) string { return help }})
	s.b.subFrom = s.back
	return cmd
}

func (s *starting) options(options [][]character.Gear) func(*builder) []buildRow {
	return func(*builder) []buildRow {
		var out []buildRow
		for i, things := range options {
			out = append(out, buildRow{cells: []string{"", gearText(things)}, card: s.b.gearCard("This gives", [][]character.Gear{things}),
				pick: func() tea.Cmd {
					s.got = append(s.got, options[i]...)
					s.at++
					return s.next()
				}})
		}
		return out
	}
}

func (s *starting) items(ids []catalog.EntityID) func(*builder) []buildRow {
	return func(b *builder) []buildRow {
		var out []buildRow
		for _, id := range ids {
			out = append(out, buildRow{id: id, has: true, cells: []string{"", b.cat().Entity(id).Row.Name, "", b.badge(id)},
				pick: func() tea.Cmd {
					one := character.Gear{Item: b.ref(id)}
					if g := &s.got[s.open]; g.Count > 1 { // asked for each
						g.Count--
						s.got = slices.Insert(s.got, s.open, one)
					} else {
						*g = one
					}
					s.open++
					return s.next()
				}})
		}
		return out
	}
}

// add puts everything in the character's equipment.
func (s *starting) add() tea.Cmd {
	b := s.b
	c := b.ch()
	things, coins := 0, character.Coins{}
	for _, g := range s.got {
		if g.Coins != (character.Coins{}) {
			coins.Add(g.Coins)
			continue
		}
		things++
		if id, ok := b.gearItem(&g); ok {
			name := gearName(g.Name)
			if g.Item == "" || strings.EqualFold(name, character.RefName(g.Item)) || len(name) > longName {
				name = ""
			}
			b.carry(id, max(g.Count, 1), name)
			continue
		}
		c.Equipment = append(c.Equipment, character.Item{Name: gearName(g.Text())})
	}
	c.Coins.Add(coins)
	if !slices.Contains(c.Started, s.from) {
		c.Started = append(c.Started, s.from)
	}
	if b.sub != nil {
		b.closeSub()
	}
	b.rows = nil
	cmd := b.commit()
	var got []string
	if things > 0 {
		got = append(got, fmt.Sprintf("%d thing%s", things, plural(things)))
	}
	if t := strings.ToLower(render.CoinText(coins)); t != "" {
		got = append(got, t)
	}
	return tea.Batch(cmd, tui.Status("added "+s.from+"'s equipment: "+strings.Join(got, ", ")))
}

// longName is where a thing's name turns into a description, which isn't
// for the character's file.
const longName = 30

// gearName is what a thing is called once it's carried, without a long
// name's aside.
func gearName(s string) string {
	if len(s) > longName {
		s, _, _ = strings.Cut(s, " (")
	}
	if s == "" {
		return ""
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// gearItem finds the thing among the items: by its link, or by its name in
// the character's edition. "20 arrows" finds Arrow.
func (b *builder) gearItem(g *character.Gear) (catalog.EntityID, bool) {
	if g.Item != "" {
		return b.resolve(model.KindItem, g.Item)
	}
	names := []string{g.Name}
	if one, ok := strings.CutSuffix(g.Name, "s"); ok && g.Count > 1 {
		names = append(names, one)
	}
	for _, name := range names {
		for _, id := range b.options(model.KindBaseItem, model.KindItem) {
			if strings.EqualFold(b.cat().Entity(id).Row.Name, name) {
				return id, true
			}
		}
	}
	return 0, false
}

// gearOfKinds lists the ordinary items of any of the kinds.
func (b *builder) gearOfKinds(kinds []string) []catalog.EntityID {
	fits := func(id catalog.EntityID, kind string) bool {
		words := strings.Fields(kind)
		switch kind {
		case "musical instrument":
			return b.facetHas(id, "type", "instrument")
		case "gaming set", "artisan's tools":
			return b.facetHas(id, "type", kind)
		case "arcane focus", "druidic focus", "holy symbol":
			return b.facetHas(id, "type", "spellcasting focus") && focusKind(b.cat(), id) == kind
		}
		if b.cat().Entity(id).Row.Kind != model.KindBaseItem || b.facetHas(id, "type", "modern") || b.facetHas(id, "type", "futuristic") ||
			b.facetHas(id, "type", "renaissance") {
			return false
		}
		for _, w := range words[:len(words)-1] { // "martial", "melee"
			if !b.facetHas(id, "type", w+" weapon") {
				return false
			}
		}
		return true
	}
	return slices.DeleteFunc(b.options(model.KindBaseItem, model.KindItem), func(id catalog.EntityID) bool {
		if b.rarity(id) != "" || !slices.ContainsFunc(kinds, func(k string) bool { return fits(id, k) }) {
			return true
		}
		var it body.Item // "Musical Instrument" is a group of them
		return b.cat().Body(id, &it) != nil || len(it.Group) > 0
	})
}

// focusKind is which spellcasting focus an item is, by its text. The 2014
// druidic ones don't say.
func focusKind(cat *catalog.Catalog, id catalog.EntityID) string {
	var it body.Item
	if cat.Body(id, &it) != nil {
		return ""
	}
	data, _ := json.Marshal(it.Entries)
	text := strings.ToLower(string(data))
	for _, k := range []string{"holy symbol", "arcane focus"} {
		if strings.Contains(text, k) {
			return k
		}
	}
	return "druidic focus"
}

func gearText(things []character.Gear) string {
	var out []string
	for _, g := range things {
		out = append(out, g.Text())
	}
	return strings.Join(out, ", ")
}

// gearCard lists what there is, a line each.
func (b *builder) gearCard(title string, choices ...[][]character.Gear) func(w int) render.Doc {
	var lines []string
	for i, options := range choices {
		if len(options) == 1 {
			if i > 0 && len(choices[i-1]) > 1 {
				lines = append(lines, "")
			}
			for _, g := range options[0] {
				lines = append(lines, "• "+g.Text())
			}
			continue
		}
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, "One of:")
		for j, things := range options {
			lines = append(lines, fmt.Sprintf("(%c) %s", 'a'+j, gearText(things)))
		}
	}
	return func(w int) render.Doc { return b.c.env.Renderer.TextCard(title, lines, w) }
}
