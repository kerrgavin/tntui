package schema

import (
	"errors"
	"testing"

	"tntui/internal/model"
	"tntui/internal/pack"
)

// Current bodies pass through untouched; older ones run the migrations
// after their version, in order.
func TestMigrate(t *testing.T) {
	raw := []byte(`{"name":"Goblin","hp":{"avg":7}}`)
	got, err := Migrate(Version, model.KindMonster, raw)
	if err != nil || &got[0] != &raw[0] {
		t.Fatalf("current body was re-encoded: %s, %v", got, err)
	}

	saved := migrations
	defer func() { migrations = saved }()
	var ran []int
	migrations = []Migration{
		{To: Version, Body: func(k model.Kind, b map[string]any) error {
			ran = append(ran, Version)
			b["name"] = b["name"].(string) + " (migrated, " + k.String() + ")"
			return nil
		}},
		{To: Version + 1, Body: func(model.Kind, map[string]any) error { // beyond this build
			ran = append(ran, Version+1)
			return nil
		}},
	}
	got, err = Migrate(Version-1, model.KindMonster, raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"hp":{"avg":7},"name":"Goblin (migrated, monster)"}` || len(ran) != 1 {
		t.Errorf("got %s, ran %v", got, ran)
	}
	if lore, err := MigrateLore(Version-1, []byte(`{"entries":["x"]}`)); err != nil || string(lore) != `{"entries":["x"]}` {
		t.Errorf("lore: %s, %v", lore, err)
	}
}

func TestCheck(t *testing.T) {
	if err := Check(pack.Manifest{}); err != nil {
		t.Errorf("a pack without schemaVersion: %v", err)
	}
	if Of(pack.Manifest{}) != 1 {
		t.Error("no schemaVersion should be version 1")
	}
	if err := Check(pack.Manifest{SchemaVersion: Version + 1}); !errors.Is(err, ErrNewer) {
		t.Errorf("newer pack: %v", err)
	}
}

// Effects, from before version 4, become a script.
func TestEffectsToScript(t *testing.T) {
	for in, want := range map[string]string{
		`{"name":"A","effects":[{"when":["no armor"],"bonus":{"to":["ac"],"add":"1 + cha min 1"}}]}`: `{"name":"A","script":"function character.sheet(c)\n  if not c.armor then\n    c:bonus(\"ac\", math.max(1 + c.cha, 1))\n  end\nend\n"}`,
		`{"name":"A","effects":[]}`:   `{"name":"A","script":"-- Nothing the sheet counts.\n"}`,
		`{"name":"A","effects":null}`: `{"name":"A"}`,
		`{"name":"A"}`:                `{"name":"A"}`,
		`{"name":"A","effects":[{"note":"x"}],"script":"-- mine"}`: `{"name":"A","script":"-- mine"}`,
	} {
		if got, err := Migrate(3, model.KindFeat, []byte(in)); err != nil || string(got) != want {
			t.Errorf("%s\n got %s, %v\nwant %s", in, got, err, want)
		}
	}
	raw := []byte(`{"name": "Goblin"}`)
	if got, _ := Migrate(3, model.KindMonster, raw); string(got) != string(raw) {
		t.Errorf("a monster was decoded: %s", got)
	}
}
