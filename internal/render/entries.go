package render

import (
	"fmt"
	"strconv"
	"strings"

	"tntui/internal/entries"
	"tntui/internal/markup"
)

// Renderer lays out entries trees.
type Renderer struct {
	Theme *Theme
	// Depth is the 5etools nesting depth of the nodes passed to Entries.
	// Named entries at depth 2 or more get an inline title ("Name. text");
	// shallower ones, and any entry that itself holds named sections, get a
	// heading. Entity bodies (spell text, traits) are at depth 2, as in
	// 5etools.
	Depth int
	// Compact drops the blank line between paragraphs.
	Compact bool
}

// NewRenderer returns a renderer for entity bodies with the default theme.
func NewRenderer() *Renderer { return &Renderer{Theme: DefaultTheme(), Depth: 2} }

// Entries renders nodes at the given width.
func (r *Renderer) Entries(nodes entries.Nodes, width int) Doc {
	return Finish(r.Lines(nodes, width), r.theme())
}

// Lines lays out nodes as lines, for composition into larger layouts.
func (r *Renderer) Lines(nodes entries.Nodes, width int) []Line {
	if width < 1 {
		return nil
	}
	return r.blocks(nodes, r.Depth, width, r.Compact)
}

func (r *Renderer) theme() *Theme {
	if r.Theme == nil {
		r.Theme = DefaultTheme()
	}
	return r.Theme
}

// Paragraph wraps inline text.
func (r *Renderer) Paragraph(s string, base Style, width int) []Line {
	return Wrap(r.Inline(s, base), width)
}

// blocks renders sibling nodes, separated by blank lines unless compact.
func (r *Renderer) blocks(nodes entries.Nodes, depth, width int, compact bool) []Line {
	var out []Line
	for _, n := range nodes {
		lines := r.block(n, depth, width, compact)
		if len(lines) == 0 {
			continue
		}
		if len(out) > 0 && !compact {
			out = append(out, Line{})
		}
		out = append(out, lines...)
	}
	return out
}

func (r *Renderer) block(n entries.Node, depth, width int, compact bool) []Line {
	switch n := n.(type) {
	case entries.Text:
		return r.Paragraph(string(n), 0, width)
	case entries.Entries:
		return r.entriesBlock(n, depth, width, compact)
	case entries.Inset:
		return r.inset(n, depth, width)
	case entries.Quote:
		return r.quote(n, depth, width)
	case entries.List:
		return r.list(n, depth, width)
	case entries.ListItem:
		return r.listItem(n, depth, width)
	case entries.Table:
		return r.table(n, depth, width)
	case entries.Spellcasting:
		return r.spellcasting(n, depth, width, compact)
	case entries.Image:
		label := "[Image]"
		if n.Title != "" {
			label = "[Image: " + n.Title + "]"
		}
		return Wrap([]Seg{{Text: label, Style: Note}}, width)
	case entries.Statblock:
		return Wrap([]Seg{{Text: "[Stat block: " + n.Name + "]", Style: Note}}, width)
	case entries.Rule:
		return []Line{{Segs: []Seg{{Text: strings.Repeat("─", width), Style: Border}}, Width: width}}
	case entries.Unknown:
		return Wrap([]Seg{{Text: "[unsupported entry: " + n.Type + "]", Style: Note}}, width)
	default:
		return Wrap(r.inlineNode(n), width)
	}
}

// inlineNode renders a node that reads as a run of text: dice, bonuses,
// references, formulas, links, roll cells.
func (r *Renderer) inlineNode(n entries.Node) []Seg {
	switch n := n.(type) {
	case entries.Text:
		return r.Inline(string(n), 0)
	case entries.Dice:
		return []Seg{{Text: diceText(n), Style: Dice}}
	case entries.Bonus:
		txt := signedInt(n.Value)
		if n.Speed {
			txt += " ft."
		}
		return []Seg{{Text: txt}}
	case entries.RefEntry:
		name := n.Name
		if name == "" {
			name, _, _ = strings.Cut(n.Target, "|")
		}
		return []Seg{{Text: markup.Plain(name)}}
	case entries.AbilityFormula:
		return abilityFormula(n)
	case entries.Link:
		return []Seg{{Text: n.Text, Style: Underline}}
	case entries.RollCell:
		// A cell with its own text shows only that text (a playing card
		// rather than its roll number), as in 5etools.
		if len(n.Entry) > 0 {
			var segs []Seg
			for _, c := range n.Entry {
				segs = append(segs, r.inlineNode(c)...)
			}
			return segs
		}
		return []Seg{{Text: rollText(n), Style: Roll}}
	}
	return []Seg{{Text: fmt.Sprintf("[%T]", n), Style: Note}}
}

