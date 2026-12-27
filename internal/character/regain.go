package character

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
)

// Regain is a way to get back slots or uses.
type Regain struct {
	Name string
	Pool int // what it gives, in Uses; -1 for slots and exhaustion
	Own  int // the limited use it takes, in Uses, or -1
	auto bool
	r    *effect.Regain
	// amount is how many, below 0 for all; level the highest slot.
	amount, level int
	paid          int // the limited use it costs, in Uses, or -1
	cost          int
}

// Slots reports whether it gives spell slots, which the player picks.
func (r Regain) Slots() bool { return r.r.What == effect.SpellSlots || r.r.What == effect.SpellLevels }

// Automatic is whether it happens by itself, with a rest.
func (r Regain) Automatic() bool { return r.auto }

// Again is whether it's for using the feature itself once more.
func (r Regain) Again() bool { return strings.EqualFold(r.r.What, r.Name) }

// regains lists what gives back slots and uses the character has.
func (s *Sheet) regains() {
	for _, e := range s.effects {
		x := e.Regain
		if x == nil || !s.applies(e) || slices.ContainsFunc(s.Regains, func(r Regain) bool { return strings.EqualFold(r.Name, x.Name) }) {
			continue
		}
		env := s.env(e.source)
		r := Regain{Name: x.Name, Pool: -1, Own: s.pool(x.Name), auto: x.When == effect.ResetShort, r: x, amount: -1, level: 9, paid: -1, cost: 1}
		if x.Amount != "" && x.Amount != effect.SlotLevel {
			r.amount = max(x.Amount.At(env), 0)
		}
		if x.Level != "" {
			r.level = clamp(x.Level.At(env), 0, 9)
		}
		if x.Cost != "" {
			r.cost = max(x.Cost.At(env), 1)
		}
		if !slices.Contains(effect.Regains, x.What) {
			if r.Pool = s.pool(x.What); r.Pool < 0 {
				continue
			}
			if r.Pool == r.Own {
				r.Own = -1
			}
		}
		if x.For != "" && x.For != effect.SpellSlot && x.For != effect.PactSlot {
			if r.paid = s.pool(x.For); r.paid < 0 {
				continue
			}
		}
		if (x.What == effect.PactSlots || x.For == effect.PactSlot) && s.Pact == 0 || x.For == effect.SpellSlot && s.Pact == 0 && s.Slots[0] == 0 ||
			r.Slots() && s.Slots[0] == 0 && !x.New {
			continue
		}
		s.Regains = append(s.Regains, r)
	}
}

// Price says what it takes, and when: "−5 Sorcery Points".
func (s *Sheet) Price(i int) string {
	r := s.Regains[i]
	var out []string
	switch {
	case r.r.For == effect.PactSlot:
		out = append(out, "−pact slot")
	case r.r.For == effect.SpellSlot && r.cost > 1:
		out = append(out, fmt.Sprintf("−slot, level %d+", r.cost))
	case r.r.For == effect.SpellSlot:
		out = append(out, "−slot")
	case len(r.r.Costs) > 0:
		out = append(out, "−"+s.Uses[r.paid].Name)
	case r.paid >= 0:
		out = append(out, fmt.Sprintf("−%d %s", r.cost, s.Uses[r.paid].Name))
	}
	if r.r.When == effect.Initiative {
		out = append(out, "on initiative")
	}
	return strings.Join(out, ", ")
}

func (s *Sheet) left(pool int) int { return s.Uses[pool].Max - s.Uses[pool].Used }

// slotsLeft counts the unspent slots of a level, pact slots included.
func (s *Sheet) slotsLeft(level int) int {
	n := s.Slots[level-1] - s.C.Play.Slots[level]
	if s.Pact > 0 && s.PactLvl == level {
		n += s.Pact - s.C.Play.PactSlots
	}
	return n
}

// useAnySlot spends a slot of a level: a pact slot if there's no other.
func (s *Sheet) useAnySlot(level int) {
	if s.Slots[level-1]-s.C.Play.Slots[level] > 0 {
		s.UseSlot(level, 1)
	} else {
		s.UsePact(1)
	}
}

// askSlot asks which slot to spend, of level from or higher.
func (s *Sheet) askSlot(from int) (question, guess string, err error) {
	var have []string
	for lv := max(from, 1); lv <= 9; lv++ {
		if s.slotsLeft(lv) > 0 {
			have = append(have, strconv.Itoa(lv))
		}
	}
	switch len(have) {
	case 0:
		return "", "", errors.New("no spell slot left for it")
	case 1:
		return "", have[0], nil
	}
	return "Spend a slot of which level? (" + strings.Join(have, ", ") + ")", have[0], nil
}

