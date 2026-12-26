package contexts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/tui"
)

func charApp(tb testing.TB, packs string) (*tui.App, *Characters) {
	tb.Helper()
	env := envFrom(tb, packs)
	env.CharacterDir = filepath.Join(tb.TempDir(), "characters")
	a := appFrom(env, 150, 46)
	typeKeys(a, ":characters", "enter")
	return a, a.Context().(*Characters)
}

func onlyChar(t *testing.T, c *Characters) *character.Character {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(c.store.Dir, "*.yaml"))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	ch, err := character.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// A 2024 wizard from a name to play, with only the SRD. Every step is in
// the file as soon as it's made.
func TestBuildCharacter2024(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	screenHas(t, screen(a), "No characters yet")
	typeKeys(a, ":new character", "enter", "Mialee", "enter")
	typeKeys(a, "enter")                     // 2024 rules, chosen already
	typeKeys(a, "/wizard", "enter", "enter") // class
	typeKeys(a, "j", "j", "enter")           // level 3
	typeKeys(a, "enter", "5", "enter", "n")  // hit points: 5 rolled at level 3
	typeKeys(a, "/evo", "enter", "enter")    // subclass
	typeKeys(a, "/elf", "enter", "enter")    // species
	typeKeys(a, "/sage", "enter", "enter")   // background
	if ch := onlyChar(t, c); ch.Describe() != "Elf Wizard 3" || ch.Classes[0].Subclass != "Evoker|XPHB" || ch.Background != "Sage|XPHB" {
		t.Fatalf("so far: %+v", ch)
	}
	// Abilities: the array, Str swapped down to where Int is, then Int +2
	// and Con +1 from the background.
	typeKeys(a, "a", "J", "J", "J", "l", "+", "+", "k", "+")
	ch := onlyChar(t, c)
	if ch.Abilities != (character.Scores{14, 13, 12, 15, 10, 8}) || ch.Origin != (character.Scores{0, 0, 1, 2}) {
		t.Fatalf("abilities %v origin %v", ch.Abilities, ch.Origin)
	}
	typeKeys(a, "n", "/insight", "enter", " ", "n") // a skill
	if ch = onlyChar(t, c); strings.Join(ch.Skills, ",") != "Arcana,History,Insight" || len(ch.Feats) != 1 {
		t.Fatalf("skills %v feats %v", ch.Skills, ch.Feats)
	}
	typeKeys(a, "n", "n", "/fire bolt", "enter", " ", "esc", "/fireball", "enter")
	screenHas(t, screen(a), "nothing here") // level 3 spells are out of reach
	typeKeys(a, "esc", "/magic missile", "enter", " ")
	typeKeys(a, "n", "/dagger", "enter", "enter", "esc", "g", "enter", "q")
	ch = onlyChar(t, c)
	if len(ch.Spells) != 2 || ch.Spells[0].Spell != "Fire Bolt|XPHB" || len(ch.Equipment) != 1 || !ch.Equipment[0].Equipped {
		t.Fatalf("spells %v equipment %v", ch.Spells, ch.Equipment)
	}
	// HP 6+1, 4+1, 5+1.
	scr := screen(a)
	screenHas(t, scr, "HP 18 / 18", "save DC 13", "Magic Missile", "Dagger", "Insight", "Still to do")

	// In play.
	typeKeys(a, "2", "-", "9", "enter", "t", "4", "enter", "-", "6", "enter")
	if p := onlyChar(t, c).Play; p.Damage != 11 || p.TempHP != 0 {
		t.Fatalf("play %+v", p)
	}
	typeKeys(a, "j", "j", " ", " ", " ", "h") // level 1 slots
	if p := onlyChar(t, c).Play; p.Slots[1] != 2 {
		t.Fatalf("slots %v", p.Slots)
	}
	typeKeys(a, "a", "Lucky charm 3 short", "enter")
	screenHas(t, screen(a), "Lucky charm")
	typeKeys(a, "s", "2", "enter", "7", "enter") // 7 + 2×1
	if p := onlyChar(t, c).Play; p.Damage != 2 || p.HitDice["d6"] != 2 {
		t.Fatalf("after a short rest: %+v", p)
	}
	typeKeys(a, "c", " ", "esc")
	if p := onlyChar(t, c).Play; len(p.Conditions) != 1 {
		t.Fatalf("conditions %v", p.Conditions)
	}
	typeKeys(a, "S", "enter")
	if p := onlyChar(t, c).Play; p.Damage != 0 || len(p.Slots) != 0 || len(p.HitDice) != 0 {
		t.Fatalf("after a long rest: %+v", p)
	}
	typeKeys(a, "U")
	if ch = onlyChar(t, c); ch.Level != 4 {
		t.Fatalf("level %d", ch.Level)
	}
	screenHas(t, screen(a), "Wizard 4")
	if _, err := os.Stat(c.entry.Path + ".bak"); err != nil {
		t.Error(err)
	}
}

