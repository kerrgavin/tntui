package character

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/effect/tolua"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/script"
	"tntui/internal/testutil"
)

func attack(s *Sheet, name string) Attack {
	for _, a := range s.Attacks {
		if a.Name == name {
			return a
		}
	}
	return Attack{}
}

// A Hexblade fights with martial weapons, and with Charisma where that's
// better.
func TestHexblade(t *testing.T) {
	cat := load(t, "packs")
	for _, x := range []struct{ rules, class string }{{"2024", "Warlock|XPHB"}, {"2014", "Warlock|PHB"}} {
		c := New("x", x.rules)
		c.Classes = []Class{{Class: x.class, Subclass: "Hexblade|XGE", Level: 3}}
		c.Abilities = Scores{16, 14, 13, 13, 10, 9}
		c.Equipment = []Item{{Item: "Longsword|PHB", Equipped: true}}
		s := c.Compute(cat)
		if a := attack(s, "Longsword"); a.Hit != 5 || a.Why != "Str +3, proficiency +2" {
			t.Errorf("%s: %+v", x.rules, a)
		}
		if !slices.Contains(s.Armor, "Shields") || !slices.Contains(s.Armor, "Medium armor") {
			t.Errorf("%s: armor %v", x.rules, s.Armor)
		}
		c.Abilities[Cha] = 18
		if a := attack(c.Compute(cat), "Longsword"); a.Hit != 6 || a.Damage != "1d8+4 slashing" {
			t.Errorf("%s with Charisma: %+v", x.rules, a)
		}
		// Of two, it's the one picked.
		c.Equipment = append(c.Equipment, Item{Item: "Mace|PHB", Equipped: true})
		s = c.Compute(cat)
		if attack(s, "Longsword").Hit != 5 || attack(s, "Mace").Hit != 5 || len(s.Unused()) != 0 {
			t.Errorf("%s, none picked: %+v", x.rules, s.Attacks)
		}
		i := slices.IndexFunc(s.Choices, func(c *Choice) bool { return c.ID == "Warlock/Hex Warrior" })
		c.Pick(s.Choices[i], "Mace")
		if s = c.Compute(cat); attack(s, "Longsword").Hit != 5 || attack(s, "Mace").Hit != 6 {
			t.Errorf("%s, mace picked: %+v", x.rules, s.Attacks)
		}
	}
}

func TestPactOfTheBlade(t *testing.T) {
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Warlock|XPHB", Level: 1}}
	c.Abilities = Scores{8, 14, 13, 13, 10, 16}
	c.Equipment = []Item{{Item: "Greatsword|XPHB", Equipped: true}}
	cat := load(t, "srd-packs")
	if a := attack(c.Compute(cat), "Greatsword"); a.Hit != -1 || a.Why != "Str −1, not proficient" {
		t.Errorf("before: %+v", a)
	}
	c.Options = []string{"Pact of the Blade|XPHB"}
	if a := attack(c.Compute(cat), "Greatsword"); a.Hit != 5 || a.Damage != "2d6+3 slashing" {
		t.Errorf("after: %+v", a)
	}
}

