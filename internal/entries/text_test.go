package entries

import (
	"strings"
	"testing"
)

// A hand-written text reads as expected.
func TestParseText(t *testing.T) {
	src := `The goblin is small.

**Nimble Escape.** The goblin can take the {@action Disengage} action.
  A second paragraph of it.

- plain item
- **Named.** item text
-- **Sub.** sub item

::: table Trinkets
  | d6 | Trinket |
  |-- col-2 text-center --|-- col-10 --|
  | {=roll 1-3} | A {@item dagger\|phb} \| or not |
  | {=roll 4 pad} | {=dice 1d6+2 -1} |
  ^ A footnote.

::: readaloud
  Read this aloud.

---
`
	got, errs := Parse(src)
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	want := Nodes{
		Text("The goblin is small."),
		Entries{Name: "Nimble Escape", Children: Nodes{Text("The goblin can take the {@action Disengage} action."), Text("A second paragraph of it.")}},
		List{Items: Nodes{Text("plain item"), ListItem{Name: "Named", Children: Nodes{Text("item text")}},
			ListItem{Name: "Sub", Sub: true, Children: Nodes{Text("sub item")}}}},
		Table{Caption: "Trinkets", ColLabels: []string{"d6", "Trinket"}, ColStyles: []string{"col-2 text-center", "col-10"},
			Rows: []Nodes{
				{RollCell{Min: 1, Max: 3}, Text("A {@item dagger|phb} | or not")},
				{RollCell{Min: 4, Max: 4, Pad: true}, Dice{Terms: []DiceTerm{{Number: 1, Faces: 6, Modifier: 2}, {Modifier: -1}}}},
			}, Footnotes: Nodes{Text("A footnote.")}},
		Inset{Style: InsetReadAloud, Children: Nodes{Text("Read this aloud.")}},
		Rule{},
	}
	for i := range max(len(got), len(want)) {
		if i >= len(got) || i >= len(want) || !same(got[i], want[i]) {
			t.Errorf("node %d:\n got %s\nwant %s", i, jsonAt(got, i), jsonAt(want, i))
		}
	}
	// And prints back to a text that reads the same.
	back, errs := Parse(Print(got))
	if len(errs) > 0 || len(back) != len(got) {
		t.Fatalf("reparse: %d nodes, %v\n%s", len(back), errs, Print(got))
	}
}

func jsonAt(ns Nodes, i int) string {
	if i >= len(ns) {
		return "-"
	}
	return jsonLine(ns[i])
}

// Problems name their line.
func TestParseErrors(t *testing.T) {
	_, errs := Parse("ok\n\n::: frob\n  x\n\n{=dice two}\n")
	var msgs []string
	for _, e := range errs {
		msgs = append(msgs, e.Error())
	}
	if got := strings.Join(msgs, "; "); got != `line 3: unknown directive "frob"; line 6: bad dice term "two"` {
		t.Errorf("errors: %s", got)
	}
}

// Text that looks like syntax is escaped, and weird nodes fall back to
// JSON, so every tree round-trips.
func TestPrintRoundTrip(t *testing.T) {
	for _, ns := range []Nodes{
		{Text("- not a list"), Text("**Not.** an entry"), Text("::: nor this"), Text("\\ backslash"), Text("---")},
		{Text("  leading spaces"), Text("two\n\nparagraphs"), Text("")},
		{List{Items: Nodes{Text("a")}}, List{Items: Nodes{Text("b")}}},
		{Entries{Name: "Ends.**odd", Children: Nodes{Text("x")}}, Entries{Children: Nodes{Text("unnamed")}}},
		{Entries{Style: StyleOptions, Count: 2, Children: Nodes{Text("pick")}}, Quote{By: "Elminster", From: "a \"book\"", Children: Nodes{Text("q")}}},
		{List{Style: "list-hang-notitle", Columns: 3, Items: Nodes{ListItem{Name: "A", Children: Nodes{Text("x"), List{Items: Nodes{Text("nested")}}}}}}},
		{Table{Rows: []Nodes{{Text("-"), Text("{=not}"), Bonus{Value: 10, Speed: true}}}}},
		{Spellcasting{Name: "Spellcasting", Header: Nodes{Text("h")}}, Unknown{Type: "x", Raw: "{}"}, Image{Href: "a b.png", Title: "T"}},
		{Statblock{Tag: "creature", Name: "Goblin", Source: "MM"}, AbilityFormula{Name: "Spell save DC", Attributes: []string{"wis"}, Attack: true}},
	} {
		s := Print(ns)
		got, errs := Parse(s)
		if len(errs) > 0 || len(got) != len(ns) {
			t.Errorf("%d nodes, %v from:\n%s", len(got), errs, s)
			continue
		}
		for i := range ns {
			if !same(got[i], ns[i]) {
				t.Errorf("node %d:\n got %s\nwant %s\ntext:\n%s", i, jsonLine(got[i]), jsonLine(ns[i]), s)
			}
		}
	}
}
