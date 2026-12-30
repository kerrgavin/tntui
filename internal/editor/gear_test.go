package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
)

// Starting equipment is typed a line for each choice, on classes and
// backgrounds.
func TestStartingEquipmentField(t *testing.T) {
	lines := []string{"Chain Mail / Leather Armor; 20 Arrow", "15 gp"}
	for _, kind := range []string{"class", "background"} {
		ed, dir := testEditor(t)
		ed.Command(kind, map[string]string{"class": "classes", "background": "backgrounds"}[kind])
		to(t, ed, "startingEquipment")
		press(ed, "enter")
		if ed.s.area == nil {
			t.Fatalf("%s: no text area", kind)
		}
		press(ed, "any swrod", "esc")
		if v := ansi.Strip(ed.View("form", 120, 40, true)); !strings.Contains(v, `no such kind as "any swrod"`) {
			t.Errorf("%s: a kind there isn't was taken:\n%s", kind, v)
		}
		press(ed, "enter", "ctrl+u", lines[0], "enter", lines[1], "esc")
		if press(ed, "ctrl+s"); ed.s != nil {
			t.Fatalf("%s: not saved: %s %v", kind, ed.s.saveErr, ed.s.problems)
		}
		cat, err := catalog.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer cat.Close()
		var got []string
		for i := range cat.Entities {
			e := &cat.Entities[i]
			switch e.Row.Kind {
			case model.KindClass:
				var b body.Class
				if cat.Body(catalog.EntityID(i), &b) == nil {
					got = b.StartingEquipment
				}
			case model.KindBackground:
				var b body.Background
				if cat.Body(catalog.EntityID(i), &b) == nil {
					got = b.StartingEquipment
				}
			}
		}
		if !slices.Equal(got, lines) {
			t.Errorf("%s: saved %s", kind, strings.Join(got, " | "))
		}
	}
}