// An option's own effects count once it's picked.
func TestDivineOrder(t *testing.T) {
	for _, dir := range []string{"srd-packs", "packs"} {
		cat := load(t, dir)
		c := New("x", "2024")
		c.Classes = []Class{{Class: "Cleric|XPHB", Level: 1}}
		c.Abilities[Wis] = 16
		s := c.Compute(cat)
		if len(s.Choices) != 1 || !slices.ContainsFunc(s.Todo, func(t Todo) bool { return t.Step == "features" }) {
			t.Fatalf("%s: choices %+v, todo %v", dir, s.Choices, s.Todo)
		}
		order, cantrips := s.Choices[0], s.Casting[0].Cantrips
		if order.ID != "Cleric/Divine Order" || strings.Join(order.From, ",") != "Protector,Thaumaturge" {
			t.Fatalf("%s: %+v", dir, order)
		}
		c.Pick(order, "Protector")
		if s = c.Compute(cat); !armorProficient(s.Armor, "heavy") || !slices.Contains(s.Weapons, "Martial weapons") {
			t.Errorf("%s: Protector: %v %v", dir, s.Armor, s.Weapons)
		}
		c.Pick(order, "Thaumaturge") // instead
		s = c.Compute(cat)
		if armorProficient(s.Armor, "heavy") || s.Casting[0].Cantrips != cantrips+1 || s.Skills[2].Bonus != 3 {
			t.Errorf("%s: Thaumaturge: %v, %d cantrips, Arcana %+v", dir, s.Armor, s.Casting[0].Cantrips, s.Skills[2])
		}
		data, err := c.Encode(cat)
		if err != nil {
			t.Fatal(err)
		}
		if back, err := Parse(data); err != nil || strings.Join(back.Choices[order.ID], ",") != "Thaumaturge" {
			t.Errorf("read back %v, %v", back.Choices, err)
		}
	}
}

// Each number that used to have its own code.
func TestOfficialNumbers(t *testing.T) {
	cat := load(t, "packs")
	scores := Scores{10, 14, 14, 10, 16, 16}
	calc := func(rules, class, sub string, level int, change func(c *Character)) *Sheet {
		c := New("x", rules)
		c.Classes, c.Abilities = []Class{{Class: class, Subclass: sub, Level: level}}, scores
		if change != nil {
			change(c)
		}
		return c.Compute(cat)
	}
	shield := func(c *Character) { c.Equipment = []Item{{Item: "Shield|XPHB", Equipped: true}} }
	mail := func(c *Character) { c.Equipment = []Item{{Item: "Chain Mail|XPHB", Equipped: true}} }
	use := func(s *Sheet, name string) string {
		for _, u := range s.Uses {
			if u.Name == name {
				return fmt.Sprint(u.Max, " ", u.Reset)
			}
		}
		return ""
	}
	for name, x := range map[string][2]any{
		"barbarian AC":         {calc("2024", "Barbarian|XPHB", "", 1, nil).AC, 14},
		"barbarian AC, shield": {calc("2024", "Barbarian|XPHB", "", 1, shield).AC, 16},
		"monk AC":              {calc("2014", "Monk|PHB", "", 1, nil).AC, 15},
		"monk AC, shield":      {calc("2014", "Monk|PHB", "", 1, shield).AC, 14},
		"monk speed 6":         {calc("2024", "Monk|XPHB", "", 6, nil).Speed, 45},
		"monk speed 10 2014":   {calc("2014", "Monk|PHB", "", 10, nil).Speed, 50},
		"monk speed in mail":   {calc("2024", "Monk|XPHB", "", 6, mail).Speed, 30},
		"monk unarmed":         {attack(calc("2024", "Monk|XPHB", "", 5, nil), "Unarmed strike").Hit, 5},
		"draconic AC 2014":     {calc("2014", "Sorcerer|PHB", "Draconic|PHB", 1, nil).AC, 15},
		"draconic HP 2014":     {calc("2014", "Sorcerer|PHB", "Draconic|PHB", 1, nil).MaxHP, 9},
		"draconic AC 2024":     {calc("2024", "Sorcerer|XPHB", "Draconic|XPHB", 3, nil).AC, 15},
		"draconic HP 2024":     {calc("2024", "Sorcerer|XPHB", "Draconic|XPHB", 3, nil).MaxHP, 6 + 4*2 + 3*2 + 3},
		"paladin saves":        {calc("2024", "Paladin|XPHB", "", 6, nil).Saves[Str].Bonus, 3},
		"alert 2014":           {calc("2014", "Rogue|PHB", "", 1, func(c *Character) { c.Feats = []string{"Alert|PHB"} }).Initiative, 7},
		"alert 2024":           {calc("2024", "Rogue|XPHB", "", 1, func(c *Character) { c.Feats = []string{"Alert|XPHB"} }).Initiative, 4},
		"tough":                {calc("2024", "Rogue|XPHB", "", 2, func(c *Character) { c.Feats = []string{"Tough|XPHB"} }).MaxHP, 8 + 5 + 4 + 4},
		"rogue expertise 1":    {calc("2024", "Rogue|XPHB", "", 1, nil).ExpertiseBudget().Want, 2},
		"rogue expertise 6":    {calc("2014", "Rogue|PHB", "", 6, nil).ExpertiseBudget().Want, 4},
		"ranger expertise 2":   {calc("2024", "Ranger|XPHB", "", 2, nil).ExpertiseBudget().Want, 1},
		"ranger expertise 9":   {calc("2024", "Ranger|XPHB", "", 9, nil).ExpertiseBudget().Want, 3},
		"lore skills":          {budget(calc("2014", "Bard|PHB", "Lore|PHB", 3, nil).MoreSkills), 3},
		"jack 2014":            {calc("2014", "Bard|PHB", "", 2, nil).Initiative, 3},
		"inspiration 4":        {use(calc("2014", "Bard|PHB", "", 4, nil), "Bardic Inspiration"), "3 long rest"},
		"inspiration 5":        {use(calc("2024", "Bard|XPHB", "", 5, nil), "Bardic Inspiration"), "3 short rest"},
		"surge 17":             {use(calc("2014", "Fighter|PHB", "", 17, nil), "Action Surge"), "2 short rest"},
		"indomitable 9":        {use(calc("2024", "Fighter|XPHB", "", 9, nil), "Indomitable"), "1 long rest"},
		"channel 2014":         {use(calc("2014", "Cleric|PHB", "", 6, nil), "Channel Divinity"), "2 short rest"},
		"channel paladin":      {use(calc("2014", "Paladin|PHB", "", 3, nil), "Channel Divinity"), "1 short rest"},
		"lay on hands":         {use(calc("2014", "Paladin|PHB", "", 3, nil), "Lay On Hands"), "15 long rest"},
		"divine sense":         {use(calc("2014", "Paladin|PHB", "", 3, nil), "Divine Sense"), "4 long rest"},
		"wild shape 2014":      {use(calc("2014", "Druid|PHB", "", 2, nil), "Wild Shape"), "2 short rest"},
		"rage 2024":            {use(calc("2024", "Barbarian|XPHB", "", 1, nil), "Rages"), "2 one per short rest"},
		"arcane recovery":      {use(calc("2014", "Wizard|PHB", "", 1, nil), "Arcane Recovery"), "1 long rest"},
		"arcanum":              {use(calc("2024", "Warlock|XPHB", "", 11, nil), "Mystic Arcanum (level 6)"), "1 long rest"},
	} {
		if x[0] != x[1] {
			t.Errorf("%s: %v, want %v", name, x[0], x[1])
		}
	}
}

