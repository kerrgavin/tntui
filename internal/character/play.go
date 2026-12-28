package character

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/effect"
	"tntui/internal/model"
)

// Hurt takes n damage, from temporary hit points first.
func (s *Sheet) Hurt(n int) {
	p := &s.C.Play
	if n <= 0 {
		return
	}
	was := s.HP()
	soaked := min(p.TempHP, n)
	p.TempHP -= soaked
	p.Damage = min(p.Damage+n-soaked, s.MaxHP)
	s.happened(OnDamage, "amount", n, "lost", n-soaked, "hp", s.HP())
	if was > 0 && s.HP() == 0 {
		s.happened(OnZeroHP, "amount", n, "beyond", n-soaked-was)
	}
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
	s.happened(OnHeal, "amount", n, "hp", s.HP())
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
		if n = min(n, max(s.Slots[level-1]-s.C.Play.Slots[level], 0)); n > 0 {
			s.happened(OnSpend, "name", effect.SpellSlot, "level", level, "amount", n)
		}
		m := s.C.Play.Slots
		if extra := m[level]; extra < 0 { // slots a feature made
			if n > 0 {
				m[level] += n
				if m[level] == 0 {
					delete(m, level)
				}
			}
			return
		}
		spend(&s.C.Play.Slots, level, n, s.Slots[level-1])
	}
}

// UsePact uses n pact slots.
func (s *Sheet) UsePact(n int) {
	if n = min(n, max(s.Pact-s.C.Play.PactSlots, 0)); n > 0 {
		s.happened(OnSpend, "name", effect.PactSlot, "level", s.PactLvl, "amount", n)
	}
	s.C.Play.PactSlots = clamp(s.C.Play.PactSlots+n, 0, s.Pact)
}

// UseFeature uses n of a limited use, by its place in Uses.
func (s *Sheet) UseFeature(i, n int) {
	if i >= 0 && i < len(s.Uses) {
		was := s.C.Play.Uses[s.Uses[i].Name]
		spend(&s.C.Play.Uses, s.Uses[i].Name, n, s.Uses[i].Max)
		if n = s.C.Play.Uses[s.Uses[i].Name] - was; n > 0 {
			s.happened(OnSpend, "name", s.Uses[i].Name, "amount", n)
		}
	}
}

// Spend is something that takes Cost of a limited use, Uses[Pool]; or, when
// Pool is -1, what From says: a spell slot of level Cost or higher, a pact
// slot or a hit die.
type Spend struct {
	Name string
	Pool int
	Cost int
	From string
}

// Pay spends a slot or a hit die. answer is the level of the slot, as asked
// by PayAsk.
func (s *Sheet) Pay(x Spend, answer string) error {
	if _, _, err := s.PayAsk(x); err != nil {
		return err
	}
	switch x.From {
	case effect.PactSlot:
		s.UsePact(1)
	case effect.HitDie:
		best := -1
		for i, h := range s.HitDice {
			if h.Used < h.Max && (best < 0 || h.Faces > s.HitDice[best].Faces) {
				best = i
			}
		}
		s.UseHitDie(best, 1)
	default:
		lv, err := strconv.Atoi(strings.TrimSpace(answer))
		if err != nil || lv < x.Cost || lv > 9 || s.slotsLeft(lv) < 1 {
			return fmt.Errorf("one level of slot you have left, from %d", x.Cost)
		}
		s.useAnySlot(lv)
	}
	return nil
}

// PayAsk is which slot to spend, as RegainAsk has it.
func (s *Sheet) PayAsk(x Spend) (question, guess string, err error) {
	switch {
	case x.From == effect.PactSlot && s.C.Play.PactSlots >= s.Pact:
		return "", "", errors.New("no pact slot left")
	case x.From == effect.HitDie && s.HitDiceLeft() == 0:
		return "", "", errors.New("no hit dice left")
	case x.From == effect.SpellSlot:
		return s.askSlot(x.Cost)
	}
	return "", "", nil
}

// Switch is something the player turns on for a while, such as Rage, and
// what that takes: Cost of Uses[Pool], or nothing if Pool is -1.
type Switch struct {
	Name string
	On   bool
	Pool int
	Cost int
}

// DiceRoll is what a feature rolls: "Sneak Attack", "3d6".
type DiceRoll struct{ Name, Roll string }

// samePools are what the two editions call one thing.
var samePools = map[string]string{"ki points": "Focus Points", "focus points": "Ki Points"}

// pool finds a limited use by name; -1 if the character hasn't got it.
func (s *Sheet) pool(name string) int {
	for _, n := range []string{name, samePools[strings.ToLower(name)]} {
		if i := slices.IndexFunc(s.Uses, func(u Use) bool { return n != "" && strings.EqualFold(u.Name, n) }); i >= 0 {
			return i
		}
	}
	return -1
}

