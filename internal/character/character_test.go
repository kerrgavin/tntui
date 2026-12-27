package character

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect/extract"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

func load(tb testing.TB, dir string) *catalog.Catalog {
	tb.Helper()
	if dir == "packs" {
		dir = testutil.PacksDir(tb)
	} else {
		dir = filepath.Join(testutil.RepoRoot(tb), dir)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.pack")); len(m) == 0 {
		tb.Skipf("no packs in %s", dir)
	}
	c, err := catalog.Load(dir)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { c.Close() })
	if r, ok := ref(model.KindFeat, "Alert|XPHB"); ok {
		if b, ok := Lookup[body.Feat](c, r); ok && b.Effects == nil {
			tb.Skipf("%s was built before packs held effects: run make packs", dir)
		}
	}
	return c
}

// fighter is a level 5 dwarf made with the 2024 rules.
func fighter() *Character {
	c := New("Tordek Ironfist", "2024")
	c.Species, c.Background = "Dwarf|XPHB", "Soldier|XPHB"
	c.Classes = []Class{{Class: "Fighter|XPHB", Subclass: "Champion|XPHB", Level: 5, HitDie: 10}}
	c.Abilities = Scores{15, 13, 14, 8, 12, 10}
	c.Origin = Scores{2, 0, 1}
	c.Skills = []string{"Athletics", "Intimidation", "Perception", "Survival"}
	c.Feats = []string{"Savage Attacker|XPHB", "Great Weapon Fighting|XPHB", "Grappler|XPHB"}
	c.Proficiencies.Languages = []string{"Common", "Dwarvish", "Giant"}
	c.Choices = map[string][]string{"Fighter/Weapon Mastery": {"Longsword", "Greataxe", "Javelin", "Longbow"},
		"Background/Soldier": {"Dice Set"}, "Feat/Grappler": {"dex"}}
	c.Equipment = []Item{{Item: "Chain Mail|XPHB", Equipped: true}, {Item: "Shield|XPHB", Equipped: true},
		{Item: "Longsword|XPHB", Equipped: true}, {Item: "Longbow|XPHB", Equipped: true}, {Name: "Lucky coin"}}
	return c
}

// The same character reads the same from the SRD and from the books.
func TestFighter2024(t *testing.T) {
	for _, dir := range []string{"srd-packs", "packs"} {
		t.Run(dir, func(t *testing.T) {
			s := fighter().Compute(load(t, dir))
			if !s.Report.Full() {
				t.Fatalf("not found: %v", s.Report.Refs)
			}
			// 10+2 at level 1, 6+2 at four more, Dwarven Toughness 5.
			got := []int{s.PB, s.MaxHP, s.AC, s.Initiative, s.Speed, s.Passive, s.Saves[Str].Bonus, s.Saves[Con].Bonus, s.Saves[Dex].Bonus, s.Darkvision}
			// Dexterity is 13, and 14 with Grappler.
			want := []int{3, 49, 18, 2, 30, 14, 6, 5, 2, 120}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("PB, HP, AC, init, speed, passive, saves, darkvision = %v, want %v", got, want)
			}
			if a := s.Attacks[0]; a.Hit != 6 || a.Damage != "1d8+3 slashing" || !strings.Contains(a.Note, "1d10+3") ||
				!strings.Contains(a.Note, "mastery: Sap") || a.Why != "Str +3, proficiency +3" {
				t.Errorf("longsword: %+v", a)
			}
			if a := s.Attacks[1]; a.Hit != 5 || a.Damage != "1d8+2 piercing" {
				t.Errorf("longbow: %+v", a)
			}
			uses := map[string]int{}
			for _, u := range s.Uses {
				uses[u.Name] = u.Max
			}
			if uses["Second Wind"] != 3 || uses["Action Surge"] != 1 || uses["Stonecunning"] != 3 || uses["Indomitable"] != 0 {
				t.Errorf("uses: %v", uses)
			}
			if len(s.Todo) != 0 {
				t.Errorf("todo: %v", s.Todo)
			}
		})
	}
}

