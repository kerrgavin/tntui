package contexts

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	typeKeys(a, "n", "/dagger", "enter", "enter", "q") // equipped at once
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
		if s.key != "equipment" && s.key != "spells" && s.key != "companions" {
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

// stepRows opens a builder step and lists its rows.
func stepRows(b *builder, key string) []buildRow {
	for i, s := range buildSteps {
		if s.key == key {
			b.goTo(i)
		}
	}
	return b.rows
}

func todoOf(b *builder, step string) []string {
	var out []string
	for _, t := range b.sheet().Todo {
		if t.Step == step {
			out = append(out, t.Text)
		}
	}
	return out
}

// pickFor makes the choice a reminder asks for, from the list the step shows
// for it. It reports whether there was one.
func pickFor(b *builder, step, todo string) bool {
	if strings.HasPrefix(todo, "use ability score improvements") {
		b.ch().Increases[0] += 2
		b.c.recompute()
		return true
	}
	section, want := "", markOff
	switch {
	case strings.HasPrefix(todo, "choose cantrips"):
		section = "Cantrips"
	case strings.HasPrefix(todo, "choose spells"):
		section = "Level "
	case strings.HasPrefix(todo, "choose a level "):
		section = "Level " + strings.Fields(todo)[3]
	case strings.Contains(todo, "fighting style feat"):
		section = "Fighting style feats"
	case strings.Contains(todo, "from its origin"):
		section = "Origin feats"
	case strings.HasPrefix(todo, "choose expertise"):
		want = markOn
	case step == "options" || step == "features":
		section, _, _ = strings.Cut(todo, ":")
	}
	in := section == ""
	for _, r := range stepRows(b, step) {
		if r.head != "" && section != "" {
			in = !r.top && (strings.HasPrefix(r.head, section) || r.head == "Choose from")
		}
		if in && !r.top && r.cells[0] == want && r.pick != nil {
			r.pick()
			return true
		}
	}
	if want == markOn { // expertise needs more skills to be in
		return pickFor(b, step, "choose skills")
	}
	return false
}

// Every class of both editions goes up in level through the builder's own
// lists, choosing until a step asks for nothing more. Each step can be
// finished, never says there's too much, and shows all that was chosen when
// the builder is opened again.
func TestLevelEveryClass(t *testing.T) {
	for _, packs := range []string{srdDir(t), packsDir(t)} {
		for _, rules := range []string{"2024", "2014"} {
			t.Run(filepath.Base(packs)+" "+rules, func(t *testing.T) {
				t.Parallel()
				levelEveryClass(t, packs, rules)
			})
		}
	}
}

func levelEveryClass(t *testing.T, packs, rules string) {
	_, c := charApp(t, packs)
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '"+rules+"'\nabilities: {int: 16, wis: 16, cha: 16}\n")
	c.sync()
	c.command("edit")
	var classes []string
	for _, r := range stepRows(c.build, "class") {
		classes = append(classes, r.cells[1])
	}
	for i := range classes {
		ch := c.entry.C
		ch.Classes, ch.Spells, ch.Options, ch.Feats, ch.Skills, ch.Expertise, ch.Increases, ch.Choices = nil, nil, nil, nil, nil, nil, character.Scores{}, nil
		c.recompute()
		stepRows(c.build, "class")[i].pick()
		for _, lv := range []int{1, 2, 3, 5, 10, 11, 20} {
			name := classes[i] + " " + strconv.Itoa(lv)
			stepRows(c.build, "level")[lv-1].pick()
			if len(todoOf(c.build, "subclass")) > 0 {
				if rows := stepRows(c.build, "subclass"); len(rows) > 0 {
					rows[0].pick()
				}
			}
			for _, step := range []string{"features", "skills", "feats", "features", "options", "spells"} {
				for tries := 0; tries < 60; tries++ {
					todo := todoOf(c.build, step)
					if len(todo) == 0 || !pickFor(c.build, step, todo[0]) {
						break
					}
				}
				if left := todoOf(c.build, step); len(left) > 0 {
					t.Errorf("%s: %s can't be finished: %v", name, step, left)
				}
			}
			// Closed and opened again, as levelling up does.
			c.build.leave()
			c.build = newBuilder(c, "hp")
			for step, want := range map[string]int{"feats": len(ch.Feats), "options": len(ch.Options), "spells": len(ch.Spells)} {
				n := 0
				for _, r := range stepRows(c.build, step) {
					if r.top && r.cells[0] == markOn {
						n++
					}
				}
				if n != want {
					t.Errorf("%s: %d %s listed of %d", name, n, step, want)
				}
			}
		}
	}
}

// A choice from the other edition's list still shows, and counts, when the
// builder is opened again without that list.
func TestChosenFromTheOtherEdition(t *testing.T) {
	_, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Warlock|XPHB, level: 2}]\n"+
		"species: Elf (High)|PHB\noptions: [Beast Speech|PHB, Agonizing Blast|XPHB, Agonizing Blast|XPHB, Gone|HB]\nfeats: [Gone Too|HB]\n")
	c.sync()
	c.command("edit")
	var heads, tops []string
	for _, r := range stepRows(c.build, "options") {
		if r.head != "" {
			heads = append(heads, r.head)
		}
		if r.top {
			tops = append(tops, r.cells[1])
		}
	}
	if heads[0] != "Eldritch Invocations: 3 of 3 chosen" || !strings.HasPrefix(heads[1], "Not from this class") ||
		strings.Join(tops, ",") != "Beast Speech,Agonizing Blast,Agonizing Blast,Gone" || len(todoOf(c.build, "options")) != 0 {
		t.Errorf("heads %q, chosen %q, todo %v", heads, tops, todoOf(c.build, "options"))
	}
	if r := stepRows(c.build, "species")[0]; r.head != "Chosen" || r.cells[1] != "Elf (High)" || r.cells[0] != markOn {
		t.Errorf("species: %+v", r)
	}
	if r := stepRows(c.build, "feats")[0]; r.cells[1] != "Gone Too" || r.cells[3] != notLoaded {
		t.Errorf("feats: %+v", r)
	}
	// One too many is said, not refused.
	c.entry.C.Options = append(c.entry.C.Options, "Devil's Sight|XPHB")
	c.recompute()
	if got := todoOf(c.build, "options"); len(got) != 1 || !strings.Contains(got[0], "1 more than") {
		t.Errorf("todo: %v", got)
	}
}

