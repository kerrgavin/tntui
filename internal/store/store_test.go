package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

func brewManifest() pack.Manifest {
	return pack.Manifest{ID: "Brew", Name: "Bob's Bestiary", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "Brew", Name: "Bob's Bestiary", Abbrev: "BB", Kind: model.SourceRulebook}}}
}

func queen(name string, cr string) Entity {
	b := &body.Monster{Name: name, Source: "Brew", Size: []string{"S"}, Type: body.CreatureType{Type: "fey"},
		CR: &body.ChallengeRating{CR: cr}, Environments: []string{"forest"},
		Traits: entries.Nodes{entries.Entries{Name: "Regal", Children: entries.Nodes{entries.Text("Knows {@spell fireball}.")}}}}
	return Entity{Row: pack.IndexRow{Kind: model.KindMonster, Name: name, Source: "Brew"}, Body: b}
}

func mref(name string) model.Ref {
	return model.Ref{Kind: model.KindMonster, Name: name, Source: "Brew"}
}

// Creating a pack, adding entities and saving writes a pack whose rows
// come from the bodies.
func TestCreateSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Brew.pack")
	p, err := Create(path, brewManifest())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Put(queen("Goblin Queen", "3")); err != nil {
		t.Fatal(err)
	}
	if err := p.Put(queen("Bugbear King", "5")); err != nil {
		t.Fatal(err)
	}
	if err := p.Put(Entity{Row: pack.IndexRow{Kind: model.KindMonster, Name: "Stray", Source: "MM"}, Body: &body.Monster{}}); err == nil {
		t.Error("put with another pack's source succeeded")
	}
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(path, brewManifest()); !errors.Is(err, ErrExists) {
		t.Errorf("create over existing: %v", err)
	}

	r, err := pack.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	m, _ := r.Manifest()
	if m.CreatedBy != pack.CreatedByApp || m.IsLocked() || !m.Homebrew() || m.SchemaVersion == 0 {
		t.Errorf("manifest %+v", m)
	}
	rows, _ := r.Index()
	if len(rows) != 2 || rows[0].Name != "Bugbear King" || strings.Join(rows[1].Facet("cr"), ",") != "3" ||
		strings.Join(rows[1].Facet("env"), ",") != "forest" {
		t.Errorf("rows %+v", rows)
	}
	var b body.Monster
	if err := r.Body(rows[1], &b); err != nil || b.Name != "Goblin Queen" {
		t.Errorf("body %+v, %v", b, err)
	}

	// Edit: reopen, replace one, delete the other.
	p, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := p.Get(mref("Goblin Queen"))
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	e.Body.(*body.Monster).CR.CR = "4"
	if err := p.Put(e); err != nil {
		t.Fatal(err)
	}
	if !p.Delete(mref("Bugbear King")) || p.Delete(mref("Bugbear King")) {
		t.Error("delete")
	}
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
	p, _ = Open(path)
	e, _, _ = p.Get(mref("Goblin Queen"))
	if p.Len() != 1 || strings.Join(e.Row.Facet("cr"), ",") != "4" {
		t.Errorf("after edit: %d entities, row %+v", p.Len(), e.Row)
	}
}

// A body with problems stops the save, and nothing is written.
func TestSaveValidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Brew.pack")
	p, _ := Create(path, brewManifest())
	bad := queen("Goblin Queen", "3")
	bad.Body.(*body.Monster).Traits = entries.Nodes{entries.Text("A {@frob thing}.")}
	bad.Body.(*body.Monster).Size = []string{"Q"}
	p.Put(bad)
	var verr *ValidationError
	if err := p.Save(Options{}); !errors.As(err, &verr) || len(verr.Problems[mref("Goblin Queen")]) != 2 {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a failed validation wrote the pack")
	}
	// Links can be checked too.
	good := queen("Goblin Queen", "3")
	p.Put(good)
	err := p.Save(Options{Resolve: func(model.Ref) bool { return false }})
	if err == nil || !strings.Contains(err.Error(), "fireball") {
		t.Errorf("unresolved link: %v", err)
	}
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
}

// failingFile fails after n bytes, like a full disk.
type failingFile struct {
	*os.File
	n int
}

func (f *failingFile) Write(b []byte) (int, error) {
	if len(b) > f.n {
		k, _ := f.File.Write(b[:f.n])
		f.n = 0
		return k, errors.New("no space left on device")
	}
	f.n -= len(b)
	return f.File.Write(b)
}