func TestWizard2014(t *testing.T) {
	for _, dir := range []string{"srd-packs", "packs"} {
		t.Run(dir, func(t *testing.T) {
			cat := load(t, dir)
			c := New("Mialee", "2014")
			c.Species = "Elf (High)|PHB"
			c.Classes = []Class{{Class: "Wizard|PHB", Level: 5}}
			c.Abilities = Scores{8, 14, 13, 15, 12, 10}
			r, _ := model.ParseRef(model.KindSpecies, c.Species)
			sp, ok := Lookup[body.Species](cat, r)
			if !ok {
				t.Fatal("no high elf")
			}
			c.Origin, _ = SpeciesIncreases(sp)
			if c.Origin != (Scores{0, 2, 0, 1}) {
				t.Fatalf("increases %v", c.Origin)
			}
			s := c.Compute(cat)
			if s.MaxHP != 6+1+4*(4+1) || s.AC != 13 || s.Slots != [9]int{4, 3, 2} {
				t.Errorf("HP %d AC %d slots %v", s.MaxHP, s.AC, s.Slots)
			}
			if ca := s.Casting[0]; ca.DC != 14 || ca.Hit != 6 || ca.Cantrips != 4 || ca.Prepared != 8 || ca.MaxSpell != 3 {
				t.Errorf("casting %+v", ca)
			}
			if s.HitDice[0] != (HitDie{Faces: 6, Max: 5}) {
				t.Errorf("hit dice %v", s.HitDice)
			}
		})
	}
}

// Magic armor's bonus is in its name or its text, and needs attuning if
// the item does.
func TestMagicItems(t *testing.T) {
	cat := load(t, "packs")
	c := fighter()
	c.Equipment = []Item{{Item: "+1 Chain Mail|XDMG", Equipped: true}, {Item: "+2 Shield|XDMG", Equipped: true},
		{Item: "+1 Longsword|XDMG", Equipped: true}, {Item: "Ring of Protection|XDMG", Equipped: true}}
	s := c.Compute(cat)
	if s.AC != 16+1+2+2 || s.Attacks[0].Hit != 7 || s.Attacks[0].Damage != "1d8+4 slashing" {
		t.Errorf("AC %d (%s), %+v", s.AC, s.ACFrom, s.Attacks[0])
	}
	save := s.Saves[Wis].Bonus
	c.Equipment[3].Attuned = true
	if s = c.Compute(cat); s.AC != 22 || s.Saves[Wis].Bonus != save+1 {
		t.Errorf("with the ring: AC %d, saves %+d", s.AC, s.Saves[Wis].Bonus)
	}
}

// Every class of every book, at every level with each subclass: nothing
// fails, and the slots worked out are those its table prints.
func TestEveryClass(t *testing.T) {
	for _, dir := range []string{"srd-packs", "packs"} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			cat := load(t, dir)
			classes := 0
			for i := range cat.Entities {
				id := catalog.EntityID(i)
				if cat.Entity(id).Row.Kind != model.KindClass {
					continue
				}
				var b body.Class
				if err := cat.Body(id, &b); err != nil {
					t.Fatal(err)
				}
				if b.Sidekick {
					continue
				}
				classes++
				r := ReadClass(&b, true)
				if len(r.Saves) == 0 || r.SkillCount == 0 || b.HitDie == 0 {
					t.Errorf("%s|%s: rules %+v", b.Name, b.Source, r)
				}
				c := New("x", "2024")
				c.Classes = []Class{{Class: RefTo(BookRef(cat, id))}}
				for lv := 1; lv <= 20; lv++ {
					c.Classes[0].Level = lv
					s := c.Compute(cat)
					if b.Caster == "pact" {
						if n := columnInt(b.Table, lv, "spell slots"); n != s.Pact {
							t.Errorf("%s|%s %d: %d pact slots, table %d", b.Name, b.Source, lv, s.Pact, n)
						}
					} else if got, ok := tableSlots(b.Table, lv); ok && got != s.Slots {
						t.Errorf("%s|%s %d: slots %v, table %v", b.Name, b.Source, lv, s.Slots, got)
					}
				}
			}
			for i := range cat.Entities {
				row := &cat.Entities[i].Row
				if row.Kind != model.KindSubclass || len(row.Parents) == 0 {
					continue
				}
				var b body.Subclass
				if err := cat.Body(catalog.EntityID(i), &b); err != nil {
					t.Fatal(err)
				}
				c := New("x", "2014")
				c.Classes = []Class{{Class: row.Parents[0].String(), Subclass: RefTo(BookRef(cat, catalog.EntityID(i))), Level: 11}}
				s := c.Compute(cat)
				if _, ok := cat.Resolve(row.Parents[0]); ok && !s.Report.Full() {
					t.Errorf("subclass %v: not found %v", row.Ref(), s.Report.Refs)
				}
				if got, ok := tableSlots(b.Table, 11); ok && got != s.Slots {
					t.Errorf("%v: slots %v, table %v", row.Ref(), s.Slots, got)
				}
			}
			t.Logf("%d classes", classes)
		})
	}
}

