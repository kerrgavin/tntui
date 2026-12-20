package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/encounter"
	"tntui/internal/model"
)

// LootRows renders a loot table for :loot (T95): what comes with every
// roll, a line each, then the rows, each result wrapped beside its rolls,
// then the footnotes. starts holds the line each row begins on, and one
// more: the line after the last row.
func (r *Renderer) LootRows(t *body.LootTable, width int) (doc Doc, starts []int) {
	if width < 1 {
		return Doc{}, nil
	}
	lines := r.lootAlways(t, width)
	if len(lines) > 0 && len(t.Rows) > 0 {
		lines = append(lines, Line{})
	}
	label := 2
	for _, row := range t.Rows {
		label = max(label, textWidth(RollRange(row.Min, row.Max)))
	}
	for _, row := range t.Rows {
		starts = append(starts, len(lines))
		rolls := RollRange(row.Min, row.Max)
		first := TextLine(strings.Repeat(" ", label-textWidth(rolls))+rolls, Roll)
		first.AddText("  ", 0)
		lines = append(lines, prefixed(Wrap(r.Inline(row.Text, 0), max(width-label-2, 1)), first, TextLine(strings.Repeat(" ", label+2), 0))...)
	}
	starts = append(starts, len(lines))
	for i, f := range t.Footnotes {
		if i == 0 {
			lines = append(lines, Line{})
		}
		lines = append(lines, r.Paragraph(f, Note, width)...)
	}
	return Finish(lines, r.theme()), starts
}

// lootAlways is what comes with every roll, a bulleted line each.
func (r *Renderer) lootAlways(t *body.LootTable, width int) []Line {
	var lines []Line
	for _, a := range t.Always {
		lines = append(lines, prefixed(Wrap(r.Inline(a, 0), max(width-2, 1)), TextLine("• ", Accent), TextLine("  ", 0))...)
	}
	return lines
}

// LootRowText is a row's text in full, above its items on :loot.
func (r *Renderer) LootRowText(t *body.LootTable, row int, width int) []Line {
	return r.Paragraph(t.Rows[row].Text, 0, width)
}

// LootCard renders a loot table as a card, beside a row that links to it
// on :loot: what it's for, on a line, then the table.
func (r *Renderer) LootCard(t *body.LootTable, rules model.Edition, width int) Doc {
	if width < 1 {
		return Doc{}
	}
	doc := Finish(Wrap([]Seg{{Text: LootAbout(t, rules), Style: Dim}}, width), r.theme())
	rows, _ := r.LootRows(t, width)
	doc.Append(rows)
	return doc
}

// LootAbout is what a loot table is for, on a line: "d100 · challenge 0–4 ·
// hoard · 2014".
func LootAbout(t *body.LootTable, rules model.Edition) string {
	var parts []string
	if t.Dice != "" && len(t.Rows) > 0 {
		parts = append(parts, t.Dice)
	}
	if c := t.Challenge(); c != "" {
		parts = append(parts, "challenge "+c)
	}
	if t.LevelMin > 0 {
		parts = append(parts, "levels "+RollRange(t.LevelMin, t.LevelMax))
	}
	if t.Group != "" {
		parts = append(parts, t.Group)
	}
	if rules != model.EditionUnknown {
		parts = append(parts, rules.Label())
	}
	return ansi.Strip(strings.Join(parts, " · "))
}

// LootTableCard renders a whole table, for the editor (T97), with the items
// and tables it links to. starts holds the line each row begins on, and one
// more.
func (r *Renderer) LootTableCard(t *body.LootTable, rules model.Edition, linked []encounter.LinkedItem, width int) (doc Doc, starts []int) {
	if width < 1 {
		return Doc{}, nil
	}
	head := Wrap(r.Inline(t.Name, Accent|Bold), width)
	head = append(head, r.Paragraph(LootAbout(t, rules), Italic, width)...)
	head = append(head, TextLine(strings.Repeat("─", width), Border))
	doc = Finish(head, r.theme())
	rows, starts := r.LootRows(t, width)
	for i := range starts {
		starts[i] += len(head)
	}
	doc.Append(rows)
	if len(t.Rows) == 0 && len(t.Always) == 0 {
		return doc, nil
	}
	out := linkedTitle("items", len(linked), width)
	for _, l := range linked {
		out = append(out, linkedLine(l.Name, l.Badge, l.Found, l.Rolls, width)...)
	}
	doc.Append(Finish(out, r.theme()))
	return doc, starts
}
