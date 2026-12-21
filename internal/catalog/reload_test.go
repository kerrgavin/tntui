package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/model"
	"tntui/internal/pack"
)

// T67: Changed sees packs added, removed and repaired; Reload loads them;
// CopyFilter keeps what was switched off and enables new sources.
func TestChangedReload(t *testing.T) {
	dir := t.TempDir()
	src := func(id string) []model.SourceInfo { return []model.SourceInfo{{ID: id, Name: id}} }
	writeManifest(t, dir, pack.Manifest{ID: "MM", Sources: src("MM")}, mon("Goblin", "MM"))
	writeManifest(t, dir, pack.Manifest{ID: "VGM", Sources: src("VGM")}, mon("Beholder", "VGM"))
	os.WriteFile(filepath.Join(dir, "Bad.pack"), []byte("junk"), 0o644)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ch := c.Changed(); len(ch) != 0 {
		t.Fatalf("Changed right after Load: %v", ch)
	}
	c.SetFilter([]string{"MM"}, model.EditionOne) // VGM off

	writeManifest(t, dir, pack.Manifest{ID: "Brew", Sources: src("Brew"), Origin: pack.OriginHomebrew}, mon("Imp King", "Brew"))
	os.Remove(filepath.Join(dir, "VGM.pack"))
	writeManifest(t, dir, pack.Manifest{ID: "Bad", Sources: src("Bad")}, mon("Fixed", "Bad")) // repaired
	if got := strings.Join(c.Changed(), ","); got != "Bad.pack,Brew.pack,VGM.pack" {
		t.Fatalf("Changed = %s", got)
	}
	n, err := c.Reload(c.Changed())
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	c.Close()
	n.CopyFilter(c)
	for name, want := range map[string]bool{"Goblin|MM": true, "Imp King|Brew": true, "Fixed|Bad": true} {
		id, ok := n.Resolve(ref(strings.Split(name, "|")[0], strings.Split(name, "|")[1]))
		if !ok || n.EntityEnabled(id) != want {
			t.Errorf("%s: loaded %v", name, ok)
		}
	}
	if _, ok := n.Resolve(ref("Beholder", "VGM")); ok {
		t.Error("removed pack still loaded")
	}
	if n.Edition() != model.EditionOne || !n.SourceEnabled("Brew") || !n.SourceEnabled("MM") {
		t.Errorf("filter not copied: edition %v", n.Edition())
	}
	if ch := n.Changed(); len(ch) != 0 {
		t.Errorf("Changed after Reload: %v", ch)
	}

	// Everything switched off stays off.
	n.SetEnabledSources([]string{})
	m, _ := n.Reload(nil)
	defer m.Close()
	m.CopyFilter(n)
	if m.SourceEnabled("MM") {
		t.Error("all-off filter came back on")
	}
}
