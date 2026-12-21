package builder

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/model"
	"tntui/internal/pack"
)

// fakeAdapter reads "fake.json" ({"thing": [{name, source, hp}]}).
type fakeAdapter struct{}

func (fakeAdapter) Name() string { return "fake" }

func (fakeAdapter) Files(string) ([]string, error) { return []string{"fake.json"}, nil }

func (fakeAdapter) Read(docs []Document) ([]RawEntity, error) {
	return ExtractAll(docs, "thing", model.KindMonster), nil
}

func (fakeAdapter) Convert(e *RawEntity) (pack.IndexRow, any, error) {
	return pack.IndexRow{Facets: []pack.Facet{{Key: "hp", Values: []string{e.Data["hp"].(interface{ String() string }).String()}}}},
		map[string]any{"hp": e.Data["hp"]}, nil
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeData creates a minimal 5etools-like tree: root/package.json and
// root/data/{books,adventures,fake}.json.
func fakeData(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "package.json"), `{"version": "9.9.9"}`)
	data := filepath.Join(root, "data")
	writeFile(t, filepath.Join(data, "books.json"), `{"book": [
		{"id": "MM", "name": "Monster Manual (2014)", "published": "2014-09-30", "group": "core"}]}`)
	writeFile(t, filepath.Join(data, "adventures.json"), `{"adventure": [
		{"id": "TftYP-AtG", "name": "Against the Giants", "published": "2017-04-04", "group": "supplement", "parentSource": "TftYP"},
		{"id": "TftYP-ToH", "name": "Tomb of Horrors", "published": "2017-04-04", "group": "supplement", "parentSource": "TftYP"}]}`)
	writeFile(t, filepath.Join(data, "fake.json"), `{"thing": [
		{"name": "Orc", "source": "MM", "hp": 15},
		{"name": "Goblin", "source": "MM", "hp": 7},
		{"name": "Hill Giant", "source": "TftYP-AtG", "hp": 105},
		{"name": "Acererak", "source": "TftYP-ToH", "hp": 285},
		{"name": "Goblin", "source": "MM", "hp": 99},
		{"name": "Mystery", "source": "ZZZ", "hp": 1},
		{"source": "MM"}]}`)
	return data
}

