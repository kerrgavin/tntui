package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Each creature starts with a bar as wide as the pane, even when its name
// doesn't fit.
func TestCreatureBar(t *testing.T) {
	r := &Renderer{Theme: DefaultTheme()}
	blocks := []CreatureBlock{{Name: "Goblin Boss", Badge: "MM'14 p166"}, {Name: "Goblin", Badge: "MM'14 p166"}}
	for _, w := range []int{60, 24, 8, 3} {
		doc, starts := r.EncounterCreatures([]Line{TextLine("1 goblin boss with 3d6 goblins", 0)}, blocks, w)
		if len(starts) != 2 {
			t.Fatalf("%d wide: starts %v", w, starts)
		}
		plain := strings.Split(doc.Plain(), "\n")
		for _, s := range starts {
			if n := ansi.StringWidth(doc.Lines[s]); n != w {
				t.Errorf("%d wide: the bar is %d: %q", w, n, doc.Lines[s])
			}
			if !strings.Contains(doc.Lines[s], "\x1b[1;7;") {
				t.Errorf("not a reversed bar: %q", doc.Lines[s])
			}
		}
		if w == 60 && (!strings.HasPrefix(plain[starts[0]], " Goblin Boss  MM'14 p166 ") || !strings.HasSuffix(plain[starts[0]], " 1 of 2")) {
			t.Errorf("bar %q", plain[starts[0]])
		}
	}
}
