package body

import "tntui/internal/entries"

// Lore is an entity's lore ("fluff", T51): 5etools' ecology, history and
// culture text, kept apart from the rules card. Pictures aren't kept, only
// counted, so the app can say how many it leaves out.
type Lore struct {
	Entries entries.Nodes `json:"entries,omitempty"`
	Images  int           `json:"images,omitempty"`
}
