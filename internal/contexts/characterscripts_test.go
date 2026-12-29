package contexts

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tntui/internal/character"
	"tntui/internal/tui"
)

// playedChar opens the app on a character, in the tracker.
func playedChar(t *testing.T, change func(c *character.Character)) (*tui.App, *Characters) {
	t.Helper()
	env := envFrom(t, srdDir(t))
	env.CharacterDir = t.TempDir()
	c := character.New("Grom", "2024")
	c.Abilities = character.Scores{16, 14, 14, 10, 10, 10}
	change(c)
	data, err := c.Encode(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.CharacterDir, "grom.yaml"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	a := appFrom(env, 150, 46)
	typeKeys(a, ":characters", "enter", "enter")
	return a, a.Context().(*Characters)
}

func row(t *testing.T, c *Characters, label string) {
	t.Helper()
	for i, r := range c.rows {
		if strings.TrimSpace(r.label) == label {
			c.play.Cursor = i
			return
		}
	}
	t.Fatalf("no row %q", label)
}

func TestRelentlessRage(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Barbarian|XPHB", Level: 11}}
		c.Play.Active = []string{"Rage"}
	})
	typeKeys(a, "-", "9", "9", "9", "enter") // dead outright
	if c.prompt != nil || c.sheet.HP() != 0 {
		t.Fatalf("prompt %+v, HP %d", c.prompt, c.sheet.HP())
	}
	typeKeys(a, "+", "3", "0", "enter", "-", "3", "0", "enter")
	screenHas(t, screen(a), "Relentless Rage: Constitution save, DC 10", "enter rolls 1d20+6")
	theDice(t, 4, 8)
	typeKeys(a, "enter")
	screenHas(t, screen(a), "1d20+6: 10 = 4 + 6")
	screenHas(t, screen(a), "Relentless Rage: hit points 0 → 22")
	typeKeys(a, "-", "2", "2", "enter")
	screenHas(t, screen(a), "DC 15")
	typeKeys(a, "enter") // 14: failed
	if c.prompt != nil || c.sheet.HP() != 0 || onlyChar(t, c).Play.Remembered == nil {
		t.Errorf("prompt %+v, HP %d", c.prompt, c.sheet.HP())
	}
	typeKeys(a, "S", "enter")
	screenHas(t, screen(a), "Grom finished a long rest")
	if r := onlyChar(t, c).Play.Remembered; r != nil {
		t.Errorf("still remembers %v", r)
	}
}

// What costs something waits for a yes.
func TestRelentlessEndurance(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Fighter|XPHB", Level: 1}}
		c.Species = "Orc|XPHB"
	})
	fall := func() { typeKeys(a, "-", "1", "2", "enter") }
	fall()
	screenHas(t, screen(a), "Relentless Endurance −1, hit points 0 → 1")
	typeKeys(a, "esc")
	if c.sheet.HP() != 0 || len(c.entry.C.Play.Uses) != 0 {
		t.Errorf("after a no: HP %d, %v", c.sheet.HP(), c.entry.C.Play.Uses)
	}
	typeKeys(a, "+", "9", "enter")
	fall()
	typeKeys(a, "enter")
	if ch := onlyChar(t, c); c.sheet.HP() != 1 || ch.Play.Uses["Relentless Endurance"] != 1 {
		t.Errorf("after a yes: HP %d, %v", c.sheet.HP(), ch.Play.Uses)
	}
	fall()
	if c.prompt != nil {
		t.Errorf("asked again: %+v", c.prompt)
	}
}

func TestSecondWind(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Fighter|XPHB", Level: 5}}
		c.Play.Damage = 20
	})
	hp := c.sheet.HP()
	row(t, c, "Heal")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Second Wind: Heal: Roll 1d10 + 5")
	typeKeys(a, "x", "enter") // asked again
	screenHas(t, screen(a), "Roll 1d10 + 5")
	typeKeys(a, "esc")
	if len(c.entry.C.Play.Uses) != 0 || len(c.queue) != 0 {
		t.Errorf("called off: %v", c.entry.C.Play.Uses)
	}
	typeKeys(a, "enter", "1", "1", "enter")
	if c.sheet.HP() != hp+11 || c.entry.C.Play.Uses["Second Wind"] != 1 {
		t.Errorf("HP %d → %d, %v", hp, c.sheet.HP(), c.entry.C.Play.Uses)
	}
	c.entry.C.Play.Uses["Second Wind"] = 9
	c.recompute()
	row(t, c, "Heal")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "not enough left: Second Wind")
}

