package render

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/encounter"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// EncounterRows renders an encounter table's rows (T88), each result
// wrapped beside its rolls, then the footnotes. starts holds the line each
// row begins on, and one more: the line after the last row.
func (r *Renderer) EncounterRows(t *body.EncounterTable, width int) (doc Doc, starts []int) {
	if width < 1 {
		return Doc{}, nil
	}
	label := 2
	for _, row := range t.Rows {
		label = max(label, textWidth(RollRange(row.Min, row.Max)))
	}
	var lines []Line
	for _, row := range t.Rows {
		starts = append(starts, len(lines))
		rolls := RollRange(row.Min, row.Max)
		first := TextLine(strings.Repeat(" ", label-textWidth(rolls))+rolls, Roll)
		first.AddText("  ", 0)
		segs := r.Inline(row.Text, 0)
		if row.Attitude != "" {
			segs = append(segs, r.Inline(" · attitude "+row.Attitude, Dim)...)
		}
		lines = append(lines, prefixed(Wrap(segs, max(width-label-2, 1)), first, TextLine(strings.Repeat(" ", label+2), 0))...)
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

// EncounterTableCard renders a whole table, for the editor (T91): what it's
// for, its rows and footnotes, and the monsters the rows link to. starts
// holds the line each row begins on, and one more.
func (r *Renderer) EncounterTableCard(t *body.EncounterTable, rules model.Edition, linked []encounter.LinkedMonster, width int) (doc Doc, starts []int) {
	if width < 1 {
		return Doc{}, nil
	}
	head := Wrap(r.Inline(t.Name, Accent|Bold), width)
	about := []string{t.Dice}
	if t.LevelMin > 0 {
		about = append(about, "levels "+RollRange(t.LevelMin, t.LevelMax))
	}
	if len(t.Environments) > 0 {
		about = append(about, strings.Join(t.Environments, ", "))
	}
	if rules != model.EditionUnknown {
		about = append(about, rules.Label()+" rules")
	}
	head = append(head, r.Paragraph(strings.Join(about, " · "), Italic, width)...)
	head = append(head, TextLine(strings.Repeat("─", width), Border))
	doc = Finish(head, r.theme())
	rows, starts := r.EncounterRows(t, width)
	for i := range starts {
		starts[i] += len(head)
	}
	doc.Append(rows)
	if len(t.Rows) == 0 {
		return doc, nil
	}
	out := linkedTitle("monsters", len(linked), width)
	for _, m := range linked {
		out = append(out, linkedLine(m.Name, m.Badge, m.Found, m.Rolls, width)...)
	}
	doc.Append(Finish(out, r.theme()))
	return doc, starts
}

// linkedTitle heads the list of the n monsters or items a table links to.
func linkedTitle(what string, n, width int) []Line {
	var l Line
	title := upperFirst(what) + " linked"
	if n == 0 {
		title = "No " + what + " linked"
	}
	l.AddText(title, Accent|Bold)
	if fill := width - l.Width - 1; fill > 0 {
		l.AddText(" "+strings.Repeat("─", fill), Border)
	}
	return []Line{{}, l}
}

// linkedLine is one of them, and the rolls it's on.
func linkedLine(name, badge string, found bool, rolls []string, width int) []Line {
	segs := []Seg{{Text: name, Style: Bold}, {Text: " " + badge, Style: Dim}}
	if !found {
		segs = append(segs, Seg{Text: " (not in the packs loaded)", Style: Dim})
	}
	segs = append(segs, Seg{Text: " · " + strings.Join(rolls, ", "), Style: Roll})
	return prefixed(Wrap(segs, width), Line{}, TextLine("  ", 0))
}

// RollRange is a row's rolls: "8", "71–75".
func RollRange(lo, hi int) string {
	if hi <= lo {
		return strconv.Itoa(lo)
	}
	return fmt.Sprintf("%d–%d", lo, hi)
}

// CreatureBlock is one creature's stat block among several: its name,
// printing and place in the list, and the block or a line saying why
// there's none.
type CreatureBlock struct {
	Name  string
	Badge string // "MM'14 ⧉2"
	Card  Doc
}

// EncounterCreatures renders what a table's row (or an encounter) holds:
// its text, then each creature's stat block under a bar with its name.
// starts holds the line each creature begins on.
func (r *Renderer) EncounterCreatures(text []Line, blocks []CreatureBlock, width int) (doc Doc, starts []int) {
	if width < 1 {
		return Doc{}, nil
	}
	doc = Finish(text, r.theme())
	for i, b := range blocks {
		head := []Line{creatureBar(b, i+1, len(blocks), width)}
		if len(doc.Lines) > 0 {
			head = []Line{{}, head[0]}
		}
		doc.Append(Finish(head, r.theme()))
		starts = append(starts, len(doc.Lines)-1)
		doc.Append(b.Card)
	}
	return doc, starts
}

// creatureBar is the solid bar a creature's stat block starts with: its
// name and printing, and at the right its place among the others. Stat
// blocks are full of thin rules, so another rule wouldn't stand out.
func creatureBar(b CreatureBlock, n, of, width int) Line {
	left, right := " "+b.Name+" ", ""
	if b.Badge != "" {
		left += " " + b.Badge + " "
	}
	if of > 1 && width >= 24 { // the name matters more
		right = fmt.Sprintf("%d of %d ", n, of)
	}
	if room := width - textWidth(right); room < textWidth(left) {
		left = ansi.Truncate(left, max(room-1, 0), "…") + " "
	}
	gap := max(width-textWidth(left)-textWidth(right), 0)
	return TextLine(ansi.Truncate(left+strings.Repeat(" ", gap)+right, width, ""), Bar)
}

// EncounterRowText is a row's text in full, for EncounterCreatures.
func (r *Renderer) EncounterRowText(row body.EncounterRow, width int) []Line {
	lines := r.Paragraph(row.Text, 0, width)
	if row.Attitude != "" {
		lines = append(lines, r.Paragraph("Attitude "+row.Attitude, Dim, width)...)
	}
	return lines
}

// EncounterCard renders an encounter (T89): what it's built for and worth,
// its creatures, and the notes to run it. rows holds the line each
// creature begins on, and one more: the line after the last.
func (r *Renderer) EncounterCard(e *body.Encounter, info encounter.Info, width int) (doc Doc, rows []int) {
	if e == nil || width < 1 {
		return Doc{}, nil
	}
	out := Wrap(r.Inline(e.Name, Accent|Bold), width)
	if e.Location != "" {
		out = append(out, r.Paragraph(e.Location, Italic, width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	field := func(label string, segs ...Seg) {
		segs = append([]Seg{{Text: label, Style: Accent}, {Text: " "}}, segs...)
		out = append(out, prefixed(Wrap(segs, max(width-2, 1)), Line{}, TextLine("  ", 0))...)
	}
	if info.Rules != model.EditionUnknown {
		field("Rules", Seg{Text: info.Rules.Label()})
	}
	if s := encounter.BuiltFor(e); s != "" {
		field("Built for", Seg{Text: s})
	}
	if s := DifficultyText(e, info); s != "" {
		field("Difficulty", Seg{Text: s})
	}
	if len(e.Creatures) > 0 {
		field("XP", Seg{Text: xpText(info)})
	}
	if len(info.Uncounted) > 0 {
		field("Not in the XP", Seg{Text: strings.Join(info.Uncounted, ", "), Style: Dim})
	}
	if s := encounterTreasure(info.Creatures, info.Rules); s != "" {
		field("Loot tables", r.Inline(s, 0)...)
	}
	section := func(title string) {
		var l Line
		l.AddText(title, Accent|Bold)
		if fill := width - l.Width - 1; fill > 0 {
			l.AddText(" "+strings.Repeat("─", fill), Border)
		}
		out = append(out, Line{}, l)
	}
	section("Creatures")
	if len(e.Creatures) == 0 {
		out = append(out, TextLine("None.", Dim))
	}
	label := 1
	for _, c := range e.Creatures {
		label = max(label, textWidth(countText(c.Count)))
	}
	label = min(label, max(width/3, 1))
	for i, c := range e.Creatures {
		rows = append(rows, len(out))
		var line encounter.Creature
		if i < len(info.Creatures) {
			line = info.Creatures[i]
		}
		n := ansi.Truncate(countText(c.Count), label, "…")
		first := TextLine(strings.Repeat(" ", label-textWidth(n))+n, Roll)
		first.AddText("  ", 0)
		name := line.Name
		if c.Monster.Name == "" {
			name = "(choose a monster)"
		}
		segs := []Seg{{Text: name, Style: Bold}}
		switch {
		case c.Monster.Name == "":
		case !line.Found:
			segs = append(segs, Seg{Text: " " + line.Badge + " · not in the packs loaded", Style: Dim})
		default:
			about := " " + line.Badge
			if line.CR != "" {
				about += " · CR " + line.CR
			}
			if line.Rated {
				about += " · " + thousands(line.XP) + " XP"
			}
			segs = append(segs, Seg{Text: about, Style: Dim})
		}
		if c.Note != "" {
			segs = append(segs, Seg{Text: " · ", Style: Dim})
			segs = append(segs, r.Inline(c.Note, 0)...)
		}
		out = append(out, prefixed(Wrap(segs, max(width-label-2, 1)), first, TextLine(strings.Repeat(" ", label+2), 0))...)
	}
	rows = append(rows, len(out))
	for _, p := range []struct {
		title string
		text  entries.Nodes
	}{{"Setup", e.Setup}, {"Tactics", e.Tactics}, {"Treasure", e.Treasure}} {
		if len(p.text) > 0 {
			section(p.title)
			out = append(out, r.blocks(p.text, 2, width, false)...)
		}
	}
	return Finish(out, r.theme()), rows
}

func countText(count string) string {
	if count == "" {
		return "1"
	}
	return count
}

// DifficultyText is "High (calculated)", or with the user's own "Low
// (yours; calculated High)"; "" when there's neither.
func DifficultyText(e *body.Encounter, info encounter.Info) string {
	calc := upperFirst(info.Difficulty)
	if e.Difficulty == "" {
		if calc == "" {
			return ""
		}
		return calc + " (calculated)"
	}
	if calc == "" {
		return upperFirst(e.Difficulty) + " (yours)"
	}
	return upperFirst(e.Difficulty) + " (yours; calculated " + calc + ")"
}

// xpText is the XP line: "1,150", or in 2014 "800 · adjusted 1,600 (×2 for
// 12 monsters)".
func xpText(info encounter.Info) string {
	s := thousands(info.XP)
	if info.Rules != model.EditionOne && info.Multiplier != 1 {
		s += " · adjusted " + thousands(info.Adjusted) + " (×" + strconv.FormatFloat(info.Multiplier, 'f', -1, 64) +
			" for " + strconv.Itoa(info.Monsters) + " monster" + plural(info.Monsters) + ")"
	}
	if info.About {
		s += ", with dice at their average"
	}
	return s
}

// thousands formats n with commas: 3,412.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
