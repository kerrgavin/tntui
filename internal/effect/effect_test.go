package effect

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestAmount(t *testing.T) {
	e := Env{Level: 6, PB: 3, Mods: [6]int{1, 2, 3, 0, 4, -1}, Column: func(n string) int { return len(n) }}
	for text, want := range map[string]int{
		"2": 2, "10 + dex + con": 15, "2 * level": 12, "pb / 2": 1, "cha min 1": 1, "1 + cha min 1": 1, "13 - 2 * str": 11,
		"table Abc": 3, "{2: 1, 6: 2, 18: 3}": 2, "{7: 4}": 0, "level / cha": -6,
	} {
		var a Amount
		if err := yaml.Unmarshal([]byte(text), &a); err != nil {
			t.Errorf("%s: %v", text, err)
		} else if got := a.At(e); got != want {
			t.Errorf("%s = %d, want %d", text, got, want)
		}
	}
	for _, text := range []string{"", "luck", "1 +", "1 1", "1 ^ 2", "cha min x", "{a: 1}", "{1: nope}"} {
		var a Amount
		if err := yaml.Unmarshal([]byte("a: "+text), &struct{ A *Amount }{&a}); err == nil && !a.IsZero() {
			t.Errorf("%q was read", text)
		}
	}
}

// A mistake in a table is named, not ignored.
func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"Feature: [{bonus: {ac: 1}}]":              "want Class/Feature",
		"A/B|3e: [{bonus: {ac: 1}}]":               "|2014 or |2024",
		"A/B: [{}]":                                "does 0 things",
		"A/B: [{bonus: {ac: 1}, armor-class: 13}]": "does 2 things",
		"A/B: [{when: [raining], bonus: {ac: 1}}]": "unknown condition",
		"A/B: [{choose: {what: fate}}]":            "can't choose",
		"A/B: [{attack: {use: luck}}]":             "isn't an ability",
		"A/B: [{use: {name: X}}]":                  "needs name, max and reset",
		"A/B: [{bonsu: {ac: 1}}]":                  "bonsu",
		"A/B: [{bonus: {ac: lots}}]":               "can't read the amount",
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
	tb, err := Parse([]byte("A/B|2014: [{bonus: {ac: 1}}]\nA/B: [{bonus: {ac: 2}}]\n'*/C': []\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		group, name, rules string
		n                  int
	}{{"a", "b", "2014", 1}, {"A", "B", "2024", 2}, {"Z", "C", "2014", 0}, {"Feat", "C", "2014", -1}, {"A", "D", "2014", -1}} {
		list, ok := tb.Find(x.group, x.name, x.rules)
		got := -1
		if ok {
			got = 0
		}
		if len(list) > 0 {
			got = list[0].Bonus["ac"].At(Env{})
		}
		if got != x.n {
			t.Errorf("%+v: %d", x, got)
		}
	}
}

func TestOfficial(t *testing.T) {
	if len(Official()) == 0 {
		t.Fatal("empty")
	}
}
