package character

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// The sentences are made up, in the way the books put it.
func TestReadWording(t *testing.T) {
	for text, want := range map[string]string{
		"When you join the lamplighters, you gain proficiency with light armor, shields, and the whip.":  "armor [Light armor Shields] weapons [Whip]",
		"You gain proficiency with Heavy armor and Glassblower's Tools. You like lamps.":                 "armor [Heavy armor] tools [Glassblower's Tools]",
		"You gain proficiency with martial weapons and training with medium armor.":                      "weapons [Martial weapons] armor [Medium armor]",
		"You gain proficiency in the Arcana and Stealth skills, and you learn a lamp's true name.":       "skills [Arcana Stealth]",
		"You gain proficiency in one of the following skills of your choice: Stealth or Sleight of Hand": "choose 1 skill [Sleight of Hand Stealth]",
		"You gain proficiency in the Nature or Survival skill (your choice).":                            "choose 1 skill [Nature Survival]",
		"You gain proficiency with two skills of your choice.":                                           "choose 2 skill []",
		"You gain proficiency in a skill of your choice from the skills available to Lamplighters.":      "choose 1 skill [class]",
		"You gain proficiency in Wisdom and Charisma saving throws.":                                     "saves [wis cha]",
		"You gain proficiency with one type of artisan's tools of your choice.":                          "choose 1 tool [artisan's tools]",
		// Not given, or not always.
		"While the lamp is lit, you have proficiency with martial weapons.":               "",
		"If you already have this proficiency, you gain proficiency with a set of wicks.": "",
		"You can throw a lamp with which you have proficiency.":                           "",
		// Given, in words that aren't known: said, not guessed.
		"You gain proficiency with whatever the lamp shows you.": "unread",
		"You have proficiency with it.":                          "unread",
	} {
		list, unread := readWording(text)
		var got []string
		for _, e := range list {
			if c := e.Choose; c != nil {
				got = append(got, fmt.Sprintf("choose %d %s %v", c.Count.At(effect.Env{}), c.What, c.From))
				continue
			}
			for _, x := range []struct {
				name string
				list []string
			}{{"armor", e.Grant.Armor}, {"weapons", e.Grant.Weapons}, {"tools", e.Grant.Tools}, {"skills", e.Grant.Skills}, {"saves", e.Grant.Saves}} {
				if len(x.list) > 0 {
					got = append(got, fmt.Sprint(x.name, " ", x.list))
				}
			}
		}
		if len(unread) > 0 {
			got = append(got, "unread")
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%s\n got %q\nwant %q", text, s, want)
		}
	}
}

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

// Every entry of the table names a feature of the books, and its numbers
// are ones the sheet has.
func TestOfficialKeys(t *testing.T) {
	cat := load(t, "packs")
	have := map[string]bool{}
	var note func(group, rules string, b block)
	note = func(group, rules string, b block) {
		for _, g := range []string{group, "*"} {
			for _, r := range []string{"", "|" + rules} {
				have[strings.ToLower(g+"/"+b.name+r)] = true
			}
		}
		for _, o := range b.options {
			note(group, rules, readBlock(o.Name, o.Children))
		}
		for _, in := range b.inner {
			note(group, rules, in)
		}
	}
	s := &Sheet{cat: cat, C: New("x", "2024")}
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		row := &cat.Entities[i].Row
		rules := s.rulesOf(row.Ref())
		read := func(group string, b any, get func() (string, entries.Nodes)) {
			if err := cat.Body(id, b); err != nil {
				t.Fatal(err)
			}
			name, ns := get()
			note(group, rules, readBlock(name, ns))
		}
		switch row.Kind {
		case model.KindClassFeature, model.KindSubclassFeature:
			var b body.ClassFeature
			if err := cat.Body(id, &b); err != nil {
				t.Fatal(err)
			}
			note(b.ClassName, rules, readBlock(b.Name, b.Entries))
		case model.KindFeat:
			var b body.Feat
			read("Feat", &b, func() (string, entries.Nodes) { return b.Name, b.Entries })
		case model.KindOptionalFeature:
			var b body.OptionalFeature
			read("Option", &b, func() (string, entries.Nodes) { return b.Name, b.Entries })
		case model.KindSpecies:
			var b body.Species
			if err := cat.Body(id, &b); err != nil {
				t.Fatal(err)
			}
			for _, x := range traits(b.Entries) {
				note("Species", rules, readBlock(x.Name, x.Children))
			}
		}
	}
	numbers := slices.Clone(effect.Bonuses)
	for _, k := range Skills {
		numbers = append(numbers, strings.ToLower(k.Name))
	}
	for k, list := range effect.Official() {
		if !have[k] {
			t.Errorf("%s: no such feature", k)
		}
		for _, e := range list {
			for b := range e.Bonus {
				if !slices.Contains(numbers, b) {
					t.Errorf("%s adds to %q, which isn't on the sheet", k, b)
				}
			}
			if e.Use != nil && !slices.Contains(Resets, e.Use.Reset) {
				t.Errorf("%s resets on %q", k, e.Use.Reset)
			}
		}
	}
}
