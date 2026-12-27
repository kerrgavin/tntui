package body

import (
	"tntui/internal/effect"
	"tntui/internal/entries"
)

// Item is the body of an item, a base (mundane) item or an item group.
//
// 5etools assembles an item card at load time (Renderer.item.enhanceItem).
// It looks up item types, properties and masteries, applies their text
// templates and merges their entries into the item's. The adapter does
// the same at build time, for the item's own edition (classic layout for
// 2014 items, "one" for 2024). So the display fields below are markup,
// ready to render, and the renderer needs no lookup tables.
type Item struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`

	// Display text (5etools markup), in the edition's casing.
	TypeLine string `json:"typeLine,omitempty"` // "Weapon ({@item Longsword|XPHB}), Rare (Requires Attunement)"
	SubType  string `json:"subType,omitempty"`  // "Martial Weapon"
	Tier     string `json:"tier,omitempty"`     // "Major Tier"
	Value    string `json:"value,omitempty"`    // "15 GP"
	Weight   string `json:"weight,omitempty"`   // "3 lb."
	Damage   string `json:"damage,omitempty"`   // "{@damage 1d8} Slashing", "AC 14 + Dex (max 2)"
	// Properties is the property list: "{@itemProperty V|XPHB|Versatile} ({@damage 1d10})".
	Properties string `json:"properties,omitempty"`
	// Mastery is "{@itemMastery Sap|XPHB}" (no "Mastery:" prefix).
	Mastery string `json:"mastery,omitempty"`

	// Entries are the item's own entries followed by the merged type,
	// property, armor, focus, mastery and group-member entries.
	Entries           entries.Nodes `json:"entries,omitempty"`
	AdditionalEntries entries.Nodes `json:"additionalEntries,omitempty"`
	LootTables        []string      `json:"lootTables,omitempty"` // "Found On"

	// Group lists an item group's members as {@item} targets ("Name|Source").
	Group []string `json:"group,omitempty"`

	// Raw values, for filters and sorting.
	Rarity     string   `json:"rarity,omitempty"`     // "rare", "none", "unknown (magic)", …
	Attunement string   `json:"attunement,omitempty"` // "", "required", "optional" or "by …" text
	Types      []string `json:"types,omitempty"`      // lower-case type words: "melee weapon", "wondrous item"
	ValueCP    *float64 `json:"valueCp,omitempty"`    // value in copper pieces
	WeightLb   float64  `json:"weightLb,omitempty"`
	DamageType string   `json:"damageType,omitempty"` // a weapon's damage type: "slashing"
	Sentient   bool     `json:"sentient,omitempty"`
	Cursed     bool     `json:"cursed,omitempty"`

	Aliases []string `json:"aliases,omitempty"` // other names search finds it by (T63)

	// What an item made in the app is built from (T72), as "Name|Source":
	// the base item whose stats it has ("Longsword|XPHB") and the generic
	// variant whose rarity and text it has ("+1 Weapon|XDMG"). The editor
	// copies them into the fields above; nothing else reads them.
	BaseItem string `json:"baseItem,omitempty"`
	Variant  string `json:"variant,omitempty"`

	// Effects are what it does to a character sheet. None at all (null)
	// means they're read from the text; an empty list, that there are none.
	Effects []effect.Effect `json:"effects,omitzero"`
	// Script is Lua that says what it does, in place of Effects.
	Script string   `json:"script,omitempty"`
	Tags   []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// ItemProperty is a weapon property ("Versatile") or other item property.
type ItemProperty struct {
	Name    string        `json:"name"`
	Source  string        `json:"source"`
	Page    int           `json:"page,omitempty"`
	Abbrev  string        `json:"abbrev"`
	Entries entries.Nodes `json:"entries,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// ItemMastery is a 2024 weapon mastery property ("Sap").
type ItemMastery struct {
	Name    string        `json:"name"`
	Source  string        `json:"source"`
	Page    int           `json:"page,omitempty"`
	Entries entries.Nodes `json:"entries,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