// The Details step's armor and weapons are the ones carried, and its
// proficiencies are chosen from lists.
func TestDetailsLists(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Fighter|XPHB, level: 1}]\n"+
		"equipment: [{item: Chain Mail|XPHB}, {item: Longsword|XPHB, equipped: true}, {name: Coin}]\n")
	typeKeys(a, "j", ":edit", "enter")
	stepRows(c.build, "details")
	typeKeys(a, "2")
	open := func(label string) {
		t.Helper()
		for i, r := range c.build.rows {
			if r.cells[1] == label {
				c.build.choices.Cursor = i
				typeKeys(a, "enter")
				return
			}
		}
		t.Fatalf("no %s", label)
	}
	open("Armor")
	screenHas(t, screen(a), "Carried: armor", "Chain Mail")
	typeKeys(a, " ", "esc")
	if !c.entry.C.Equipment[0].Equipped || c.sheet.AC != 16 {
		t.Errorf("AC %d, %+v", c.sheet.AC, c.entry.C.Equipment)
	}
	if r, _ := c.build.row(); r.cells[1] != "Armor" || r.cells[2] != "Chain Mail" {
		t.Errorf("back on %v", r.cells)
	}
	open("Languages")
	typeKeys(a, "/elv", "enter", " ", "esc", "esc")
	open("Saving throws")
	typeKeys(a, "j", " ", "esc")
	if ch := c.entry.C; strings.Join(ch.Proficiencies.Languages, ",") != "Elvish" || strings.Join(ch.Saves, ",") != "dex" {
		t.Errorf("languages %v, saves %v", ch.Proficiencies.Languages, ch.Saves)
	}
}

