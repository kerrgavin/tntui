package dice

import (
	"math/rand/v2"
	"testing"
)

// rolls is a Roller that shows these faces in turn.
func rolls(faces ...int) Roller {
	return func(n int) int {
		f := faces[0]
		faces = faces[1:]
		return f - 1
	}
}

func TestRoll(t *testing.T) {
	for _, x := range []struct {
		in, text, want string
		faces          []int
		natural        int
	}{
		{"2d6+3", "2d6+3", "12 = [4 5] + 3", []int{4, 5}, 0},
		{"2d6", "2d6", "9 = 4 5", []int{4, 5}, 0},
		{"D20", "1d20", "7", []int{7}, 7},
		{"d%", "1d100", "42", []int{42}, 0},
		{" 1d20 + 5  ADV ", "1d20+5 advantage", "22 = (4) 17 + 5", []int{4, 17}, 17},
		{"1d20-1 disadvantage", "1d20-1 disadvantage", "3 = 4 (17) - 1", []int{4, 17}, 4},
		{"4d6kh3", "4d6kh3", "13 = 4 (1) 6 3", []int{4, 1, 6, 3}, 0},
		{"2d20kl1", "2d20kl1", "2 = (9) 2", []int{9, 2}, 0},
		{"1d8 + 1d6 − 2", "1d8+1d6-2", "7 = 8 + 1 - 2", []int{8, 1}, 0},
		{"1d20 - 5", "1d20-5", "-4 = 1 - 5", []int{1}, 1},
	} {
		d, err := Parse(x.in)
		if err != nil {
			t.Errorf("%s: %v", x.in, err)
			continue
		}
		r := d.Roll(rolls(x.faces...))
		if d.String() != x.text || r.String() != x.want || r.Natural != x.natural {
			t.Errorf("%s: %s, %s, natural %d; want %s, %s", x.in, d, r, r.Natural, x.text, x.want)
		}
	}
	for _, s := range []string{"", "x", "2d", "d", "2d6 3", "2d6++3", "0d6", "101d6", "1d0", "1d1001", "4d6kh5", "4d6kh0",
		"2d6 adv", "2d20 adv", "adv", "99999", "9999999999999999999999d6", "1d6 fire"} {
		if d, err := Parse(s); err == nil {
			t.Errorf("%q is %s", s, d)
		}
	}
}

func TestInText(t *testing.T) {
	for in, want := range map[string]string{
		"1d8+3 slashing":                     "1d8+3",
		"1d8−1 slashing + 2d6 (Level 3)":     "1d8-1+2d6",
		"4 bludgeoning":                      "4",
		"1d6 + 2 piercing plus 1d4 + 1 fire": "1d6+2+1d4+1",
	} {
		if d, ok := InText(in); !ok || d.String() != want {
			t.Errorf("%s: %s, %v", in, d, ok)
		}
	}
	if d, ok := InText("special"); ok {
		t.Errorf("special: %s", d)
	}
	d, _ := InText("1d8+3 slashing + 2d6 (Smite)")
	if got := d.Double().String(); got != "2d8+3+4d6" {
		t.Errorf("a critical hit is %s", got)
	}
}

// Every face comes up, and none that isn't there.
func TestFair(t *testing.T) {
	d, _ := Parse("1d6")
	r := rand.New(rand.NewPCG(1, 2))
	seen := map[int]int{}
	for range 6000 {
		seen[d.Roll(r.IntN).Total]++
	}
	for f := 1; f <= 6; f++ {
		if seen[f] < 850 || seen[f] > 1150 {
			t.Errorf("%d came up %d times in 6000", f, seen[f])
		}
	}
	if len(seen) != 6 {
		t.Errorf("rolled %v", seen)
	}
}
