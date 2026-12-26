package character

import (
	"slices"

	"tntui/internal/model"
)

// Hurt takes n damage, from temporary hit points first.
func (s *Sheet) Hurt(n int) {
	p := &s.C.Play
	if n <= 0 {
		return
	}
	soaked := min(p.TempHP, n)
	p.TempHP -= soaked
	p.Damage = min(p.Damage+n-soaked, s.MaxHP)
}

// Heal gives back n hit points. Getting any ends dying.
func (s *Sheet) Heal(n int) {
	p := &s.C.Play
	if n <= 0 {
		return
	}
	p.Damage = max(min(p.Damage, s.MaxHP)-n, 0)
	if s.HP() > 0 {
		p.DeathSuccess, p.DeathFailure = 0, 0
	}
}

// Spend uses up n (or, below 0, gives back) of a used-up count kept in m,
// within 0 and limit, and drops it at 0.
func spend[K comparable](m *map[K]int, key K, n, limit int) {
	v := clamp((*m)[key]+n, 0, limit)
	if v == 0 {
		delete(*m, key)
		return
	}
	if *m == nil {
		*m = map[K]int{}
	}
	(*m)[key] = v
}

// UseSlot uses n spell slots of a level (1 to 9).
func (s *Sheet) UseSlot(level, n int) {
	if level >= 1 && level <= 9 {
		spend(&s.C.Play.Slots, level, n, s.Slots[level-1])
	}
}

// UsePact uses n pact slots.
func (s *Sheet) UsePact(n int) {
	s.C.Play.PactSlots = clamp(s.C.Play.PactSlots+n, 0, s.Pact)
}

// UseFeature uses n of a limited use, by its place in Uses.
func (s *Sheet) UseFeature(i, n int) {
	if i >= 0 && i < len(s.Uses) {
		spend(&s.C.Play.Uses, s.Uses[i].Name, n, s.Uses[i].Max)
	}
}

// UseHitDie uses n hit dice, by their place in HitDice.
func (s *Sheet) UseHitDie(i, n int) {
	if i >= 0 && i < len(s.HitDice) {
		spend(&s.C.Play.HitDice, s.HitDice[i].Key(), n, s.HitDice[i].Max)
	}
}

// HitDiceLeft is how many hit dice are left, of every size.
func (s *Sheet) HitDiceLeft() int {
	n := 0
	for _, h := range s.HitDice {
		n += h.Max - h.Used
	}
	return n
}

// ShortRest spends dice hit dice, the largest first, which rolled a total
// of rolled, and brings back what a short rest does. The Constitution
// modifier is added here.
func (s *Sheet) ShortRest(dice, rolled int) {
	dice = clamp(dice, 0, s.HitDiceLeft())
	if dice > 0 {
		heal := rolled + dice*s.Mods[Con]
		if s.Edition == model.EditionOne {
			heal = max(heal, dice) // at least 1 each
		}
		s.Heal(heal)
	}
	order := make([]int, len(s.HitDice))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return s.HitDice[b].Faces - s.HitDice[a].Faces })
	for _, i := range order {
		h := s.HitDice[i]
		n := min(dice, h.Max-h.Used)
		s.UseHitDie(i, n)
		dice -= n
	}
	s.C.Play.PactSlots = 0
	for i, u := range s.Uses {
		switch u.Reset {
		case ResetShort:
			s.UseFeature(i, -u.Max)
		case ResetOne:
			s.UseFeature(i, -1)
		}
	}
}

// LongRest brings back hit points, slots and uses, one level of
// exhaustion, and hit dice: all in 2024, half the total in 2014.
func (s *Sheet) LongRest() {
	p := &s.C.Play
	p.Damage, p.TempHP, p.DeathSuccess, p.DeathFailure = 0, 0, 0, 0
	p.Slots, p.PactSlots, p.Concentrating = nil, 0, ""
	p.Exhaustion = max(p.Exhaustion-1, 0)
	for i, u := range s.Uses {
		if u.Reset != ResetNone {
			s.UseFeature(i, -u.Max)
		}
	}
	if s.Edition == model.EditionOne {
		p.HitDice = nil
		return
	}
	back := max(s.Level/2, 1)
	for i, h := range s.HitDice {
		n := min(back, h.Used)
		s.UseHitDie(i, -n)
		back -= n
	}
}