// play lists what's switched on and off, what costs uses, and dice.
func (s *Sheet) play() {
	cost := map[string]Spend{}
	var spends []Spend
	for _, e := range s.effects {
		if x := e.Spend; x != nil && s.applies(e) {
			sp := Spend{Name: x.Name, Pool: s.pool(x.From), Cost: 1}
			if x.Cost != "" {
				sp.Cost = max(x.Cost.At(s.env(e.source)), 0)
			}
			switch x.From {
			case effect.SpellSlot, effect.PactSlot, effect.HitDie:
				if x.From == effect.PactSlot && s.Pact == 0 || x.From == effect.SpellSlot && s.Pact == 0 && s.Slots[0] == 0 {
					continue
				}
				sp.Pool, sp.From = -1, x.From
				if !slices.ContainsFunc(spends, func(o Spend) bool { return strings.EqualFold(o.Name, sp.Name) }) {
					spends = append(spends, sp)
				}
				continue
			}
			if sp.Pool < 0 {
				continue
			}
			if _, has := cost[strings.ToLower(x.Name)]; !has {
				cost[strings.ToLower(x.Name)] = sp
			}
			// Two wands can cast the same spell, each with its charges.
			if !slices.ContainsFunc(spends, func(o Spend) bool { return strings.EqualFold(o.Name, sp.Name) && (o.Pool == sp.Pool || e.item == 0) }) {
				spends = append(spends, sp)
			}
		}
		if d := e.Dice; d != nil && s.applies(e) {
			roll := d.Roll.At(s.env(e.source))
			if roll != "" && !slices.ContainsFunc(s.Dice, func(x DiceRoll) bool { return x.Name == d.Name }) {
				s.Dice = append(s.Dice, DiceRoll{d.Name, roll})
			}
		}
	}
	for _, e := range s.effects {
		for _, w := range e.When {
			name, is := effect.Active(w)
			if !is || slices.ContainsFunc(s.Switches, func(x Switch) bool { return strings.EqualFold(x.Name, name) }) {
				continue
			}
			sw := Switch{Name: name, On: s.C.Play.isActive(name), Pool: -1}
			if c, ok := cost[strings.ToLower(name)]; ok {
				sw.Pool, sw.Cost = c.Pool, c.Cost
			} else if i := s.pool(name); i >= 0 {
				sw.Pool, sw.Cost = i, 1
			}
			s.Switches = append(s.Switches, sw)
		}
	}
	s.regains()
	for _, x := range spends { // a switch's own cost is spent by turning it on
		if !slices.ContainsFunc(s.Switches, func(w Switch) bool { return strings.EqualFold(w.Name, x.Name) }) {
			s.Spends = append(s.Spends, x)
		}
	}
}

// Enough reports whether a limited use has cost left.
func (s *Sheet) Enough(pool, cost int) bool {
	return pool < 0 || s.Uses[pool].Max-s.Uses[pool].Used >= cost
}

// Flip turns a switch, by its place in Switches, on or off. Turning it on
// spends its cost; undo turns it off and gives that back.
func (s *Sheet) Flip(i int, undo bool) {
	w := s.Switches[i]
	p := &s.C.Play
	defer func() {
		if on := p.isActive(w.Name); on != w.On && !undo {
			s.happened(OnSwitch, "name", w.Name, "on", on)
		}
	}()
	switch {
	case w.On:
		p.Active = slices.DeleteFunc(p.Active, func(a string) bool { return strings.EqualFold(a, w.Name) })
		if undo && w.Pool >= 0 {
			s.UseFeature(w.Pool, -w.Cost)
		}
	case !undo && s.Enough(w.Pool, w.Cost):
		p.Active = append(p.Active, w.Name)
		if w.Pool >= 0 {
			s.UseFeature(w.Pool, w.Cost)
		}
	}
}

// UseHitDie uses n hit dice, by their place in HitDice.
func (s *Sheet) UseHitDie(i, n int) {
	if i >= 0 && i < len(s.HitDice) {
		was := s.C.Play.HitDice[s.HitDice[i].Key()]
		spend(&s.C.Play.HitDice, s.HitDice[i].Key(), n, s.HitDice[i].Max)
		if n = s.C.Play.HitDice[s.HitDice[i].Key()] - was; n > 0 {
			s.happened(OnSpend, "name", effect.HitDie, "amount", n)
		}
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
	defer s.only(OnShortRest)()
	dice = clamp(dice, 0, s.HitDiceLeft())
	if dice > 0 {
		heal := rolled + dice*s.Mods[Con]
		if s.Edition == model.EditionOne {
			heal = max(heal, dice) // at least 1 each
		}
		s.Heal(heal)
	}
	for _, i := range s.hitDiceOrder() {
		h := s.HitDice[i]
		n := min(dice, h.Max-h.Used)
		s.UseHitDie(i, n)
		dice -= n
	}
	s.C.Play.PactSlots, s.C.Play.Active = 0, nil
	for i, r := range s.Regains {
		if r.auto {
			_ = s.Regain(i, "")
		}
	}
	for i, u := range s.Uses {
		switch u.Reset {
		case ResetShort:
			s.UseFeature(i, -u.Max)
		case ResetOne:
			s.UseFeature(i, -1)
		}
	}
}

// hitDiceOrder is the places of the hit dice, the biggest first.
func (s *Sheet) hitDiceOrder() []int {
	order := make([]int, len(s.HitDice))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return s.HitDice[b].Faces - s.HitDice[a].Faces })
	return order
}

// LongRest brings back hit points, slots and uses, one level of
// exhaustion, and hit dice: all in 2024, half the total in 2014.
func (s *Sheet) LongRest() {
	defer s.only(OnLongRest)()
	p := &s.C.Play
	p.Damage, p.TempHP, p.DeathSuccess, p.DeathFailure = 0, 0, 0, 0
	p.Slots, p.PactSlots, p.Concentrating, p.Active = nil, 0, "", nil
	p.Exhaustion = max(p.Exhaustion-1, 0)
	for _, x := range s.Companions {
		x.Damage, x.TempHP = 0, 0
	}
	for i, u := range s.Uses {
		if u.Reset != ResetNone && u.Reset != ResetDawn {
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
