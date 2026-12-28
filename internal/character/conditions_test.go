package character

import (
	"strings"
	"testing"

	"tntui/internal/body"
)

func TestConditionsOnRolls(t *testing.T) {
	cat := load(t, "srd-packs")
	for _, x := range []struct {
		rules, conditions, roll string
		edge                    int
		fails, note             string
	}{
		{"2024", "Poisoned", "Longsword to hit", -1, "", "disadvantage: Poisoned"},
		{"2024", "Poisoned", "Stealth", -1, "", "disadvantage: Poisoned"},
		{"2024", "Poisoned", "Initiative", -1, "", "disadvantage: Poisoned"},
		{"2024", "Poisoned", "Dexterity save", 0, "", ""},
		{"2024", "Restrained", "Dexterity save", -1, "", "disadvantage: Restrained"},
		{"2024", "Restrained", "Strength save", 0, "", ""},
		{"2024", "Stunned", "Dexterity save", 0, "Stunned", ""},
		{"2024", "Stunned,Paralyzed", "Strength save", 0, "Stunned, Paralyzed", ""},
		{"2024", "Stunned", "Constitution save", 0, "", ""},
		{"2024", "Stunned", "Initiative", -1, "", "disadvantage: Stunned"},
		{"2014", "Stunned", "Initiative", 0, "", ""},
		{"2024", "Unconscious", "Longsword to hit", -1, "", "disadvantage: Unconscious; Unconscious: can't act"},
		{"2024", "Invisible", "Longsword to hit", 1, "", "advantage: Invisible"},
		{"2024", "Invisible", "Initiative", 1, "", "advantage: Invisible"},
		{"2014", "Invisible", "Initiative", 0, "", ""},
		// One of each cancels out, however many there are.
		{"2024", "Invisible,Poisoned,Prone", "Longsword to hit", 0, "", "disadvantage: Poisoned, Prone; advantage: Invisible"},
		{"2024", "Frightened", "Longsword to hit", 0, "", "Frightened: disadvantage while the source of fear is in sight"},
		{"2024", "Grappled", "Longsword to hit", 0, "", "Grappled: disadvantage against all but the grappler"},
		{"2014", "Grappled", "Longsword to hit", 0, "", ""},
		{"2024", "Blinded", "Perception", 0, "", "Blinded: fails if it needs sight"},
		{"2024", "Moonstruck|Brew", "Perception", 0, "", ""},
		{"2024", "Restrained", "Longsword damage", 0, "", ""},
	} {
		c := New("x", x.rules)
		c.Classes = []Class{{Class: "Fighter|XPHB", Level: 3}}
		c.Equipment = []Item{{Item: "Longsword|XPHB", Equipped: true}}
		for _, n := range strings.Split(x.conditions, ",") {
			if !strings.Contains(n, "|") {
				n += "|XPHB"
			}
			c.Play.Conditions = append(c.Play.Conditions, n)
		}
		found := false
		for _, r := range c.Compute(cat).Rolls() {
			if r.Name != x.roll {
				continue
			}
			found = true
			if r.Dice.Edge != x.edge || r.Fails != x.fails || r.Note != x.note {
				t.Errorf("%s, %s, %s: %d %q %q", x.rules, x.conditions, x.roll, r.Dice.Edge, r.Fails, r.Note)
			}
		}
		if !found {
			t.Errorf("no %s", x.roll)
		}
	}
}

// With a feature's advantage and two things against it, it's a plain roll.
func TestConditionsAndFeatures(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2014")
	c.Classes = []Class{{Class: "Barbarian|XPHB", Level: 5}} // Danger Sense
	c.Play.Conditions, c.Play.Exhaustion = []string{"Restrained|PHB"}, 3
	for _, r := range c.Compute(cat).Rolls() {
		if r.Name == "Dexterity save" && r.Dice.Edge != 0 {
			t.Errorf("%+v", r)
		}
	}
}

func TestConditionsOnSpellsAndCompanions(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Wizard|XPHB", Level: 3}}
	c.Play.Conditions = []string{"Prone|XPHB"}
	c.Companions = []Companion{{Creature: "Wolf|XMM", Conditions: []string{"Poisoned|XPHB", "Paralyzed|XPHB"}}}
	s := c.Compute(cat)
	hit := s.SpellRolls(&body.Spell{Name: "Zap", SpellAttack: []string{"R"}}, 0, false)[0]
	if hit.Dice.Edge != -1 || hit.Note != "disadvantage: Prone" || hit.Does != RollHit {
		t.Errorf("%+v", hit)
	}
	seen := 0
	for _, r := range s.CompanionRolls(s.Companions[0], Creature{}) {
		switch r.Name {
		case "Bite to hit", "Stealth":
			seen++
			if r.Dice.Edge != -1 || !strings.HasPrefix(r.Note, "disadvantage: Poisoned") {
				t.Errorf("%+v", r)
			}
		case "Dexterity save":
			seen++
			if r.Fails != "Paralyzed" {
				t.Errorf("%+v", r)
			}
		}
	}
	if seen != 3 {
		t.Errorf("saw %d", seen)
	}
}

// c:save doesn't ask when it can only fail.
func TestScriptSaveFails(t *testing.T) {
	const src = `function character.actions(c) c:action{name = "Try", run = function()
		if c:save("dex", 13) then c:tell("made") else c:tell("failed") end end} end`
	s := withScript(t, src, func(c *Character) { c.Play.Conditions = []string{"Stunned|XPHB"} })
	r, err := s.Act(0).Run(s)
	if err != nil || r.Ask != nil || !strings.Contains(r.Summary(), "Dexterity save, DC 13: fails (Stunned)") || !strings.Contains(r.Summary(), "failed") {
		t.Errorf("%+v, %v", r, err)
	}
}

func TestConcentration(t *testing.T) {
	const caster = `function character.sheet(c) c:advantage("con saves", "to maintain Concentration") end`
	for _, x := range []struct {
		rules         string
		damage, want  int
		script, noted string
		edge          int
	}{
		{"2024", 5, 10, caster, "", 1},
		{"2024", 27, 13, "", "", 0},
		{"2024", 90, 30, "", "", 0},
		{"2014", 90, 45, "", "", 0},
	} {
		s := withScript(t, x.script, func(c *Character) { c.Rules = x.rules })
		if save, dc := s.ConcentrationSave(x.damage); dc != x.want || save.Dice.Edge != x.edge || save.Note != x.noted {
			t.Errorf("%s, %d: DC %d, %+v", x.rules, x.damage, dc, save)
		}
		for _, r := range s.Rolls() { // on any other, it's only noted
			if r.Name == "Constitution save" && (r.Dice.Edge != 0 || (x.script != "") != strings.Contains(r.Note, "Concentration")) {
				t.Errorf("%+v", r)
			}
		}
	}
	for _, x := range []struct {
		condition string
		damage    int
		want      string
	}{{"", 0, ""}, {"Prone", 0, ""}, {"Stunned", 0, "Stunned"}, {"incapacitated", 0, "incapacitated"}, {"", 999, "0 hit points"}} {
		s := withScript(t, "", func(c *Character) {
			c.Classes = []Class{{Class: "Wizard|XPHB", Level: 3}}
			c.Play.Damage = x.damage
			if x.condition != "" {
				c.Play.Conditions = []string{x.condition}
			}
		})
		if got := s.CantConcentrate(); got != x.want {
			t.Errorf("%+v: %q", x, got)
		}
		if x.damage > 0 {
			if got := s.saveRoll(Dex); got.Fails != "Unconscious" {
				t.Errorf("at 0: %+v", got)
			}
		}
	}
}
