package character

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect"
	"tntui/internal/effect/extract"
	"tntui/internal/effect/tolua"
	"tntui/internal/model"
	"tntui/internal/script"
)

// TNTUI_LUA=1 go test ./internal/character runs every test here with the
// effects turned into scripts.
func TestMain(m *testing.M) {
	if os.Getenv("TNTUI_LUA") != "" {
		viaLua = tolua.Script
	}
	os.Exit(m.Run())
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

// variants are characters that show what an entry does: bare, then with
// all it offers picked and switched on, one for each option.
func variants(cat *catalog.Catalog, c *Character) []*Character {
	out := []*Character{c}
	armor := [][]Item{nil, {{Item: "Chain Mail|XPHB", Equipped: true}, {Item: "Shield|XPHB", Equipped: true}, {Item: "Longsword|XPHB", Equipped: true}},
		{{Item: "Leather Armor|XPHB", Equipped: true}, {Item: "Dagger|XPHB", Equipped: true}, {Item: "Longbow|XPHB", Equipped: true}}}
	options := 1
	for i := 0; i < options || i < len(armor); i++ {
		v := *c
		v.Choices = map[string][]string{}
		v.Equipment = append(slices.Clone(c.Equipment), armor[i%len(armor)]...)
		// What's picked can offer more choices, and switches.
		for range 3 {
			s := v.Compute(cat)
			for _, ch := range s.Choices {
				from := ch.From
				if len(from) == 0 {
					from = map[string][]string{effect.Score: Abilities[:], effect.ScoreSave: Abilities[:], effect.Save: Abilities[:],
						effect.Tool: {"Smith's Tools", "Lute"}, effect.Language: {"Elvish", "Giant"}, effect.SkillTool: {"Arcana", "Lute"},
						effect.Training: {"Longsword", "Longbow"}, effect.Mastery: {"Longsword", "Dagger"}, effect.Resistance: {"fire"}}[ch.What]
				}
				if ch.What == effect.Option {
					options = max(options, len(from))
				}
				var picked []string
				for n := 0; n < min(ch.Count, len(from)); n++ {
					picked = append(picked, from[(i+n)%len(from)])
				}
				if len(picked) > 0 {
					v.Choices[ch.ID] = picked
				}
			}
			v.Play.Active = nil
			for _, w := range s.Switches {
				v.Play.Active = append(v.Play.Active, w.Name)
			}
		}
		out = append(out, &v)
	}
	return out
}

// Every entry with effects comes to the same sheet as a script, whatever is
// picked and switched on.
func TestScriptsSame(t *testing.T) {
	if viaLua != nil {
		t.Skip("compares both")
	}
	dir := "packs"
	if testing.Short() {
		dir = "srd-packs"
	}
	cat := load(t, dir)
	type trial struct {
		name string
		c    *Character
		want string
	}
	var bases []trial
	base := func(name, rules string, change func(c *Character)) {
		c := New("x", rules)
		c.Abilities = Scores{14, 16, 13, 9, 15, 17}
		change(c)
		bases = append(bases, trial{name: name, c: c})
	}
	items, carrier := 0, 0
	perKind := map[model.Kind]int{}
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		r := cat.Entity(id).Ref()
		name := RefTo(r)
		add := func(change func(c *Character)) { base(string(r.Kind)+" "+name, "2024", change) }
		perKind[r.Kind]++
		levels := func(c *Character, class, sub string, n int) {
			c.Classes = []Class{{Class: class, Subclass: sub, Level: n}}
		}
		switch r.Kind {
		case model.KindClass:
			for _, n := range []int{1, 3, 6, 11, 15, 20} {
				for _, rules := range []string{"2014", "2024"} {
					base(fmt.Sprint(name, " ", n), rules, func(c *Character) { levels(c, name, "", n) })
				}
			}
		case model.KindSubclass:
			var b body.Subclass
			if cat.Body(id, &b) != nil {
				continue
			}
			class, name := b.ClassName+"|"+b.ClassSource, b.Name+"|"+b.Source
			for _, n := range []int{3, 10, 20} {
				if n == 20 && b.Name == "Armorer" {
					continue // effects had it wrong: TestPerfectedArmor
				}
				base(fmt.Sprint(name, " ", n), "2024", func(c *Character) { levels(c, class, name, n) })
			}
		case model.KindSpecies:
			add(func(c *Character) { c.Species = name; levels(c, "Fighter|XPHB", "", 9) })
		case model.KindBackground:
			add(func(c *Character) { c.Background = name; levels(c, "Fighter|XPHB", "", 1) })
		case model.KindFeat:
			add(func(c *Character) { c.Feats = []string{name}; levels(c, "Bard|XPHB", "", 13) })
		case model.KindOptionalFeature:
			add(func(c *Character) { c.Options = []string{name}; levels(c, "Warlock|XPHB", "", 12) })
		case model.KindItem:
			if b, ok := Lookup[body.Item](cat, r); !ok || len(extract.Effects(b)) == 0 {
				continue
			}
			// Eight to a character, as there are thousands, and two of each.
			if items%8 == 0 {
				add(func(c *Character) { levels(c, "Fighter|XPHB", "", 5) })
				carrier = len(bases) - 1
			}
			items++
			it := Item{Item: name, Equipped: true, Attuned: true}
			c := bases[carrier].c
			c.Equipment = append(c.Equipment, it, it)
		}
	}
	t.Log(perKind[model.KindFeat], "feats,", perKind[model.KindItem], "items,", perKind[model.KindSubclass], "subclasses")
	if only := os.Getenv("TNTUI_ONLY"); only != "" { // to look into some
		bases = slices.DeleteFunc(bases, func(x trial) bool { return !strings.Contains(x.name, only) })
	}
	parallel := func(n int, f func(i int)) {
		var wg sync.WaitGroup
		next := make(chan int)
		for range min(runtime.GOMAXPROCS(0), 8) {
			wg.Go(func() {
				for i := range next {
					f(i)
				}
			})
		}
		for i := range n {
			next <- i
		}
		close(next)
		wg.Wait()
	}
	all := make([][]trial, len(bases))
	parallel(len(bases), func(i int) {
		for _, v := range variants(cat, bases[i].c) {
			all[i] = append(all[i], trial{bases[i].name, v, shown(v.Compute(cat))})
		}
	})
	viaLua = tolua.Script
	defer func() { viaLua = nil }()
	var mu sync.Mutex
	count, bad := 0, 0
	parallel(len(all), func(i int) {
		for n, x := range all[i] {
			got := shown(x.c.Compute(cat))
			mu.Lock()
			count++
			if got != x.want {
				if bad++; bad <= 25 {
					t.Errorf("%s, variant %d:\n%s", x.name, n, difference(got, x.want))
				}
			}
			mu.Unlock()
		}
	})
	t.Logf("%d sheets of %d entries compared, %d differ", count, len(all), bad)
}

