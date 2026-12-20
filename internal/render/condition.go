package render

import (
	"strings"

	"tntui/internal/body"
)

// ConditionCard renders a condition, disease or status. kind ("Condition")
// is shown under the name unless the entry has a type of its own (a
// disease's "Magical Contagion"), which 5etools shows instead.
func (r *Renderer) ConditionCard(c *body.Condition, kind string, width int) Doc {
	if c == nil || width < 1 {
		return Doc{}
	}
	out := Wrap(r.Inline(c.Name, Accent|Bold), width)
	sub := kind
	if c.Type != "" {
		sub = c.Type
	}
	if sub != "" {
		out = append(out, Wrap(r.Inline(sub, Italic), width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(c.Entries, 2, width, false)...)
	return Finish(out, r.theme())
}