// What the packs' own fields give: a feat's increase and save, an item's
// score, and spells with their uses.
func TestGivenEffects(t *testing.T) {
	cat := load(t, "packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Rogue|XPHB", Level: 5}}
	c.Abilities = Scores{10, 15, 14, 10, 13, 10}
	c.Feats = []string{"Resilient|XPHB", "Fey-Touched|XPHB", "Skulker|XPHB"}
	s := c.Compute(cat)
	if s.Scores[Dex] != 16 || !slices.ContainsFunc(s.Grants, func(g Grant) bool { return g.Ref.Name == "Misty Step" && g.From == "Fey-Touched" }) {
		t.Errorf("Dexterity %d, spells %+v", s.Scores[Dex], s.Grants)
	}
	i := slices.IndexFunc(s.Choices, func(c *Choice) bool { return c.ID == "Feat/Resilient" })
	if i < 0 {
		t.Fatalf("choices %+v", s.Choices)
	}
	c.Pick(s.Choices[i], "wis")
	if s = c.Compute(cat); s.Scores[Wis] != 14 || s.Saves[Wis].Bonus != 5 {
		t.Errorf("Resilient: Wisdom %d, save %+d", s.Scores[Wis], s.Saves[Wis].Bonus)
	}
	c.Equipment = []Item{{Item: "Amulet of Health|XDMG", Equipped: true, Attuned: true}, {Item: "Ring of Protection|XDMG", Equipped: true, Attuned: true},
		{Item: "+1 Leather Armor|XDMG", Equipped: true}, {Item: "+2 Shield|XDMG"}, {Item: "+1 Shortsword|XDMG", Equipped: true}}
	before := s.MaxHP
	s = c.Compute(cat)
	if s.Scores[Con] != 19 || s.MaxHP != before+2*5 {
		t.Errorf("Amulet of Health: Constitution %d, %d hit points from %d", s.Scores[Con], s.MaxHP, before)
	}
	if s.AC != 11+1+3+1 || s.Saves[Str].Bonus != 1 {
		t.Errorf("AC %d (%s), Strength save %+d", s.AC, s.ACFrom, s.Saves[Str].Bonus)
	}
	if a := attack(s, "+1 Shortsword"); a.Hit != 7 || a.Why != "Dex +3, proficiency +3, magic +1" {
		t.Errorf("%+v", a)
	}
	c.Equipment[1].Attuned = false
	if s = c.Compute(cat); s.AC != 15 {
		t.Errorf("unattuned, AC %d", s.AC)
	}
	for _, n := range s.Notes {
		if strings.Contains(n, "packed before") {
			t.Error(n)
		}
	}
}