// T66 acceptance: a save that fails partway leaves the pack as it was.
func TestSaveFailsPartway(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Brew.pack")
	p, _ := Create(path, brewManifest())
	p.Put(queen("Goblin Queen", "3"))
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	orig := createTemp
	t.Cleanup(func() { createTemp = orig })
	createTemp = func(dir string) (tempFile, error) {
		f, err := os.CreateTemp(dir, ".pack-*")
		return &failingFile{f, 100}, err
	}
	p.Put(queen("Bugbear King", "5"))
	if err := p.Save(Options{}); err == nil || !strings.Contains(err.Error(), "no space") {
		t.Fatalf("err = %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("pack changed")
	}
	if _, err := Open(path); err != nil {
		t.Errorf("pack unreadable: %v", err)
	}
	files, _ := os.ReadDir(dir) // no temporary file left, and no backup shifted
	if len(files) != 1 {
		t.Errorf("left behind: %d files", len(files))
	}
	createTemp = orig
	if err := p.Save(Options{}); err != nil { // the edit is still there to save
		t.Fatal(err)
	}
	if q, _ := Open(path); q.Len() != 2 {
		t.Errorf("retry saved %d entities", q.Len())
	}
}

// T66 acceptance: a locked pack can't be saved, or restored over; saves
// keep 3 backups; restore brings back the previous version and can be
// undone.
func TestLockedBackupsRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Brew.pack")
	p, _ := Create(path, brewManifest())
	versions := [][]byte{}
	for i := range 5 {
		p.Put(queen(fmt.Sprintf("Queen %d", i), "3"))
		if err := p.Save(Options{}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		versions = append(versions, data)
	}
	bs := Backups(path)
	if len(bs) != 3 || bs[0].N != 1 {
		t.Fatalf("backups %+v", bs)
	}
	for n := 1; n <= 3; n++ {
		if data, _ := os.ReadFile(backupPath(path, n)); !bytes.Equal(data, versions[4-n]) {
			t.Errorf("backup %d isn't version %d", n, 4-n)
		}
	}
	if _, err := os.Stat(backupPath(path, 4)); !os.IsNotExist(err) {
		t.Error("a fourth backup")
	}

	if err := Restore(path, 1); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, versions[3]) {
		t.Error("restore 1 isn't the previous version")
	}
	if err := Restore(path, 1); err != nil { // undo the restore
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, versions[4]) {
		t.Error("restoring again didn't undo")
	}

	if err := pack.EditManifest(path, func(m *pack.Manifest) error { m.SetLocked(true); return nil }); err != nil {
		t.Fatal(err)
	}
	p.Put(queen("Late", "1"))
	if err := p.Save(Options{}); !errors.Is(err, ErrLocked) {
		t.Errorf("save over a pack locked on disk: %v", err)
	}
	q, _ := Open(path)
	if err := q.Save(Options{}); !errors.Is(err, ErrLocked) {
		t.Errorf("save locked: %v", err)
	}
	if err := Restore(path, 1); !errors.Is(err, ErrLocked) {
		t.Errorf("restore locked: %v", err)
	}
}

// Sections this version doesn't know survive a save.
func TestUnknownSectionsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Brew.pack")
	var w pack.Writer
	m := brewManifest()
	m.SetLocked(false)
	w.SetManifest(m)
	w.AddSection(42, pack.CodecRaw, []byte("from the future"))
	if err := w.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	p, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p.Put(queen("Goblin Queen", "3"))
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
	r, _ := pack.Open(path)
	defer r.Close()
	data, _, err := r.Section(42)
	if string(data) != "from the future" || err != nil {
		t.Errorf("section 42: %q, %v", data, err)
	}
}

// A save updates the folder's catalog cache, which is trusted by file
// name, so the next catalog load sees the change.
func TestSaveUpdatesCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Brew.pack")
	p, _ := Create(path, brewManifest())
	p.Put(queen("Goblin Queen", "3"))
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load(dir) // writes the cache
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	p.Put(queen("Bugbear King", "5"))
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"save", "restore"} {
		c, err = catalog.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		_, ok := c.Resolve(mref("Bugbear King"))
		c.Close()
		if want := step == "save"; ok != want {
			t.Errorf("after %s: Bugbear King loaded %v", step, ok)
		}
		if step == "save" {
			if err := Restore(path, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
}
