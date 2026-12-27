package body

import (
	"tntui/internal/effect"
	"tntui/internal/entries"
)

// Feat is a feat as its card shows it. The adapter writes every field in
// the feat's edition wording, as 5etools does for its style.
type Feat struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Header is the category and prerequisite line: "General Feat
	// (Prerequisites: Level 4+, Strength 13+)", or "Prerequisite: Strength
	// 13 or higher" for a 2014 feat. It may hold tags.
	Header string `json:"header,omitempty"`
	// Repeatable is "{@b Repeatable:} Yes" or a note (2014 feats only;
	// 2024 feats say so in their entries).
	Repeatable string `json:"repeatable,omitempty"`
	// Entries include the ability score increases, merged in as 5etools
	// does.
	Entries entries.Nodes `json:"entries,omitempty"`

	// For filters (T63): the category code ("G" general, "O" origin, …),
	// a short prerequisite summary, the prerequisite's levels and kinds,
	// the abilities it can increase, and whether it can be taken again.
	Category      string   `json:"category,omitempty"`
	PrereqSummary string   `json:"prereqSummary,omitempty"`
	PrereqLevels  []int    `json:"prereqLevels,omitempty"`
	Requires      []string `json:"requires,omitempty"`
	Abilities     []string `json:"abilities,omitempty"`
	Repeats       bool     `json:"repeats,omitempty"`

	// Effects are what it does to a character sheet. None at all (null)
	// means they're read from the text; an empty list, that there are none.
	Effects []effect.Effect `json:"effects,omitzero"`
	// Script is Lua that says what it does, in place of Effects.
	Script string   `json:"script,omitempty"`
	Tags   []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