// Changing the rules moves what was chosen to its other printing.
func TestChangeRules(t *testing.T) {
	_, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Wizard|XPHB, level: 3}]\n"+
		"spells: [{spell: Fireball|XPHB}]\nequipment: [{item: Dagger|XPHB}]\n")
	c.sync()
	c.command("edit")
	stepRows(c.build, "rules")[1].pick()
	ch := c.entry.C
	if ch.Rules != "2014" || ch.Classes[0].Class != "Wizard|PHB" || ch.Spells[0].Spell != "Fireball|PHB" || ch.Equipment[0].Item != "Dagger|PHB" {
		t.Errorf("%+v", ch)
	}
}

// What features let a character pick has a step, passed over when there's
// nothing in it; what a feature gives can't be turned off by hand.
func TestFeatureChoices(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Cleric|XPHB, level: 1}]\n"+
		"abilities: {str: 14, wis: 16}\nequipment: [{item: Longsword|XPHB, equipped: true}]\nchoices: {Bard/Lost Song: [Loud]}\n")
	typeKeys(a, "j", ":edit", "enter")
	stepRows(c.build, "features")
	typeKeys(a, "2")
	screenHas(t, screen(a), "Divine Order (level 1): 0 of 1", "Protector", "Thaumaturge", "Lost Song: Loud")
	typeKeys(a, " ")
	if ch := c.entry.C; strings.Join(ch.Choices["Cleric/Divine Order"], ",") != "Protector" || c.sheet.Attacks[0].Hit != 4 {
		t.Errorf("%v, %+v", ch.Choices, c.sheet.Attacks[0])
	}
	typeKeys(a, "j", "j", " ")
	if len(c.entry.C.Choices) != 1 {
		t.Errorf("the old class's stays: %v", c.entry.C.Choices)
	}
	typeKeys(a, "esc", "q")
	screenHas(t, screen(a), "(Str +2, proficiency +2)")

	// Another class: its choices go, and the step has nothing to stop for.
	c.command("edit")
	for _, r := range stepRows(c.build, "class") {
		if r.cells[1] == "Wizard" {
			r.pick()
		}
	}
	if len(c.entry.C.Choices) != 0 {
		t.Errorf("after changing class: %v", c.entry.C.Choices)
	}
	stepRows(c.build, "subclass")
	c.build.next(1)
	if k := c.build.step().key; k != "species" {
		t.Errorf("next is %s", k)
	}
	c.build.next(-1)
	if k := c.build.step().key; k != "subclass" {
		t.Errorf("back is %s", k)
	}
}

// Rage in the tracker: on spends one and shows on the sheet, and without
// any left it says so.
func TestTrackerSwitch(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	ch := character.New("Krug", "2024")
	ch.Classes = []character.Class{{Class: "Barbarian|XPHB", Level: 1}}
	e, err := c.store.Create(ch, c.env.Catalog)
	if err != nil {
		t.Fatal(err)
	}
	c.choose(e)
	at := func(label string) playRow {
		for i, r := range c.rows {
			if r.label == label {
				c.play.Cursor = i
				return r
			}
		}
		t.Fatalf("no row %s in %+v", label, c.rows)
		return playRow{}
	}
	if r := at("Rage"); r.value != "off −1" {
		t.Errorf("off: %q", r.value)
	}
	c.playKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if r := at("Rage"); r.value != "on" || at("Rages").value != "■□" {
		t.Errorf("on: %q, %q", r.value, at("Rages").value)
	}
	if !strings.Contains(screen(a), "Active Rage") {
		t.Errorf("the sheet doesn't say it's active:\n%s", screen(a))
	}
	at("Rage")
	c.playKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}) // off, on, off
	c.playKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	c.playKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if r := at("Rage"); r.short == "" || at("Rages").value != "□□" {
		t.Errorf("none left: %+v", r)
	}
	at("Rage")
	if c.playKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}); len(c.entry.C.Play.Active) != 0 {
		t.Error("raged without any left")
	}
}

