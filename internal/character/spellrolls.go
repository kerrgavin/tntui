package character

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/dice"
	"tntui/internal/entries"
)

var (
	// Cantrips say in their text what they roll at higher levels, which
	// their scaling dice have too.
	laterRe = regexp.MustCompile(`(?i)[^.]*\b(?:when you reach|at (?:5th|11th|17th) level)\b[^.]*\.?`)
	labelRe = regexp.MustCompile(`(?i)^(?:extra )?(?:([a-z]+) )?damage ?(.*)$`)
	// "{@scaledamage 8d6|3-9|1d6}": the dice it adds to, the levels, and
	// what each adds.
	scaledRe = regexp.MustCompile(`( to )?\{@scale(?:damage|dice) ([^|}]*)\|([^|}]*)\|([^|}]*)[^}]*\}`)
	diceTag  = regexp.MustCompile(`\{@(?:scale)?(?:damage|dice) `)
	eachRe   = regexp.MustCompile(`by \{@(?:damage|dice) ([^|}]*)[^}]*\} for (?:each|every) (?:spell )?slot level above (\d+)`)
)

// spellScale is what a higher slot adds to a spell's dice.
type spellScale struct {
	base   []string // the dice it's for, without what's added to them
	levels []int    // each level but the first adds once
	add    dice.Dice
	choice bool // it's for one of several, as the caster likes
	first  bool // it's for the first of them only
}

func spellScales(sp *body.Spell) []spellScale {
	var out []spellScale
	entries.Walk(sp.HigherLevel, func(n entries.Node) bool {
		t, ok := n.(entries.Text)
		if !ok {
			return true
		}
		text := string(t)
		choice := strings.Contains(text, "your choice")
		first := strings.Contains(text, "initial") && !strings.Contains(text, "both")
		for _, m := range scaledRe.FindAllStringSubmatch(text, -1) {
			add, err := dice.Parse(m[4])
			if err != nil || m[1] != "" { // "increases to" is the whole of it
				continue
			}
			s := spellScale{levels: scaleLevels(m[3]), add: add, choice: choice, first: first}
			for _, b := range strings.Split(m[2], ";") {
				if d, err := dice.Parse(b); err == nil {
					s.base = append(s.base, onlyDice(d))
				}
			}
			out = append(out, s)
		}
		for _, m := range eachRe.FindAllStringSubmatch(text, -1) {
			if add, err := dice.Parse(m[1]); err == nil {
				out = append(out, spellScale{levels: scaleLevels(m[2] + "-9"), add: add, choice: choice, first: first})
			}
		}
		return true
	})
	return out
}

// moreDice reports whether text has dice in it.
func moreDice(list entries.Nodes) (yes bool) {
	entries.Walk(list, func(n entries.Node) bool {
		if t, ok := n.(entries.Text); ok {
			yes = yes || diceTag.MatchString(string(t))
		}
		return !yes
	})
	return yes
}

