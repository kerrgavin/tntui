package tui

import "testing"

func at(n int) crumb { return crumb{ctx: n} }

func TestJumplist(t *testing.T) {
	var j jumplist
	if _, ok := j.back(at(0)); ok {
		t.Error("back on an empty list")
	}
	if len(j.entries) != 0 {
		t.Error("empty back recorded a place")
	}
	// 1 → 2 → 3 → 4 (now at 4).
	j.push(at(1))
	j.push(at(2))
	j.push(at(3))
	step := func(what string, c crumb, ok bool, want int) {
		t.Helper()
		if !ok || c.ctx != want {
			t.Errorf("%s: got %v %v, want %d", what, c.ctx, ok, want)
		}
	}
	c, ok := j.back(at(4))
	step("back", c, ok, 3)
	c, ok = j.back(at(3))
	step("back", c, ok, 2)
	c, ok = j.forward(at(2))
	step("forward", c, ok, 3)
	c, ok = j.forward(at(3))
	step("forward", c, ok, 4) // the place recorded by the first back
	if _, ok := j.forward(at(4)); ok {
		t.Error("forward past the end")
	}
	// From the middle, a new jump drops the forward entries.
	j.back(at(4))
	j.back(at(3)) // at 2
	j.push(at(2)) // jump from 2 to 9
	if len(j.entries) != 2 || j.entries[1].ctx != 2 || j.pos != 2 {
		t.Errorf("after a jump from the middle: %v pos %d", j.entries, j.pos)
	}
	c, ok = j.back(at(9))
	step("back after the new jump", c, ok, 2)
	c, ok = j.forward(at(2))
	step("forward to the new place", c, ok, 9)
	// Back as far as it goes.
	j.back(at(9))
	j.back(at(2))
	if _, ok := j.back(at(1)); ok {
		t.Error("back past the start")
	}
}

func TestJumplistCap(t *testing.T) {
	var j jumplist
	for i := range 250 {
		j.push(at(i))
	}
	if len(j.entries) != jumpCap || j.entries[0].ctx != 150 || j.pos != jumpCap {
		t.Errorf("len %d first %d pos %d", len(j.entries), j.entries[0].ctx, j.pos)
	}
}