// A book from before packs said what entries do: the sheet reads the text,
// and says so. In one from since, no script means there's nothing.
func TestOldPack(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Cleric|XPHB", Level: 1}}
	s := c.Compute(cat)
	r, _ := ref(model.KindFeat, "Grappler|XPHB")
	id, ok := cat.Linked(r)
	if !ok || len(s.old) > 0 {
		t.Fatalf("a new pack is taken for an old one: %v", s.old)
	}
	b := &body.Feat{Name: "Grappler", Entries: entries.Nodes{entries.Text("You gain proficiency with shields.")}}
	if got := s.scriptOf(r, b); got != "" || len(s.old) > 0 {
		t.Errorf("read %q in a new pack, old %v", got, s.old)
	}
	cat.Entity(id).Pack.Manifest.SchemaVersion = 3
	if got := s.scriptOf(r, b); !strings.Contains(got, "Shields") || len(s.old) != 1 {
		t.Errorf("read %q, old packs %v", got, s.old)
	}
	if s.notes(); !slices.ContainsFunc(s.Notes, func(n string) bool { return strings.Contains(n, "packed before") }) {
		t.Errorf("notes %v", s.Notes)
	}
	if b.Script = tolua.Nothing; s.scriptOf(r, b) != tolua.Nothing {
		t.Error("read the text in spite of a script")
	}
}

func TestNoScripts(t *testing.T) {
	cat := load(t, "srd-packs")
	NoScripts = true
	defer func() { NoScripts = false }()
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Barbarian|XPHB", Level: 11}}
	s := c.Compute(cat)
	if len(s.scripts)+len(s.Switches)+len(s.Actions) > 0 || !slices.ContainsFunc(s.Notes, func(n string) bool { return strings.Contains(n, "scripts are off") }) {
		t.Errorf("switches %v, notes %q", s.Switches, s.Notes)
	}
}