// titled reports whether a named entry gets a heading rather than an
// inline title.
func titled(e entries.Entries, depth int) bool {
	if e.Style == entries.StyleSection || e.Style == entries.StyleVariantInner || depth < 2 {
		return true
	}
	for _, c := range e.Children {
		if ce, ok := c.(entries.Entries); ok && ce.Name != "" {
			return true
		}
	}
	return false
}

func headingStyle(depth int) Style {
	switch {
	case depth <= 0:
		return Heading
	case depth == 1:
		return Heading2
	default:
		return Heading3
	}
}

func (r *Renderer) entriesBlock(e entries.Entries, depth, width int, compact bool) []Line {
	if e.Style == entries.StyleInline {
		var segs []Seg
		for _, c := range e.Children {
			segs = append(segs, r.inlineNode(c)...)
		}
		return Wrap(segs, width)
	}
	if e.Name == "" {
		return r.blocks(e.Children, depth+1, width, compact)
	}
	if titled(e, depth) {
		head := r.Paragraph(e.Name, headingStyle(depth), width)
		body := r.blocks(e.Children, depth+1, width, compact)
		if len(body) == 0 {
			return head
		}
		if !compact && depth < 2 {
			head = append(head, Line{})
		}
		return append(head, body...)
	}
	return r.inlineTitled(e.Name, e.Children, depth, width, compact)
}

// inlineTitled renders "Name. first paragraph" followed by the remaining
// children.
func (r *Renderer) inlineTitled(name string, children entries.Nodes, depth, width int, compact bool) []Line {
	title := r.Inline(withPeriod(name), Name)
	if len(children) > 0 {
		if t, ok := children[0].(entries.Text); ok {
			segs := append(title, Seg{Text: " "})
			segs = append(segs, r.Inline(string(t), 0)...)
			out := Wrap(segs, width)
			if rest := r.blocks(children[1:], depth+1, width, compact); len(rest) > 0 {
				if !compact {
					out = append(out, Line{})
				}
				out = append(out, rest...)
			}
			return out
		}
	}
	out := Wrap(title, width)
	return append(out, r.blocks(children, depth+1, width, compact)...)
}

// withPeriod ends a title with a period, as 5etools does for inline titles,
// unless it already ends in punctuation.
func withPeriod(name string) string {
	plain := strings.TrimSpace(markup.Plain(name))
	if plain == "" {
		return name
	}
	switch plain[len(plain)-1] {
	case '.', '!', '?', ':':
		return name
	}
	return name + "."
}

func (r *Renderer) inset(in entries.Inset, depth, width int) []Line {
	title := in.Name
	if in.Style == entries.InsetVariant && !strings.HasPrefix(title, "Variant") {
		title = strings.TrimSpace("Variant: " + title)
	}
	if in.Style == entries.InsetReadAloud {
		// A bar down the left, like 5etools' read-aloud boxes.
		body := r.blocks(in.Children, depth+1, width-2, false)
		if title != "" {
			body = append(r.Paragraph(title, Bold, width-2), body...)
		}
		bar := TextLine("▌ ", Border)
		return prefixed(body, bar, bar)
	}
	return r.box(title, r.blocks(in.Children, depth+1, width-4, false), width)
}

// box draws a rounded border around lines (laid out at width-4) with an
// optional title in the top edge.
func (r *Renderer) box(title string, body []Line, width int) []Line {
	inner := max(width-4, 1)
	var top Line
	top.AddText("╭─", Border)
	if title != "" {
		segs := r.Inline(title, Bold)
		head := Wrap(segs, max(inner-2, 1))[0] // titles longer than the box are cut to one line
		top.AddText(" ", Border)
		top.Append(head)
		top.AddText(" ", Border)
	}
	if fill := inner + 3 - top.Width; fill > 0 {
		top.AddText(strings.Repeat("─", fill), Border)
	}
	top.AddText("╮", Border)
	out := []Line{top}
	for _, l := range body {
		var nl Line
		nl.AddText("│ ", Border)
		nl.Append(l)
		nl.Pad(inner + 2)
		nl.AddText(" │", Border)
		out = append(out, nl)
	}
	out = append(out, TextLine("╰"+strings.Repeat("─", inner+2)+"╯", Border))
	return out
}

