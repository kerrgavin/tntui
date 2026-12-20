package body

import (
	"tntui/internal/entries"
	"tntui/internal/model"
)

// MonsterTemplate is a template that modifies an existing stat block
// (T60), e.g. the 2014 Shadow Dragon Template.
type MonsterTemplate struct {
	Name    string        `json:"name"`
	Source  string        `json:"source"`
	Page    int           `json:"page,omitempty"`
	Entries entries.Nodes `json:"entries"`
	// Examples are the book's sample creatures made with it; Related are
	// later stand-alone stat blocks of the same creature.
	Examples []model.Ref `json:"examples,omitempty"`
	Related  []model.Ref `json:"related,omitempty"`

	Tags []string `json:"tags,omitempty"` // the user's own labels, for filters: "curse" (T74)
}
