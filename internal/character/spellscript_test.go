package character

import (
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
)

var (
	zap = &body.Spell{Name: "Zap", School: "V", SpellAttack: []string{"R"}, DamageInflict: []string{"fire"}, Classes: []body.SpellClass{{Name: "Wizard"}},
		Entries: entries.Nodes{entries.Text("On a hit, it takes {@damage 1d10} Fire damage.")}}
	twin = &body.Spell{Name: "Twin", School: "C", Level: 2, Entries: entries.Nodes{entries.Text("It takes {@damage 2d6} Fire damage and {@damage 2d6} Radiant damage.")}}
	mend = &body.Spell{Name: "Mend", School: "A", Level: 1, Entries: entries.Nodes{entries.Text("It regains {@dice 2d8} Hit Points.")}}
)

// Strength is 16 in these: +3.
func TestSpellScripts(t *testing.T) {
	for _, x := range []struct {
		script string
		sp     *body.Spell
		slot   int
		want   string
		once   string // when what's added once is spent
	}{
		{`if s.spell_level == 0 and s:on_list("wizard") and s.school == "evocation" and not s.slot then s:add{damage = c.str} end`, zap, 0,
			"Zap damage: 1d10+3 fire (+3 Alert)", ""},
		{`if s:on_list("Cleric") then s:add{damage = 9} end`, zap, 0, "Zap damage: 1d10 fire", ""},
		{`s:add{name = "Glow", damage = 2, types = {"radiant"}, once = true}`, twin, 2, "Twin damage: 2d6 fire + 2d6+2 radiant (+2 Glow, once a casting)", "Twin damage: 2d6 fire + 2d6 radiant"},
		{`if s:deals("cold") then s:add{damage = 9} end if s:deals({"cold", "radiant"}) then s:add{dice = "1d6"} end`, twin, 2, "Twin damage: 3d6 fire + 2d6 radiant (+1d6 Alert)", ""},
		{`s:add{dice = "1d8", type = "Cold"}`, zap, 0, "Zap damage: 1d10 fire + 1d8 cold (+1d8 Alert)", ""},
		{`if s.heals and s.slot then s:add{healing = 2 + s.level, damage = 50} end`, mend, 3, "Mend: 2d8+5 healing (+5 Alert)", ""},
		{`s:add{highest = true}`, mend, 1, "Mend: 16 healing (highest dice Alert)", ""},
		{`s:add{healing = 3} s:add{highest = true}`, mend, 1, "Mend: 19 healing (+3 Alert; highest dice Alert)", ""},
		{`s:add{highest = true}`, zap, 0, "Zap damage: 1d10 fire", ""},
		{`s:add{dice = "1d8", type = "fire"}`, zap, 0, "Zap damage: 1d10+1d8 fire (+1d8 Alert)", ""},
		{`s:add{dice = "1d6", type = "radiant"}`, twin, 2, "Twin damage: 2d6 fire + 3d6 radiant (+1d6 Alert)", ""},
		{`s:add{damage = 0}`, zap, 0, "Zap damage: 1d10 fire", ""},
	} {
		s := withScript(t, "function character.spell(c, s) "+x.script+" end", nil)
		get := func(spent bool) string {
			rolls := s.SpellRolls(x.sp, x.slot, spent)
			return rollText(rolls[len(rolls)-1])
		}
		if got := get(false); got != x.want {
			t.Errorf("%s:\n got %s\nwant %s", x.script, got, x.want)
		}
		if got := get(true); x.once != "" && got != x.once {
			t.Errorf("%s, spent:\n got %s\nwant %s", x.script, got, x.once)
		}
	}
	for src, want := range map[string]string{
		`s:add{damage = "lots"}`:  "damage must be a whole number",
		`s:add{type = "fire"}`:    "type is of the dice",
		`s:add{dice = "many"}`:    "can't read the dice",
		`s:add{harm = 1}`:         `doesn't know "harm"`,
		`if s.colour then end`:    `s has no "colour"`,
		`s:add{damage = 1} c:x()`: `c has no "x"`,
	} {
		s := withScript(t, "function character.spell(c, s) "+src+" end", nil)
		rolls := s.SpellRolls(zap, 0, false)
		if got := rollText(rolls[1]); got != "Zap damage: 1d10 fire" || !strings.Contains(strings.Join(s.Notes, "\n"), want) {
			t.Errorf("%s: %s, %q", src, got, s.Notes)
		}
		if msg := strings.Join(Try("function character.spell(c, s) "+src+" end"), "; "); !strings.Contains(msg, want) {
			t.Errorf("trying %s: %q", src, msg)
		}
	}
}