func TestCast(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Wizard|XPHB", Level: 3}}
		c.Spells = []character.Spell{{Spell: "Fire Bolt|XPHB"}, {Spell: "Blur|XPHB"}}
	})
	typeKeys(a, "C", "enter")
	screenHas(t, screen(a), "cast Fire Bolt", "Roll for Fire Bolt", "Fire Bolt to hit", "1d10 fire")
	theDice(t, 20, 4, 5)
	typeKeys(a, "enter")
	screenHas(t, screen(a), "natural 20", "2d10 fire critical")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Fire Bolt damage, critical: 9 =")
	typeKeys(a, "esc")
	typeKeys(a, "C", "j")
	screenHas(t, screen(a), "Blur · level 2")
	typeKeys(a, "enter", "enter")
	if p := onlyChar(t, c).Play; p.Slots[2] != 1 || p.Concentrating != "Blur" {
		t.Errorf("%+v", p)
	}
	typeKeys(a, "C", "j", "enter")
	c.prompt.text = "1"
	typeKeys(a, "enter")
	screenHas(t, screen(a), "no level 1 slot left for it")
	typeKeys(a, "i", "1", "4", "enter")
	screenHas(t, screen(a), "initiative 14")
}

func TestConcentration(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Wizard|XPHB", Level: 5}}
		c.Play.Concentrating = "Blur"
	})
	spell := func() string { return onlyChar(t, c).Play.Concentrating }
	typeKeys(a, "-", "3", "enter")
	screenHas(t, screen(a), "Keep up Blur: Constitution save, DC 10", "enter rolls 1d20")
	typeKeys(a, "12", "enter")
	screenHas(t, screen(a), "still concentrating on Blur")
	typeKeys(a, "-", "1", "enter", "esc") // nothing to save against
	if spell() != "Blur" || c.prompt != nil {
		t.Errorf("%q", spell())
	}
	theDice(t, 1)
	typeKeys(a, "-", "1", "enter", "enter")
	screenHas(t, screen(a), "Blur ends")
	if spell() != "" {
		t.Errorf("%q", spell())
	}
	typeKeys(a, "-", "1", "enter")
	if c.prompt != nil {
		t.Error("asks without a spell")
	}
	again := func(p character.Play) {
		c.entry.C.Play = p
		c.save()
	}
	again(character.Play{Concentrating: "Blur"})
	typeKeys(a, "-", "999", "enter")
	screenHas(t, screen(a), "Blur ends: 0 hit points")
	if c.prompt != nil || spell() != "" {
		t.Errorf("%+v", c.prompt)
	}
	again(character.Play{Concentrating: "Blur"})
	typeKeys(a, "c")
	for i, n := range c.picker.names {
		if n == "Stunned" {
			for range i {
				typeKeys(a, "j")
			}
		}
	}
	typeKeys(a, "enter")
	if spell() != "Blur" {
		t.Error("ended with the list still open")
	}
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Blur ends: Stunned")
}

// A script that keeps the character up comes before concentration.
func TestConcentrationAfterScripts(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Species = "Orc|XPHB" // Relentless Endurance
		c.Classes = []character.Class{{Class: "Wizard|XPHB", Level: 5}}
		c.Play.Concentrating = "Blur"
	})
	hp := c.sheet.HP()
	typeKeys(a, "-", strconv.Itoa(hp), "enter")
	if c.prompt == nil || !strings.Contains(screen(a), "Relentless") {
		t.Fatal(screen(a))
	}
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Keep up Blur: Constitution save, DC")
	if c.sheet.HP() != 1 {
		t.Errorf("%d hit points", c.sheet.HP())
	}
}
