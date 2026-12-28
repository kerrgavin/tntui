package character

import (
	"fmt"
	"slices"
	"strings"

	"tntui/internal/dice"
	"tntui/internal/effect"
	"tntui/internal/model"
)

// Roll is something a character can roll.
type Roll struct {
	Kind string // the heading it's under
	Name string // "Stealth", "Longsword to hit"
	Dice dice.Dice
	Type string // a damage roll's: "slashing"
	Note string // advantage it only sometimes has, and what exhaustion does
	Does int    // what it is, besides a number: RollHit and so on
	More []Part // the rest of a damage roll, of other types
	Need int    // what a recharge has to roll
	Once bool   // it has something added that's for one roll of a casting
}

// Part is some of a damage roll: "1d8", "acid".
type Part struct {
	Dice dice.Dice
	Type string
}

const (
	RollHit    = iota + 1 // the damage comes after it
	RollDamage            // twice the dice on a critical hit
	RollDeath             // counts as a death save
	RollInitiative
	RollRecharge // comes back at Need or more
)

var abilityNames = [6]string{"Strength", "Dexterity", "Constitution", "Intelligence", "Wisdom", "Charisma"}

// tired is what exhaustion does to d20 rolls: what to add, and
// disadvantage (-1) on checks, or on attacks and saves.
func (s *Sheet) tired() (add, checks, others int) {
	n := s.C.Play.Exhaustion
	switch {
	case s.Edition == model.EditionOne:
		return -2 * n, 0, 0
	case n >= 3:
		return 0, -1, -1
	case n >= 1:
		return 0, -1, 0
	}
	return 0, 0, 0
}

// d20 is a d20 roll with a bonus: with advantage, disadvantage, or if both
// or neither, plain.
func (s *Sheet) d20(bonus, edge, tired int) dice.Dice {
	add, _, _ := s.tired()
	d := dice.Dice{Terms: []dice.Term{{N: 1, Faces: 20}}}.Plus(bonus).Plus(add)
	d.Edge = max(min(edge+tired, 1), -1)
	return d
}

