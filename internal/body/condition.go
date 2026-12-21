package body

import "tntui/internal/entries"

// Condition is a condition, disease or status (the row's kind says which).
type Condition struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Page   int    `json:"page,omitempty"`
	// Type is a disease's type ("Magical Contagion"), if any.
	Type    string        `json:"type,omitempty"`
	Entries entries.Nodes `json:"entries,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