// tableSlots reads the "Spell Slots per Spell Level" group.
func tableSlots(gs []body.ClassTableGroup, lv int) (out [9]int, ok bool) {
	for _, g := range gs {
		if !strings.HasPrefix(g.Title, "Spell Slots") || lv > len(g.Rows) {
			continue
		}
		for i, n := range g.Rows[lv-1] {
			if i < 9 {
				out[i], _ = strconv.Atoi(markup.Plain(extract.Text(n)))
			}
		}
		return out, true
	}
	return out, false
}

func TestMulticlass(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("Both", "2024")
	c.Classes = []Class{{Class: "Fighter|XPHB", Level: 1}, {Class: "Wizard|XPHB", Level: 3}, {Class: "Paladin|XPHB", Level: 3}}
	s := c.Compute(cat)
	if s.Level != 7 || s.PB != 3 || s.Slots != slotTable[5] || s.MaxHP != 10+3*4+3*6 {
		t.Errorf("level %d PB %d slots %v HP %d", s.Level, s.PB, s.Slots, s.MaxHP)
	}
	if s.Saves[Str].Prof != 1 || s.Saves[Int].Prof != 0 {
		t.Error("only the first class gives saves")
	}
	if len(s.HitDice) != 2 || s.HitDice[0].Max != 4 {
		t.Errorf("hit dice %v", s.HitDice)
	}
}

func TestPlay(t *testing.T) {
	cat := load(t, "srd-packs")
	c := fighter()
	s := c.Compute(cat)
	c.Play.TempHP = 5
	s.Hurt(20)
	if s.HP() != 34 || c.Play.TempHP != 0 {
		t.Fatalf("HP %d", s.HP())
	}
	s.Hurt(500)
	if s.HP() != 0 {
		t.Fatalf("HP %d", s.HP())
	}
	c.Play.DeathFailure = 2
	s.Heal(1)
	if s.HP() != 1 || c.Play.DeathFailure != 0 {
		t.Fatal("healing ends dying")
	}
	s.UseFeature(0, 99)
	if n := c.Play.Uses[s.Uses[0].Name]; n != s.Uses[0].Max {
		t.Fatalf("used %d", n)
	}
	s = c.Compute(cat)
	s.ShortRest(2, 11) // +2 Con each
	if s.HP() != 16 || c.Play.HitDice["d10"] != 2 {
		t.Fatalf("HP %d, dice %v", s.HP(), c.Play.HitDice)
	}
	s = c.Compute(cat)
	c.Play.Exhaustion = 2
	s.LongRest()
	if s = c.Compute(cat); s.HP() != 49 || s.HitDiceLeft() != 5 || c.Play.Exhaustion != 1 {
		t.Fatalf("after a long rest: %+v", c.Play)
	}
	// 2014: half the hit dice come back.
	c.Rules = "2014"
	c.Play.HitDice = map[string]int{"d10": 5}
	s = c.Compute(cat)
	s.LongRest()
	if c.Play.HitDice["d10"] != 3 {
		t.Fatalf("2014 hit dice %v", c.Play.HitDice)
	}
}

