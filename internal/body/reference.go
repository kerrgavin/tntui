package body

import "tntui/internal/entries"

// Reference is a DM screen section (T53): one or more parts taken from
// the books, each with where it came from.
type Reference struct {
	Name  string          `json:"name"`
	Group string          `json:"group,omitempty"` // "Combat", …
	Order int             `json:"order"`           // 1-based position on the screen
	Parts []ReferencePart `json:"parts"`
}

// ReferencePart is one book section, table or glossary entry.
type ReferencePart struct {
	Source  string        `json:"source"`
	Page    int           `json:"page,omitempty"`
	Path    []string      `json:"path,omitempty"` // headings above it, outermost first
	Entries entries.Nodes `json:"entries"`
}
