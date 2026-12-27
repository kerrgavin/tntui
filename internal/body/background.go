package body

import (
	"tntui/internal/effect"
	"tntui/internal/entries"
)

// Background is a character background as its card shows it (T48). Its
// entries start with the data's own summary list (ability scores, feat,
// skills, tools, languages, equipment), as 5etools renders it.
type Background struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Prerequisite is the prerequisite line, in the background's edition
	// wording ("Prerequisite: Planescape Campaign"). It may hold tags.
	Prerequisite string        `json:"prerequisite,omitempty"`
	Entries      entries.Nodes `json:"entries,omitempty"`

	// For search and filters (T63): what it grants.
	Aliases   []string `json:"aliases,omitempty"`
	Skills    []string `json:"skills,omitempty"`
	Tools     []string `json:"tools,omitempty"`
	Feats     []string `json:"feats,omitempty"`
	Abilities []string `json:"abilities,omitempty"`

	// Effects are what it does to a character sheet. None at all (null)
	// means they're read from the text; an empty list, that there are none.
	Effects []effect.Effect `json:"effects,omitzero"`
	// Script is Lua that says what it does, in place of Effects.
	Script string   `json:"script,omitempty"`
	Tags   []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
