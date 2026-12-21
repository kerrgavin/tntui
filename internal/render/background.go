package render

import (
	"strings"

	"tntui/internal/body"
)

// BackgroundCard renders a background (T48).
func (r *Renderer) BackgroundCard(bg *body.Background, width int) Doc {
	return Finish(r.BackgroundCardLines(bg, width), r.theme())
}

// BackgroundCardLines lays out a background as 5etools does: the name,
// the prerequisite, then the entries, whose summary list (ability scores,
// feat, skills, tools, equipment) comes first.
func (r *Renderer) BackgroundCardLines(bg *body.Background, width int) []Line {
	if bg == nil || width < 1 {
		return nil
	}
	out := Wrap(r.Inline(bg.Name, Accent|Bold), width)
	if bg.Prerequisite != "" {
		out = append(out, Wrap(r.Inline(bg.Prerequisite, Italic), width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	return append(out, r.blocks(bg.Entries, 2, width, false)...)
}