// A later feature improves only the option that's picked. Effects gave what
// Perfected Armor does for every armor model.
func TestPerfectedArmor(t *testing.T) {
	cat := load(t, "packs")
	was := viaLua
	viaLua = tolua.Script
	defer func() { viaLua = was }()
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

// difference shows the first lines two texts differ in.
func difference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			end := func(l []string) string { return strings.Join(l[max(i-3, 0):min(i+5, len(l))], "\n") }
			return "script:\n" + end(g) + "\neffects:\n" + end(w)
		}
	}
	return fmt.Sprintf("%d lines, not %d", len(g), len(w))
}

// Every entry's effects can be written as a script that loads, those of
// printings no character gets included.
func TestScriptsLoad(t *testing.T) {
	cat := load(t, "packs")
	vm, n := script.New(), 0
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
		src := tolua.Script(extract.Effects(b))
		if src == "" {
			continue
		}
		n++
		if _, err := vm.Load(RefTo(cat.Entity(id).Ref()), src); err != nil {
			t.Errorf("%v\n%s", err, src)
		}
	}
	t.Log(n, "entries")
}

// withScript is a character with nothing but a feat that has this script.
func withScript(t *testing.T, src string, change func(c *Character)) *Sheet {
	t.Helper()
	was := viaLua
	viaLua = func(list []effect.Effect) string {
		if len(list) == 1 && list[0].Bonus != nil && slices.Equal(list[0].Bonus.To, []string{"initiative"}) { // the feat
			return src
		}
		return tolua.Script(list)
	}
	defer func() { viaLua = was }()
	c := New("x", "2024")
	c.Abilities = Scores{16, 14, 10, 10, 10, 10}
	c.Feats = []string{"Alert|XPHB"}
	if change != nil {
		change(c)
	}
	return c.Compute(load(t, "srd-packs"))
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
		`function character.shee(c) end`:                                                    "there's no character.shee to define",
		`function character.attack(c, a) a:add{hit = "lots"} end`:                           "hit must be a whole number",
		`function character.sheet(c) if`:                                                    "Alert, line 1:",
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
			t.Errorf("%s changed the sheet:\n%s", src, difference(got, shown(plain)))
		}
	}
}

// BenchmarkComputeLua is what a change to a character costs with scripts,
// next to effects.
func BenchmarkComputeLua(b *testing.B) {
	cat := load(b, "srd-packs")
	c := fighter()
	c.Classes = append(c.Classes, Class{Class: "Wizard|XPHB", Level: 9}, Class{Class: "Monk|XPHB", Level: 6})
	run := func(b *testing.B, via func([]effect.Effect) string) {
		was := viaLua
		viaLua = via
		defer func() { viaLua = was }()
		for b.Loop() {
			c.Compute(cat)
		}
	}
	b.Run("effects", func(b *testing.B) { run(b, nil) })
	b.Run("lua", func(b *testing.B) { run(b, tolua.Script) })
	b.Run("first", func(b *testing.B) { // nothing compiled yet
		viaLua = tolua.Script
		defer func() { viaLua = nil }()
		for b.Loop() {
			engines = sync.Pool{New: engines.New}
			c.Compute(cat)
		}
	})
}
