package render

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/character"
	"tntui/internal/model"
)

// SheetSpell is a spell on a character sheet.
type SheetSpell struct {
	Name       string
	Ref        model.Ref
	Level      int // -1 when it isn't loaded
	Unprepared bool
	Note       string // "C, R", "always prepared"
}

// CharacterSheet renders a character: what's missing or still to choose,
// the numbers used all the time, then attacks, spells, features and
// equipment, as links to their cards.
func (r *Renderer) CharacterSheet(s *character.Sheet, spells []SheetSpell, width int) Doc {
	if width < 1 {
		return Doc{}
	}
	c := s.C
	out := Wrap([]Seg{{Text: c.Name, Style: Accent | Bold}}, width)
	about := []string{"Level " + strconv.Itoa(s.Level)}
	if sp := character.RefName(c.Species); sp != "" {
		about = append(about, sp)
	}
	for _, cl := range c.Classes {
		t := character.RefName(cl.Class)
		if len(c.Classes) > 1 {
			t += " " + strconv.Itoa(cl.Level)
		}
		if cl.Subclass != "" {
			t += " (" + character.RefName(cl.Subclass) + ")"
		}
		about = append(about, t)
	}
	for _, t := range []string{character.RefName(c.Background), c.Alignment, c.Rules + " rules"} {
		if t != "" {
			about = append(about, t)
		}
	}
	para := func(text string, st Style) { out = append(out, Wrap([]Seg{{Text: text, Style: st}}, width)...) }
	para(strings.Join(about, " · "), Italic)
	if c.Player != "" {
		para("Played by "+c.Player, Dim)
	}
	rule := func() { out = append(out, TextLine(strings.Repeat("─", width), Border)) }
	head := func(title string) {
		var l Line
		l.AddText(title, Accent|Bold)
		if fill := width - l.Width - 1; fill > 0 {
			l.AddText(" "+strings.Repeat("─", fill), Border)
		}
		out = append(out, Line{}, l)
	}
	labelled := func(label, text string) {
		if text != "" {
			segs := []Seg{{Text: label + " ", Style: Accent}, {Text: text}}
			out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
		}
	}
	rule()
	if !s.Report.Full() {
		var books, names []string
		for _, m := range s.Report.Missing {
			t := m.ID
			if m.Name != "" {
				t = m.Name + " (" + m.ID + ")"
			}
			if m.Homebrew {
				t += ", homebrew"
			}
			books = append(books, t)
		}
		for _, x := range s.Report.Refs {
			names = append(names, x.DisplayName())
		}
		para("⚠ Not everything it uses is in your packs, so parts of this sheet are missing.", Check)
		if len(books) > 0 {
			labelled("Books not loaded:", strings.Join(books, "; "))
		}
		labelled("Not found:", strings.Join(names, ", "))
		rule()
	}
	if len(s.Todo) > 0 {
		var todo []string
		for _, t := range s.Todo {
			todo = append(todo, t.Text)
		}
		labelled("Still to do:", strings.Join(todo, " · "))
		rule()
	}

	// The numbers.
	hp := fmt.Sprintf("%d / %d", s.HP(), s.MaxHP)
	if c.Play.TempHP > 0 {
		hp += fmt.Sprintf(" +%d temp", c.Play.TempHP)
	}
	speed := strconv.Itoa(s.Speed) + " ft."
	if len(s.Speeds) > 0 {
		speed += ", " + strings.Join(s.Speeds, ", ")
	}
	var facts []Seg
	for i, f := range [][2]string{{"AC", strconv.Itoa(s.AC)}, {"HP", hp}, {"Initiative", signedInt(s.Initiative)},
		{"Speed", speed}, {"Proficiency", signedInt(s.PB)}, {"Passive Perception", strconv.Itoa(s.Passive)}} {
		if i > 0 {
			facts = append(facts, Seg{Text: " · ", Style: Dim})
		}
		facts = append(facts, Seg{Text: f[0] + " ", Style: Accent}, Seg{Text: f[1], Style: Bold})
	}
	out = append(out, Wrap(facts, width)...)
	para("AC from "+s.ACFrom, Dim)
	var hd []string
	for _, h := range s.HitDice {
		hd = append(hd, fmt.Sprintf("%d/%d %s", h.Max-h.Used, h.Max, h.Key()))
	}
	labelled("Hit Dice", strings.Join(hd, ", "))
	if s.Size != "" {
		labelled("Size", s.Size)
	}
	if s.Darkvision > 0 {
		labelled("Darkvision", strconv.Itoa(s.Darkvision)+" ft.")
	}
	if len(s.Senses) > 0 {
		labelled("Senses", strings.Join(s.Senses, ", "))
	}
	labelled("Resistances", strings.Join(s.Resist, ", "))
	labelled("Advantage on", edgeText(s, false))
	labelled("Disadvantage on", edgeText(s, true))
	var conds []string
	for _, x := range c.Play.Conditions {
		conds = append(conds, character.RefName(x))
	}
	if c.Play.Exhaustion > 0 {
		conds = append(conds, fmt.Sprintf("Exhaustion %d", c.Play.Exhaustion))
	}
	var on []string
	for _, w := range s.Switches {
		if w.On {
			on = append(on, w.Name)
		}
	}
	if len(on) > 0 {
		out = append(out, Wrap([]Seg{{Text: "Active ", Style: Accent}, {Text: strings.Join(on, ", "), Style: Bold}}, width)...)
	}
	if len(conds) > 0 {
		out = append(out, Wrap([]Seg{{Text: "Conditions ", Style: Accent}, {Text: strings.Join(conds, ", "), Style: Condition}}, width)...)
	}
	rule()

	out = append(out, abilityLines(s, width)...)
	head("Skills")
	out = append(out, skillLines(s, width)...)

	head("Attacks")
	for _, a := range s.Attacks {
		segs := []Seg{{Text: a.Name, Style: Bold | Link, Link: a.Ref}}
		if a.Ref == nil {
			segs[0].Style = Bold
		}
		segs = append(segs, Seg{Text: "  "}, Seg{Text: signedInt(a.Hit), Style: Dice | Check}, Seg{Text: " to hit "}, Seg{Text: "(" + a.Why + ")", Style: Dim}, Seg{Text: ", "}, Seg{Text: a.Damage, Style: Dice})
		if a.Note != "" {
			segs = append(segs, Seg{Text: " · " + a.Note, Style: Dim})
		}
		out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}

	var dice []string
	for _, d := range s.Dice {
		dice = append(dice, d.Name+" "+d.Roll)
	}
	labelled("Dice:", strings.Join(dice, " · "))

	if len(s.Casting) > 0 || len(spells) > 0 {
		head("Spells")
		for _, ca := range s.Casting {
			var parts []string
			if ca.Ability >= 0 {
				parts = append(parts, character.AbilityNames[ca.Ability])
			}
			if ca.DC > 0 {
				parts = append(parts, fmt.Sprintf("save DC %d", ca.DC), "attack "+signedInt(ca.Hit))
			}
			if ca.Cantrips > 0 {
				parts = append(parts, fmt.Sprintf("%d cantrips", ca.Cantrips))
			}
			if ca.Prepared > 0 && ca.MaxSpell > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", ca.Prepared, ca.Label))
			}
			labelled(ca.Class+":", strings.Join(parts, ", "))
		}
		out = append(out, spellLines(s, spells, width)...)
	}

	head("Features")
	var froms []string
	for i, f := range s.Features {
		if slices.Contains(froms, f.From) { // with the others from there
			continue
		}
		froms = append(froms, f.From)
		title := f.From
		switch title {
		case "feat":
			title = "Feats"
		case "option":
			title = "Options"
		}
		segs := []Seg{{Text: title + ": ", Style: Accent}}
		first := true
		for _, x := range s.Features[i:] {
			if x.From != f.From {
				continue
			}
			if !first {
				segs = append(segs, Seg{Text: ", "})
			}
			first = false
			segs = append(segs, Seg{Text: x.Name, Style: Link, Link: x.Ref})
			if x.Level > 0 {
				segs = append(segs, Seg{Text: " " + strconv.Itoa(x.Level), Style: Dim})
			}
		}
		out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}

	head("Proficiencies")
	labelled("Armor:", strings.Join(s.Armor, "; "))
	labelled("Weapons:", strings.Join(s.Weapons, "; "))
	labelled("Tools:", strings.Join(s.Tools, "; "))
	labelled("Languages:", strings.Join(s.Languages, ", "))

	head("Equipment")
	for _, it := range c.Equipment {
		mark := "  "
		if it.Equipped {
			mark = "● "
		}
		l := []Seg{{Text: mark, Style: Dim}, {Text: it.Label()}}
		if ref, err := model.ParseRef(model.KindItem, it.Item); it.Item != "" && err == nil {
			l[1].Style, l[1].Link = Link|LinkItem, &ref
		}
		if it.Quantity() > 1 {
			l = append(l, Seg{Text: " ×" + strconv.Itoa(it.Count)})
		}
		if it.Attuned {
			l = append(l, Seg{Text: " attuned", Style: Dim})
		}
		out = append(out, prefixed(Wrap(l, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}
	labelled("Coins:", CoinText(c.Coins))

	if len(s.Companions) > 0 {
		head("Companions")
	}
	for _, x := range s.Companions {
		segs := []Seg{{Text: x.Label(), Style: Bold}}
		if x.Ref != nil {
			segs[0].Style, segs[0].Link = Bold|Link, x.Ref
		}
		say := func(label, text string) {
			segs = append(segs, Seg{Text: " · ", Style: Dim}, Seg{Text: label, Style: Accent}, Seg{Text: text})
		}
		if name := character.RefName(x.Creature); name != "" && name != x.Label() {
			say("", name)
		}
		if x.AC != "" {
			say("AC ", x.AC)
		}
		if x.MaxHP > 0 {
			hp := fmt.Sprintf("%d / %d", x.Left(), x.MaxHP)
			if x.TempHP > 0 {
				hp += fmt.Sprintf(" +%d temp", x.TempHP)
			}
			say("HP ", hp)
		}
		if x.Body != nil {
			say("Speed ", speedText(x.Body, s.Edition == model.EditionOne))
		}
		var in []string
		for _, r := range x.Conditions {
			in = append(in, character.RefName(r))
		}
		if len(in) > 0 {
			say("", strings.Join(in, ", "))
		}
		out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}

	if len(s.Notes) > 0 || c.Notes != "" {
		head("Notes")
		for _, n := range s.Notes {
			para("• "+n, Note)
		}
		for _, p := range strings.Split(strings.TrimSpace(c.Notes), "\n") {
			if c.Notes != "" {
				para(p, 0)
			}
		}
	}
	return Finish(out, r.theme())
}

// CoinText is "12 GP, 3 SP".
func CoinText(c character.Coins) string {
	var out []string
	for _, x := range []struct {
		n    int
		name string
	}{{c.PP, "PP"}, {c.GP, "GP"}, {c.EP, "EP"}, {c.SP, "SP"}, {c.CP, "CP"}} {
		if x.n != 0 {
			out = append(out, fmt.Sprintf("%d %s", x.n, x.name))
		}
	}
	return strings.Join(out, ", ")
}

// abilityLines are the abilities with their saves, three to a line where
// they fit, as in a stat block. A ● marks a proficient save.
func abilityLines(s *character.Sheet, width int) []Line {
	const cell = 21
	per := 3
	if width < 3*cell {
		per = max(width/cell, 1)
	}
	var head Line
	for range per {
		head.AddText("          mod  save   ", Dim)
	}
	out := []Line{head}
	for row := 0; row < 6; row += per {
		var l Line
		for i := row; i < min(row+per, 6); i++ {
			mark := " "
			if s.Saves[i].Prof > 0 {
				mark = "●"
			}
			l.AddText(strings.ToUpper(character.Abilities[i]), Accent)
			l.AddText(fmt.Sprintf(" %3d  ", s.Scores[i]), Bold)
			l.AddText(fmt.Sprintf("%4s", signedInt(s.Mods[i])), Check)
			l.AddText(fmt.Sprintf("  %3s%s%s ", signedInt(s.Saves[i].Bonus), mark, edgeMark(s.Saves[i].Edge)), 0)
		}
		out = append(out, l)
	}
	return out
}

// skillLines are the skills in as many columns as fit, read downwards.
// ● is proficiency, ◆ expertise.
func skillLines(s *character.Sheet, width int) []Line {
	const cell = 24
	cols := clampCols(width/cell, 3)
	rows := (len(s.Skills) + cols - 1) / cols
	out := make([]Line, rows)
	for i, k := range s.Skills {
		l := &out[i%rows]
		l.Pad(i / rows * cell)
		mark, st := "  ", Style(0)
		switch k.Prof {
		case 1:
			mark, st = "● ", Bold
		case 2:
			mark, st = "◆ ", Bold
		}
		l.AddText(mark, Check)
		l.AddText(fmt.Sprintf("%3s ", signedInt(k.Bonus)), Check)
		l.AddText(k.Name, st)
		if k.Edge != 0 {
			l.AddText(" "+edgeMark(k.Edge), Check)
		}
	}
	return out
}

// edgeMark is ▲ for advantage and ▼ for disadvantage.
func edgeMark(edge int) string {
	switch {
	case edge > 0:
		return "▲"
	case edge < 0:
		return "▼"
	}
	return " "
}

// edgeText lists what has advantage, or disadvantage: "Perception that rely
// on smell (Keen Nose) · saves against being charmed (Fey Ancestry)".
func edgeText(s *character.Sheet, dis bool) string {
	var out []string
	for _, x := range s.Edges {
		if x.Dis != dis {
			continue
		}
		var on []string
		for _, o := range x.On {
			if len(o) > 4 && o[3] == ' ' { // "str saves"
				o = strings.ToUpper(o[:3]) + o[3:]
			}
			on = append(on, o)
		}
		t := strings.Join(on, ", ")
		if x.Only != "" {
			t += " " + x.Only
		}
		out = append(out, t+" ("+x.From+")")
	}
	return strings.Join(out, " · ")
}

func clampCols(n, most int) int { return max(min(n, most), 1) }

// spellLines lists the spells by level, each level with its slots.
func spellLines(s *character.Sheet, spells []SheetSpell, width int) []Line {
	var out []Line
	for lv := -1; lv <= 9; lv++ {
		var on []SheetSpell
		for _, sp := range spells {
			if sp.Level == lv {
				on = append(on, sp)
			}
		}
		slots := 0
		if lv > 0 {
			slots = s.Slots[lv-1]
		}
		pact := lv > 0 && s.Pact > 0 && lv == s.PactLvl
		if len(on) == 0 && slots == 0 && !pact {
			continue
		}
		title := "Level " + strconv.Itoa(lv)
		switch lv {
		case -1:
			title = "Not loaded"
		case 0:
			title = "Cantrips"
		}
		segs := []Seg{{Text: title, Style: Accent}}
		if slots > 0 {
			segs = append(segs, Seg{Text: " " + SlotBoxes(slots, s.C.Play.Slots[lv]), Style: Action})
		}
		if pact {
			segs = append(segs, Seg{Text: " pact " + SlotBoxes(s.Pact, s.C.Play.PactSlots), Style: Action})
		}
		segs = append(segs, Seg{Text: "  "})
		for i, sp := range on {
			if i > 0 {
				segs = append(segs, Seg{Text: ", "})
			}
			st := Link | LinkSpell
			if sp.Unprepared {
				st |= Dim
			}
			segs = append(segs, Seg{Text: sp.Name, Style: st, Link: &sp.Ref})
			note := sp.Note
			if sp.Unprepared {
				note = strings.TrimPrefix(note+", not prepared", ", ")
			}
			if note != "" {
				segs = append(segs, Seg{Text: " (" + note + ")", Style: Dim})
			}
		}
		out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}
	return out
}

// SlotBoxes draws uses as boxes, those left filled: "■■□"; as numbers when
// there are many.
func SlotBoxes(n, used int) string {
	used = min(used, n) // below 0: more than usual, until a long rest
	if n-used > 10 || n > 10 {
		return fmt.Sprintf("%d/%d", n-used, n)
	}
	return strings.Repeat("■", n-used) + strings.Repeat("□", max(used, 0))
}
