package render

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/entries"
)

var update = flag.Bool("update", false, "rewrite golden files")

func decode(t testing.TB, js string) entries.Nodes {
	t.Helper()
	n, err := entries.Decode([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// golden compares got with testdata/name, or rewrites it with -update.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -update)", err)
	}
	if strings.TrimSuffix(string(want), "\n") != got {
		t.Errorf("%s differs (go test -update to accept):\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

// fixtures have the shapes of real 5etools entries.
var fixtures = map[string]string{
	"list": `[
		"You gain the following benefits:",
		{"type": "list", "items": [
			"You gain 10 feet of speed.",
			"Taking the {@action Dash} action lets you ignore {@i difficult terrain} until the turn is over, mud included.",
			{"type": "item", "name": "Opportunist", "entries": ["A creature you have swung at this turn is too busy ducking to make {@action opportunity attack|PHB|opportunity attacks} against you, hit or miss."]},
			{"type": "itemSub", "name": "Sub-item", "entries": ["A nested point."]}
		]},
		{"type": "list", "style": "list-hang-notitle", "items": [
			{"type": "item", "name": "Hanging.", "entries": ["No bullet, hanging indent for long lines that wrap onto a second line."]}
		]}
	]`,
	"table": `[{"type": "table", "caption": "Trouble in the Kettle", "colLabels": ["{@dice d100}", "Effect"],
		"colStyles": ["col-2 text-center", "col-10"],
		"rows": [
			[{"type": "cell", "roll": {"min": 1, "max": 2, "pad": true}}, "The kettle boils over. Roll again at the top of every round for a minute, and skip this row if it comes up a second time."],
			[{"type": "cell", "roll": {"min": 3, "max": 4, "pad": true}}, "Steam settles on every {@condition invisible} creature in the room, and you can see its outline for a minute."],
			[{"type": "cell", "roll": {"exact": 5}}, "A {@creature modron} climbs out of the spout, asks for the time, and leaves by the nearest window 1 minute later."],
			[{"type": "cell", "roll": {"min": 99, "max": 100}}, "The tea is excellent."]
		],
		"footnotes": ["{@note Roll again on a 100 if you like.}"]}]`,
	"inset": `[
		{"type": "inset", "name": "Kettle Lore", "entries": ["Every kettle was made by somebody, and a few of those somebodies were wizards with a grudge.", {"type": "list", "items": ["One", "Two"]}]},
		{"type": "insetReadaloud", "entries": ["The door creaks open. Beyond, a stair spirals down into darkness, and the air smells of old smoke."]},
		{"type": "quote", "entries": ["The sea is a cruel mistress."], "by": "Captain Ahab", "from": "Log"}
	]`,
	"nested": `[
		{"type": "entries", "name": "Spellcasting", "entries": [
			"You have learned to channel arcane power.",
			{"type": "entries", "name": "Cantrips", "entries": ["You know three cantrips of your choice from the wizard spell list."]},
			{"type": "entries", "name": "Spell Slots", "entries": ["The Wizard table shows how many spell slots you have.", {"type": "entries", "name": "Deeper", "entries": ["Even deeper text, rendered inline."]}]},
			{"type": "abilityDc", "name": "Spell", "attributes": ["int"]},
			{"type": "abilityAttackMod", "name": "Spell", "attributes": ["int", "wis", "cha"]}
		]},
		{"type": "entries", "name": "Multiattack", "entries": ["The dragon makes three attacks: one with its bite and two with its claws."]},
		{"type": "spellcasting", "name": "Innate Spellcasting", "headerEntries": ["The lich's spellcasting ability is Intelligence (spell save {@dc 20})."],
			"will": ["{@spell mage hand}", "{@spell prestidigitation}"], "daily": {"3e": ["{@spell fireball}", "{@spell dispel magic}"], "1e": ["{@spell power word kill}"]},
			"spells": {"0": {"spells": ["{@spell ray of frost}"]}, "1": {"slots": 4, "spells": ["{@spell magic missile}", "{@spell shield}"]}, "5": {"lower": 1, "slots": 3, "spells": ["{@spell cloudkill}"]}},
			"footerEntries": ["*The lich casts these spells on itself before combat."]},
		{"type": "image", "href": {"type": "internal", "path": "x.webp"}, "title": "A Lich"},
		{"type": "mysteryNode", "foo": 1}
	]`,
}

func TestGolden(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	for name, js := range fixtures {
		nodes := decode(t, js)
		for _, w := range []int{40, 80, 120} {
			d := r.Entries(nodes, w)
			golden(t, name+"_"+itoa(w)+".golden", d.Plain())
			for i, l := range strings.Split(d.Plain(), "\n") {
				if tw := textWidth(l); tw > w {
					t.Errorf("%s at %d: line %d is %d cells wide: %q", name, w, i, tw, l)
				}
			}
		}
		golden(t, name+"_80.styled.golden", r.Entries(nodes, 80).String())
	}
}

func itoa(n int) string { return strings.TrimSpace(strings.Repeat(" ", 0) + fmtInt(n)) }

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestNoPanics(t *testing.T) {
	r := NewRenderer()
	for name, js := range fixtures {
		nodes := decode(t, js)
		for _, w := range []int{-5, 0, 1, 2, 3, 5, 8} {
			func() {
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("%s at width %d panicked: %v", name, w, p)
					}
				}()
				r.Entries(nodes, w)
			}()
		}
	}
	r.Entries(entries.Nodes{entries.Unknown{Type: "x"}, nil, entries.Table{}, entries.List{}, entries.Inset{}}, 20)
}

func TestWrap(t *testing.T) {
	segs := []Seg{{Text: "Melee Attack Roll:", Style: Mech}, {Text: " "}, {Text: "+5", Style: Dice}, {Text: ", reach 5 ft.  Hit:"}, {Text: "\nnext line"}}
	got := Wrap(segs, 12)
	var plain []string
	for _, l := range got {
		plain = append(plain, l.Plain())
		if l.Width > 12 {
			t.Errorf("line %q too wide", l.Plain())
		}
	}
	want := "Melee Attack|Roll: +5,|reach 5 ft.|Hit:|next line"
	if strings.Join(plain, "|") != want {
		t.Errorf("wrap = %q, want %q", strings.Join(plain, "|"), want)
	}
	// Long words are broken; empty input gives one empty line.
	if l := Wrap([]Seg{{Text: "abcdefghij"}}, 4); len(l) != 3 || l[2].Plain() != "ij" {
		t.Errorf("hard break = %v", l)
	}
	if l := Wrap(nil, 10); len(l) != 1 || l[0].Width != 0 {
		t.Errorf("empty = %v", l)
	}
}

func TestAllocate(t *testing.T) {
	for _, tc := range []struct {
		nat, min []int
		avail    int
		want     []int
	}{
		{[]int{5, 10}, []int{3, 4}, 40, []int{5, 10}},   // fits
		{[]int{5, 100}, []int{5, 12}, 40, []int{5, 35}}, // the wide column absorbs the squeeze
		{[]int{20, 20}, []int{15, 15}, 20, []int{10, 10}},
	} {
		got := allocate(tc.nat, tc.min, tc.avail)
		if strings.Trim(strings.Join(strings.Fields(fmtInts(got)), ","), ",") != strings.Trim(strings.Join(strings.Fields(fmtInts(tc.want)), ","), ",") {
			t.Errorf("allocate(%v, %v, %d) = %v, want %v", tc.nat, tc.min, tc.avail, got, tc.want)
		}
	}
}

func fmtInts(xs []int) string {
	var s []string
	for _, x := range xs {
		s = append(s, fmtInt(x))
	}
	return strings.Join(s, " ")
}
