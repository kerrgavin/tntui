package character

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect/extract"
	"tntui/internal/effect/tolua"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/script"
	"tntui/internal/store"
	"tntui/internal/testutil"
)

// A later feature improves only the option that's picked.
func TestPerfectedArmor(t *testing.T) {
	cat := load(t, "packs")
	for _, model := range []string{"Guardian", "Infiltrator"} {
		c := New("x", "2014")
		c.Classes = []Class{{Class: "Artificer|TCE", Subclass: "Armorer|TCE", Level: 15}}
		c.Choices = map[string][]string{"Artificer/Armor Model": {model}}
		s := c.Compute(cat)
		uses := slices.ContainsFunc(s.Uses, func(u Use) bool { return u.Name == "Guardian" })
		dice := slices.ContainsFunc(s.Dice, func(d DiceRoll) bool { return d.Name == "Infiltrator" })
		if uses != (model == "Guardian") || dice != (model == "Infiltrator") {
			t.Errorf("%s: Guardian's uses %v, Infiltrator's dice %v", model, uses, dice)
		}
	}
}

// Every entry's script loads and gives no trouble, those of printings no
// character gets included.
func TestScriptsLoad(t *testing.T) {
	cat := load(t, "packs")
	n := 0
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		var b any
		switch cat.Entity(id).Ref().Kind {
		case model.KindClassFeature:
			b = new(body.ClassFeature)
		case model.KindSubclassFeature:
			b = new(body.SubclassFeature)
		case model.KindFeat:
			b = new(body.Feat)
		case model.KindOptionalFeature:
			b = new(body.OptionalFeature)
		case model.KindSpecies:
			b = new(body.Species)
		case model.KindBackground:
			b = new(body.Background)
		case model.KindItem, model.KindBaseItem, model.KindMagicVariant:
			b = new(body.Item)
		default:
			continue
		}
		if err := cat.Body(id, b); err != nil {
			t.Fatal(err)
		}
		src := *extract.ScriptField(b)
		if src == "" {
			continue
		}
		n++
		if err := script.Check(src); err != nil {
			t.Errorf("%s: %v\n%s", RefTo(cat.Entity(id).Ref()), err, src)
		}
		if n%16 == 0 || strings.Contains(src, "character.on") || strings.Contains(src, "character.actions") {
			for _, p := range Try(src) {
				t.Errorf("%s: %s\n%s", RefTo(cat.Entity(id).Ref()), p, src)
			}
		}
	}
	t.Log(n, "entries")
}

// shown is all a sheet says, as text.
func shown(s *Sheet) string {
	x := *s
	x.C, x.Regains = nil, nil
	// In these lists what's picked can come elsewhere.
	for _, l := range []*[]string{&x.Armor, &x.Weapons, &x.Tools, &x.Languages} {
		*l = slices.Sorted(slices.Values(*l))
	}
	data, err := json.MarshalIndent(x, "", " ")
	if err != nil {
		return err.Error()
	}
	var b strings.Builder
	b.Write(data)
	for i, r := range s.Regains {
		fmt.Fprintf(&b, "\nregain %s: %s %d %d %d %d %d %v, %s, %v %v %v %s %s", r.Name, s.Price(i), r.Pool, r.Own, r.amount, r.level, r.cost, r.auto,
			r.r.What, r.r.Upto, r.r.New, r.r.Costs, r.r.When, r.r.For)
	}
	return b.String()
}