// notes are what to know about a roll known by any of names: the advantage
// that depends on something, and exhaustion.
func (s *Sheet) notesOn(names ...string) string {
	var out []string
	for _, x := range s.Edges {
		if x.Only == "" {
			continue
		}
		for _, on := range x.On {
			if containsFold(names, on) {
				word := "advantage "
				if x.Dis {
					word = "disadvantage "
				}
				out = append(out, word+x.Only)
				break
			}
		}
	}
	if n := s.C.Play.Exhaustion; n > 0 {
		add, checks, others := s.tired()
		switch check := slices.Contains(names, "checks"); {
		case add != 0:
			out = append(out, fmt.Sprintf("exhaustion %d", add))
		case check && checks < 0, !check && others < 0:
			out = append(out, "disadvantage from exhaustion")
		}
	}
	return strings.Join(out, "; ")
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// Rolls lists what the character can roll, with what the sheet knows
// counted in.
func (s *Sheet) Rolls() []Roll {
	var out []Roll
	_, checks, others := s.tired()
	if s.HP() == 0 && s.MaxHP > 0 && s.C.Play.DeathFailure < 3 && s.C.Play.DeathSuccess < 3 {
		names := []string{"death saves", "saves"}
		out = append(out, Roll{Kind: "Dying", Name: "Death save", Dice: s.d20(0, s.edge(names...), others), Note: s.notesOn(names...), Does: RollDeath})
	}
	for _, a := range s.Attacks {
		out = append(out, Roll{Kind: "Attacks", Name: a.Name + " to hit", Dice: s.d20(a.Hit, s.edge("attacks"), others), Note: s.notesOn("attacks"), Does: RollHit})
		if d, ok := dice.InText(a.Damage); ok {
			out = append(out, Roll{Kind: "Attacks", Name: a.Name + " damage", Dice: d, Type: damageWords(a.Damage), Does: RollDamage})
			if d, ok := twoHanded(a, d); ok {
				out = append(out, Roll{Kind: "Attacks", Name: a.Name + " damage, two hands", Dice: d, Type: damageWords(a.Damage), Does: RollDamage})
			}
		}
	}
	for _, c := range s.Casting {
		if c.Ability >= 0 {
			out = append(out, Roll{Kind: "Attacks", Name: c.Class + " spell attack", Dice: s.d20(c.Hit, s.edge("attacks"), others), Note: s.notesOn("attacks")})
		}
	}
	for i := range s.Saves {
		out = append(out, Roll{Kind: "Saves", Name: abilityNames[i] + " save", Dice: s.saveDice(i), Note: s.notesOn("saves", Abilities[i]+" saves")})
	}
	names := []string{"initiative", "checks", "dex checks"}
	out = append(out, Roll{Kind: "Checks", Name: "Initiative", Dice: s.d20(s.Initiative, s.edge(names...), checks), Note: s.notesOn(names...), Does: RollInitiative})
	for i, c := range s.Skills {
		names := []string{"checks", Abilities[Skills[i].Ability] + " checks", c.Name}
		out = append(out, Roll{Kind: "Checks", Name: c.Name, Dice: s.d20(c.Bonus, c.Edge, checks), Note: s.notesOn(names...)})
	}
	for i, m := range s.Mods {
		names := []string{"checks", Abilities[i] + " checks"}
		out = append(out, Roll{Kind: "Checks", Name: abilityNames[i] + " check", Dice: s.d20(m, s.edge(names...), checks), Note: s.notesOn(names...)})
	}
	for _, x := range s.Dice {
		if d, err := dice.Parse(x.Roll); err == nil {
			out = append(out, Roll{Kind: "Features", Name: x.Name, Dice: d})
		}
	}
	return out
}

func (s *Sheet) saveDice(ability int) dice.Dice {
	_, _, others := s.tired()
	return s.d20(s.Saves[ability].Bonus, s.Saves[ability].Edge, others)
}

// damageWords is a damage line without its numbers: "slashing".
func damageWords(text string) string {
	_, words, _ := strings.Cut(text, " ")
	return words
}

// twoHanded is the damage of a versatile weapon in both hands, whose dice
// are in its note, in place of the weapon's own.
func twoHanded(a Attack, d dice.Dice) (dice.Dice, bool) {
	_, note, ok := strings.Cut(strings.ToLower(a.Note), "versatile")
	m := diceRe.FindString(note)
	if !ok || m == "" || len(d.Terms) == 0 {
		return d, false
	}
	v, err := dice.Parse(m)
	if err != nil || v.Terms[0] == d.Terms[0] {
		return d, false
	}
	d.Terms = append([]dice.Term{v.Terms[0]}, d.Terms[1:]...)
	return d, true
}

// HitDiceRoll is what n hit dice roll, the biggest first, as a short rest
// spends them.
func (s *Sheet) HitDiceRoll(n int) dice.Dice {
	var d dice.Dice
	for _, i := range s.hitDiceOrder() {
		h := s.HitDice[i]
		if k := min(n, h.Max-h.Used); k > 0 {
			d.Terms = append(d.Terms, dice.Term{N: k, Faces: h.Faces})
			n -= k
		}
	}
	return d
}

// DeathSave counts a death save, by the total and what the d20 shows, and
// says what came of it.
func (s *Sheet) DeathSave(total, natural int) string {
	p := &s.C.Play
	switch {
	case natural == 20:
		s.Heal(1)
		return "back up with 1 hit point"
	case natural == 1:
		p.DeathFailure = min(p.DeathFailure+2, 3)
	case total >= 10:
		p.DeathSuccess = min(p.DeathSuccess+1, 3)
	default:
		p.DeathFailure = min(p.DeathFailure+1, 3)
	}
	switch {
	case p.DeathSuccess == 3:
		return "stable"
	case p.DeathFailure == 3:
		return "dead"
	case natural == 1:
		return fmt.Sprintf("two failures: %d of 3", p.DeathFailure)
	case total >= 10:
		return fmt.Sprintf("made: %d of 3", p.DeathSuccess)
	}
	return fmt.Sprintf("failed: %d of 3", p.DeathFailure)
}

// saveQuestion asks for a saving throw against a DC.
func (s *Sheet) saveQuestion(ability string, dc int) (Question, error) {
	for i, a := range effect.Abilities {
		if a == ability {
			d := s.saveDice(i)
			return Question{What: AskNumber, Text: fmt.Sprintf("%s save, DC %d", abilityNames[i], dc), Help: "the total", Dice: d.String()}, nil
		}
	}
	return Question{}, fmt.Errorf("no ability %q: want %s", ability, strings.Join(effect.Abilities, ", "))
}
