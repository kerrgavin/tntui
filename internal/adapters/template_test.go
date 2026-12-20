package adapters

import (
	"encoding/json"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/testutil"
)

// The four 2014 templates build from the MM text (T60).
func TestMonsterTemplatesLoad(t *testing.T) {
	es, err := builder.LoadAdapter(MonsterTemplates{}, testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Shadow Dragon Template": "Living Shadow",
		"Dracolich Template":     "Magic Resistance",
		"Half-Dragon Template":   "Breath Weapon",
		"Spore Servant Template": "Lost Characteristics",
	}
	if len(es) != len(want) {
		t.Fatalf("%d templates", len(es))
	}
	for i := range es {
		_, b, err := MonsterTemplates{}.Convert(&es[i])
		if err != nil {
			t.Fatal(err)
		}
		tm := b.(*body.MonsterTemplate)
		j, _ := json.Marshal(tm.Entries)
		if !strings.Contains(string(j), want[tm.Name]) || tm.Page == 0 || tm.Source != "MM" ||
			len(tm.Examples) == 0 || len(tm.Related) == 0 {
			t.Errorf("%s p%d %s: examples %v related %v, text %.150s", tm.Name, tm.Page, tm.Source, tm.Examples, tm.Related, j)
		}
		if strings.HasPrefix(string(j), `[{"t":"entries","name":"`+tm.Name) {
			t.Errorf("%s: entries repeat the template's heading", tm.Name)
		}
	}
}
