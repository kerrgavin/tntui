package body

import "tntui/internal/entries"

// Spell is a spell's body. Fields follow the 5etools spell schema, reduced
// to what the spell card and filters need.
type Spell struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`

	Level  int    `json:"level"`            // 0 for cantrips
	School string `json:"school"`           // 5etools code: A C D E I N T V (or a homebrew code)
	Ritual bool   `json:"ritual,omitempty"` // meta.ritual

	Time       []CastTime    `json:"time"`
	Range      SpellRange    `json:"range"`
	Components Components    `json:"components"`
	Duration   []SpellPeriod `json:"duration"`

	Entries     entries.Nodes `json:"entries,omitempty"`
	HigherLevel entries.Nodes `json:"higherLevel,omitempty"`
	// ScalingDice are cantrip damage steps by character level.
	ScalingDice []ScalingDice `json:"scalingDice,omitempty"`

	DamageInflict    []string `json:"damageInflict,omitempty"`
	ConditionInflict []string `json:"conditionInflict,omitempty"`
	SavingThrow      []string `json:"savingThrow,omitempty"`
	SpellAttack      []string `json:"spellAttack,omitempty"` // M (melee), R (ranged)
	AbilityCheck     []string `json:"abilityCheck,omitempty"`

	// Classes and Subclasses that have the spell on their list, from
	// generated/gendata-spell-source-lookup.json.
	Classes    []SpellClass    `json:"classes,omitempty"`
	Subclasses []SpellSubclass `json:"subclasses,omitempty"`

	Aliases []string `json:"aliases,omitempty"` // other names search finds it by (T63)

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}

// CastTime is one casting time: "1 action", "1 reaction, which you take
// when …".
type CastTime struct {
	Number    int    `json:"number"`
	Unit      string `json:"unit"` // action, bonus, reaction, minute, hour
	Condition string `json:"condition,omitempty"`
	Note      string `json:"note,omitempty"`
}

// SpellRange is a spell's range. Type is "point" (a distance), an area
// shape centred on the caster (cone, emanation, line, radius, sphere,
// cube, hemisphere) or "special".
type SpellRange struct {
	Type     string `json:"type"`
	Distance string `json:"distance,omitempty"` // feet, miles, self, touch, sight, unlimited
	Amount   int    `json:"amount,omitempty"`
}

// Components are a spell's V/S/M (and R, royalty) components.
type Components struct {
	V bool `json:"v,omitempty"`
	S bool `json:"s,omitempty"`
	R bool `json:"r,omitempty"`
	// M is the material description; MCost its cost in copper pieces, and
	// MConsume "true" or "optional" when the spell uses it up.
	M        string `json:"m,omitempty"`
	HasM     bool   `json:"hasM,omitempty"` // m: true with no description
	MCost    int    `json:"mCost,omitempty"`
	MConsume string `json:"mConsume,omitempty"`
}

// SpellPeriod is one duration: instant, timed (Amount Unit, possibly "up
// to" and concentration), permanent (until dispelled/triggered) or special.
type SpellPeriod struct {
	Type          string   `json:"type"`
	Amount        int      `json:"amount,omitempty"`
	Unit          string   `json:"unit,omitempty"` // round, minute, hour, day
	UpTo          bool     `json:"upTo,omitempty"`
	Concentration bool     `json:"concentration,omitempty"`
	Ends          []string `json:"ends,omitempty"` // dispel, trigger
}

// ScalingDice is a cantrip's damage by character level.
type ScalingDice struct {
	Label string        `json:"label"`
	Steps []DiceAtLevel `json:"steps"`
}

// DiceAtLevel is one step of ScalingDice.
type DiceAtLevel struct {
	Level int    `json:"level"`
	Dice  string `json:"dice"`
}

// SpellClass is a class whose list has the spell. Variant marks optional
// expanded lists (5etools "classVariant"), with the sources that add them.
type SpellClass struct {
	Name      string   `json:"name"`
	Source    string   `json:"source"`
	Variant   bool     `json:"variant,omitempty"`
	DefinedIn []string `json:"definedIn,omitempty"`
}

// SpellSubclass is a subclass that always has the spell prepared or on its
// list.
type SpellSubclass struct {
	Class         string   `json:"class"`
	ClassSource   string   `json:"classSource"`
	Name          string   `json:"name"`      // full name, "College of Lore"
	ShortName     string   `json:"shortName"` // "Lore"
	Source        string   `json:"source"`
	SubSubclasses []string `json:"subSubclasses,omitempty"`
}
