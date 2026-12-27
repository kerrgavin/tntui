package body

import (
	"tntui/internal/entries"
)

// Species is a species (race) or a subrace merged with its race, as its
// card shows it (T46). Text is in the entity's edition wording, as 5etools
// writes it for its style.
type Species struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Attributes are 5etools' list above the traits: "Ability Scores:",
	// "Creature Type:", "Size:" and "Speed:" items (entries of type item),
	// each present only when the data has it.
	Attributes entries.Nodes `json:"attributes,omitempty"`
	// Darkvision is the range in feet, 0 for none.
	Darkvision int `json:"darkvision,omitempty"`
	// Resist lists the damage types it resists ("fire").
	Resist []string `json:"resist,omitempty"`
	// Entries are the traits. For a race with subraces (a base race) they
	// start with the list of subraces, then its traits under "Traits".
	Entries entries.Nodes `json:"entries,omitempty"`
	// HeightWeight is the random height and weight text and table, when
	// the data has one.
	HeightWeight entries.Nodes `json:"heightWeight,omitempty"`

	// For search and filters (T63).
	Aliases []string `json:"aliases,omitempty"`
	Sizes   []string `json:"sizes,omitempty"` // codes: "S", "M"
	// Walk is the walking speed in feet; SpeedModes the other modes it has
	// ("fly", "swim").
	Walk          int      `json:"walk,omitempty"`
	SpeedModes    []string `json:"speedModes,omitempty"`
	ResistChoices []string `json:"resistChoices,omitempty"` // damage types it may choose to resist
	Abilities     []string `json:"abilities,omitempty"`     // abilities it increases (2014)
	CreatureTypes []string `json:"creatureTypes,omitempty"` // empty means humanoid
	Lineage       bool     `json:"lineage,omitempty"`
	// Base marks a race with subraces; Subrace a subrace merged with its
	// race.
	Base    bool `json:"base,omitempty"`
	Subrace bool `json:"subrace,omitempty"`
	// Script is Lua that says what it does to a character (docs/scripts.md).
	// Empty in homebrew, it's read from the text.
	Script string   `json:"script,omitempty"`
	Tags   []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
