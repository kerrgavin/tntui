package body

import (
	"tntui/internal/entries"
	"tntui/internal/model"
)

// Class is a class: its sidebar, table and ordered feature list. Feature
// text lives in ClassFeature entities (the Features refs).
type Class struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// SubclassTitle names the class's subclasses ("Martial Archetype").
	SubclassTitle string `json:"subclassTitle,omitempty"`
	// Sidebar holds 5etools' class sidebar as named entries blocks, in the
	// class's edition wording: "Hit Points", "Proficiencies", "Starting
	// Equipment" (2014) or "Core Traits" (2024), then "Multiclassing".
	Sidebar entries.Nodes `json:"sidebar,omitempty"`
	// Table is the class table's own column groups; the level, proficiency
	// bonus and features columns come from Features.
	Table    []ClassTableGroup `json:"table,omitempty"`
	Features []FeatureRef      `json:"features,omitempty"`
	// Options are the optional features it chooses from (T50).
	Options []OptionProgression `json:"options,omitempty"`
	// StartingEquipment is what a new character gets: a line for each
	// choice, its options separated by " / " and the things in one by "; "
	// (character.ReadGear).
	StartingEquipment []string `json:"startingEquipment,omitempty"`

	// For filters (T63): the hit die's faces, the caster progression
	// ("full", "1/2", …), the primary abilities, and sidekick or hero
	// classes.
	HitDie   int      `json:"hitDie,omitempty"`
	Caster   string   `json:"caster,omitempty"`
	Primary  []string `json:"primary,omitempty"`
	Sidekick bool     `json:"sidekick,omitempty"`
	Hero     bool     `json:"hero,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// OptionProgression is a choice of optional features a class or subclass
// makes as it levels ("Eldritch Invocations", "Maneuvers"), from 5etools'
// optionalfeatureProgression.
type OptionProgression struct {
	Name  string   `json:"name"`
	Types []string `json:"types"` // feature type codes, e.g. "EI", "MV:B"
	// Known is how many are known at each level, 1 to 20.
	Known [20]int `json:"known"`
	// InTable is set when the class table already has a column for these
	// (the Warlock's "Invocations Known").
	InTable bool `json:"inTable,omitempty"`
}

// ClassTableGroup is a group of class table columns ("Spell Slots per
// Spell Level"). Rows has one row per level, 1 to 20.
type ClassTableGroup struct {
	Title     string          `json:"title,omitempty"`
	ColLabels []string        `json:"colLabels"`
	Rows      []entries.Nodes `json:"rows"`
}

// FeatureRef is one entry of a class's (or subclass's) feature list.
type FeatureRef struct {
	Name  string    `json:"name"`
	Level int       `json:"level"`
	Ref   model.Ref `json:"ref"`
	// GainSubclass marks the levels where the subclass grants a feature.
	GainSubclass bool `json:"gainSubclass,omitempty"`
}

// ClassFeature is a class feature. Entries have referenced features
// (refClassFeature) inlined, as 5etools does.
type ClassFeature struct {
	Name        string        `json:"name"`
	Source      string        `json:"source"`
	Page        int           `json:"page,omitempty"`
	ClassName   string        `json:"className"`
	ClassSource string        `json:"classSource"`
	Level       int           `json:"level"`
	Entries     entries.Nodes `json:"entries,omitempty"`
	// Script is Lua that says what it does to a character (docs/scripts.md).
	// Empty in homebrew, it's read from the text.
	Script string `json:"script,omitempty"`
}

// Subclass is a subclass of ClassName|ClassSource. Feature text lives in
// SubclassFeature entities.
type Subclass struct {
	Name        string `json:"name"`
	ShortName   string `json:"shortName"`
	Source      string `json:"source"`
	Page        int    `json:"page,omitempty"`
	ClassName   string `json:"className"`
	ClassSource string `json:"classSource"`
	// Table holds extra class table columns some subclasses add (third
	// casters' spell slots).
	Table            []ClassTableGroup   `json:"table,omitempty"`
	Features         []FeatureRef        `json:"features,omitempty"`
	AdditionalSpells []SpellGrant        `json:"additionalSpells,omitempty"`
	Options          []OptionProgression `json:"options,omitempty"`
	Caster           string              `json:"caster,omitempty"` // a third caster's progression (T63)

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// SpellGrant is one level of a subclass's extra spells: Kind is
// "prepared" (always prepared), "known", "expanded" (added to the class
// list) or "innate"; Level is the class level ("3"), or a character level
// with a "c" suffix. Spells are {@spell} tags.
type SpellGrant struct {
	Kind   string   `json:"kind"`
	Level  string   `json:"level"`
	Spells []string `json:"spells"`
}

// SubclassFeature is a subclass feature.
type SubclassFeature struct {
	ClassFeature
	SubclassShortName string `json:"subclassShortName"`
	SubclassSource    string `json:"subclassSource"`
}