func TestFile(t *testing.T) {
	cat := load(t, "srd-packs")
	st := &Store{Dir: filepath.Join(t.TempDir(), "characters")}
	st.Sync()
	e, err := st.Create(fighter(), cat)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(e.Path) != "tordek-ironfist.yaml" {
		t.Error(e.Path)
	}
	data, _ := os.ReadFile(e.Path)
	if !strings.Contains(string(data), "summary: Dwarf Fighter 5") || !strings.Contains(string(data), "id: XPHB") {
		t.Errorf("header:\n%s", data)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, e.C) {
		t.Errorf("read back\n%+v\nwant\n%+v", got, e.C)
	}
	if st.Sync() {
		t.Error("nothing changed")
	}
	// An edit elsewhere isn't overwritten.
	other := strings.Replace(string(data), "name: Tordek Ironfist", "name: Tordek the Bold\nfuture-key: {a: 1}", 1)
	if err := os.WriteFile(e.Path, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	e.C.Play.Damage = 3
	if err := st.Save(e, cat); !errors.Is(err, ErrChanged) || e.C.Name != "Tordek the Bold" || e.C.Play.Damage != 0 {
		t.Fatalf("save over an edit: %v, %+v", err, e.C)
	}
	e.C.Play.Damage = 3
	if err := st.Save(e, cat); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(e.Path); !strings.Contains(string(data), "future-key") {
		t.Error("lost a key it doesn't know")
	}
	if e2, err := st.Create(fighter(), cat); err != nil || filepath.Base(e2.Path) != "tordek-ironfist-2.yaml" {
		t.Fatalf("a second one: %v %v", e2, err)
	}
	if err := st.Delete(e); err != nil || len(st.Entries) != 1 {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.Path + ".deleted"); err != nil {
		t.Error(err)
	}
}

// Whatever a file holds, it's refused with a reason or it works.
func TestBadFiles(t *testing.T) {
	cat := load(t, "srd-packs")
	for name, x := range map[string]struct {
		text string
		err  error
	}{
		"empty":   {"", ErrNotCharacter},
		"other":   {"a: 1", ErrNotCharacter},
		"binary":  {"\x00\x01{{{", ErrNotCharacter},
		"newer":   {"format: tntui-character\nversion: 99\nabilities: something else", ErrNewer},
		"minimal": {"format: tntui-character\nversion: 1", nil},
		"wild": {"format: tntui-character\nversion: 1\nrules: '3.5'\nspecies: '|'\nbackground: x|NOPE\nabilities: {str: 9000, dex: -4}\n" +
			"classes: [{class: Gunslinger|HB, subclass: Trick|HB, level: 900, hit-die: -1, hp-rolls: [99999]}, {class: '', level: 4}, {}]\n" +
			"feats: ['', '|||']\nspells: [{spell: Nope|HB}, {}]\nequipment: [{}, {item: Zap|HB, count: -5, equipped: true}]\n" +
			"play: {damage: -5, exhaustion: 77, spell-slots-used: {40: 2, 1: -1}, used: {x: 9}}\ncounters: [{name: x, max: -3}]\nsources: [{id: HB, name: My brew, homebrew: true}]", nil},
	} {
		t.Run(name, func(t *testing.T) {
			c, err := Parse([]byte(x.text))
			if !errors.Is(err, x.err) || x.err == nil && err != nil {
				t.Fatalf("error %v, want %v", err, x.err)
			}
			if err != nil {
				return
			}
			s := c.Compute(cat)
			s.Hurt(5)
			s.UseSlot(40, 1)
			s.UseHitDie(3, 1)
			s.ShortRest(50, 3)
			s.LongRest()
			if _, err := c.Encode(cat); err != nil {
				t.Error(err)
			}
			if name == "wild" {
				if len(s.Report.Missing) == 0 || s.Level != 20 {
					t.Errorf("level %d, report %+v", s.Level, s.Report)
				}
				for _, m := range s.Report.Missing {
					if m.ID == "HB" && m.Name != "My brew" {
						t.Errorf("missing %+v", m)
					}
				}
			}
		})
	}
}
