package contexts

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"tntui/internal/character"
	"tntui/internal/dice"
)

// theDice makes the next dice show these faces.
func theDice(t *testing.T, faces ...int) {
	t.Helper()
	was := rollDie
	rollDie = dice.Roller(func(n int) int {
		if len(faces) == 0 {
			t.Error("rolled more than expected")
			return 0
		}
		f := faces[0]
		faces = faces[1:]
		if f > n {
			t.Errorf("a d%d can't show %d", n, f)
		}
		return f - 1
	})
	t.Cleanup(func() {
		rollDie = was
		if len(faces) > 0 {
			t.Errorf("not rolled: %v", faces)
		}
	})
}

func asFighter(level int) func(c *character.Character) {
	return func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Fighter|XPHB", Level: level}}
		c.Equipment = []character.Item{{Item: "Longsword|XPHB", Equipped: true}}
	}
}

// r in the Abilities step rolls all six scores, highest first, and asks
// before it or the standard array replaces them.
func TestRollAbilities(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	typeKeys(a, ":new character", "enter", "Mialee", "enter")
	c.build.goTo(slices.IndexFunc(buildSteps, func(s buildStep) bool { return s.key == "abilities" }))
	theDice(t, 1, 2, 3, 4, 6, 6, 6, 1, 1, 1, 1, 1, 5, 5, 5, 5, 2, 6, 2, 4, 3, 3, 3, 6, // 9 18 3 15 12 12
		4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5)
	typeKeys(a, "a", "r") // the array isn't asked about
	want := character.Scores{18, 15, 12, 12, 9, 3}
	if got := onlyChar(t, c).Abilities; got != want {
		t.Fatalf("rolled %v", got)
	}
	screenHas(t, screen(a), "Rolled 9, 18, 3, 15, 12, 12")
	typeKeys(a, "r")
	screenHas(t, screen(a), "Roll all six scores again?", "enter replaces 18 15 12 12 9 3")
	typeKeys(a, "esc", "a")
	screenHas(t, screen(a), "Use the standard array?")
	typeKeys(a, "esc", "J")
	want[0], want[1] = want[1], want[0]
	if got := onlyChar(t, c).Abilities; got != want {
		t.Fatalf("esc lost the scores: %v", got)
	}
	typeKeys(a, "r", "enter")
	if got := onlyChar(t, c).Abilities; got != (character.Scores{15, 12, 12, 12, 12, 12}) {
		t.Fatalf("rolled again %v", got)
	}
	typeKeys(a, "a", "enter")
	if got := onlyChar(t, c).Abilities; got != standardArray {
		t.Fatalf("the array %v", got)
	}
}

// R in the Hit points step rolls the levels that have the average, and
// leaves the first and those rolled before.
func TestRollHitPoints(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Fighter|XPHB", Level: 5, HP: []int{0, 0, 9}}, {Class: "Wizard|XPHB", Level: 2}}
	})
	typeKeys(a, ":edit", "enter")
	c.build.goTo(slices.IndexFunc(buildSteps, func(s buildStep) bool { return s.key == "hp" }))
	theDice(t, 3, 10, 1, 6, 2) // fighter 2, 4 and 5, wizard 1 and 2
	typeKeys(a, "n", "N", "R")
	screenHas(t, screen(a), "Rolled 5 levels, lowest first: 3, 10, 1, 6, 2")
	hp := func() string { return fmt.Sprint(c.entry.C.Classes[0].HP, c.entry.C.Classes[1].HP) }
	if hp() != "[0 3 9 10 1] [6 2]" {
		t.Fatalf("rolled %s", hp())
	}
	if want := 10 + 3 + 9 + 10 + 1 + 6 + 2; c.sheet.MaxHP-7*c.sheet.Mods[character.Con] != want {
		t.Errorf("max %d with Con %+d", c.sheet.MaxHP, c.sheet.Mods[character.Con])
	}
	typeKeys(a, "R") // rolls nothing again
	if screenHas(t, screen(a), "no level has the average"); hp() != "[0 3 9 10 1] [6 2]" {
		t.Errorf("rolled again: %s", hp())
	}
}

