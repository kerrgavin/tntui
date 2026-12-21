package catalog

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/pack"
	"tntui/internal/schema"
)

// A pack from a newer content schema is skipped with a message tntui always
// shows; packs at the current version or without one load (T61).
func TestNewerSchemaSkipped(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "A.pack", "A", mon("Goblin", "MM")) // no schemaVersion: version 1
	for _, tc := range []struct {
		file, id string
		version  int
	}{{"B.pack", "B", schema.Version}, {"C.pack", "C", schema.Version + 1}} {
		var w pack.Writer
		w.SetManifest(pack.Manifest{ID: tc.id, SchemaVersion: tc.version})
		w.AddEntity(mon("Orc "+tc.id, "MM"), body{Name: "Orc"})
		if err := w.WriteFile(filepath.Join(dir, tc.file)); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // from the packs, then from the cache
		c, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Packs) != 2 || len(c.Skipped) != 1 ||
			!strings.Contains(c.Skipped[0], fmt.Sprintf("C.pack: skipped: built by a newer tntui (content schema %d; this tntui reads up to %d)", schema.Version+1, schema.Version)) {
			t.Errorf("%d packs, skipped %q", len(c.Packs), c.Skipped)
		}
		var b body
		id, ok := c.Resolve(ref("Goblin", "MM"))
		if err := c.Body(id, &b); !ok || err != nil || b.Name != "Goblin@A" {
			t.Errorf("Goblin from a pack without schemaVersion: %q, %v", b.Name, err)
		}
		c.Close()
	}
}
