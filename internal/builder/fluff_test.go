package builder

import (
	"encoding/json"
	"strings"
	"testing"

	"tntui/internal/testutil"
)

// Real fluff: _copy chains resolve, with _mod applied (T51).
func TestLoadFluffReal(t *testing.T) {
	f, problems, err := LoadFluff(testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
	text := func(prop, key string) string {
		d := f.byProp[prop][key]
		if d == nil {
			t.Fatalf("no %s %s", prop, key)
		}
		if _, ok := d["_copy"]; ok {
			t.Errorf("%s %s: _copy left", prop, key)
		}
		b, _ := json.Marshal(d["entries"])
		return string(b)
	}
	if s := text("monsterFluff", "goblin|mm"); !strings.Contains(s, "Goblins are small, black-hearted") {
		t.Errorf("goblin: %.200s", s)
	}
	// A _copy with prependArr: its own text first, then the base's.
	s := text("backgroundFluff", "initiate (dissenter)|psa")
	own, base := strings.Index(s, "Even in the carefully constructed"), strings.Index(s, text("backgroundFluff", "initiate|psa")[2:40])
	if own < 0 || base < 0 || own > base {
		t.Errorf("Initiate (Dissenter): own text at %d, base at %d", own, base)
	}
}
