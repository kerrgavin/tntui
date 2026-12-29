package effect

import "slices"

// Regain gives back what was used up: spell slots, or uses of something. It
// takes a use of its own Name, if there's a Use called that, and what For
// says.
type Regain struct {
	Name   string `json:"name"`
	What   string `json:"what"`             // see Regains, or a Use's name
	Amount Amount `json:"amount,omitempty"` // empty for all
	// Upto makes Amount how many there are afterwards, not how many more.
	Upto bool `json:"upto,omitempty"`
	// Level is the highest spell slot it gives, and New that it gives one
	// beyond those used up, until a long rest.
	Level Amount `json:"level,omitempty"`
	New   bool   `json:"new,omitempty"`
	// For is what it takes: SpellSlot, PactSlot or a Use's name. Cost is how
	// many, or the lowest level of slot; Costs is by the level of the slot
	// it gives.
	For   string `json:"for,omitempty"`
	Cost  Amount `json:"cost,omitempty"`
	Costs []int  `json:"costs,omitempty"`
	// When is ShortRest for what happens by itself, or Initiative.
	When string `json:"when,omitempty"`
}

// What a Regain can give besides uses, and take.
const (
	SpellSlots  = "spell slots"  // so many
	SpellLevels = "spell levels" // whose levels add up to so many
	PactSlots   = "pact slots"
	Exhaustion  = "exhaustion"
	SpellSlot   = "spell slot"
	PactSlot    = "pact slot"
	HitDie      = "hit die"
	Initiative  = "initiative"
	// SlotLevel is the Amount that's the level of the slot spent.
	SlotLevel Amount = "slot level"
)

// Regains are what a Regain can give besides uses.
var Regains = []string{SpellSlots, SpellLevels, PactSlots, Exhaustion}

func (r *Regain) check(add func(path, format string, args ...any)) {
	if r.Name == "" {
		add("regain.name", "required")
	}
	if r.What == "" {
		add("regain.what", "required")
	}
	if r.Amount == SlotLevel {
		if r.For != SpellSlot {
			add("regain.amount", "%q needs for: %s", SlotLevel, SpellSlot)
		}
	} else if err := r.Amount.Check(); err != nil {
		add("regain.amount", "%v", err)
	}
	for _, x := range []struct {
		path string
		a    Amount
	}{{"regain.level", r.Level}, {"regain.cost", r.Cost}} {
		if err := x.a.Check(); err != nil {
			add(x.path, "%v", err)
		}
	}
	if r.When != "" && !slices.Contains([]string{ResetShort, Initiative}, r.When) {
		add("regain.when", "must be %q or %q", ResetShort, Initiative)
	}
	if r.For == "" && (r.Cost != "" || len(r.Costs) > 0) {
		add("regain.for", "required with a cost")
	}
}
