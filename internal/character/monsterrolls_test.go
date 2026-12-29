package character

import (
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
)

func rollText(x Roll) string {
	s := strings.TrimSpace(x.Dice.String() + " " + x.Type)
	for _, p := range x.More {
		s += " + " + strings.TrimSpace(p.Dice.String()+" "+p.Type)
	}
	if x.Note != "" {
		s += " (" + x.Note + ")"
	}
	return x.Name + ": " + s
}

// How stat blocks word their dice, in made-up actions.
func TestMonsterText(t *testing.T) {
	four := 4
	for _, x := range []struct {
		name, text string
		want       []string
	}{
		{"Wick", "{@atkr m} {@hit 5}, reach 5 ft. {@h}7 ({@damage 1d8 + 3}) Slashing damage plus 4 ({@damage 1d8}) Fire damage. If it's a moth, it has the {@condition Prone} condition.",
			[]string{"Wick to hit: 1d20+5", "Wick damage: 1d8+3 slashing + 1d8 fire"}},
		{"Pole", "{@atk mw} {@hit 2} to hit ({@hit 4} to hit with oil), reach 5 ft. {@h}3 ({@damage 1d6}) bludgeoning damage, or 4 ({@damage 1d8}) bludgeoning damage if used with two hands, and the target blinks.",
			[]string{"Pole to hit: 1d20+2", "Pole to hit: 1d20+4 (with oil)", "Pole damage: 1d6 bludgeoning", "Pole damage: 1d8 bludgeoning (if used with two hands)"}},
		{"Nip", "{@atkr m} {@hit 0}, reach 5 ft. {@h}1 Piercing damage plus 3 ({@damage 1d6}) Fire damage.",
			[]string{"Nip to hit: 1d20", "Nip damage: 1 piercing + 1d6 fire"}},
		{"Glare {@recharge 5}", "{@dc 13}. {@actSaveFail}27 ({@damage 6d8}) Radiant damage on a failed save, or half as much. It's dazzled for {@dice 1d4} rounds.",
			[]string{"Glare damage: 6d8 radiant", "Glare: 1d4 rounds", "Glare recharge: 1d6"}},
		{"Snuff (Costs 2 Actions)", "It regains 7 ({@dice 2d6}) hit points.", []string{"Snuff: 2d6 hit points"}},
		{"Spark", "{@hitYourSpellAttack}. {@h}{@damage 1d8 + 2 + summonSpellLevel} plus your Wisdom modifier Fire damage.",
			[]string{"Spark to hit: 1d20+4", "Spark damage: 1d8+5 fire (plus your Wisdom modifier)"}},
		{"Ember", "{@hit 3} {@h}{@damage 1d6 + PB} fire damage.", []string{"Ember to hit: 1d20+3", "Ember damage: 1d6 fire (plus your proficiency bonus)"}},
		{"Odd", "It rolls {@dice 2d4 × 10} and {@damage lots} cold damage.", nil},
	} {
		m := &body.Monster{Actions: entries.Nodes{entries.Entries{Name: x.name, Children: entries.Nodes{entries.Text(x.text)}}}}
		var got []string
		for _, r := range MonsterRolls(m, Creature{SpellLevel: 3, Attack: &four}) {
			got = append(got, rollText(r))
		}
		if strings.Join(got, "\n") != strings.Join(x.want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", x.name, got, x.want)
		}
	}
	// Only its summoner knows the modifiers, and the proficiency bonus.
	m := &body.Monster{Actions: entries.Nodes{entries.Text("{@h}{@damage 1d8 + 2 + PB} + your Wisdom modifier fire damage.")}}
	if got := MonsterRolls(m, Creature{PB: 3, Mods: &[6]int{Wis: 4}}); len(got) != 1 || rollText(got[0]) != "Action damage: 1d8+9 fire" {
		t.Errorf("a companion's: %+v", got)
	}
}

func TestMonsterNumbers(t *testing.T) {
	two := 2
	m := &body.Monster{HP: body.HitPoints{Formula: "3d8 + 6"}, Initiative: &body.Initiative{AdvantageMode: "adv"},
		Saves: []body.Bonus{{Name: "dex", Value: "+5"}, {Name: "wis", Value: "+1 plus PB"}}, Skills: []body.Bonus{{Name: "sleight of hand", Value: "+7"}}}
	for i := range 5 {
		m.Abilities[i].Score = 14
	}
	m.Abilities[5].Special = "—"
	got := map[string]string{}
	for _, r := range MonsterRolls(m, Creature{Initiative: &two, PB: 2}) {
		got[r.Name] = r.Dice.String()
	}
	for name, want := range map[string]string{"Dexterity save": "1d20+5", "Strength save": "1d20+2", "Wisdom save": "1d20+3", "Charisma save": "",
		"Sleight of Hand": "1d20+7", "Stealth": "1d20+2", "Persuasion": "", "Initiative": "1d20+2 advantage", "Hit points": "3d8+6"} {
		if got[name] != want {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
}
