package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tntui/internal/entries"
	"tntui/internal/testutil"
)

// largest returns the entries of the item with the biggest entries array
// under key in a data file.
func largest(b *testing.B, file, key string) (string, entries.Nodes) {
	raw, err := os.ReadFile(filepath.Join(testutil.DataDir(b), file))
	if err != nil {
		b.Skip(err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil {
		b.Fatal(err)
	}
	var items []struct {
		Name    string          `json:"name"`
		Entries json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(data[key], &items); err != nil {
		b.Fatal(err)
	}
	var name string
	var best json.RawMessage
	for _, it := range items {
		if len(it.Entries) > len(best) {
			name, best = it.Name, it.Entries
		}
	}
	nodes, err := entries.Decode(best)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("%s: %d bytes of entries JSON", name, len(best))
	return name, nodes
}

func BenchmarkRenderLarge(b *testing.B) {
	for _, src := range []struct{ file, key string }{
		{"spells/spells-xphb.json", "spell"},
		{"class/class-wizard.json", "classFeature"},
		{"class/class-artificer.json", "classFeature"},
		{"class/class-cleric.json", "subclassFeature"},
		{"variantrules.json", "variantrule"},
	} {
		_, nodes := largest(b, src.file, src.key)
		r := NewRenderer()
		b.Run(filepath.Base(src.file), func(b *testing.B) {
			for b.Loop() {
				r.Entries(nodes, 80)
			}
		})
	}
}
