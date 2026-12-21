package body

import "strconv"

// LootTable is a treasure table (T93): a hoard, individual treasure, a
// magic item table, gems, art objects or trinkets. The DM rolls; the app
// finds the row (PLAN D26, D28). A row's items are the items its text
// links to, so they aren't stored twice.
type LootTable struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Group sorts the list: one of LootGroups.
	Group string `json:"group,omitempty"`
	// CRMin and CRMax are the challenge ratings it's for (hoards and
	// individual treasure); CRMax 0 means it doesn't say, and 30 is "and
	// up": "Challenge 17+".
	CRMin int `json:"crMin,omitempty"`
	CRMax int `json:"crMax,omitempty"`
	// LevelMin and LevelMax are the character levels it's for; 0 if it
	// doesn't say.
	LevelMin int `json:"levelMin,omitempty"`
	LevelMax int `json:"levelMax,omitempty"`
	// Always is what comes with every roll, a line each: a hoard's coins,
	// "6d6 × 100 cp, 3d6 × 100 sp", or "1d3 magic items". A table can be
	// just these, with no rows (2024's individual treasure).
	Always    []string  `json:"always,omitempty"`
	Dice      string    `json:"dice,omitempty"` // "d100", "d12"; "" when there are no rows
	Rows      []LootRow `json:"rows,omitempty"`
	Footnotes []string  `json:"footnotes,omitempty"`
	// Unlinked are items' names the table has as ordinary words, in lower
	// case, so editing doesn't link them (T97).
	Unlinked []string `json:"unlinked,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// LootRow is one result of a loot table: the rolls it's for, and its text.
type LootRow struct {
	Min  int    `json:"min"`
	Max  int    `json:"max"` // Min for a single number; 100, not 00
	Text string `json:"text"`
}

// LootGroups are a loot table's groups, in the order lists show them.
var LootGroups = []string{"hoard", "individual", "magic items", "gems", "art objects", "trinkets", "other"}

// Challenge is the table's challenge range as the books print it:
// "0–4", "17+"; "" when it doesn't say.
func (t *LootTable) Challenge() string {
	switch {
	case t.CRMax == 0 && t.CRMin == 0:
		return ""
	case t.CRMax >= 30:
		return strconv.Itoa(t.CRMin) + "+"
	case t.CRMax <= t.CRMin:
		return strconv.Itoa(t.CRMin)
	}
	return strconv.Itoa(t.CRMin) + "–" + strconv.Itoa(t.CRMax)
}

// TreasureThemes are the 2024 DMG's magic item themes, which 2024
// monsters list as their treasure (T96).
var TreasureThemes = []string{"arcana", "armaments", "implements", "relics"}

// ChallengeBand is the band of the treasure tables for a challenge rating:
// "0–4", "5–10", "11–16" or "17+".
func ChallengeBand(cr float64) string {
	switch {
	case cr <= 4:
		return "0–4"
	case cr <= 10:
		return "5–10"
	case cr <= 16:
		return "11–16"
	}
	return "17+"
}
