package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/entries"
)

// T52: lore text with its picture note, pictures only, and none.
func TestLoreCard(t *testing.T) {
	r := &Renderer{Theme: MarkerTheme(), Depth: 2}
	text := func(l *body.Lore) string {
		return ansi.Strip(strings.Join(r.LoreCard("Goblin", l, 60).Lines, "\n"))
	}
	for _, tc := range []struct {
		lore *body.Lore
		want []string
		not  string
	}{
		{&body.Lore{Entries: entries.Nodes{entries.Text("Goblins are small.")}, Images: 2},
			[]string{"Goblin", "Goblins are small.", "2 images (not shown)."}, "No lore"},
		{&body.Lore{Images: 1}, []string{"No lore text.", "1 image (not shown)."}, "for this entry"},
		{nil, []string{"Goblin", "No lore for this entry."}, "image"},
	} {
		s := text(tc.lore)
		for _, w := range tc.want {
			if !strings.Contains(s, w) {
				t.Errorf("lore %+v lacks %q:\n%s", tc.lore, w, s)
			}
		}
		if strings.Contains(s, tc.not) {
			t.Errorf("lore %+v has %q:\n%s", tc.lore, tc.not, s)
		}
	}
}
