package character

import (
	"slices"
	"strings"
	"testing"
)

func TestTryOn(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("Ember", "2024")
	c.Abilities = Scores{10, 14, 12, 16, 10, 10}
	c.Classes = []Class{{Class: "Wizard|XPHB", Level: 5}}
	c.Species = "Dwarf|XPHB"
	c.Spells = []Spell{{Spell: "Fire Bolt|XPHB"}}
	c.Feats = []string{"Alert|XPHB"}
	try := func(x Trial) *Tried {
		t.Helper()
		got, err := c.TryOn(cat, x)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	has := func(got []string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("no %q in\n%s", w, strings.Join(got, "\n"))
			}
		}
	}
	got := try(Trial{Group: "Feat", Name: "Brew", Sources: []string{"Mine"}, Script: `
		function character.choices(c) c:choose{what = "option", from = {"Bright", "Dim"}} end
		function character.sheet(c)
			c:use{name = "Lamplight", max = c.pb, reset = "long rest"}
			c:grant{languages = {"Elvish"}}
			if c:chose("Bright") then c:bonus("Perception", 1) end
			if c:switch("Lamplight") then c:bonus("ac", 1) end
		end
		function character.spell(c, s) if s.spell_level == 0 then s:add{damage = 2} end end
		function character.actions(c) c:action{name = "Glow", note = "1d4", run = function() end} end`})
	if got.Had || got.Problem != "" || len(got.Picked) != 1 || !strings.Contains(got.Picked[0], "Bright") {
		t.Errorf("%+v", got)
	}
	has(got.Changes, "new: Lamplight: 3 uses, long rest", "new: language: Elvish", "Perception: 1d20 → 1d20+1", "new: action: Glow: 1d4",
		"Fire Bolt damage: 2d10 fire → 2d10+2 fire (+2 Brew)", "new: switch: Lamplight")
	if !slices.Equal(got.On, []string{"Armor Class: 12 → 13"}) {
		t.Errorf("switched on: %q", got.On)
	}
	// Its own feat, in place of what the book says: once, not twice.
	got = try(Trial{Group: "Feat", Name: "Alert", Sources: []string{"XPHB"}, Script: `function character.sheet(c) c:bonus("initiative", 1) end`})
	if !got.Had {
		t.Error("it has it")
	}
	has(got.Changes, "Initiative: 1d20+2 → 1d20+3")
	if len(got.Changes) != 1 {
		t.Errorf("%q", got.Changes)
	}
	// A feature goes by the class's level; what fails is said.
	got = try(Trial{Group: "Wizard", Name: "New Trick", Level: 3, Sources: []string{"Mine"}, Script: `function character.sheet(c) c:bonus("ac", c.level) end`})
	has(got.Changes, "Armor Class: 12 → 17")
	got = try(Trial{Group: "Feat", Name: "Bad", Sources: []string{"Mine"}, Script: `function character.sheet(c) c:nope() end`})
	if !strings.Contains(got.Problem, "nope") || len(got.Changes) > 0 {
		t.Errorf("%+v", got)
	}
	// An item is put on.
	got = try(Trial{Group: "Item", Name: "Cloak of Protection", Sources: []string{"XDMG"}, Script: `function character.sheet(c) c:bonus("ac", 2) end`})
	has(got.Changes, "Armor Class: 12 → 14")
	if len(c.Choices) > 0 || len(c.Equipment) > 0 || len(c.Play.Active) > 0 {
		t.Errorf("the character changed: %+v", c)
	}
}