func (r *Renderer) quote(q entries.Quote, depth, width int) []Line {
	body := addStyle(r.blocks(q.Children, depth+1, width-2, false), Italic)
	out := indent(body, 2)
	by := q.By
	if q.From != "" {
		if by != "" {
			by += ", "
		}
		by += q.From
	}
	if by != "" {
		out = append(out, indent(Wrap(r.Inline("— "+by, Note), width-4), 4)...)
	}
	return out
}

// listStyleBullets reports whether a 5etools list style shows bullets.
func listStyleBullets(style string) bool {
	return !strings.Contains(style, "list-hang") && !strings.Contains(style, "list-no-bullets")
}

func (r *Renderer) list(l entries.List, depth, width int) []Line {
	var out []Line
	if l.Name != "" {
		out = append(out, r.Paragraph(l.Name, Caption, width)...)
	}
	bullets := listStyleBullets(l.Style)
	for _, it := range l.Items {
		ind := 0
		if li, ok := it.(entries.ListItem); ok && li.Sub {
			ind = 2
		}
		var lines []Line
		switch it := it.(type) {
		case entries.ListItem:
			lines = r.listItem(it, depth, width-2-ind)
		case entries.Text:
			lines = r.Paragraph(string(it), 0, width-2-ind)
		default:
			lines = r.block(it, depth+1, width-2-ind, true)
		}
		if len(lines) == 0 {
			continue
		}
		first := TextLine(strings.Repeat(" ", ind)+"  ", 0)
		if bullets {
			first = TextLine(strings.Repeat(" ", ind), 0)
			first.AddText("• ", Border)
		}
		rest := TextLine(strings.Repeat(" ", ind+2), 0)
		out = append(out, prefixed(lines, first, rest)...)
	}
	return out
}

func (r *Renderer) listItem(li entries.ListItem, depth, width int) []Line {
	if li.Name == "" {
		return r.blocks(li.Children, depth+1, width, true)
	}
	return r.inlineTitled(li.Name, li.Children, depth+1, width, true)
}

func diceText(d entries.Dice) string {
	var parts []string
	for _, t := range d.Terms {
		switch {
		case t.Faces > 0:
			parts = append(parts, fmt.Sprintf("%dd%d", max(t.Number, 1), t.Faces))
		case t.Modifier != 0:
			parts = append(parts, strconv.Itoa(t.Modifier))
		}
		if t.Faces > 0 && t.Modifier != 0 {
			parts = append(parts, strconv.Itoa(t.Modifier))
		}
	}
	s := strings.Join(parts, " + ")
	return strings.ReplaceAll(s, "+ -", "− ")
}

func signedInt(n int) string {
	if n >= 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// rollText formats a table roll range: "5", "1–4", "01–10".
func rollText(c entries.RollCell) string {
	f := func(n int) string {
		if c.Pad && n < 10 && n >= 0 {
			return "0" + strconv.Itoa(n)
		}
		if c.Pad && n == 100 {
			return "00"
		}
		return strconv.Itoa(n)
	}
	if c.Min == c.Max {
		return f(c.Min)
	}
	return f(c.Min) + "–" + f(c.Max)
}

var abilityFull = map[string]string{"str": "Strength", "dex": "Dexterity", "con": "Constitution", "int": "Intelligence", "wis": "Wisdom", "cha": "Charisma"}

// abilityFormula follows 5etools' abilityDc and abilityAttackMod entries.
func abilityFormula(f entries.AbilityFormula) []Seg {
	var names []string
	for _, a := range f.Attributes {
		if n, ok := abilityFull[a]; ok {
			names = append(names, n)
		} else {
			names = append(names, a)
		}
	}
	attrs := orList(names)
	if f.Attack {
		return []Seg{{Text: f.Name + " attack modifier", Style: Bold}, {Text: " = your proficiency bonus + your " + attrs + " modifier"}}
	}
	return []Seg{{Text: f.Name + " save DC", Style: Bold}, {Text: " = 8 + your proficiency bonus + your " + attrs + " modifier"}}
}

// orList joins "a", "a or b", "a, b, or c".
func orList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " or " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", or " + items[len(items)-1]
}
