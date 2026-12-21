package render

import (
	"strings"

	"tntui/internal/body"
)

// FeatCard renders a feat.
func (r *Renderer) FeatCard(ft *body.Feat, width int) Doc {
	return Finish(r.FeatCardLines(ft, width), r.theme())
}

// FeatCardLines lays out a feat as 5etools does: the name, the italic
// category and prerequisite line, "Repeatable" (2014 style), then the
// entries with the ability score increase merged in by the adapter.
func (r *Renderer) FeatCardLines(ft *body.Feat, width int) []Line {
	if ft == nil || width < 1 {
		return nil
	}
	out := Wrap(r.Inline(ft.Name, Accent|Bold), width)
	if ft.Header != "" {
		out = append(out, Wrap(r.Inline(ft.Header, Italic), width)...)
	}
	if ft.Repeatable != "" {
		out = append(out, Wrap(r.Inline(ft.Repeatable, 0), width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	return append(out, r.blocks(ft.Entries, 2, width, false)...)
}
