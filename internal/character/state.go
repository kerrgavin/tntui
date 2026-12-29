package character

import (
	"fmt"
	"slices"
	"strings"

	"tntui/internal/effect"
)

// Edge is advantage (or disadvantage) a feature gives on some rolls, always
// or, with Only, just some of them.
type Edge struct {
	On   []string
	Only string
	Dis  bool
	From string
}

// always reports whether it counts on every roll known by names. What's
// only for concentration does on a roll for that.
func (x Edge) always(names []string) bool {
	return x.Only == "" || slices.Contains(names, "concentration") && strings.Contains(strings.ToLower(x.Only), "concentrat")
}

// edges lists the advantage the effects give.
func (s *Sheet) edges() {
	for _, e := range s.effects {
		a := e.Advantage
		if a == nil || !s.applies(e) {
			continue
		}
		x := Edge{On: a.On, Only: a.Only, Dis: a.Disadvantage, From: e.name}
		if !slices.ContainsFunc(s.Edges, func(y Edge) bool {
			return slices.Equal(x.On, y.On) && strings.EqualFold(x.Only, y.Only) && x.Dis == y.Dis
		}) {
			s.Edges = append(s.Edges, x)
		}
	}
}

// edge is 1 if a roll, known by any of names, always has advantage, -1 for
// disadvantage, and 0 for neither or both.
func (s *Sheet) edge(names ...string) int {
	up, down := s.sides(names...)
	return up - down
}

// sides is whether it has each: 1 or 0.
func (s *Sheet) sides(names ...string) (up, down int) {
	for _, x := range s.Edges {
		if x.always(names) && slices.ContainsFunc(x.On, func(o string) bool {
			return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, o) })
		}) {
			if x.Dis {
				down = 1
			} else {
				up = 1
			}
		}
	}
	return up, down
}

// speeds works out how fast the character moves: the best of each way.
func (s *Sheet) speeds() {
	feet := map[string]int{}
	var order []string
	see := func(text string) {
		mode, n, ok := effect.ReadSpeed(text)
		if !ok {
			return
		}
		if mode == "walk" {
			s.Speed = max(s.Speed, n)
			return
		}
		if !slices.Contains(order, mode) {
			order = append(order, mode)
		}
		if n == 0 {
			n = -1 // as fast as walking, once that's known
		}
		if feet[mode] == 0 || n > 0 && n > feet[mode] {
			feet[mode] = n
		}
	}
	as := map[string]bool{} // given as fast as walking by a feature, not only named
	for _, e := range s.effects {
		if e.Grant != nil && len(e.Grant.Speeds) > 0 && s.applies(e) {
			for _, x := range e.Grant.Speeds {
				see(x)
				if mode, n, _ := effect.ReadSpeed(x); n == 0 {
					as[mode] = true
				}
			}
		}
	}
	for _, x := range s.Speeds { // the species' own, which doesn't say how fast
		see(x)
	}
	s.Speed += s.plus("speed", nil)
	s.Speeds = nil
	for _, mode := range order {
		n := feet[mode]
		if n < 0 || as[mode] {
			n = max(n, s.Speed)
		}
		s.Speeds = append(s.Speeds, fmt.Sprintf("%s %d ft.", mode, n))
	}
}