// Arcane Recovery in the tracker asks which slots to get back.
func TestTrackerRegain(t *testing.T) {
	_, c := charApp(t, srdDir(t))
	ch := character.New("Wiz", "2024")
	ch.Classes = []character.Class{{Class: "Wizard|XPHB", Level: 5}}
	ch.Play.Slots = map[int]int{1: 2, 2: 1}
	e, err := c.store.Create(ch, c.env.Catalog)
	if err != nil {
		t.Fatal(err)
	}
	c.choose(e)
	for i, r := range c.rows {
		if r.label == "Arcane Recovery" {
			c.play.Cursor = i
		}
	}
	c.playKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if c.prompt == nil || c.prompt.text != "2 1" {
		t.Fatalf("asked %+v", c.prompt)
	}
	c.prompt.then(c.prompt.text)
	if p := onlyChar(t, c).Play; p.Slots[1] != 1 || p.Slots[2] != 0 || p.Uses["Arcane Recovery"] != 1 {
		t.Errorf("after: %+v", p)
	}
}

// A file without the hit die has its class's in the builder too, and a
// choice says what it's of.
func TestBuilderHitDieAndLabels(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2014'\nclasses: [{class: Paladin|PHB, level: 2}]\n"+
		"species: Half-Elf|PHB\n")
	typeKeys(a, ":edit", "enter")
	if rows := hpRows(c.build); len(rows) != 2 || !strings.Contains(rows[0].cells[2]+rows[1].cells[2], "10 (all of the d10)") {
		t.Errorf("hit points %+v", rows)
	}
	if todo := strings.Join(todoOf(c.build, "features"), "; "); !strings.Contains(todo, ", a language: 0 of 1") {
		t.Errorf("to do: %s", todo)
	}
}

// Species with many variants are one row that opens; a search finds them
// all, and choosing one in the list goes on.
func TestGroupedSpecies(t *testing.T) {
	a, c := charApp(t, packsDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Wizard|XPHB, level: 3}]\n")
	typeKeys(a, ":edit", "enter")
	b := c.build
	group := -1
	for i, r := range stepRows(b, "species") {
		if r.cells[1] == "Dragonborn" {
			group = i
		}
		if strings.Contains(r.cells[1], "Dragonborn (") || strings.Contains(r.cells[1], "Dragonborn;") {
			t.Errorf("%q is listed by itself", r.cells[1])
		}
	}
	if group < 0 || !strings.Contains(b.rows[group].cells[2], "kinds") {
		t.Fatalf("no group: %+v", b.rows)
	}
	at := b.at
	b.choices.Cursor = group
	typeKeys(a, "2", "enter")
	if b.sub == nil || b.at != at || len(b.rows) < 3 {
		t.Fatalf("not opened: %+v", b.sub)
	}
	typeKeys(a, "j", "enter")
	if c.entry.C.Species == "" || b.sub != nil || b.at == at {
		t.Errorf("chose %q, step %d of %d", c.entry.C.Species, b.at, at)
	}
	if rows := stepRows(b, "species"); rows[b.choices.Cursor].cells[1] != "Dragonborn" || rows[b.choices.Cursor].cells[0] != markOn {
		t.Errorf("back on %+v", rows[b.choices.Cursor].cells)
	}
	typeKeys(a, "/dragonborn", "enter")
	if len(b.rows) < 3 {
		t.Errorf("a search finds %d", len(b.rows))
	}
}

// The card has something to say in the steps without entries of their own.
func TestBuilderCards(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Wizard|XPHB, level: 3}]\nabilities: {int: 16}\n")
	typeKeys(a, ":edit", "enter")
	for step, want := range map[string]string{"level": "Level 3:", "hp": "Level 3:", "abilities": "Saving throw", "skills": "Acrobatics"} {
		stepRows(c.build, step)
		if out := c.build.view("detail", 50, 20, false); !strings.Contains(out, want) {
			t.Errorf("%s: %q", step, out)
		}
	}
	for _, td := range c.sheet.Todo {
		if td.Short == "" || len(td.Short) > len(td.Text)+4 {
			t.Errorf("reminder %+v", td)
		}
	}
}

