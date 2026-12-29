package effect

import (
	"encoding/json"
	"testing"
)

func TestAmount(t *testing.T) {
	e := Env{Level: 6, PB: 3, Mods: [6]int{1, 2, 3, 0, 4, -1}, Column: func(n string) int { return len(n) }}
	for text, want := range map[Amount]int{
		"": 0, "2": 2, "10 + dex + con": 15, "2 * level": 12, "pb / 2": 1, "cha min 1": 1, "1 + cha min 1": 1, "13 - 2 * str": 11,
		"table Abc": 3, "1 at 2 then 2 at 6 then 3 at 18": 2, "4 at 7": 0, "2 then wis at 5": 4, "level / cha": -6,
	} {
		if err := text.Check(); err != nil {
			t.Errorf("%s: %v", text, err)
		} else if got := text.At(e); got != want {
			t.Errorf("%s = %d, want %d", text, got, want)
		}
	}
	for _, text := range []Amount{"luck", "1 +", "1 1", "1 ^ 2", "cha min x", "1 at a", "nope at 1", " then "} {
		if text.Check() == nil {
			t.Errorf("%q was read", text)
		}
	}
	var a Amount
	if err := json.Unmarshal([]byte("3"), &a); err != nil || a != "3" {
		t.Errorf("a plain number: %q, %v", a, err)
	}
}