// 2014 rules: the race's increases are filled in, and subraces are chosen.
func TestBuildCharacter2014(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	typeKeys(a, "n", "Tordek", "enter", "j", "enter", "/fighter", "enter", "enter", "enter", "n", "n", "/dwarf (hill", "enter", "enter")
	ch := onlyChar(t, c)
	if ch.Rules != "2014" || ch.Classes[0].Class != "Fighter|PHB" || ch.Origin != (character.Scores{0, 0, 2, 0, 1}) {
		t.Fatalf("%+v", ch)
	}
	// The edition shown elsewhere doesn't change what a 2014 character has.
	typeKeys(a, "e") // 2024 only
	c.build.goTo(1)
	if rows := c.build.rows; len(rows) != 12 {
		t.Errorf("%d classes offered", len(rows))
	}
	typeKeys(a, "q", "n", "Other", "enter") // starts with the edition shown
	if c.entry.C.Rules != "2024" {
		t.Error(c.entry.C.Rules)
	}
}

func writeChar(t *testing.T, c *Characters, name, text string) {
	t.Helper()
	if err := os.MkdirAll(c.store.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.store.Dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Files someone shared show up at once. What can't be opened says why, what
// needs other books says which, and neither is changed by looking.
func TestSharedCharacters(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	brew := "format: tntui-character\nversion: 1\nname: Bo\nrules: '2024'\nsources: [{id: HB, name: My brew, homebrew: true}]\n" +
		"species: Moth|HB\nclasses: [{class: Wizard|XPHB, level: 2}]\nabilities: {str: 10}\nspells: [{spell: Moon Dust|HB}]\n"
	writeChar(t, c, "a.yaml", "format: tntui-character\nversion: 99\n")
	writeChar(t, c, "b.yaml", brew)
	writeChar(t, c, "c.yaml", "just: some yaml")
	typeKeys(a, "j") // any key picks them up
	seen := ""
	typeKeys(a, "k", "k", "k")
	for range 4 {
		seen += screen(a)
		typeKeys(a, "-", "3", "enter")
		ctrlE(a)
		typeKeys(a, "esc", "esc", "1", "j")
	}
	seen += screen(a)
	screenHas(t, seen, "can't be opened", "Update tntui", "not a tntui character", "My brew (HB), homebrew", "Moth", "Moon Dust")
	if got, _ := os.ReadFile(filepath.Join(c.store.Dir, "a.yaml")); string(got) != "format: tntui-character\nversion: 99\n" {
		t.Errorf("changed: %s", got)
	}
}

// Links on the sheet open their card and esc comes back; a reload of the
// packs keeps the character and the builder's step.
func TestCharacterLinksAndReload(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Wizard|XPHB, level: 5}]\n"+
		"abilities: {int: 16}\nspells: [{spell: Fireball|XPHB}]\n")
	typeKeys(a, "3")
	screen(a)
	typeKeys(a, "]", "enter")
	if a.Context().Name() == "characters" {
		t.Fatal("the link wasn't followed")
	}
	typeKeys(a, "esc")
	if a.Context().Name() != "characters" {
		t.Fatalf("esc went to %s", a.Context().Name())
	}
	typeKeys(a, ":edit", "enter", "j", "j")
	a.Reload = func(old *catalog.Catalog, changed []string) (*tui.Registry, error) {
		cat, err := old.Reload(changed)
		if err != nil {
			return nil, err
		}
		env := NewEnv(cat)
		env.CharacterDir = c.env.CharacterDir
		return Registry(env), nil
	}
	sendMsg(a, tui.ReloadMsg{Changed: []string{"SRD52.pack"}})
	after := a.Context().(*Characters)
	if after == c || after.build == nil || after.build.step().key != "level" || after.entry.C.Name != "Vex" {
		t.Fatalf("after a reload: %+v", after.build)
	}
}

// Whatever keys are pressed, on any size of screen, nothing breaks.
func TestCharacterKeysAnywhere(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nclasses: [{class: Warlock|XPHB, subclass: Fiend|XPHB, level: 9}]\n")
	keys := []string{"j", "k", "enter", " ", "x", "p", "o", "a", "h", "l", "-", "+", "J", "K", "t", "/", "z", "esc", "n", "N", "G", "g", "tab", "s", "S", "c", "U"}
	for i, size := range [][2]int{{150, 46}, {80, 24}, {30, 8}, {5, 3}} {
		a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		x := i + 1
		for range 400 {
			x = (x*1103515245 + 12345) & 0x7fffffff // the same keys every time
			typeKeys(a, keys[x>>8%len(keys)])
			if x>>4%40 == 0 {
				typeKeys(a, "esc", "esc", ":edit", "enter")
			}
			a.Render()
		}
		typeKeys(a, "esc", "esc", "esc")
	}
}

// The builder's largest lists stay within a frame of 16 ms, with every book.
func TestBuilderLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("timing")
	}
	a, c := charApp(t, packsDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nclasses: [{class: Wizard|XPHB, level: 20}]\n")
	typeKeys(a, ":edit", "enter")
	for i, s := range buildSteps {
		if s.key != "equipment" && s.key != "spells" {
			continue
		}
		c.build.goTo(i)
		typeKeys(a, "2")
		best := time.Hour
		for range 5 {
			start := time.Now()
			typeKeys(a, "j", "k")
			a.Render()
			best = min(best, time.Since(start))
		}
		pick := time.Hour
		for range 5 {
			start := time.Now()
			c.recompute()
			a.Render()
			pick = min(pick, time.Since(start))
		}
		t.Logf("%s: move %v, choose %v", s.key, best, pick)
		if best > 16*time.Millisecond || pick > 50*time.Millisecond {
			t.Errorf("%s: move %v, choose %v", s.key, best, pick)
		}
	}
}
