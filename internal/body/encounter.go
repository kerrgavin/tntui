package body

import (
	"tntui/internal/entries"
	"tntui/internal/model"
)

// Encounter is a prepared encounter (T86): the creatures in it, what it's
// built for, and the notes to run it. It holds no live state: dice, hit
// points and positions are handled outside the app (PLAN D26).
type Encounter struct {
	Name     string `json:"name"`
	Source   string `json:"source"`
	Page     int    `json:"page,omitempty"`
	Location string `json:"location,omitempty"` // groups the list: "Chapter 2 / Goblin Caves"

	// Rules is the ruleset XP and difficulty follow, "2014" or "2024"; ""
	// is the entry's own edition.
	Rules string `json:"rules,omitempty"`
	// Level and Characters are who it's built for. Level 0 means it isn't
	// said: there is XP but no difficulty. Characters 0 means 4.
	Level      int `json:"level,omitempty"`
	Characters int `json:"characters,omitempty"`
	// Difficulty overrides the calculated one; "" uses that.
	Difficulty string `json:"difficulty,omitempty"`

	Creatures []EncounterCreature `json:"creatures,omitempty"`

	Setup    entries.Nodes `json:"setup,omitempty"`
	Tactics  entries.Nodes `json:"tactics,omitempty"`
	Treasure entries.Nodes `json:"treasure,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// EncounterCreature is one kind of creature in an encounter, and how many.
type EncounterCreature struct {
	Monster model.Ref `json:"monster"`
	Count   string    `json:"count,omitempty"` // "3", or dice, "3d6"; "" is 1
	Note    string    `json:"note,omitempty"`  // "on the ledge"
}

// EncounterTable is a random encounter table (T86). The creatures in a row
// are the monsters its text links to; see encounter.Creatures.
type EncounterTable struct {
	Name         string   `json:"name"`
	Source       string   `json:"source"`
	Page         int      `json:"page,omitempty"`
	Environments []string `json:"env,omitempty"` // as monsters': "forest", "underdark"
	// LevelMin and LevelMax are the party levels it's for; 0 if it doesn't
	// say.
	LevelMin  int            `json:"levelMin,omitempty"`
	LevelMax  int            `json:"levelMax,omitempty"`
	Dice      string         `json:"dice"` // "d100", "d12 + d8"
	Rows      []EncounterRow `json:"rows"`
	Footnotes []string       `json:"footnotes,omitempty"`
	// Unlinked are monsters' names the rows have as ordinary words ("on
	// guard"), in lower case, so editing doesn't link them (T91).
	Unlinked []string `json:"unlinked,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// EncounterRow is one result of an encounter table: the rolls it's for,
// and its text.
type EncounterRow struct {
	Min      int    `json:"min"`
	Max      int    `json:"max"` // Min for a single number; 100, not 00
	Text     string `json:"text"`
	Attitude string `json:"attitude,omitempty"` // the creatures' starting attitude, rolled: "{@dice 1d12}" (BAM)
}
