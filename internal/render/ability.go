package render

import (
	"fmt"
	"strings"

	"tntui/internal/character"
)

// AbilityCard is what one of a character's abilities counts for.
func (r *Renderer) AbilityCard(s *character.Sheet, i, width int) Doc {
	if width < 1 || i < 0 || i >= len(s.Mods) {
		return Doc{}
	}
	out := Wrap([]Seg{{Text: character.AbilityNames[i], Style: Accent | Bold}}, width)
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	line := func(label, text string) {
		segs := []Seg{{Text: label + " ", Style: Accent}, {Text: text}}
		out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}
	line("Score", fmt.Sprintf("%d (%+d)", s.C.Score(i), character.Mod(s.C.Score(i))))
	save := signedInt(s.Saves[i].Bonus)
	if s.Saves[i].Prof > 0 {
		save += ", proficient"
	}
	line("Saving throw", save)
	var skills []string
	for j, k := range character.Skills {
		if k.Ability == i {
			skills = append(skills, k.Name+" "+signedInt(s.Skills[j].Bonus))
		}
	}
	if len(skills) > 0 {
		line("Skills", strings.Join(skills, ", "))
	}
	switch i {
	case character.Str:
		line("Attacks", "with melee weapons, and thrown ones")
	case character.Dex:
		line("Attacks", "with ranged weapons, and finesse ones if it's better")
		line("Armor Class", fmt.Sprintf("%d now; heavy armor doesn't add it", s.AC))
		line("Initiative", signedInt(s.Initiative))
	case character.Con:
		line("Hit points", fmt.Sprintf("%+d at each of %d levels: %d in all", s.Mods[i], s.Level, s.MaxHP))
		line("Concentration", "saves to keep a spell going")
	}
	for _, ca := range s.Casting {
		if ca.Ability == i {
			line("Spells", fmt.Sprintf("%s: save DC %d, attack %+d", ca.Class, ca.DC, ca.Hit))
		}
	}
	return Finish(out, r.theme())
}

// TextCard is a title over plain lines, which wrap.
func (r *Renderer) TextCard(title string, lines []string, width int) Doc {
	if width < 1 {
		return Doc{}
	}
	out := Wrap([]Seg{{Text: title, Style: Accent | Bold}}, width)
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	for _, l := range lines {
		if l == "" {
			out = append(out, Line{})
			continue
		}
		out = append(out, prefixed(Wrap([]Seg{{Text: l}}, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}
	return Finish(out, r.theme())
}
