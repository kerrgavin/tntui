package editor

import (
	"strings"

	"tntui/internal/markup"
	"tntui/internal/render"
)

// markupHelp is the help over a text field (T70): the text form's syntax
// and the tags the app knows, from the same lists as the spec (T61).
func markupHelp(w, h int) string {
	w = max(w, 30)
	lines := []string{
		boxTitle.Render("Card text"),
		"A paragraph is a line of text; a blank line separates them.",
		"**Name.** starts a named entry; indent its other paragraphs 2 spaces.",
		"- an item in a list    - **Name.** a named item",
		"::: table Caption, then indented | cells |; other ::: blocks nest by indent.",
		"",
		boxTitle.Render("Tags"),
		"{@tag text|source|shown as}: {@spell fireball}, {@creature goblin|MM},",
		"{@condition poisoned}, {@damage 2d6}, {@dice 1d20+3}, {@dc 15}, {@b bold}.",
		"",
	}
	list := func(title string, c markup.Class) {
		text := title + ": " + strings.Join(markup.TagNames(c), ", ")
		for _, l := range render.Wrap([]render.Seg{{Text: text}}, w) {
			lines = append(lines, l.Plain())
		}
	}
	list("Style", markup.ClassStyle)
	list("Mechanics", markup.ClassMechanic)
	list("Links", markup.ClassLink)
	lines = append(lines, "", dim.Render("any key closes"))
	if len(lines) > h {
		lines = append(lines[:max(h-1, 1)], dim.Render("…"))
	}
	return strings.Join(lines, "\n")
}
