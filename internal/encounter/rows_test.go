package encounter

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// testNames knows a few monsters, all from MM.
func testNames() *Names {
	n := &Names{byPhrase: map[string]name{}, words: map[string]bool{}, read: map[string]wasRead{}, odd: map[string][]Unknown{}}
	for _, m := range []string{"Giant Boar", "Goblin", "Goblin Boss", "Wolf", "Fire Giant", "Half-Dragon", "Guard", "Giant", "Veteran", "Merfolk", "Swarm of Rats", "Harpy"} {
		add := func(p string, rank int) {
			n.byPhrase[fold(p)] = name{ref: model.Ref{Kind: model.KindMonster, Name: m, Source: "MM"}, rank: rank}
			for _, w := range wordsRE.FindAllString(fold(p), -1) {
				n.words[w] = true
			}
		}
		add(m, rankName)
		for _, p := range plurals(m) {
			add(p, rankPlural)
		}
	}
	n.longest = 3
	n.sizes()
	return n
}

// rowsAs shows rows with <> around what's linked.
func rowsAs(rows []body.EncounterRow) string {
	var out []string
	for _, r := range rows {
		s := rolls(r.Min, r.Max) + " "
		for _, seg := range markup.Parse(r.Text) {
			switch x := seg.(type) {
			case markup.Text:
				s += string(x)
			case markup.Tag:
				if x.Name == "creature" {
					s += "<" + x.DisplayText() + ">"
				} else {
					s += x.DisplayText()
				}
			}
		}
		if r.Attitude != "" {
			s += " / " + markup.Plain(r.Attitude)
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func TestReadRows(t *testing.T) {
	for _, c := range []struct{ name, text, want, dice string }{
		{"typed", "1-5 | 1d4 giant boars\n6 | A goblin\n7-100 | Nothing", "1–5 1d4 <giant boars>\n6 A <goblin>\n7–100 Nothing", ""},
		{"a PDF", "d100 Encounter\r\n01–05 1d4 giant boars and\r\n2 wolves\r\n06—10 A ﬁre giant’s hunting party: 3d6 gob-\r\nlins led by a half-\r\ndragon\r\n11 − 99 3 harpies\r\n00 Nothing",
			"1–5 1d4 <giant boars> and 2 <wolves>\n6–10 A <fire giant>'s hunting party: 3d6 <goblins> led by a <half-dragon>\n11–99 3 <harpies>\n100 Nothing", "d100"},
		{"a heading on each page", "d12 + d8 | Result\n2. A goblin\nd12 + d8 Encounter\n3. 12 goblins\nd100 | Encounter\n4: A wolf", "2 A <goblin>\n3 12 <goblins>\n4 A <wolf>", "d12 + d8"},
		{"rolls on lines of their own", "1–2\nA goblin\n3\nA wolf\nand 4 goblins", "1–2 A <goblin>\n3 A <wolf> and 4 <goblins>", ""},
		{"Markdown", "| d4 | Encounter |\n|----|----|\n| 1-3 | 2 wolves |\n| 4 | Nothing |", "1–3 2 <wolves>\n4 Nothing", "d4"},
		{"a d10's 0, open ends", "1d10\n1-8 | A wolf\n9 to 9 | A goblin\n0 | Nothing", "1–8 A <wolf>\n9 A <goblin>\n10 Nothing", "d10"},
		{"open ends", "d20 Encounter\n1-15 A wolf\n16+ A goblin", "1–15 A <wolf>\n16–20 A <goblin>", "d20"},
		{"a gap and an overlap", "1-5 A wolf\n8-10 A goblin\n10-12 Nothing", "1–5 A <wolf>\n8–10 A <goblin>\n10–12 Nothing", ""},
		{"attitude", "1 | A goblin | attitude 1d12\n2 | this | that", "1 A <goblin> / 1d12\n2 this | that", ""},
		{"held back", `1 | 2 wolves on \guard, then 2 \goblin bosses`, "1 2 <wolves> on guard, then 2 goblin bosses", ""},
		{"things that aren't rolls", "1 | A tent\n50-foot cliffs\n3,000 gp\n2 | 10 minutes of rain", "1 A tent 50-foot cliffs 3,000 gp\n2 10 minutes of rain", ""},
		{"what it's for in brackets", "1 | 2d6 goblin soldiers (guards) and a swarm of rats", "1 2d6 goblin soldiers (<guards>) and a <swarm of rats>", ""},
	} {
		n := testNames()
		got := n.ReadRows(c.text, "d100")
		if s := rowsAs(got.Rows); s != c.want || got.Dice != c.dice || len(got.Orphans) > 0 {
			t.Errorf("%s: dice %q, orphans %v\n%s\nwant\n%s", c.name, got.Dice, got.Orphans, s, c.want)
		}
		// As text again, it reads the same.
		text := n.RowsText(got.Rows, got.Unlinked)
		if again := n.ReadRows(text, "d100"); !slices.Equal(again.Rows, got.Rows) {
			t.Errorf("%s: written as\n%s\nit reads\n%s", c.name, text, rowsAs(again.Rows))
		}
		if strings.Contains(text, "{@creature") {
			t.Errorf("%s: has tags to edit:\n%s", c.name, text)
		}
	}
	got := testNames().ReadRows("Some say the forest is haunted.\n1 A wolf", "d100")
	if !slices.Equal(got.Orphans, []int{1}) || len(got.Rows) != 1 {
		t.Errorf("a line before the first roll: %+v", got)
	}
}

func TestLinkTags(t *testing.T) {
	n := testNames()
	got, held := n.Link(`1d4+1 goblin bosses, a Wolf and {@b 2 wolves} near \giant rocks`)
	want := `{@dice 1d4 + 1} {@creature Goblin Boss|MM|goblin bosses}, a {@creature Wolf|MM} and {@b 2 wolves} near giant rocks`
	if got != want || !slices.Equal(held, []string{"giant"}) {
		t.Errorf("%s\nwant %s (held %v)", got, want, held)
	}
}

func TestCheck(t *testing.T) {
	n := testNames()
	for text, want := range map[string]string{
		`1-5 | 2 \potions, 3 \web cocoons` + "\n6-20 | Nothing": "",
		"1-5 | A wolf\n6-20 | Nothing":                          "",
		"1-5 | 2d4 gobblins\n6-20 | Nothing":                    `no monster "gobblins" (Goblin?)`,
		"1-5 | A goblin bos\n6-20 | 3 zorbos":                   `no monster "goblin bos" (Goblin Boss?)/no monster "zorbos"`,
		"1-5 | 1 gaint wolf\n6-20 | 3 gaint boars":              `no monster "gaint boars" (Giant Boar?)`,
		"1-5 | 1d4 hours of rain\n6-20 | A crowd, 10 gold":      "",
		"1-5 | A wolf\n8-20 | Nothing":                          "no row for 6–7",
		"1-5 | A wolf\n4-20 | Nothing":                          "4–5 is in more than one row",
		"1-5 | A wolf\n6-25 | Nothing":                          "d20 only rolls 1 to 20",
		"1-5 | 3d4 refugees (guards)\n6-20 | 2 hungry harpies":  "",
	} {
		b := &body.EncounterTable{Dice: "d20"}
		read := n.ReadRows(text, b.Dice)
		b.Rows, b.Unlinked = read.Rows, read.Unlinked
		var got []string
		for _, d := range n.Check(b) {
			got = append(got, d.Msg)
		}
		if s := strings.Join(got, "/"); s != want {
			t.Errorf("%q:\n got %s\nwant %s", text, s, want)
		}
	}
}

// What's known not to be a monster stays known, without its backslash.
func TestKeepWords(t *testing.T) {
	n := testNames()
	b := &body.EncounterTable{Dice: "d2"}
	for _, text := range []string{`1 | 2 \potions and a \wolf` + "\n2 | Rain", ""} {
		if text == "" {
			text = n.RowsText(b.Rows, b.Unlinked)
			if text != `1 | 2 potions and a \wolf`+"\n2 | Rain\n" {
				t.Errorf("%q", text)
			}
		}
		got := n.ReadRows(text, b.Dice)
		b.Rows, b.Unlinked = got.Rows, n.KeepWords(got.Unlinked, b.Unlinked, got.Rows)
		if d := n.Check(b); len(d) > 0 || !slices.Equal(b.Unlinked, []string{"potions", "wolf"}) {
			t.Errorf("%q: %v, unlinked %v", text, d, b.Unlinked)
		}
	}
}

// Words are kept only while a row has them, whole, as ordinary words.
func TestKeepWordsRows(t *testing.T) {
	n := testNames()
	rows := []body.EncounterRow{{Min: 1, Max: 1, Text: "3 potions near a wolf"}, {Min: 2, Max: 2, Text: "A {@creature Goblin|MM}"}}
	got := n.KeepWords([]string{"guard"}, []string{"pot", "potions", "wolf", "goblin", "giant"}, rows)
	if want := []string{"guard", "potions", "wolf"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestReadRoll(t *testing.T) {
	for in, want := range map[string]string{"8": "8 8", "1-5": "1 5", " 01–05 ": "1 5", "96 to 00": "96 100", "00": "100 100",
		"16+": "16 20", "9-6": "0 0 9-6 ends before it starts", "": "0 0 type a roll, like 8, or a range, like 1-5",
		"2 wolves": "0 0 type a roll, like 8, or a range, like 1-5"} {
		lo, hi, err := ReadRoll(in, "d20")
		got := fmt.Sprint(lo, hi)
		if err != nil {
			got += " " + err.Error()
		}
		if got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func TestNextRoll(t *testing.T) {
	row := func(lo, hi int) body.EncounterRow { return body.EncounterRow{Min: lo, Max: hi} }
	for _, c := range []struct {
		dice string
		rows []body.EncounterRow // the new one is at i
		i    int
		want int
	}{
		{"d100", []body.EncounterRow{{}}, 0, 1},
		{"d12 + d8", []body.EncounterRow{{}}, 0, 2},
		{"d100", []body.EncounterRow{row(1, 5), {}}, 1, 6},
		{"d20", []body.EncounterRow{row(1, 5), row(8, 20), {}}, 2, 6}, // the gap
		{"a card", []body.EncounterRow{row(1, 5), {}}, 1, 6},
	} {
		if got := NextRoll(&body.EncounterTable{Dice: c.dice, Rows: c.rows}, c.i); got != c.want {
			t.Errorf("%s %v: %d, want %d", c.dice, c.rows, got, c.want)
		}
	}
}

func TestDiceRange(t *testing.T) {
	for in, want := range map[string]string{"d100": "1 100", "d12 + d8": "2 20", "2d6+3": "5 15", "1d4 - 1": "0 3", "a card": "0 0"} {
		lo, hi := DiceRange(in)
		if got := fmt.Sprint(lo, hi); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}
