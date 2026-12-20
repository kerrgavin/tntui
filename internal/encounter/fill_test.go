package encounter

import (
	"slices"
	"strings"
	"testing"
)

// The rows are the books', some shortened. "?" marks a count the text
// doesn't give.
func TestFromText(t *testing.T) {
	for text, want := range map[string]string{
		"1 {@creature goblin boss} with {@dice 3d6} {@creature goblin||goblins}":                                      "1 goblin boss, 3d6 goblin",
		"1d3 + 2 {@creature noble||nobles} with an escort of 1d10 {@creature guard||guards}":                          "1d3 + 2 noble, 1d10 guard",
		"{@dice 2d4} {@creature hobgoblin||hobgoblins} or {@dice 2d6} {@creature orc||orcs}":                          "2d4 hobgoblin, 2d6 orc",
		"2 {@creature Roc||rocs} or {@creature Killer Whale||killer whales}":                                          "2 Roc, 2 Killer Whale",
		"Hostile {@creature griffon||griffons} or {@creature harpy||harpies}":                                         "1? griffon, 1? harpy",
		"Three {@creature Harpy||harpies} fly by. {@creature Orc||Orcs} jeer.":                                        "3 Harpy, 1? Orc",
		"An elf riding a {@creature pegasus}":                                                                         "1 pegasus",
		"{@dice 1d6} {@creature goblin||goblins} riding {@creature worg||worgs}":                                      "1d6 goblin, 1d6 worg",
		"{@dice 1d6} {@creature goblin||goblins}, each riding a {@creature worg}":                                     "1d6 goblin, 1d6 worg",
		"1 {@creature noble}, all of them astride {@creature camel||camels}":                                          "1 noble, 1? camel",
		"{@dice 3d4} refugees ({@creature commoner||commoners}) fleeing from orcs":                                    "3d4 commoner",
		"A druid leads {@b {@dice 2d6}} {@creature Scout|XMM|Scouts}.":                                                "2d6 Scout",
		"1 {@creature marid} as it lounges with 1 {@creature azer} (attitude for both: {@dice 1d10})":                 "1 marid, 1 azer",
		"{@dice 2d4} cave bears ({@creature Polar Bear||polar bears}; attitude: {@dice 1d6 + 1}) on patrol":           "2d4 Polar Bear",
		"2 {@creature Ogre||ogres} butting each other while 4 {@creature Orc||orcs} cheer":                            "2 Ogre, 4 Orc",
		"1 gold dragon (your choice of {@creature Young Gold Dragon||young} or {@creature Adult Gold Dragon||adult})": "1 Young Gold Dragon, 1 Adult Gold Dragon",
		"succeeding on a {@dc 10} Wisdom check find {@creature gnoll} tracks":                                         "1? gnoll",
		"2d4 {@creature pixie} (75%) or {@creature sprite} (25%)":                                                     "2d4 pixie, 1? sprite",
		"several dozen stray {@creature Larva||larvae}":                                                               "1? Larva",
		"following a herd of antelope ({@creature deer})":                                                             "1? deer",
		"crewed by fifty {@creature Guard||guards} and led by a {@creature Berserker}":                                "50 Guard, 1 Berserker",
		"1 {@creature treant}. The {@creature treant} is friendly to elves.":                                          "1 treant",
		"one is a {@creature Veteran}, the others are {@creature Infantry}":                                           "1 Veteran, 1? Infantry",
		"A deserted camp.": "",
	} {
		cs, guessed := FromText(text)
		var got []string
		for i, c := range cs {
			n := countOr1(c.Count)
			if slices.Contains(guessed, i) {
				n += "?"
			}
			got = append(got, n+" "+c.Monster.Name)
		}
		if s := strings.Join(got, ", "); s != want {
			t.Errorf("%s\n got %s\nwant %s", text, s, want)
		}
	}
}

func countOr1(s string) string {
	if s == "" {
		return "1"
	}
	return s
}

func TestAddOne(t *testing.T) {
	for in, want := range map[string]string{"": "2", "1": "2", "9": "10", "3d6": "3d6 + 1", "3d6 + 1": "3d6 + 2", "2d6+3": "2d6+4", "2d6 - 1": "2d6 - 1 + 1"} {
		got := AddOne(in)
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
		if _, _, ok := Average(got); !ok {
			t.Errorf("%q can't be read back", got)
		}
	}
}
