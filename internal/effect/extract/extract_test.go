package extract

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/entries"
)

// The sentences are made up, in the way the books put it.
func TestReadProficiencies(t *testing.T) {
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
		list, unread := readProficiencies(text)
		var got []string
		for _, e := range list {
			if c := e.Choose; c != nil {
				n := 1
				if c.Count != "" {
					n = c.Count.At(effect.Env{})
				}
				got = append(got, fmt.Sprintf("choose %d %s %v", n, c.What, c.From))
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

// How often, in made-up features.
func TestReadUse(t *testing.T) {
	for text, want := range map[string]string{
		"You can light a lamp a number of times equal to your Wisdom modifier (minimum of once), and you regain all expended uses when you finish a Long Rest.": "wis min 1 long rest",
		"You can do so a number of times equal to your proficiency bonus. You regain them when you finish a short or long rest.":                                "pb short rest",
		"Once you use this feature, you can't use it again until you finish a short rest.":                                                                      "1 short rest",
		"Once you light the lamp, a creature can't put it out until you finish a long rest.":                                                                    "",
		"You can't use this feature again until you finish a short or long rest.":                                                                               "1 short rest",
		"After you light the lamp, you can't do so again until you complete a long rest.":                                                                       "1 long rest",
		"You can light it for free, and you must finish a Long Rest before you can light it in this way again.":                                                 "1 long rest",
		"You can light it once with this trait, and you regain the ability to do so when you finish a long rest.":                                               "1 long rest",
		"If the moth succeeds, you can't use this feature on it again until you finish a long rest.":                                                            "",
		"You light a number of lamps equal to your Wisdom modifier.":                                                                                            "",
	} {
		got := ""
		if u := readUse("Lamp", text); u != nil {
			got = string(u.Max) + " " + u.Reset
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

func block1(name, text string) entries.Node {
	return entries.Entries{Name: name, Children: entries.Nodes{entries.Text(text)}}
}

func show(list []effect.Effect) string {
	b, _ := json.Marshal(list)
	return string(b)
}

// What's written by hand counts over the data's fields, and those over the
// wording, about the same thing.
func TestSources(t *testing.T) {
	ft := &body.Feat{Name: "Lamplighter", Entries: entries.Nodes{
		entries.Text("You gain proficiency in the Arcana skill and with Glassblower's Tools."), block1("Wick", "You gain proficiency with shields.")}}
	given := []effect.Effect{{Grant: &effect.Grant{Skills: []string{"Stealth"}}}}
	hand := func(name string) ([]effect.Effect, bool) {
		if name == "Wick" {
			return []effect.Effect{{Bonus: &effect.Bonus{To: []string{"ac"}, Add: "1"}}}, true
		}
		return nil, false
	}
	list, ok := Of(ft, hand, given)
	want := `[{"part":"Wick","bonus":{"to":["ac"],"add":"1"}},{"grant":{"skills":["Stealth"]}}]`
	if got := show(list); !ok || got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if ft.Effects = []effect.Effect{}; len(Effects(ft)) != 0 {
		t.Error("an empty list was taken as none given")
	}
	if ft.Effects = nil; len(Effects(ft)) == 0 {
		t.Error("the wording wasn't read")
	}
}

// An option's effects count when it's chosen.
func TestOptions(t *testing.T) {
	f := &body.ClassFeature{Name: "Trade", Entries: entries.Nodes{entries.Text("You gain one of the following options of your choice."),
		entries.Entries{Children: entries.Nodes{block1("Snuffer", "You gain proficiency with shields."), block1("Trimmer", "You see well.")}}}}
	list, _ := Of(f, nil, nil)
	want := `[{"choose":{"what":"option","from":["Snuffer","Trimmer"]}},{"part":"Snuffer","when":["chose Snuffer"],"grant":{"armor":["Shields"]}}]`
	if got := show(list); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestReadLanguages(t *testing.T) {
	sp := &body.Species{Name: "Mothfolk", Entries: entries.Nodes{block1("Languages", "You can speak, read, and write Common and Moth and one extra language of your choice.")}}
	list, _ := Of(sp, nil, nil)
	want := `[{"part":"Languages","grant":{"languages":["Common","Moth"]}},{"part":"Languages","choose":{"what":"language"}}]`
	if got := show(list); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// What it costs, in made-up features.
func TestReadSpend(t *testing.T) {
	for text, want := range map[string]string{
		"You can spend 2 ki points to light a lamp.":                             "Ki Points 2",
		"You can expend one use of your Bardic Inspiration to snuff it.":         "Bardic Inspiration ",
		"As an action, you light the lamp, using your Channel Divinity.":         "Channel Divinity ",
		"You can expend a Superiority Die and add it to the light.":              "Superiority Dice ",
		"Whenever you spend 1 sorcery point, the lamp flickers.":                 "",
		"You light it without expending a use of your Wild Shape.":               "",
		"You can expend 1 to 5 sorcery points to make it brighter.":              "",
		"When you hit, you can expend 7 Focus Points to put the creature's out.": "Focus Points 7",
	} {
		got := ""
		if x := readSpend("Lamp", text); x != nil {
			got = x.From + " " + string(x.Cost)
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	if readSpend("Channel Divinity", "You can use your Channel Divinity to glow.") != nil {
		t.Error("a pool spends itself")
	}
}

// Parts of a feature written by hand still say what they cost.
func TestHandParts(t *testing.T) {
	f := &body.ClassFeature{Name: "Lamp Oil", Entries: entries.Nodes{entries.Text("You have oil. You gain proficiency with shields."),
		block1("Flare", "You can expend one use of your Wild Shape to flare. You gain proficiency with heavy armor.")}}
	hand := func(name string) ([]effect.Effect, bool) {
		return []effect.Effect{{Use: &effect.Use{Name: "Lamp Oil", Max: "1", Reset: effect.ResetLong}}}, name == "Lamp Oil"
	}
	list, _ := Of(f, hand, nil)
	want := `[{"use":{"name":"Lamp Oil","max":"1","reset":"long rest"}},{"part":"Flare","spend":{"name":"Flare","from":"Wild Shape"}}]`
	if got := show(list); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// Advantage and speeds, in made-up wordings.
func TestReadState(t *testing.T) {
	for text, want := range map[string]string{
		"You have advantage on saving throws against soot.":                                     `[{"advantage":{"on":["saves"],"only":"against soot"}}]`,
		"You have Advantage on Wisdom (Perception) checks that rely on lamplight.":              `[{"advantage":{"on":["Perception"],"only":"that rely on lamplight"}}]`,
		"You have advantage on Wisdom and Charisma saving throws, and you can't be dazzled.":    `[{"advantage":{"on":["wis saves","cha saves"]}}]`,
		"While raging, you have advantage on Strength checks.":                                  `[{"when":["active Rage"],"advantage":{"on":["str checks"]}}]`,
		"You light it for 1 minute. While it burns, you smell of oil.":                          `null`,
		"You glow for 10 minutes. You have advantage on Charisma (Performance) checks.":         `[{"when":["active Lamp"],"advantage":{"on":["Performance"]}}]`,
		"You have advantage on the next attack roll you make.":                                  `null`,
		"If a creature is within 5 feet of you, you have advantage on Dexterity saving throws.": `null`,
		"You have a climbing speed equal to your walking speed.":                                `[{"grant":{"speeds":["climb"]}}]`,
		"You gain a flying speed of 30 feet while you aren't wearing medium or heavy armor.":    `[{"when":["no medium armor"],"grant":{"speeds":["fly 30 ft."]}}]`,
		"Your speed increases by 10 feet while you aren't wearing heavy armor.":                 `[{"when":["no heavy armor"],"bonus":{"to":["speed"],"add":"10"}}]`,
		"Your walking speed increases to 35 feet.":                                              `[{"grant":{"speeds":["walk 35 ft."]}}]`,
		"Until the end of the turn, your speed increases by 10 feet.":                           `null`,
	} {
		list := append(readAdvantage("Lamp", text, false), readSpeeds("Lamp", text, false, false)...)
		if got := show(list); got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
	// What's inside a feature that lasts a while, or gives one of several
	// things, has a switch.
	f := &body.ClassFeature{Name: "Lit", Entries: entries.Nodes{entries.Text("You shine for 10 minutes and gain these benefits."), block1("Glide", "You have a Fly Speed of 30 feet.")}}
	none := func(string) ([]effect.Effect, bool) { return nil, false }
	if list, _ := Of(f, none, nil); show(list) != `[{"part":"Glide","when":["active Lit"],"grant":{"speeds":["fly 30 ft."]}}]` {
		t.Errorf("inside: %s", show(list))
	}
}

// Using something again for a price, in made-up features.
func TestReadRestore(t *testing.T) {
	for text, want := range map[string]string{
		"Once you light it, you can't do so again until you finish a Long Rest unless you expend a level 3+ spell slot (no action required) to restore your use of it.": "spell slot 3",
		"You can also restore your use of it by expending one use of your Bardic Inspiration (no action required).":                                                     "Bardic Inspiration ",
		"It stays dark unless you expend a Pact Magic spell slot (no action required) to restore your use of it.":                                                       "pact slot ",
		"It stays dark unless you expend three Psionic Energy Dice (no action required) to restore your use of it.":                                                     "Psionic Energy Dice 3",
		"You can restore Hit Points by expending one use of your Bardic Inspiration.":                                                                                   "",
	} {
		got := ""
		r, rest := readRestore("Lamp", text)
		if r != nil {
			got = r.For + " " + string(r.Cost)
			if readSpend("Lamp", rest) != nil {
				t.Errorf("%s: also spent when it's used", text)
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

// Slots, hit dice and extra damage, in made-up features.
func TestReadCostsAndDice(t *testing.T) {
	for text, want := range map[string]string{
		"When you hit a creature, you can expend one spell slot to dazzle it.":              "spell slot ",
		"As an action, you can expend a level 3+ spell slot to light the town.":             "spell slot 3",
		"Once per turn, you can expend a Pact Magic spell slot to flare.":                   "pact slot ",
		"You can cast Light without expending a spell slot.":                                "",
		"When you cast a spell using a spell slot, you can brighten the lamp.":              "",
		"As a bonus action, you can expend one of your Hit Point Dice and roll it.":         "hit die ",
		"When you fail, you can expend a use of your Second Wind to keep the lamp from it.": "Second Wind ",
	} {
		got := ""
		if x := readSpend("Lamp", text); x != nil {
			got = x.From + " " + string(x.Cost)
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]string{
		"When you hit, the target takes an extra 1d6 fire damage.":                                                    "1d6",
		"You can deal an extra 1d8 damage. When you reach 14th level, the extra damage increases to 2d8.":             "1d8 then 2d8 at 14",
		"You deal an extra 2d6 fire damage. The damage increases, to 3d6 at 5th level and 5d6 at 10th level.":         "2d6 then 3d6 at 5 then 5d6 at 10",
		"The beast's bite deals an extra 1d6 damage when you ask.":                                                    "",
		"You hurl oil. The target takes an extra 1d10 damage for each additional ki point.":                           "",
		"Choose what you add. The target takes an extra 1d6 cold damage. The target takes an extra 1d10 fire damage.": "",
	} {
		got := ""
		if x := readDice("Lamp", text); x != nil {
			got = string(x.Roll)
			if err := x.Roll.Check(); err != nil {
				t.Error(err)
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	if r, _ := readRestore("Lamp", "You can't light it again until you finish a long rest, unless you expend a spell slot of 2nd level or higher to use this feature again."); r == nil || r.For != effect.SpellSlot || r.Cost != "2" {
		t.Errorf("again: %+v", r)
	}
}