func TestRollBox(t *testing.T) {
	a, c := playedChar(t, asFighter(5))
	typeKeys(a, "r")
	screenHas(t, screen(a), "Attacks", "Longsword to hit", "1d20+6", "tab advantage", "enter rolls")

	// A 20 to hit goes on to the damage, as a critical hit.
	theDice(t, 20, 3, 8, 12, 5, 4, 19)
	typeKeys(a, "long", "enter")
	screenHas(t, screen(a), "Longsword to hit: 26 = 20 + 6 · natural 20", "2d8+3 slashing critical", "tab critical hit")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Longsword damage, critical: 14 = [3 8] + 3")
	if c.roller.crit || c.roller.rolls[c.roller.shown[c.roller.cursor]].Name != "Longsword to hit" {
		t.Error("not back at the attack")
	}
	// Tab gives a check advantage, for one roll.
	for range "long" {
		typeKeys(a, "backspace")
	}
	typeKeys(a, "ste", "tab")
	screenHas(t, screen(a), "Stealth", "1d20+2 advantage")
	typeKeys(a, "enter", "enter")
	screenHas(t, screen(a), "Stealth: 14 = 12 (5) + 2", "Stealth: 6 = 4 + 2")
	// And again disadvantage, which a feature's dice can't have.
	typeKeys(a, "tab", "tab")
	screenHas(t, screen(a), "1d20+2 disadvantage")
	typeKeys(a, "tab", "enter", "esc")
	if c.roller != nil || c.CapturesInput() {
		t.Error("still open")
	}
	// Opened again, the last rolls are still there.
	typeKeys(a, "r")
	screenHas(t, screen(a), "Stealth: 21 = 19 + 2")
	typeKeys(a, "nothing like it", "enter", "tab")
	screenHas(t, screen(a), "nothing by that name")
}

func TestDeathSave(t *testing.T) {
	a, c := playedChar(t, func(ch *character.Character) { asFighter(5)(ch); ch.Play.Damage = 999 })
	p := &c.entry.C.Play
	theDice(t, 1, 10, 9, 20)
	typeKeys(a, "r")
	screenHas(t, screen(a), "Dying", "Death save")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Death save: 1 · natural 1 · two failures: 2 of 3")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Death save: 10 · made: 1 of 3")
	if p.DeathFailure != 2 || p.DeathSuccess != 1 {
		t.Errorf("%d failed, %d made", p.DeathFailure, p.DeathSuccess)
	}
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Death save: 9 · dead")
	p.DeathFailure = 0
	c.recompute()
	c.roller.load()
	typeKeys(a, "enter")
	screenHas(t, screen(a), "back up with 1 hit point")
	if c.sheet.HP() != 1 || strings.Contains(screen(a), "Dying") || p.DeathSuccess != 0 {
		t.Errorf("HP %d, %d made", c.sheet.HP(), p.DeathSuccess)
	}
}

// Prompts for a number roll it, if asked to, or take what's typed.
func TestRollPrompts(t *testing.T) {
	a, c := playedChar(t, func(ch *character.Character) { asFighter(5)(ch); ch.Play.Damage = 30 })
	hp := c.sheet.HP()
	theDice(t, 7, 3, 4, 6, 2, 11, 5)
	row(t, c, "Heal")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "enter rolls 1d10+5 · or type the total")
	typeKeys(a, "enter") // Second Wind
	screenHas(t, screen(a), "1d10+5: 12 = 7 + 5")
	if c.sheet.HP() != hp+12 {
		t.Errorf("healed %d", c.sheet.HP()-hp)
	}
	typeKeys(a, "-", "2d6+1", "enter")
	screenHas(t, screen(a), "2d6+1: 8 = [3 4] + 1")
	if c.sheet.HP() != hp+4 {
		t.Errorf("then hurt: %+d", c.sheet.HP()-hp)
	}
	typeKeys(a, "-", "enter") // nothing to roll by itself
	screenHas(t, screen(a), "not a number")
	typeKeys(a, "s", "2", "enter")
	screenHas(t, screen(a), "enter rolls 2d10 ·")
	typeKeys(a, "enter")
	if c.sheet.HP() != hp+4+8+4 || c.sheet.HitDiceLeft() != 3 {
		t.Errorf("rested: %+d, %d hit dice", c.sheet.HP()-hp, c.sheet.HitDiceLeft())
	}
	typeKeys(a, "i", "enter")
	screenHas(t, screen(a), "initiative 13")
	// Hit points of a level: rolled, typed, or the average again.
	typeKeys(a, ":edit", "enter")
	c.build.goTo(0)
	for c.build.step().key != "hp" {
		typeKeys(a, "n")
	}
	typeKeys(a, "enter", "enter")
	if got := c.entry.C.Classes[0].HP; len(got) != 5 || got[4] != 5 {
		t.Errorf("hit points %v", got)
	}
	typeKeys(a, "x")
	if got := c.entry.C.Classes[0].HP; got != nil {
		t.Errorf("hit points %v", got)
	}
}

