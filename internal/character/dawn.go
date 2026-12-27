package character

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"tntui/internal/effect"
)

// AtDawn lists the uses, by their place in Uses, that get some back at
// dawn: a wand's charges.
func (s *Sheet) AtDawn() []int {
	var out []int
	for i, u := range s.Uses {
		if u.Reset == ResetDawn && u.Used > 0 {
			out = append(out, i)
		}
	}
	return out
}

var backRe = regexp.MustCompile(`^(\d+)d(\d+)([+-]\d+)?$`)

// Average is what the dice that say how many come back give on average.
// ok is false if there are none to roll: it's a number, or all.
func (u Use) Average() (n int, ok bool) {
	m := backRe.FindStringSubmatch(u.Back)
	if m == nil {
		return 0, false
	}
	dice, _ := strconv.Atoi(m[1])
	faces, _ := strconv.Atoi(m[2])
	plus, _ := strconv.Atoi(m[3])
	return max(dice*(faces+1)/2+plus, 0), true
}

// Refill gives back what dawn does to a use, by its place in Uses. rolled
// counts for those with dice.
func (s *Sheet) Refill(i, rolled int) {
	u := s.Uses[i]
	n := u.Max
	if _, dice := u.Average(); dice {
		n = rolled
	} else if k, err := strconv.Atoi(u.Back); err == nil {
		n = k
	}
	s.UseFeature(i, -max(n, 0))
}

// numbered are the effects of the nth of the same item, whose uses are
// apart from the others'.
func numbered(list []effect.Effect, n int) []effect.Effect {
	own := map[string]bool{}
	for _, e := range list {
		if e.Use != nil {
			own[e.Use.Name] = true
		}
	}
	name := func(s string) string {
		if own[s] {
			return fmt.Sprintf("%s (%d)", s, n)
		}
		return s
	}
	list = slices.Clone(list)
	for i, e := range list {
		if e.Use != nil {
			u := *e.Use
			u.Name = name(u.Name)
			list[i].Use = &u
		}
		if e.Spend != nil {
			x := *e.Spend
			x.Name, x.From = name(x.Name), name(x.From)
			list[i].Spend = &x
		}
		if e.Regain != nil {
			r := *e.Regain
			r.Name, r.What, r.For = name(r.Name), name(r.What), name(r.For)
			list[i].Regain = &r
		}
	}
	return list
}
