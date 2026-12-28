package character

import (
	"slices"
	"strings"

	"tntui/internal/dice"
	"tntui/internal/model"
)

// What conditions do to the d20 rolls of whoever has them. Rolls are known
// by the same names as an Edge's: "attacks", "checks", "saves", "dex saves",
// "initiative".

// conditionRule is one thing a condition does.
type conditionRule struct {
	on   []string
	edge int    // advantage or disadvantage, always
	only string // or what to know, when it depends on something
	fail bool   // or it fails, without a roll
	in   string // "2014" or "2024" if just those rules say so
}

var conditionRules = map[string][]conditionRule{
	"blinded":       {{on: []string{"attacks"}, edge: -1}, {on: []string{"checks"}, only: "fails if it needs sight"}},
	"charmed":       {{on: []string{"attacks"}, only: "not against the charmer"}},
	"deafened":      {{on: []string{"checks"}, only: "fails if it needs hearing"}},
	"frightened":    {{on: []string{"attacks", "checks"}, only: "disadvantage while the source of fear is in sight"}},
	"grappled":      {{on: []string{"attacks"}, only: "disadvantage against all but the grappler", in: "2024"}},
	"incapacitated": {{on: []string{"attacks"}, only: "can't act"}, {on: []string{"initiative"}, edge: -1, in: "2024"}},
	"invisible":     {{on: []string{"attacks"}, edge: 1}, {on: []string{"initiative"}, edge: 1, in: "2024"}},
	"paralyzed":     {{on: []string{"str saves", "dex saves"}, fail: true}},
	"petrified":     {{on: []string{"str saves", "dex saves"}, fail: true}},
	"poisoned":      {{on: []string{"attacks", "checks"}, edge: -1}},
	"prone":         {{on: []string{"attacks"}, edge: -1}},
	"restrained":    {{on: []string{"attacks", "dex saves"}, edge: -1}},
	"stunned":       {{on: []string{"str saves", "dex saves"}, fail: true}},
	"surprised":     {{on: []string{"initiative"}, edge: -1, in: "2024"}},
	"unconscious":   {{on: []string{"str saves", "dex saves"}, fail: true}},
}

// conditionHas are the conditions that come with another.
var conditionHas = map[string][]string{
	"paralyzed": {"incapacitated"}, "petrified": {"incapacitated"}, "stunned": {"incapacitated"}, "unconscious": {"incapacitated", "prone"},
}

// hindrance is what conditions come to for one roll.
type hindrance struct {
	up, down, fails []string // the conditions that do it
	notes           []string
}

// hindered works out what the conditions do to a roll known by names.
func hindered(conditions []string, edition model.Edition, names ...string) hindrance {
	var h hindrance
	rules := "2014"
	if edition == model.EditionOne {
		rules = "2024"
	}
	add := func(list *[]string, s string) {
		if !slices.Contains(*list, s) {
			*list = append(*list, s)
		}
	}
	for _, r := range conditions {
		name := RefName(r)
		key := strings.ToLower(name)
		for _, k := range append([]string{key}, conditionHas[key]...) {
			for _, x := range conditionRules[k] {
				if x.in != "" && x.in != rules || !slices.ContainsFunc(x.on, func(on string) bool { return containsFold(names, on) }) {
					continue
				}
				switch {
				case x.fail:
					add(&h.fails, name)
				case x.edge > 0:
					add(&h.up, name)
				case x.edge < 0:
					add(&h.down, name)
				default:
					add(&h.notes, name+": "+x.only)
				}
			}
		}
	}
	return h
}

// note says what they do.
func (h hindrance) note() string {
	var out []string
	if len(h.down) > 0 {
		out = append(out, "disadvantage: "+strings.Join(h.down, ", "))
	}
	if len(h.up) > 0 {
		out = append(out, "advantage: "+strings.Join(h.up, ", "))
	}
	return strings.Join(append(out, h.notes...), "; ")
}

// edgeOf is 1 for advantage, -1 for disadvantage and 0 for neither or both,
// however many there are of each.
func edgeOf(edges ...int) int {
	up, down := 0, 0
	for _, e := range edges {
		if e > 0 {
			up = 1
		} else if e < 0 {
			down = 1
		}
	}
	return up - down
}

// conditions are the character's, with being unconscious at 0 hit points.
func (s *Sheet) conditions() []string {
	list := s.C.Play.Conditions
	if s.MaxHP > 0 && s.HP() == 0 && !slices.ContainsFunc(list, func(r string) bool { return strings.EqualFold(RefName(r), "Unconscious") }) {
		return append(slices.Clone(list), "Unconscious")
	}
	return list
}

// CantConcentrate is what keeps the character from concentrating; "" if
// nothing does.
func (s *Sheet) CantConcentrate() string {
	if s.MaxHP > 0 && s.HP() == 0 {
		return "0 hit points"
	}
	for _, r := range s.C.Play.Conditions {
		name := RefName(r)
		if key := strings.ToLower(name); key == "incapacitated" || slices.Contains(conditionHas[key], "incapacitated") {
			return name
		}
	}
	return ""
}

// ConcentrationSave is the saving throw to keep a spell up after taking
// damage, and its DC.
func (s *Sheet) ConcentrationSave(damage int) (save Roll, dc int) {
	if dc = max(10, damage/2); s.Edition == model.EditionOne {
		dc = min(dc, 30)
	}
	return s.d20(Roll{Kind: "Saves", Name: "Constitution save"}, s.Saves[Con].Bonus, "saves", "con saves", "concentration"), dc
}

// d20 fills in a roll of the character's, known by names: its bonus, and
// what advantage, exhaustion and conditions do to it.
func (s *Sheet) d20(x Roll, bonus int, names ...string) Roll {
	add, checks, others := s.tired()
	if !slices.Contains(names, "checks") {
		checks = others
	}
	up, down := s.sides(names...)
	h := hindered(s.conditions(), s.Edition, names...)
	x.Dice = dice.Dice{Terms: []dice.Term{{N: 1, Faces: 20}}}.Plus(bonus).Plus(add)
	x.Dice.Edge = edgeOf(up, -down, checks, len(h.up), -len(h.down))
	x.Fails = strings.Join(h.fails, ", ")
	x.Note = joinNotes(h.note(), s.notesOn(names...))
	return x
}

func joinNotes(notes ...string) string {
	return strings.Join(slices.DeleteFunc(notes, func(n string) bool { return n == "" }), "; ")
}

// hinder does to a creature's rolls what its conditions do.
func hinder(rolls []Roll, conditions []string, edition model.Edition) {
	for i := range rolls {
		x := &rolls[i]
		var names []string
		switch {
		case x.Does == RollHit:
			names = []string{"attacks"}
		case x.Kind == "Saves":
			for a, name := range abilityNames {
				if x.Name == name+" save" {
					names = []string{"saves", Abilities[a] + " saves"}
				}
			}
		case x.Kind == "Checks":
			if names = []string{"checks", x.Name}; x.Name == "Initiative" {
				names = append(names, "dex checks")
			}
		default:
			continue
		}
		h := hindered(conditions, edition, names...)
		x.Dice.Edge = edgeOf(x.Dice.Edge, len(h.up), -len(h.down))
		x.Fails = strings.Join(h.fails, ", ")
		x.Note = joinNotes(h.note(), x.Note)
	}
}
