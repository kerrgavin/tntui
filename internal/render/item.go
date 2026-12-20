package render

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"tntui/internal/body"
	"tntui/internal/entries"
)

// ItemCard renders an item, base item or generic magic variant.
func (r *Renderer) ItemCard(it *body.Item, width int) Doc {
	return Finish(r.ItemCardLines(it, width), r.theme())
}

// ItemCardLines lays out an item as 5etools' item page does: the type line
// (with the tier on the right), the subtype, then value and weight, damage
// or AC, properties and mastery, then the entries and "Found On". The
// adapter has already put each field into the item's edition wording (see
// body.Item).
func (r *Renderer) ItemCardLines(it *body.Item, width int) []Line {
	if it == nil || width < 1 {
		return nil
	}
	var out []Line
	rule := func() { out = append(out, TextLine(strings.Repeat("─", width), Border)) }
	line := func(s string, st Style) {
		if s != "" {
			out = append(out, Wrap(upperFirstSegs(r.Inline(s, st)), width)...)
		}
	}

	out = append(out, Wrap(r.Inline(it.Name, Accent|Bold), width)...)
	out = append(out, r.typeLine(it, width)...)
	line(it.SubType, 0)

	var stats []string
	if vw := joinNonEmpty(", ", it.Value, it.Weight); vw != "" {
		stats = append(stats, vw)
	}
	// Vehicle stat lines are joined with "; " in the body.
	stats = append(stats, strings.Split(it.Damage, "; ")...)
	stats = append(stats, it.Properties)
	if it.Mastery != "" {
		stats = append(stats, "Mastery: "+it.Mastery)
	}
	var shown []string
	for _, s := range stats {
		if s != "" {
			shown = append(shown, s)
		}
	}
	if len(shown) > 0 {
		rule()
		for _, s := range shown {
			line(s, 0)
		}
	}

	if len(it.Entries) > 0 || len(it.AdditionalEntries) > 0 {
		rule()
		// As for spells, entries sit in a depth-1 wrapper, so named
		// children get inline "Name." titles.
		out = append(out, r.blocks(it.Entries, 2, width, false)...)
		if len(it.AdditionalEntries) > 0 {
			if len(it.Entries) > 0 {
				out = append(out, Line{})
			}
			out = append(out, r.blocks(it.AdditionalEntries, 2, width, false)...)
		}
	}
	if len(it.LootTables) > 0 {
		out = append(out, Line{})
		tables := make([]string, len(it.LootTables))
		for i, t := range it.LootTables {
			tables[i] = "{@lootTable " + t + "}" // T94
		}
		segs := append([]Seg{{Text: "Found On:", Style: Bold}, {Text: " "}}, r.Inline(strings.Join(tables, ", "), 0)...)
		out = append(out, hang(segs, width, 2)...)
	}
	return out
}

// typeLine is the italic type/rarity/attunement line, with the tier at the
// right edge when both fit on one line.
func (r *Renderer) typeLine(it *body.Item, width int) []Line {
	segs := upperFirstSegs(r.Inline(it.TypeLine, Italic))
	if it.Tier == "" {
		if it.TypeLine == "" {
			return nil
		}
		return Wrap(segs, width)
	}
	lw, tw := 0, textWidth(it.Tier) // measured as rendered: links add brackets
	for _, sg := range segs {
		lw += textWidth(sg.Text)
	}
	if it.TypeLine != "" && lw+2+tw <= width {
		segs = append(segs, Seg{Text: strings.Repeat(" ", width-lw-tw)}, Seg{Text: it.Tier, Style: Dim})
		return []Line{{Segs: segs, Width: width}}
	}
	var out []Line
	if it.TypeLine != "" {
		out = Wrap(segs, width)
	}
	return append(out, Wrap([]Seg{{Text: it.Tier, Style: Dim}}, width)...)
}

// PropertyCard renders an item property ("Versatile").
func (r *Renderer) PropertyCard(p *body.ItemProperty, width int) Doc {
	if p == nil {
		return Doc{}
	}
	return r.refCard(p.Name, "Item property ("+p.Abbrev+")", p.Entries, width)
}

// MasteryCard renders a weapon mastery property ("Sap").
func (r *Renderer) MasteryCard(m *body.ItemMastery, width int) Doc {
	if m == nil {
		return Doc{}
	}
	return r.refCard(m.Name, "Weapon mastery property", m.Entries, width)
}

func (r *Renderer) refCard(name, kind string, ents entries.Nodes, width int) Doc {
	if width < 1 {
		return Doc{}
	}
	out := Wrap(r.Inline(name, Accent|Bold), width)
	out = append(out, Wrap([]Seg{{Text: kind, Style: Italic}}, width)...)
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(ents, 2, width, false)...)
	return Finish(out, r.theme())
}

// upperFirstSegs upper-cases the first letter of the first non-empty
// segment (5etools' uppercaseFirst on rendered text).
func upperFirstSegs(segs []Seg) []Seg {
	for i := range segs {
		if segs[i].Text == "" {
			continue
		}
		r, n := utf8.DecodeRuneInString(segs[i].Text)
		if unicode.IsLower(r) {
			segs[i].Text = string(unicode.ToUpper(r)) + segs[i].Text[n:]
		}
		break
	}
	return segs
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