func TestRollCommand(t *testing.T) {
	a, tb := newTables(t, 150, 40)
	theDice(t, 4, 6, 1, 2, 73)
	typeKeys(a, ":roll", "enter")
	screenHas(t, screen(a), "roll what?")
	typeKeys(a, ":roll 2d6 + 3", "enter")
	screenHas(t, screen(a), "2d6+3: 13 = [4 6] + 3")
	typeKeys(a, ":roll", "enter")
	screenHas(t, screen(a), "2d6+3: 6 = [1 2] + 3")
	typeKeys(a, ":roll 2x6", "enter")
	screenHas(t, screen(a), "can't read the dice")
	// A table's own dice.
	typeKeys(a, "/forest level:5", "enter", "r")
	screenHas(t, screen(a), "Roll █ enter rolls it")
	typeKeys(a, "enter")
	if got := tb.rowTitle(); got != "Roll 72–73" || a.Focused() != "table" {
		t.Errorf("rolled 73: %s in %s", got, a.Focused())
	}
	screenHas(t, screen(a), "1d100: 73")
	typeKeys(a, "enter")
	if a.Focused() != "detail" {
		t.Errorf("enter then went to %s", a.Focused())
	}
}

func TestRollForMonster(t *testing.T) {
	a := appFrom(envFrom(t, srdDir(t)), 150, 46)
	typeKeys(a, ":monsters", "enter", "/adult black dragon", "enter", "r")
	screenHas(t, screen(a), "Roll for Adult Black Dragon", "Actions")
	m := a.Context().(*Monsters)
	name := func() string { return m.roller.rolls[m.roller.shown[m.roller.cursor]].Name }
	theDice(t, 20, 1, 2, 3, 4, 5, 6, 5, 4, 9, 12)
	typeKeys(a, "rend", "enter")
	screenHas(t, screen(a), "natural 20", "4d6+6 slashing + 2d8 acid critical")
	if name() != "Rend damage" {
		t.Errorf("at %s", name())
	}
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Rend damage, critical: 27 = 16 slashing [1 2 3 4 + 6] + 11 acid [5 6]")
	if name() != "Rend to hit" {
		t.Errorf("then at %s", name())
	}
	for range "rend" {
		typeKeys(a, "backspace")
	}
	typeKeys(a, "recharge", "enter", "enter")
	screenHas(t, screen(a), "Acid Breath recharge: 5 · it's back", "Acid Breath recharge: 4 · not yet: it needs 5")
	typeKeys(a, "esc", "r", "strength save", "tab", "enter")
	screenHas(t, screen(a), "(9) 12 +")
	typeKeys(a, "esc")
	if m.CapturesInput() {
		t.Error("still open")
	}
}

// A companion's box is its own, with the character's numbers.
func TestRollForCompanion(t *testing.T) {
	a, c := playedChar(t, func(ch *character.Character) {
		asFighter(5)(ch)
		ch.Companions = []character.Companion{{Creature: "Wolf|XMM", Name: "Ash"}}
	})
	for i, r := range c.rows {
		if r.friend != nil {
			c.play.Cursor = i
		}
	}
	typeKeys(a, "r")
	screenHas(t, screen(a), "Roll for Ash", "Bite to hit")
	theDice(t, 10)
	typeKeys(a, "enter", "esc")
	if c.roller != nil {
		t.Error("still open")
	}
}

