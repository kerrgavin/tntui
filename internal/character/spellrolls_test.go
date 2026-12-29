package character

import (
	"slices"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
)

// How spells word their dice, in made-up ones.
func TestSpellRolls(t *testing.T) {
	mod, attack := 3, 7
	own := Creature{Spell: &mod, Attack: &attack}
	text := func(s string) entries.Nodes { return entries.Nodes{entries.Text(s)} }
	steps := func(label string, dice ...string) body.ScalingDice {
		s := body.ScalingDice{Label: label}
		for i, d := range dice {
			if d != "" {
				s.Steps = append(s.Steps, body.DiceAtLevel{Level: []int{1, 5, 11, 17}[i], Dice: d})
			}
		}
		return s
	}
	for _, x := range []struct {
		name  string
		sp    body.Spell
		level int
		c     Creature
		want  []string
	}{
		{"own level", body.Spell{Level: 3, Entries: text("It takes {@damage 8d6} Fire damage on a failed save."), HigherLevel: text("The damage increases by {@scaledamage 8d6|3-9|1d6} for each level.")},
			3, own, []string{"Zot damage: 8d6 fire"}},
		{"a higher slot", body.Spell{Level: 3, Entries: text("It takes {@damage 8d6} Fire damage on a failed save."), HigherLevel: text("The damage increases by {@scaledamage 8d6|3-9|1d6} for each level.")},
			5, own, []string{"Zot damage: 10d6 fire"}},
		{"every two levels", body.Spell{Level: 2, Entries: text("It takes {@damage 1d8} Fire damage."), HigherLevel: text("The damage increases by {@scaledamage 1d8|2,4,6,8|1d8}.")},
			5, own, []string{"Zot damage: 2d8 fire"}},
		{"healing", body.Spell{Level: 1, Entries: text("It regains Hit Points equal to {@dice 2d8} plus your spellcasting ability modifier."), HigherLevel: text("The healing increases by {@scaledice 2d8|1-9|2d8} for each.")},
			2, own, []string{"Zot: 4d8+3 healing"}},
		{"nobody's", body.Spell{Level: 1, SpellAttack: []string{"R"}, Entries: text("On a hit, it takes Cold damage equal to {@damage 1d8} plus your spellcasting ability modifier.")},
			1, Creature{}, []string{"Zot to hit: 1d20 (plus your spell attack bonus)", "Zot damage: 1d8 cold (plus your spellcasting ability modifier)"}},
		{"the first only", body.Spell{Level: 1, Entries: text("It takes {@damage 1d12} Cold damage. Later it takes {@damage 1d12} Cold damage if it moves."), HigherLevel: text("The initial damage increases by {@scaledamage 1d12|1-9|1d12} for each.")},
			2, own, []string{"Zot damage: 2d12 cold", "Zot damage: 1d12 cold (if it moves)"}},
		{"now and later", body.Spell{Level: 2, SpellAttack: []string{"R"}, Entries: text("It takes {@damage 4d4} Acid damage and {@damage 2d4} Acid damage at the end of its next turn."), HigherLevel: text("The damage (both initial and later) increases by {@scaledamage 4d4;2d4|2-9|1d4} for each.")},
			3, own, []string{"Zot to hit: 1d20+7", "Zot damage: 5d4 acid", "Zot damage: 3d4 acid (at the end of its next turn)"}},
		{"either type", body.Spell{Level: 5, Entries: text("It takes {@damage 4d6} Fire damage and {@damage 4d6} Radiant damage."), HigherLevel: text("One (your choice) increases by {@scaledamage 4d6|5-9|1d6} for each.")},
			6, own, []string{"Zot damage: 5d6 fire + 4d6 radiant (the slot's extra dice can be of either type)"}},
		{"plain dice", body.Spell{Level: 1, Entries: text("It takes {@damage 2d8} Cold damage."), HigherLevel: text("The damage increases by {@damage 1d8} for each spell slot level above 1.")},
			3, own, []string{"Zot damage: 4d8 cold"}},
		{"can't tell", body.Spell{Level: 2, Entries: text("It takes {@damage 2d8} Cold damage."), HigherLevel: text("With a level 3 slot the damage increases to {@damage 3d8}.")},
			3, own, []string{"Zot damage: 2d8 cold (at the spell's own level: see it for a higher slot's)"}},
		{"a cantrip", body.Spell{SpellAttack: []string{"R"}, ScalingDice: []body.ScalingDice{steps("Fire damage", "1d10", "2d10", "3d10", "4d10")},
			Entries: text("On a hit, it takes {@damage 1d10} Fire damage. This increases by {@damage 1d10} when you reach 5th level ({@damage 2d10}).")},
			12, own, []string{"Zot to hit: 1d20+7", "Zot damage: 3d10 fire"}},
		{"a cantrip's later dice", body.Spell{ScalingDice: []body.ScalingDice{steps("cold damage on hit", "", "1d8", "2d8"), steps("cold damage to another", "{{spellcasting_mod}}", "1d8 + {{spellcasting_mod}}")}, Entries: text("Hit it.")},
			5, own, []string{"Zot damage: 1d8 cold (on hit)", "Zot damage: 1d8+3 cold (to another)"}},
		{"none", body.Spell{Level: 1, Entries: text("It glows.")}, 1, own, nil},
	} {
		x.sp.Name = "Zot"
		var got []string
		for _, r := range SpellRolls(&x.sp, x.level, x.c) {
			got = append(got, rollText(r))
		}
		if strings.Join(got, "\n") != strings.Join(x.want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", x.name, got, x.want)
		}
	}
}

func TestSpellLevels(t *testing.T) {
	up := entries.Nodes{entries.Text("More: {@scaledamage 1d6|7-9|1d6}.")}
	if got := SpellLevels(&body.Spell{Level: 7, HigherLevel: up}); !slices.Equal(got, []int{7, 8, 9}) {
		t.Error(got)
	}
	if got := SpellLevels(&body.Spell{Level: 7}); got != nil {
		t.Error(got)
	}
	if got := SpellLevels(&body.Spell{ScalingDice: []body.ScalingDice{{Steps: []body.DiceAtLevel{{Level: 5}, {Level: 11}}}}}); !slices.Equal(got, []int{1, 5, 11}) {
		t.Error(got)
	}
}