// scaleLevels reads "3-9" or "2,4,6,8".
func scaleLevels(text string) []int {
	var out []int
	if a, b, ok := strings.Cut(text, "-"); ok {
		from, _ := strconv.Atoi(a)
		to, _ := strconv.Atoi(b)
		for l := from; l <= min(to, 9); l++ {
			out = append(out, l)
		}
		return out
	}
	for _, s := range strings.Split(text, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// onlyDice is dice without the numbers added to them, to know them by.
func onlyDice(d dice.Dice) string {
	d.Terms = slices.DeleteFunc(slices.Clone(d.Terms), func(t dice.Term) bool { return t.Faces == 0 })
	return d.String()
}

// SpellLevels are the levels at which a spell rolls differently: slots', or
// for a cantrip its caster's. There are none if it's always the same.
func SpellLevels(sp *body.Spell) []int {
	var out []int
	if sp.Level == 0 {
		for _, s := range sp.ScalingDice {
			for _, st := range s.Steps {
				out = append(out, st.Level)
			}
		}
		if len(out) > 0 {
			out = append(out, 1)
		}
	} else if len(spellScales(sp)) > 0 {
		for l := sp.Level; l <= 9; l++ {
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// SpellRolls lists what a spell rolls, read from its text: its attack, and
// its damage, healing and other dice. level is the slot's, or for a cantrip
// the caster's own.
func SpellRolls(sp *body.Spell, level int, c Creature) []Roll {
	r := &textRolls{c: c, seen: map[string]bool{}, spell: true, attack: len(sp.SpellAttack) > 0}
	if sp.Level == 0 {
		r.skip = laterRe
	}
	r.entry(sp.Name, sp.Entries)
	out := r.out
	if sp.Level == 0 {
		out = cantripRolls(sp, level, c, out)
	} else {
		scales := spellScales(sp)
		for _, s := range scales {
			s.apply(out, level)
		}
		if len(scales) == 0 && level > sp.Level && moreDice(sp.HigherLevel) {
			for i := range out {
				out[i].Note = strings.TrimSpace("at the spell's own level: see it for a higher slot's " + out[i].Note)
			}
		}
	}
	if r.attack {
		hit := Roll{Name: sp.Name + " to hit", Dice: plainD20(0), Does: RollHit, Note: "plus your spell attack bonus"}
		if c.Attack != nil {
			hit.Dice, hit.Note = plainD20(*c.Attack), ""
		}
		out = append([]Roll{hit}, out...)
	}
	return out
}

// apply adds what a slot of the level does to the rolls it's for.
func (s spellScale) apply(rolls []Roll, level int) {
	times := -1
	for _, l := range s.levels {
		if l <= level {
			times++
		}
	}
	if times < 1 {
		return
	}
	type at struct{ roll, part int } // part -1 for the roll's own dice
	get := func(a at) *dice.Dice {
		if a.part < 0 {
			return &rolls[a.roll].Dice
		}
		return &rolls[a.roll].More[a.part].Dice
	}
	var is, like, damage []at
	for i := range rolls {
		for p := -1; p < len(rolls[i].More); p++ {
			a := at{i, p}
			d := onlyDice(*get(a))
			if slices.Contains(s.base, d) {
				is = append(is, a)
			}
			if len(s.add.Terms) > 0 && len(get(a).Terms) > 0 && get(a).Terms[0].Faces == s.add.Terms[0].Faces {
				like = append(like, a)
			}
			if strings.HasSuffix(rolls[i].Name, " damage") {
				damage = append(damage, a)
			}
		}
	}
	if len(is) == 0 { // not the dice it says, or it doesn't say
		if is = like; len(is) == 0 {
			is = damage
		}
		is = is[:min(len(is), 1)]
	}
	if s.first {
		is = is[:min(len(is), 1)]
	}
	if s.choice && len(is) > 1 {
		if is[0].roll == is[1].roll {
			is = is[:1]
			rolls[is[0].roll].Note = "the slot's extra dice can be of either type"
		} else {
			for _, a := range is {
				rolls[a.roll].Note = strings.TrimSpace("with the slot's extra dice, which only one of them gets " + rolls[a.roll].Note)
			}
		}
	}
	for _, a := range is {
		more := dice.Dice{Terms: slices.Clone(s.add.Terms)}
		for i := range more.Terms {
			more.Terms[i].N *= times
		}
		*get(a) = get(a).With(more)
	}
}

// cantripRolls puts a cantrip's dice at the caster's level in its rolls.
func cantripRolls(sp *body.Spell, level int, c Creature, rolls []Roll) []Roll {
	for _, s := range sp.ScalingDice {
		now, first := "", ""
		for _, st := range s.Steps {
			if st.Level <= level {
				now = st.Dice
			}
			if st.Level == 1 {
				first = st.Dice
			}
		}
		x := Roll{Name: sp.Name + " damage"}
		if len(sp.SpellAttack) > 0 {
			x.Does = RollDamage
		}
		if m := labelRe.FindStringSubmatch(s.Label); m != nil {
			x.Type, x.Note = strings.ToLower(m[1]), m[2]
		}
		read := func(text string) (dice.Dice, bool) {
			n := 0
			if strings.Contains(text, "{{spellcasting_mod}}") {
				if c.Spell != nil {
					n = *c.Spell
				} else if x.Note = strings.TrimSpace("plus your spellcasting ability modifier " + x.Note); text == "{{spellcasting_mod}}" {
					return dice.Dice{}, false
				}
				text = strings.ReplaceAll(text, "{{spellcasting_mod}}", strconv.Itoa(max(n, -n)))
				if n < 0 {
					text = strings.TrimPrefix(strings.ReplaceAll(text, "+ ", "- "), "- ")
				}
			}
			d, err := dice.Parse(text)
			return d.Simple(), err == nil && (d.Rolls() || n > 0)
		}
		d, ok := read(now)
		if !ok {
			continue
		}
		if was, err := dice.Parse(first); err == nil {
			if i := slices.IndexFunc(rolls, func(o Roll) bool {
				return onlyDice(o.Dice) == onlyDice(was) && (o.Type == x.Type || x.Type == "")
			}); i >= 0 {
				var own int // a number the text adds
				for _, t := range rolls[i].Dice.Simple().Terms {
					if t.Faces == 0 && t.Minus {
						own -= t.N
					} else if t.Faces == 0 {
						own += t.N
					}
				}
				rolls[i].Dice = d.Plus(own).Simple()
				continue
			}
		}
		x.Dice = d
		rolls = append(rolls, x)
	}
	return rolls
}

// SpellRolls are a spell's cast by the character, with a slot of the level
// or 0 for none; a cantrip goes by the character's own. spent leaves out
// what's added to only one roll of a casting, once that's been rolled.
func (s *Sheet) SpellRolls(sp *body.Spell, slot int, spent bool) []Roll {
	var c Creature
	if ca := s.castingOf(sp); ca != nil {
		c.Attack, c.Spell = &ca.Hit, &s.Mods[ca.Ability]
	}
	c.PB, c.Mods = s.PB, &s.Mods
	level := max(slot, sp.Level)
	if sp.Level == 0 {
		level = s.Level
	}
	rolls := SpellRolls(sp, level, c)
	for i := range rolls {
		if rolls[i].Does == RollHit && c.Attack != nil {
			_, _, others := s.tired()
			rolls[i].Dice, rolls[i].Note = s.d20(*c.Attack, s.edge("attacks"), others), s.notesOn("attacks")
		}
	}
	for _, a := range s.spellScripts(sp, slot, rolls) {
		if !a.once || !spent {
			a.apply(sp, rolls)
		}
	}
	return rolls
}

// castingOf is the class a spell is cast with: the one with it on its list,
// or else the better at it, since which it's from isn't kept. nil if the
// character has no spellcasting.
func (s *Sheet) castingOf(sp *body.Spell) *Casting {
	var best *Casting
	listed := false
	for i := range s.Casting {
		ca := &s.Casting[i]
		if ca.Ability < 0 {
			continue
		}
		on := slices.ContainsFunc(sp.Classes, func(c body.SpellClass) bool { return strings.EqualFold(c.Name, ca.Class) })
		if best == nil || on && !listed || on == listed && ca.Hit > best.Hit {
			best, listed = ca, on
		}
	}
	return best
}