func TestRollInTables(t *testing.T) {
	a, tb := newTables(t, 150, 40)
	typeKeys(a, "/forest level:5", "enter", "enter", "8", "R")
	screenHas(t, screen(a), "Roll for Goblin Boss")
	typeKeys(a, "esc", "n", "n", "R")
	if tb.roller == nil || tb.roller.title != "Roll for Goblin" {
		t.Errorf("%+v", tb.roller)
	}
	typeKeys(a, "8", "esc") // to the box, not the table
	if tb.roller != nil || tb.rowTitle() != "Roll 8" {
		t.Errorf("table at %s", tb.rowTitle())
	}
}

func TestRollForSpell(t *testing.T) {
	a := appFrom(envFrom(t, srdDir(t)), 150, 46)
	typeKeys(a, ":spells", "enter", "/fireball level:3", "enter", "r")
	screenHas(t, screen(a), "Roll for Fireball · level 3", "8d6 fire", "←/→ level")
	typeKeys(a, "left", "right", "right")
	screenHas(t, screen(a), "level 5", "10d6 fire")
	theDice(t, 1, 2, 3, 4, 5, 6, 1, 2, 3, 4)
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Fireball damage: 31 =")
	typeKeys(a, "esc", "esc", "/=light", "enter", "r")
	if s := a.Context().(*Spells); s.CapturesInput() {
		t.Error("a box for a spell without dice")
	}
}

// Casting opens the box, at the slot's level and with the caster's modifier.
func TestRollAfterCast(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Cleric|XPHB", Level: 3}}
		c.Spells = []character.Spell{{Spell: "Cure Wounds|XPHB"}, {Spell: "Bless|XPHB"}}
	})
	typeKeys(a, "C", "j", "enter")
	c.prompt.text = "2"
	typeKeys(a, "enter")
	if c.roller == nil {
		t.Fatal(screen(a))
	}
	want := "4d8"
	if m := c.sheet.Mods[character.Wis]; m > 0 {
		want += "+"
	}
	screenHas(t, screen(a), "Roll for Cure Wounds · level 2", want, "healing")
	if p := onlyChar(t, c).Play; p.Slots[2] != 1 {
		t.Errorf("%+v", p.Slots)
	}
}

// What a feature adds to one roll of a casting goes once it's been rolled.
func TestRollOnceACasting(t *testing.T) {
	a, c := playedChar(t, func(c *character.Character) {
		c.Classes = []character.Class{{Class: "Wizard|XPHB", Subclass: "Evoker|XPHB", Level: 10}}
		c.Abilities[character.Int] = 16
		c.Spells = []character.Spell{{Spell: "Scorching Ray|XPHB"}}
	})
	typeKeys(a, "C", "enter", "enter")
	if c.roller == nil {
		t.Fatal(screen(a))
	}
	screenHas(t, screen(a), "2d6+3 fire")
	theDice(t, 10, 2, 3, 11, 4, 5)
	typeKeys(a, "enter")
	screenHas(t, screen(a), "+3 Empowered Evocation, once a casting")
	typeKeys(a, "enter")
	screenHas(t, screen(a), "Scorching Ray damage: 8 =")
	if strings.Contains(screen(a), "2d6+3") {
		t.Error("still added:\n" + screen(a))
	}
	typeKeys(a, "enter", "enter")
	screenHas(t, screen(a), "Scorching Ray damage: 9 =")
	typeKeys(a, "esc", "C", "enter", "enter")
	screenHas(t, screen(a), "2d6+3 fire")
}

func TestRollWithConditions(t *testing.T) {
	a, c := playedChar(t, func(ch *character.Character) {
		asFighter(5)(ch)
		ch.Play.Conditions = []string{"Paralyzed|XPHB", "Poisoned|XPHB"}
	})
	typeKeys(a, "r", "dexterity save")
	screenHas(t, screen(a), "fails: Paralyzed")
	theDice(t)
	typeKeys(a, "tab", "enter")
	screenHas(t, screen(a), "Dexterity save: fails (Paralyzed)")
	typeKeys(a, "esc", "r", "longsword to hit")
	screenHas(t, screen(a), "1d20+6 disadvantage", "disadvantage: Poisoned; Paralyzed: can't act")
	typeKeys(a, "esc")
	c.entry.C.Play.Conditions = nil
	c.recompute()
	typeKeys(a, "r", "longsword to hit")
	if s := screen(a); strings.Contains(s, "disadvantage") {
		t.Error(s)
	}
}
