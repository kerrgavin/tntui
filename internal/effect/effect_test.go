package effect

import (
	"encoding/json"
	"strings"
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

// A mistake is named, not ignored.
func TestParseTable(t *testing.T) {
	for text, want := range map[string]string{
		"Feature: [{bonus: {to: [ac], add: 1}}]":              "want Class/Feature",
		"A/B: [{}]":                                           "does nothing",
		"A/B: [{bonus: {to: [ac], add: 1}, armorClass: 13}]":  "does 2 things",
		"A/B: [{when: [raining], bonus: {to: [ac], add: 1}}]": "unknown condition",
		"A/B: [{choose: {what: fate}}]":                       "can't choose",
		"A/B: [{choose: {what: option}}]":                     "needs the options",
		"A/B: [{attack: {use: luck}}]":                        "isn't an ability",
		"A/B: [{use: {name: X, reset: long rest}}]":           "use.max: required",
		"A/B: [{use: {name: X, max: 1, reset: noon}}]":        "isn't one of",
		"A/B: [{bonsu: {to: [ac], add: 1}}]":                  "bonsu",
		"A/B: [{bonus: {to: [ac], add: lots}}]":               "can't read the amount",
		"A/B: [{bonus: {to: [luck], add: 1}}]":                "isn't a number of the sheet",
		"A/B: [{ability: {of: [str]}}]":                       "either add or set",
		"A/B: [{grant: {}}]":                                  "gives nothing",
	} {
		if _, err := ParseTable([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
	tb, err := ParseTable([]byte("A/B: [{bonus: {to: [ac, Stealth], add: 2}}]\nA/C: []\n"))
	if err != nil || len(tb[Key("a", "B")]) != 1 || tb[Key("A", "c")] == nil {
		t.Errorf("%v, %v", tb, err)
	}
}
