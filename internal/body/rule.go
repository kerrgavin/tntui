package body

import "tntui/internal/entries"

// Rule is a variant rule, action, sense or skill (the row's kind says
// which).
type Rule struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Subtitle is the italic line under the name: "Optional Rule" for a
	// variant rule, the time for an action ("1 action", "Bonus Action"),
	// "Ability: Dexterity" for a skill. It may hold tags.
	Subtitle string        `json:"subtitle,omitempty"`
	Entries  entries.Nodes `json:"entries,omitempty"`
	// SeeAlso are related actions as {@action …} tags.
	SeeAlso []string `json:"seeAlso,omitempty"`

	// For filters (T63): a variant rule's type code ("O" optional, …), an
	// action's time units and whether it comes from a variant rule, a
	// skill's ability.
	RuleType    string   `json:"ruleType,omitempty"`
	TimeUnits   []string `json:"timeUnits,omitempty"`
	FromVariant bool     `json:"fromVariant,omitempty"`
	Ability     string   `json:"ability,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