func TestTry(t *testing.T) {
	for src, want := range map[string]string{
		`function character.sheet(c) c:bonus("ac", 1) c:use{name = "Lamp", max = c.pb, reset = "dawn"} end
		function character.on.zero_hp(c, e) c:spend("Lamp") c:set_hp(c:roll("1d4")) end`: "",
		`function character.sheet(c) c:bonus("armour", 1) end`:                                                                                      `line 1: c:bonus: bonus.to[0]: "armour"`,
		`function character.sheet(c) if c.level > 10 then oops() end end`:                                                                           "line 1:",
		`function character.sheet(c) if c:switch("Glow") then oops() end end`:                                                                       "line 1:",
		`function character.choices(c) c:choose{what = "option", from = {"A"}} end function character.sheet(c) if c:chose("A") then oops() end end`: "line 1:",
		`function character.on.short_rest(c, e) c:heal(e.amount) end`:                                                                               `on short_rest, e has no "amount"`,
		`function character.actions(c) c:action{name = "Go", run = function() c:heal("x") end} end`:                                                 "Go, line 1: c:heal",
		`function character.on.dawn(c, e) c:spend("Ki Points") end`:                                                                                 "", // another feature's
	} {
		got := strings.Join(Try(src), "\n")
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%s\n got %q, want %q", src, got, want)
		}
	}
}

func BenchmarkTry(b *testing.B) {
	for b.Loop() {
		Try(`function character.sheet(c) if c:switch("Glow") then c:bonus("ac", 1) end end
			function character.on.zero_hp(c, e) c:set_hp(c:roll("1d4")) end`)
	}
}

// Rage is turned on for a use, changes the sheet, and ends with a rest.
func TestRage(t *testing.T) {
	cat := load(t, "srd-packs")
	for _, rules := range []string{"2014", "2024"} {
		src := map[string]string{"2014": "PHB", "2024": "XPHB"}[rules]
		c := New("x", rules)
		c.Classes = []Class{{Class: "Barbarian|" + src, Level: 5}}
		c.Abilities = Scores{16, 14, 14, 10, 10, 10}
		c.Equipment = []Item{{Item: "Greataxe|" + src, Equipped: true}, {Item: "Longbow|" + src, Equipped: true}}
		s := c.Compute(cat)
		if len(s.Switches) != 1 || s.Switches[0].Name != "Rage" || s.Switches[0].On || len(s.Resist) != 0 {
			t.Fatalf("%s: switches %+v, resist %v", rules, s.Switches, s.Resist)
		}
		pool := s.Switches[0].Pool
		s.Flip(0, false)
		s = c.Compute(cat)
		if axe, bow := attack(s, "Greataxe"), attack(s, "Longbow"); axe.Damage != "1d12+5 slashing" || bow.Damage != "1d8+2 piercing" ||
			len(s.Resist) != 3 || s.Uses[pool].Used != 1 || !s.Switches[0].On {
			t.Errorf("%s: raging: %+v, %+v, resist %v, uses %+v", rules, axe, bow, s.Resist, s.Uses[pool])
		}
		s.Flip(0, true) // by mistake: the use comes back
		if s = c.Compute(cat); s.Uses[pool].Used != 0 || s.Switches[0].On {
			t.Errorf("%s: undone: %+v", rules, s.Uses[pool])
		}
		s.UseFeature(pool, 99)
		s = c.Compute(cat)
		if s.Flip(0, false); len(c.Play.Active) != 0 {
			t.Errorf("%s: raged without any left", rules)
		}
		s.LongRest()
		s = c.Compute(cat)
		s.Flip(0, false)
		data, err := c.Encode(cat)
		if err != nil {
			t.Fatal(err)
		}
		if back, err := Parse(data); err != nil || !back.Play.isActive("rage") {
			t.Errorf("%s: not kept: %v", rules, err)
		}
		if s = c.Compute(cat); s.C == c {
			s.ShortRest(0, 0)
		}
		if len(c.Play.Active) != 0 {
			t.Errorf("%s: still raging after a rest", rules)
		}
	}
}