// RegainAsk is what the player has to say first: which slots, with a guess.
// The question is empty if there's nothing to ask, and err says why it
// can't be done now.
func (s *Sheet) RegainAsk(i int) (question, guess string, err error) {
	r := s.Regains[i]
	if r.Own >= 0 && s.left(r.Own) < 1 {
		return "", "", errors.New(r.Name + " is used up")
	}
	if r.paid >= 0 && len(r.r.Costs) == 0 && s.left(r.paid) < r.cost {
		return "", "", errors.New("not enough left: " + s.Uses[r.paid].Name)
	}
	if !r.Slots() && s.back(r) == 0 {
		return "", "", errors.New("nothing to get back")
	}
	switch {
	case r.r.For == effect.PactSlot && s.C.Play.PactSlots >= s.Pact:
		return "", "", errors.New("no pact slot left")
	case r.r.For == effect.SpellSlot:
		return s.askSlot(r.cost)
	case !r.Slots():
		return "", "", nil
	}
	pick := s.guess(r)
	if len(pick) == 0 {
		if len(r.r.Costs) > 0 {
			return "", "", errors.New("not enough left: " + s.Uses[r.paid].Name)
		}
		return "", "", errors.New("no spell slot to get back")
	}
	var words []string
	for _, lv := range pick {
		words = append(words, strconv.Itoa(lv))
	}
	guess = strings.Join(words, " ")
	switch {
	case r.level == 1 && r.amount == 1:
		return "", guess, nil
	case len(r.r.Costs) > 0:
		var costs []string
		for lv := 1; lv <= min(r.level, len(r.r.Costs)); lv++ {
			costs = append(costs, fmt.Sprintf("%d for %d", lv, r.r.Costs[lv-1]))
		}
		return "Make a slot of which level? (" + strings.Join(costs, ", ") + ")", guess, nil
	case r.r.What == effect.SpellLevels:
		return fmt.Sprintf("Slots to get back: levels adding up to %d, none above %d", r.amount, r.level), guess, nil
	}
	return fmt.Sprintf("Slots to get back: %d, none above level %d", r.amount, r.level), guess, nil
}

// back is how many uses, pact slots or levels of exhaustion it would give.
func (s *Sheet) back(r Regain) int {
	used, left := 0, 0
	switch {
	case r.Pool >= 0:
		used, left = s.Uses[r.Pool].Used, s.left(r.Pool)
	case r.r.What == effect.PactSlots:
		used, left = s.C.Play.PactSlots, s.Pact-s.C.Play.PactSlots
	case r.r.What == effect.Exhaustion:
		used = s.C.Play.Exhaustion
	}
	switch {
	case r.amount < 0:
		return used
	case r.r.Upto:
		return clamp(r.amount-left, 0, used)
	}
	return min(r.amount, used)
}

// guess picks the best slots: the highest first.
func (s *Sheet) guess(r Regain) []int {
	var pick []int
	for lv := r.level; lv >= 1; lv-- {
		for s.checkSlots(r, append(slices.Clone(pick), lv)) == nil {
			pick = append(pick, lv)
		}
	}
	return pick
}

// checkSlots says what's wrong with getting back slots of these levels.
func (s *Sheet) checkSlots(r Regain, levels []int) error {
	sum, each := 0, map[int]int{}
	for _, lv := range levels {
		if lv < 1 || lv > r.level {
			return fmt.Errorf("a slot of level 1 to %d", r.level)
		}
		sum += lv
		each[lv]++
		if !r.r.New && each[lv] > s.C.Play.Slots[lv] {
			return fmt.Errorf("not that many level %d slots are used up", lv)
		}
	}
	n := len(levels)
	if r.r.What == effect.SpellLevels {
		n = sum
	}
	switch {
	case n == 0:
		return errors.New("which levels?")
	case r.amount >= 0 && n > r.amount:
		return fmt.Errorf("that's more than %d", r.amount)
	case len(r.r.Costs) > 0 && (levels[0] > len(r.r.Costs) || r.r.Costs[levels[0]-1] > s.left(r.paid)):
		return errors.New("not enough left: " + s.Uses[r.paid].Name)
	}
	return nil
}

// Regain gives it back, for what it costs. levels answers RegainAsk.
func (s *Sheet) Regain(i int, levels string) error {
	if _, _, err := s.RegainAsk(i); err != nil {
		return err
	}
	r, p := s.Regains[i], &s.C.Play
	var picked []int
	for _, w := range strings.FieldsFunc(levels, func(c rune) bool { return c == ' ' || c == ',' || c == '+' }) {
		n, err := strconv.Atoi(w)
		if err != nil {
			return fmt.Errorf("levels, such as 2 1: not %q", w)
		}
		picked = append(picked, n)
	}
	n, cost := s.back(r), r.cost
	switch {
	case r.Slots():
		if err := s.checkSlots(r, picked); err != nil {
			return err
		}
		if len(r.r.Costs) > 0 {
			cost = r.r.Costs[picked[0]-1]
		}
	case r.r.For == effect.SpellSlot:
		if len(picked) != 1 || picked[0] < r.cost || picked[0] > 9 || s.slotsLeft(picked[0]) < 1 {
			return fmt.Errorf("one level of slot you have left, from %d", r.cost)
		}
		s.useAnySlot(picked[0])
		if r.r.Amount == effect.SlotLevel {
			n = min(picked[0], n)
		}
	case r.r.For == effect.PactSlot:
		s.UsePact(1)
	}
	if r.paid >= 0 {
		s.UseFeature(r.paid, cost)
	}
	if r.Own >= 0 {
		s.UseFeature(r.Own, 1)
	}
	switch {
	case r.Slots():
		for _, lv := range picked {
			if p.Slots == nil {
				p.Slots = map[int]int{}
			}
			if p.Slots[lv]--; p.Slots[lv] == 0 {
				delete(p.Slots, lv)
			}
		}
	case r.Pool >= 0:
		s.UseFeature(r.Pool, -n)
	case r.r.What == effect.PactSlots:
		s.UsePact(-n)
	default:
		p.Exhaustion = max(p.Exhaustion-n, 0)
	}
	return nil
}