func TestKin(t *testing.T) {
	for name, want := range map[string]string{"Dwarf": "Dwarf", "Dwarf (Hill)": "Dwarf", "Elf; Drow Lineage": "Elf", "Lamp Folk (Oil; Tall)": "Lamp Folk"} {
		if got := kin(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// A long rest asks about dawn, and dawn what a wand's dice rolled.
func TestDawn(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	const start = "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Wizard|XPHB, level: 5}]\nequipment: [{item: Wand of Fireballs|XDMG, equipped: true, attuned: true}]\nplay: {used: {Wand of Fireballs: 6}}\n"
	writeChar(t, c, "x.yaml", start)
	used := func() int { return c.entry.C.Play.Uses["Wand of Fireballs"] }
	typeKeys(a, "j", "S", "enter")
	if c.prompt == nil || used() != 6 {
		t.Fatalf("no question about dawn; %d used", used())
	}
	typeKeys(a, "esc", "D")
	if c.prompt == nil || !strings.Contains(c.prompt.title, "1d6+1") {
		t.Fatalf("prompt %+v", c.prompt)
	}
	typeKeys(a, "5", "enter")
	if used() != 1 || c.prompt != nil {
		t.Errorf("%d used, prompt %+v", used(), c.prompt)
	}
}

// What a rest lets the player choose again is changed in the tracker, and
// a rest leaves it as it is.
func TestChangeChoice(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Ranger|XPHB, subclass: Hunter|XPHB, level: 3}]\n")
	typeKeys(a, "j", "enter")
	at := func() string {
		for i, r := range c.rows {
			if strings.HasPrefix(r.label, "Hunter's Prey") {
				c.play.Cursor = i
				return r.label
			}
		}
		return ""
	}
	if got := at(); got != "Hunter's Prey: not chosen" {
		t.Fatalf("%q", got)
	}
	typeKeys(a, "enter")
	if c.picker == nil || !slices.Equal(c.picker.names, []string{"Colossus Slayer", "Horde Breaker"}) {
		t.Fatalf("picker %+v", c.picker)
	}
	typeKeys(a, "j", "enter")
	if got := at(); c.picker != nil || got != "Hunter's Prey: Horde Breaker" {
		t.Errorf("%q, picker %+v", got, c.picker)
	}
	typeKeys(a, "S", "enter", "enter", "k", "enter")
	if got := at(); got != "Hunter's Prey: Colossus Slayer" {
		t.Errorf("after a rest %q", got)
	}
}

// A companion is added from the tracker, and its line has its own damage,
// conditions and stat block.
func TestCompanions(t *testing.T) {
	a, c := charApp(t, srdDir(t))
	writeChar(t, c, "x.yaml", "format: tntui-character\nversion: 1\nname: Vex\nrules: '2024'\nclasses: [{class: Wizard|XPHB, level: 3}]\n")
	typeKeys(a, "j", "enter", "G", "enter")
	if c.build == nil || c.build.step().key != "companions" {
		t.Fatal("the builder isn't open on companions")
	}
	typeKeys(a, "/owl", "enter", "enter")
	co := c.entry.C.Companions
	if len(co) != 1 || !strings.HasPrefix(co[0].Creature, "Owl") {
		t.Fatalf("added %+v", co)
	}
	typeKeys(a, "q")
	if c.build != nil {
		t.Fatal("the builder is still open")
	}
	if f := a.Focused(); f != "play" || c.rows[c.play.Cursor].friend == nil {
		t.Fatalf("back in %s, row %d", f, c.play.Cursor)
	}
	typeKeys(a, "-")
	if c.prompt == nil || !strings.HasPrefix(c.prompt.title, "Owl") {
		t.Fatalf("prompt %+v", c.prompt)
	}
	typeKeys(a, "1", "enter")
	if c.entry.C.Companions[0].Damage != 1 || c.entry.C.Play.Damage != 0 {
		t.Errorf("%+v, character %+v", c.entry.C.Companions[0], c.entry.C.Play)
	}
	if c.key(tea.KeyPressMsg{Code: 'c', Text: "c"}, "play"); c.picker == nil {
		t.Fatal("no conditions")
	}
	typeKeys(a, "enter", "esc")
	if len(c.entry.C.Companions[0].Conditions) != 1 || len(c.entry.C.Play.Conditions) != 0 {
		t.Errorf("%+v", c.entry.C.Companions[0])
	}
	if cmd := c.key(tea.KeyPressMsg{Code: tea.KeyEnter}, "play"); cmd == nil {
		t.Error("enter doesn't open the stat block")
	} else if _, ok := cmd().(tui.FollowMsg); !ok {
		t.Errorf("enter gives %T", cmd())
	}
}