// Ki, dice and extra damage dice.
func TestSpendAndDice(t *testing.T) {
	cat := load(t, "srd-packs")
	roll := func(s *Sheet, name string) string {
		for _, d := range s.Dice {
			if d.Name == name {
				return d.Roll
			}
		}
		return ""
	}
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Monk|XPHB", Level: 5}}
	s := c.Compute(cat)
	i := slices.IndexFunc(s.Spends, func(x Spend) bool { return x.Name == "Flurry of Blows" })
	if i < 0 || s.Uses[s.Spends[i].Pool].Name != "Focus Points" || s.Spends[i].Cost != 1 {
		t.Errorf("spends %+v", s.Spends)
	}
	c.Classes = []Class{{Class: "Rogue|XPHB", Level: 5}}
	if s = c.Compute(cat); roll(s, "Sneak Attack") != "3d6" {
		t.Errorf("rogue's dice %+v", s.Dice)
	}
	c.Classes = []Class{{Class: "Fighter|XPHB", Level: 5}}
	if s = c.Compute(cat); roll(s, "Second Wind") != "1d10+5" {
		t.Errorf("fighter's dice %+v", s.Dice)
	}
	c.Classes = []Class{{Class: "Paladin|XPHB", Level: 11}}
	c.Equipment = []Item{{Item: "Longsword|XPHB", Equipped: true}}
	if a := attack(c.Compute(cat), "Longsword"); !strings.HasSuffix(a.Damage, "slashing + 1d8 (Radiant Strikes)") {
		t.Errorf("%+v", a)
	}
}

// Speeds are the best of each way of moving, and advantage counts once.
func TestSpeedsAndEdges(t *testing.T) {
	give := func(e ...effect.Effect) (out []active) {
		for _, x := range e {
			out = append(out, active{Effect: x, source: source{name: "Lamp"}})
		}
		return out
	}
	fast := func(x ...string) effect.Effect { return effect.Effect{Grant: &effect.Grant{Speeds: x}} }
	adv := func(dis bool, only string, on ...string) effect.Effect {
		return effect.Effect{Advantage: &effect.Advantage{On: on, Only: only, Disadvantage: dis}}
	}
	s := &Sheet{C: New("x", "2024"), Speed: 30, Speeds: []string{"swim"}}
	s.effects = give(fast("fly 20 ft."), fast("fly 60 ft.", "climb"), fast("walk 35 ft."), effect.Effect{Bonus: &effect.Bonus{To: []string{"speed"}, Add: "10"}},
		adv(false, "", "Stealth"), adv(false, "", "Stealth"), adv(true, "", "Stealth"), adv(false, "", "saves"), adv(false, "against soot", "checks"))
	s.speeds()
	if s.Speed != 45 || strings.Join(s.Speeds, ", ") != "fly 60 ft., climb 45 ft., swim 45 ft." {
		t.Errorf("%d, %v", s.Speed, s.Speeds)
	}
	if s.edges(); len(s.Edges) != 4 || s.edge("checks", "Stealth") != 0 || s.edge("saves", "wis saves") != 1 || s.edge("checks", "Arcana") != 0 {
		t.Errorf("%+v", s.Edges)
	}
}

// Chain mail is loud, and a raging barbarian strong.
func TestAdvantageOnSheet(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Barbarian|XPHB", Level: 5}}
	c.Play.Active = []string{"Rage"}
	s := c.Compute(cat)
	if s.Saves[0].Edge != 1 || s.Saves[1].Edge != 1 || s.Saves[2].Edge != 0 { // Danger Sense for Dexterity
		t.Errorf("saves %+v", s.Saves)
	}
	c.Equipment = []Item{{Item: "Chain Mail|XPHB", Equipped: true}}
	s = c.Compute(cat)
	i := slices.IndexFunc(s.Skills, func(k Check) bool { return k.Name == "Stealth" })
	if s.Skills[i].Edge != -1 || s.Saves[0].Edge != 0 {
		t.Errorf("in chain mail: %+v, %+v", s.Skills[i], s.Saves[0])
	}
}

