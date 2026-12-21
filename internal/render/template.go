package render

import (
	"strings"

	"tntui/internal/body"
)

// MonsterTemplateCard renders a monster template (T60): its name, what it
// is, the rules, then links to the book's sample creatures and to later
// stand-alone stat blocks.
func (r *Renderer) MonsterTemplateCard(t *body.MonsterTemplate, examples, related []VersionLink, width int) Doc {
	if t == nil || width < 1 {
		return Doc{}
	}
	out := Wrap(r.Inline(t.Name, Accent|Bold), width)
	out = append(out, Wrap(r.Inline("Monster template: apply it to an existing stat block.", Italic), width)...)
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(t.Entries, 2, width, false)...)
	if len(examples)+len(related) > 0 {
		out = append(out, Line{})
		out = append(out, versionLines("Example", examples, width)...)
		out = append(out, versionLines("2025 stat block", related, width)...)
	}
	return Finish(out, r.theme())
}
