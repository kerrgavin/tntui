package render

import (
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
)

// SpeciesCard renders a species (T47).
func (r *Renderer) SpeciesCard(sp *body.Species, width int) Doc {
	return Finish(r.SpeciesCardLines(sp, width), r.theme())
}

// SpeciesCardLines lays out a species as 5etools does: the name, the
// attribute list (ability scores, creature type, size, speed), then a
// short stat line (darkvision, resistances), the traits, and the random
// height and weight table. A base race's traits start with its subraces.
func (r *Renderer) SpeciesCardLines(sp *body.Species, width int) []Line {
	if sp == nil || width < 1 {
		return nil
	}
	out := Wrap(r.Inline(sp.Name, Accent|Bold), width)
	for _, n := range sp.Attributes {
		it, ok := n.(entries.ListItem)
		if !ok {
			out = append(out, r.blocks(entries.Nodes{n}, 2, width, false)...)
			continue
		}
		segs := []Seg{{Text: it.Name, Style: Bold}, {Text: " "}}
		for i, c := range it.Children {
			if t, ok := c.(entries.Text); ok {
				if i > 0 {
					segs = append(segs, Seg{Text: " "})
				}
				segs = append(segs, r.Inline(string(t), 0)...)
			}
		}
		out = append(out, Wrap(segs, width)...)
	}
	var stats []string
	if sp.Darkvision > 0 {
		stats = append(stats, "{@sense Darkvision|XPHB} "+strconv.Itoa(sp.Darkvision)+" ft.")
	}
	if len(sp.Resist) > 0 {
		stats = append(stats, "Resistance: "+strings.Join(sp.Resist, ", "))
	}
	if len(stats) > 0 {
		out = append(out, Wrap(r.Inline(strings.Join(stats, " · "), Dim), width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(sp.Entries, 2, width, false)...)
	if len(sp.HeightWeight) > 0 {
		out = append(out, TextLine(strings.Repeat("─", width), Border))
		out = append(out, r.blocks(sp.HeightWeight, 2, width, false)...)
	}
	return out
}
