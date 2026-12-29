package effect

import "testing"

func TestRoll(t *testing.T) {
	e := Env{Level: 11, PB: 4, Mods: [6]int{0, 0, 0, 0, -1, 3}, Cell: func(n string) string { return map[string]string{"Die": "D8", "Many": "10d6"}[n] }}
	for r, want := range map[Roll]string{
		"": "", "d6": "1d6", "2d6": "2d6", "1d10 + level": "1d10+11", "1d8 + wis": "1d8-1", "2d4 - 1": "2d4-1", "pb d4": "4d4", "wis d6": "1d6",
		"table Die": "1d8", "table Many": "10d6", "table None": "", "1d8 at 7 then 2d8 at 14": "1d8", "1d6 at 12": "",
	} {
		if err := r.Check(); err != nil {
			t.Errorf("%s: %v", r, err)
		} else if got := r.At(e); got != want {
			t.Errorf("%s = %q, want %q", r, got, want)
		}
	}
	for _, r := range []Roll{"six", "2x6", "1d6 + lots", "1d6 then x"} {
		if r.Check() == nil {
			t.Errorf("%q was read", r)
		}
	}
}