// Getting back slots and points.
func TestRegain(t *testing.T) {
	cat := load(t, "srd-packs")
	at := func(s *Sheet, name string) int {
		t.Helper()
		i := slices.IndexFunc(s.Regains, func(r Regain) bool { return r.Name == name })
		if i < 0 {
			t.Fatalf("no %s in %+v", name, s.Regains)
		}
		return i
	}
	// A level 5 wizard gets back three levels of slots.
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Wizard|XPHB", Level: 5}}
	s := c.Compute(cat)
	i := at(s, "Arcane Recovery")
	if _, _, err := s.RegainAsk(i); err == nil {
		t.Error("slots back with none used")
	}
	c.Play.Slots = map[int]int{1: 3, 2: 1}
	s = c.Compute(cat)
	if q, guess, err := s.RegainAsk(i); q == "" || guess != "2 1" || err != nil {
		t.Errorf("%q, %q, %v", q, guess, err)
	}
	for _, bad := range []string{"", "x", "3", "2 2", "2 1 1", "-1"} {
		if s.Regain(i, bad) == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	if len(c.Play.Uses) != 0 || c.Play.Slots[1] != 3 {
		t.Errorf("a refusal changed something: %+v", c.Play)
	}
	if err := s.Regain(i, "1, 1 1"); err != nil || c.Play.Slots[1] != 0 || c.Play.Slots[2] != 1 {
		t.Errorf("%v, %+v", err, c.Play)
	}
	s = c.Compute(cat)
	if _, _, err := s.RegainAsk(i); err == nil || !strings.Contains(err.Error(), "used up") {
		t.Errorf("twice: %v", err)
	}

	// A sorcerer turns points into a slot beyond the usual, and back.
	c = New("x", "2024")
	c.Classes = []Class{{Class: "Sorcerer|XPHB", Level: 5}}
	s = c.Compute(cat)
	i = at(s, "Create Spell Slot")
	if _, guess, err := s.RegainAsk(i); guess != "3" || err != nil {
		t.Errorf("%q, %v", guess, err)
	}
	if err := s.Regain(i, "2"); err != nil || c.Play.Slots[2] != -1 || c.Play.Uses["Sorcery Points"] != 3 {
		t.Fatalf("%v, %+v", err, c.Play)
	}
	s = c.Compute(cat)
	if s.Regain(i, "2") == nil {
		t.Error("made a slot with 2 points left")
	}
	if err := s.Regain(at(s, "Convert Spell Slot"), "2"); err != nil || c.Play.Slots[2] != 0 || c.Play.Uses["Sorcery Points"] != 1 {
		t.Errorf("%v, %+v", err, c.Play)
	}
	c.Play.Slots = map[int]int{2: -1}
	if s = c.Compute(cat); true {
		s.LongRest()
	}
	if len(c.Play.Slots) != 0 {
		t.Errorf("an extra slot after a long rest: %v", c.Play.Slots)
	}

	// A warlock's pact slots, a monk's points, and what comes with a rest.
	c = New("x", "2024")
	c.Classes = []Class{{Class: "Warlock|XPHB", Level: 5}}
	c.Play.PactSlots = 2
	s = c.Compute(cat)
	if err := s.Regain(at(s, "Magical Cunning"), ""); err != nil || c.Play.PactSlots != 1 || c.Play.Uses["Magical Cunning"] != 1 {
		t.Errorf("%v, %+v", err, c.Play)
	}
	c.Classes = []Class{{Class: "Monk|XPHB", Level: 15}}
	c.Play = Play{Uses: map[string]int{"Focus Points": 13}}
	s = c.Compute(cat)
	if err := s.Regain(at(s, "Perfect Focus"), ""); err != nil || c.Play.Uses["Focus Points"] != 11 {
		t.Errorf("%v, %+v", err, c.Play)
	}
	c.Classes = []Class{{Class: "Ranger|XPHB", Level: 10}}
	c.Play = Play{Exhaustion: 2}
	c.Compute(cat).ShortRest(0, 0)
	if c.Play.Exhaustion != 1 {
		t.Errorf("exhaustion %d after a rest", c.Play.Exhaustion)
	}
}

// Costs paid with a slot, and with a hit die.
func TestPay(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2014")
	c.Classes = []Class{{Class: "Paladin|PHB", Level: 5}}
	s := c.Compute(cat)
	i := slices.IndexFunc(s.Spends, func(x Spend) bool { return x.Name == "Divine Smite" })
	if i < 0 {
		t.Fatalf("spends %+v", s.Spends)
	}
	x := s.Spends[i]
	if q, guess, err := s.PayAsk(x); q == "" || guess != "1" || err != nil {
		t.Errorf("%q, %q, %v", q, guess, err)
	}
	if s.Pay(x, "3") == nil || s.Pay(x, "") == nil {
		t.Error("paid with a slot that isn't there")
	}
	if err := s.Pay(x, "2"); err != nil || c.Play.Slots[2] != 1 {
		t.Errorf("%v, %+v", err, c.Play)
	}
	die := Spend{Name: "Lamp", Pool: -1, From: effect.HitDie}
	for range 5 {
		if err := s.Pay(die, ""); err != nil {
			t.Error(err)
		}
		s = c.Compute(cat)
	}
	if s.HitDiceLeft() != 0 || s.Pay(die, "") == nil {
		t.Errorf("%d hit dice left", s.HitDiceLeft())
	}
}

// A wand's charges are spent by its spells and come back at dawn, not with a
// rest; a second wand has its own.
func TestCharges(t *testing.T) {
	cat := load(t, "srd-packs")
	c := New("x", "2024")
	c.Classes = []Class{{Class: "Wizard|XPHB", Level: 5}}
	wand := Item{Item: "Wand of Fireballs|XDMG", Equipped: true, Attuned: true}
	c.Equipment = []Item{wand, wand, {Item: "Pearl of Power|XDMG", Equipped: true, Attuned: true}}
	s := c.Compute(cat)
	a, b, pearl := s.pool("Wand of Fireballs"), s.pool("Wand of Fireballs (2)"), s.pool("Pearl of Power")
	if a < 0 || b < 0 || pearl < 0 {
		t.Fatalf("uses %+v", s.Uses)
	}
	if u := s.Uses[a]; u.Max != 7 || u.Reset != ResetDawn || u.Back != "1d6+1" {
		t.Errorf("%+v", u)
	}
	if n, ok := s.Uses[a].Average(); n != 4 || !ok {
		t.Errorf("average %d, %v", n, ok)
	}
	pools := []int{}
	for _, x := range s.Spends {
		if x.Name == "Fireball" {
			pools = append(pools, x.Pool)
		}
	}
	if !slices.Equal(pools, []int{a, b}) {
		t.Errorf("fireballs from %v", pools)
	}
	if !slices.ContainsFunc(s.Regains, func(r Regain) bool { return r.Name == "Pearl of Power" && r.Slots() && r.level == 3 && r.Own == pearl }) {
		t.Errorf("regains %+v", s.Regains)
	}
	s.UseFeature(b, 6)
	s.UseFeature(pearl, 1)
	s.LongRest()
	s = c.Compute(cat)
	if got := s.AtDawn(); !slices.Equal(got, []int{b, pearl}) && !slices.Equal(got, []int{pearl, b}) {
		t.Fatalf("at dawn %v of %+v", got, s.Uses)
	}
	s.Refill(b, 4)
	s.Refill(pearl, 0)
	if s = c.Compute(cat); s.Uses[b].Used != 2 || s.Uses[pearl].Used != 0 {
		t.Errorf("after dawn %+v", s.Uses)
	}
}

// The examples in the docs work.
func TestDocs(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join(testutil.RepoRoot(t), "docs", "scripts.md"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, part := range strings.Split(string(doc), "```lua\n")[1:] {
		src, _, _ := strings.Cut(part, "```")
		n++
		if err := script.Check(src); err != nil {
			t.Errorf("%v\n%s", err, src)
		}
		for _, p := range Try(src) {
			t.Errorf("%s\n%s", p, src)
		}
	}
	if n < 5 {
		t.Errorf("%d examples", n)
	}
}
