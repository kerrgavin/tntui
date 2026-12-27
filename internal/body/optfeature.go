package body

import (
	"tntui/internal/effect"
	"tntui/internal/entries"
)

// OptionalFeature is an invocation, maneuver, metamagic option and the
// like (T49), laid out as 5etools does: the prerequisite and cost lines,
// the entries, then the type note.
type OptionalFeature struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Prerequisite is the prerequisite line ("Prerequisite: Level 5+
	// Warlock"); Cost is "{@i Cost: 1 Superiority Die}". Both may hold tags.
	Prerequisite string        `json:"prerequisite,omitempty"`
	Cost         string        `json:"cost,omitempty"`
	Entries      entries.Nodes `json:"entries,omitempty"`
	// Type is "Eldritch Invocation" or "Fighting Style; Fighter/Paladin".
	Type string `json:"type,omitempty"`

	// For search and filters (T63): the feature type codes ("EI",
	// "MV:B"), the prerequisite's level (0 for none) and classes, the
	// resource it consumes, and a short prerequisite summary.
	Aliases       []string `json:"aliases,omitempty"`
	FeatureTypes  []string `json:"featureTypes,omitempty"`
	Level         int      `json:"level,omitempty"`
	PrereqClasses []string `json:"prereqClasses,omitempty"`
	Consumes      string   `json:"consumes,omitempty"`
	PrereqSummary string   `json:"prereqSummary,omitempty"`

	// Effects are what it does to a character sheet. None at all (null)
	// means they're read from the text; an empty list, that there are none.
	Effects []effect.Effect `json:"effects,omitzero"`
	// Script is Lua that says what it does, in place of Effects.
	Script string   `json:"script,omitempty"`
	Tags   []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