// withScript is a character with nothing but a feat that has this script,
// from a homebrew pack.
func withScript(t *testing.T, src string, change func(c *Character)) *Sheet {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(testutil.RepoRoot(t), "srd-packs")
	for _, name := range []string{"SRD51.pack", "SRD52.pack"} {
		if err := os.Symlink(filepath.Join(root, name), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := store.Create(filepath.Join(dir, "Brew.pack"), pack.Manifest{ID: "Brew", Name: "Brew", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Brew", Kind: model.SourceRulebook, Edition: model.EditionOne}}})
	if err != nil {
		t.Fatal(err)
	}
	if src == "" {
		src = tolua.Nothing
	}
	ft := &body.Feat{Name: "Alert", Source: "Brew", Script: src}
	if err := p.Put(store.Entity{Row: pack.IndexRow{Kind: model.KindFeat, Name: "Alert", Source: "Brew", Edition: model.EditionOne}, Body: ft}); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	c := New("x", "2024")
	c.Abilities = Scores{16, 14, 10, 10, 10, 10}
	c.Feats = []string{"Alert|Brew"}
	if change != nil {
		change(c)
	}
	return c.Compute(cat)
}

func TestScriptHooks(t *testing.T) {
	plain := withScript(t, "", nil)
	s := withScript(t, `
		local function add(c) return math.max(c.str - 1, 1) end
		function character.choices(c)
			c:choose{what = "option", from = {"Stone", "Wind"}}
		end
		function character.scores(c)
			if c:chose("Stone") then c:raise("str", 2) end
		end
		function character.sheet(c)
			if c:switch("Stance") and not c.armor then c:bonus("ac", add(c)) end
			c:use{name = "Shove", max = c.pb, reset = "short rest"}
			c:part("Boast"):note("must be loud")
			c:dice("Slam", c:by_level{[0] = "1d6", [5] = "2d6"})
		end
		function character.attack(c, a)
			if a.unarmed then a:add{hit = 1, damage = c.scores.str, dice = "1d4+1"} end
		end`, func(c *Character) {
		c.Choices = map[string][]string{"Feat/Alert": {"Stone"}}
		c.Play.Active = []string{"stance"}
	})
	if s.Scores[Str] != 18 || s.AC != plain.AC+3 {
		t.Errorf("Strength %d, AC %d", s.Scores[Str], s.AC)
	}
	if len(s.Choices) != 1 || len(s.Switches) != 1 || !s.Switches[0].On {
		t.Errorf("choices %v, switches %v", s.Choices, s.Switches)
	}
	if len(s.Uses) != 1 || s.Uses[0].Max != 2 || len(s.Dice) != 1 || !slices.Contains(s.Notes, "Boast must be loud") {
		t.Errorf("uses %v, dice %v, notes %v", s.Uses, s.Dice, s.Notes)
	}
	if a := attack(s, "Unarmed strike"); a.Hit != 4+2+1 || a.Damage != "23 bludgeoning + 1d4+1 (Alert)" {
		t.Errorf("%+v", a)
	}
}

// A script that fails does nothing at all, says so, and spares the rest.
func TestScriptFails(t *testing.T) {
	plain := withScript(t, "", nil)
	for src, want := range map[string]string{
		`function character.sheet(c) c:bonus("ac", 1) error("oh no") end`:                   "Alert, line 1: oh no",
		`function character.sheet(c) c:bonus("ac", 1) while true do end end`:                "Alert: stopped: it ran for too long",
		`function character.sheet(c) c:bonus("armour", 1) end`:                              `bonus.to[0]: "armour" isn't a number of the sheet`,
		`function character.sheet(c) c:bonus("ac", "1") end`:                                "argument 2 must be how much, a whole number",
		`function character.sheet(c) c:bonus("ac", 1e9) end`:                                "argument 2 must be how much, a whole number",
		`function character.sheet(c) c:use{name = "X", max = 1, resets = "dawn"} end`:       `doesn't know "resets": it takes back, max, name, reset`,
		`function character.sheet(c) c:dice("X", "lots") end`:                               `can't read the dice "lots"`,
		`function character.sheet(c) c:raise("str", 1) end`:                                 `c has no "raise"`,
		`function character.scores(c) c:raise("str", c.dex) end`:                            "c.dex: not known yet in character.scores",
		`function character.choices(c) c:choose{what = "feat", count = 2} error("no") end`:  "Alert, line 1: no",
		`function character.choices(c) c:choose{what = "skill"} c:choose{what = "pet"} end`: `can't choose "pet"`,
		`function character.attack(c, a) a:add{hit = "lots"} end`:                           "hit must be a whole number",
	} {
		s := withScript(t, src, nil)
		if n := len(s.Notes); n == 0 || !strings.Contains(s.Notes[n-1], want) || !strings.Contains(s.Notes[n-1], "a script failed") {
			t.Errorf("%s:\n got %q\nwant %q", src, s.Notes, want)
			continue
		}
		s.Notes = s.Notes[:len(s.Notes)-1]
		if len(s.Notes) == 0 {
			s.Notes = plain.Notes
		}
		if got := shown(s); got != shown(plain) {
			t.Errorf("%s changed the sheet:\n%s\nfrom\n%s", src, got, shown(plain))
		}
	}
}

func BenchmarkCompute(b *testing.B) {
	cat := load(b, "packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Paladin|XPHB", Subclass: "Vengeance|XPHB", Level: 20}}
	c.Species, c.Background = "Elf|XPHB", "Sage|XPHB"
	b.Run("again", func(b *testing.B) {
		for b.Loop() {
			c.Compute(cat)
		}
	})
	b.Run("first", func(b *testing.B) { // nothing compiled yet
		for b.Loop() {
			engines = sync.Pool{New: engines.New}
			c.Compute(cat)
		}
	})
}
