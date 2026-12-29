package character

import (
	"strings"
	"testing"
)

func TestRolls(t *testing.T) {
	cat := load(t, "srd-packs")
	of := func(change func(c *Character), name string) Roll {
		t.Helper()
		c := New("x", "2024")
		c.Abilities = Scores{16, 14, 14, 10, 12, 8}
		c.Classes = []Class{{Class: "Barbarian|XPHB", Level: 5}}
		c.Equipment = []Item{{Item: "Longsword|XPHB", Equipped: true}}
		change(c)
		for _, r := range c.Compute(cat).Rolls() {
			if r.Name == name {
				return r
			}
		}
		return Roll{}
	}
	raging := func(c *Character) { c.Play.Active = []string{"Rage"} }
	tired := func(rules string, n int) func(c *Character) {
		return func(c *Character) { c.Rules, c.Play.Exhaustion = rules, n }
	}
	plain := func(*Character) {}
	for _, x := range []struct {
		change     func(c *Character)
		name, want string
	}{
		{plain, "Longsword to hit", "1d20+6"},
		{plain, "Longsword damage", "1d8+3"},
		{plain, "Longsword damage, two hands", "1d10+3"},
		{raging, "Longsword damage, two hands", "1d10+5"},
		{plain, "Unarmed strike damage", "4"},
		{plain, "Strength save", "1d20+6"},
		{raging, "Strength save", "1d20+6 advantage"},
		{raging, "Athletics", "1d20+3 advantage"},
		{plain, "Charisma check", "1d20-1"},
		{plain, "Death save", ""},
		{func(c *Character) { c.Play.Damage = 999 }, "Death save", "1d20"},
		{tired("2024", 2), "Wisdom save", "1d20+1-4"},
		{tired("2014", 1), "Wisdom save", "1d20+1"},
		{tired("2014", 1), "Wisdom check", "1d20+1 disadvantage"},
		{tired("2014", 3), "Longsword to hit", "1d20+6 disadvantage"},
	} {
		if got := of(x.change, x.name); got.Dice.String() != x.want {
			t.Errorf("%s: %s, want %s", x.name, got.Dice, x.want)
		}
	}
}

func TestRollNotes(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Fighter|XPHB", Level: 1}}
	c.Species, c.Play.Exhaustion = "Dwarf|XPHB", 1
	for _, r := range c.Compute(cat).Rolls() {
		if r.Name == "Constitution save" && (!strings.HasPrefix(r.Note, "advantage ") || !strings.HasSuffix(r.Note, "; exhaustion -2")) ||
			r.Name == "Stealth" && r.Note != "exhaustion -2" || r.Does == RollDamage && r.Note != "" {
			t.Errorf("%s: %q", r.Name, r.Note)
		}
	}
}

// c:save asks for the total of a saving throw.
func TestScriptSave(t *testing.T) {
	const src = `function character.actions(c) c:action{name = "Try", run = function()
		if c:save("dex", 13, "The lamp") then c:tell("made") else c:tell("failed") end end} end`
	for answer, want := range map[string]string{"12": "failed", "13": "made"} {
		s := withScript(t, src, nil)
		m := s.Act(0)
		r, err := m.Run(s)
		if err != nil || r.Ask == nil || r.Ask.Text != "The lamp: Dexterity save, DC 13" || r.Ask.Dice != "1d20+2" {
			t.Fatalf("%+v, %v", r, err)
		}
		if err := m.Answer(r.Ask, answer); err != nil {
			t.Fatal(err)
		}
		if r, err = m.Run(s); err != nil || !strings.Contains(r.Summary(), want) {
			t.Errorf("%s: %+v, %v", answer, r, err)
		}
	}
	if got := Try(strings.Replace(src, `"dex"`, `"luck"`, 1)); len(got) != 1 || !strings.Contains(got[0], `no ability "luck"`) {
		t.Errorf("luck: %q", got)
	}
}