func TestBuildGroupsByPublication(t *testing.T) {
	data := fakeData(t)
	out := t.TempDir()
	writeManifestPack(t, filepath.Join(out, "Stale.pack"), pack.Manifest{ID: "Stale"}) // built: no createdBy

	b := &Builder{DataDir: data, Adapters: []Adapter{fakeAdapter{}}, BuilderVersion: "test"}
	res, err := b.Build(out)
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]int{}
	for _, p := range res.Packs {
		ids[p.ID] = p.Entities[model.KindMonster]
	}
	if want := map[string]int{"MM": 2, "TftYP": 2, "ZZZ": 1}; !equalMaps(ids, want) {
		t.Errorf("packs = %v, want %v", ids, want)
	}
	if _, err := os.Stat(filepath.Join(out, "Stale.pack")); !os.IsNotExist(err) {
		t.Error("stale pack was not removed")
	}

	// The anthology pack lists both parts, and keeps each entity's source.
	r, err := pack.Open(filepath.Join(out, "TftYP.pack"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	m, _ := r.Manifest()
	if len(m.Sources) != 2 || m.Sources[0].ID != "TftYP-AtG" || m.DataVersion != "9.9.9" || m.Name != "Tales from the Yawning Portal" {
		t.Errorf("manifest = %+v", m)
	}
	rows, _ := r.Index()
	if len(rows) != 2 || rows[0].Name != "Acererak" || rows[0].Source != "TftYP-ToH" || rows[0].Edition != model.EditionClassic { // tagged by the signals stage from the 2017 publish date
		t.Errorf("rows = %+v", rows)
	}

	// The duplicate Goblin and the unknown source are reported, not fatal.
	var dup, unknown bool
	for _, p := range res.Problems {
		dup = dup || (p.Stage == "load" && p.Ref.Name == "Goblin")
		unknown = unknown || (p.Stage == "sources" && p.Msg == "unclassified source ZZZ")
	}
	if !dup || !unknown {
		t.Errorf("expected duplicate and unknown-source problems, got %v", res.Problems)
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	data := fakeData(t)
	read := func() []byte {
		out := t.TempDir()
		b := &Builder{DataDir: data, Adapters: []Adapter{fakeAdapter{}}, BuilderVersion: "test"}
		if _, err := b.Build(out); err != nil {
			t.Fatal(err)
		}
		bytes, err := os.ReadFile(filepath.Join(out, "MM.pack"))
		if err != nil {
			t.Fatal(err)
		}
		return bytes
	}
	if !bytes.Equal(read(), read()) {
		t.Error("two builds of the same data differ")
	}
}

func TestHooksRun(t *testing.T) {
	var order []string
	b := &Builder{
		DataDir:  fakeData(t),
		Adapters: []Adapter{fakeAdapter{}},
		ResolveCopies: func(s *Store) []Problem {
			order = append(order, "copy")
			return nil
		},
		Signals: func(s *Store) []Problem {
			order = append(order, "signals")
			for _, e := range s.All() {
				e.Edition = model.EditionOne
			}
			return []Problem{{Stage: "signals", Msg: "hello"}}
		},
	}
	out := t.TempDir()
	res, err := b.Build(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "copy" {
		t.Errorf("hook order = %v", order)
	}
	r, _ := pack.Open(filepath.Join(out, "MM.pack"))
	defer r.Close()
	rows, _ := r.Index()
	if rows[0].Edition != model.EditionOne {
		t.Error("edition set by the signals hook did not reach the index")
	}
	found := false
	for _, p := range res.Problems {
		found = found || p.Msg == "hello"
	}
	if !found {
		t.Error("hook problem not recorded")
	}
}

func equalMaps(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// writeManifestPack writes an empty pack with manifest m.
func writeManifestPack(t *testing.T, path string, m pack.Manifest) {
	t.Helper()
	var w pack.Writer
	if err := w.SetManifest(m); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFile(path); err != nil {
		t.Fatal(err)
	}
}

// T65: a build marks its packs official, locked and built; leaves packs
// it didn't make alone, even unreadable ones; and refuses to overwrite
// one with a built pack's id unless forced.
func TestBuildLeavesOtherPacks(t *testing.T) {
	data := fakeData(t)
	out := t.TempDir()
	writeManifestPack(t, filepath.Join(out, "Brew.pack"), pack.Manifest{ID: "Brew", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByApp})
	writeManifestPack(t, filepath.Join(out, "Book.pack"), pack.Manifest{ID: "Book", CreatedBy: pack.CreatedByApp}) // entered by hand, official
	writeFile(t, filepath.Join(out, "Junk.pack"), "not a pack")

	b := &Builder{DataDir: data, Adapters: []Adapter{fakeAdapter{}}, BuilderVersion: "test"}
	res, err := b.Build(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(res.Kept, ","); got != "Book.pack,Brew.pack,Junk.pack" {
		t.Errorf("kept %s", got)
	}
	for _, f := range []string{"Brew.pack", "Book.pack", "Junk.pack"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	r, err := pack.Open(filepath.Join(out, "MM.pack"))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := r.Manifest()
	r.Close()
	if m.Origin != pack.OriginOfficial || !m.IsLocked() || m.Locked == nil || m.CreatedBy != pack.CreatedByBuild {
		t.Errorf("built manifest marks: %+v", m)
	}

	// A homebrew pack named like a built one stops the build, before
	// anything is written.
	mm := filepath.Join(out, "MM.pack")
	writeManifestPack(t, mm, pack.Manifest{ID: "MM", Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByApp})
	before, _ := os.ReadFile(mm)
	if _, err := b.Build(out); err == nil || !strings.Contains(err.Error(), "MM.pack (homebrew, made in the app)") {
		t.Fatalf("err = %v", err)
	}
	if after, _ := os.ReadFile(mm); !bytes.Equal(before, after) {
		t.Error("refused build changed MM.pack")
	}
	b.Force = true
	res, err = b.Build(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Overwritten) != 1 || !strings.HasPrefix(res.Overwritten[0], "MM.pack") {
		t.Errorf("overwritten %v", res.Overwritten)
	}
}