// A choice of a cantrip offers those known that deal damage, and assumes the
// only one.
func TestChooseCantrip(t *testing.T) {
	src := `function character.choices(c) c:choose{what = "cantrip", from = {"Wizard"}} end
		function character.spell(c, s) if c:chose(s.name) then s:add{damage = 1} end end`
	know := func(names ...string) *Sheet {
		return withScript(t, src, func(c *Character) {
			for _, n := range names {
				c.Spells = append(c.Spells, Spell{Spell: n + "|XPHB"})
			}
		})
	}
	if s := know("Light", "Fireball"); len(s.Choices) != 0 || !strings.Contains(strings.Join(s.Notes, "\n"), "needs a cantrip that deals damage") {
		t.Errorf("%+v %q", s.Choices, s.Notes)
	}
	s := know("Light", "Fire Bolt", "Sacred Flame")
	if len(s.Choices) != 1 || s.Choices[0].Assumed != "Fire Bolt" {
		t.Fatalf("%+v", s.Choices)
	}
	fire := *zap
	fire.Name = "Fire Bolt"
	if got := rollText(s.SpellRolls(&fire, 0, false)[1]); !strings.Contains(got, "1d10+1 fire") {
		t.Error(got)
	}
	if s = know("Fire Bolt", "Ray of Frost"); len(s.Choices) != 1 || s.Choices[0].Assumed != "" || len(s.Choices[0].From) != 2 {
		t.Errorf("%+v", s.Choices)
	}
}

// One feature can stand in for another of its class.
func TestReplace(t *testing.T) {
	src := func(what string) string {
		return `function character.choices(c) c:choose{what = "option", from = {"New", "Old"}}
			if c:chose("New") then c:replace(` + what + `) end end`
	}
	// The feat's group is Feat, so it can only stand in for feats: itself.
	gone := func(what, pick string) bool {
		s := withScript(t, src(what)+` function character.sheet(c) c:bonus("ac", 5) end`, func(c *Character) {
			if pick != "" {
				c.Choices = map[string][]string{"Feat/Alert": {pick}}
			}
		})
		return s.AC == withScript(t, "", nil).AC
	}
	for _, x := range []struct {
		what, pick string
		gone       bool
	}{{`"alert"`, "New", true}, {`{"Other", "Alert"}`, "New", true}, {`"Alert"`, "Old", false}, {`"Alert"`, "", false}, {`"Other"`, "New", false}} {
		if got := gone(x.what, x.pick); got != x.gone {
			t.Errorf("%+v: %v", x, got)
		}
	}
}

func TestGivenBy(t *testing.T) {
	src := `function character.sheet(c) c:grant{spells = {"Fire Bolt|XPHB"}} end
		function character.spell(c, s) if s:given_by("alert") then s:add{damage = 1} end end`
	s := withScript(t, src, nil)
	fire := *zap
	fire.Name = "Fire Bolt"
	if got := rollText(s.SpellRolls(&fire, 0, false)[1]); !strings.Contains(got, "1d10+1 fire") {
		t.Error(got)
	}
	if got := rollText(s.SpellRolls(zap, 0, false)[1]); !strings.Contains(got, "1d10 fire") {
		t.Error(got)
	}
}
