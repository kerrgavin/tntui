package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// writeTestPack writes a small pack with two monsters and a spell.
func writeTestPack(t *testing.T, dir string) string {
	t.Helper()
	var w pack.Writer
	if err := w.SetManifest(pack.Manifest{ID: "MM", Name: "Monster Manual (2014)",
		Sources: []model.SourceInfo{{ID: "MM", Kind: model.SourceRulebook}}}); err != nil {
		t.Fatal(err)
	}
	add := func(kind model.Kind, name string) {
		body := map[string]any{"name": name, "entries": entries.Nodes{entries.Text("text")}}
		if err := w.AddEntity(pack.IndexRow{Kind: kind, Name: name, Source: "MM"}, body); err != nil {
			t.Fatal(err)
		}
	}
	add(model.KindMonster, "Goblin")
	add(model.KindMonster, "Orc")
	add(model.KindSpell, "Goblin") // same name, different kind
	path := filepath.Join(dir, "MM.pack")
	if err := w.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func runOK(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("tntui-pack %v: exit %d, stderr: %s", args, code, stderr.String())
	}
	return stdout.String()
}

func TestLs(t *testing.T) {
	dir := t.TempDir()
	writeTestPack(t, dir)
	out := runOK(t, "ls", dir)
	for _, want := range []string{"PACK", "MM", "Monster Manual (2014)", "2 monster, 1 spell"} {
		if !strings.Contains(out, want) {
			t.Errorf("ls output missing %q:\n%s", want, out)
		}
	}
}

func TestLsEmptyDir(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"ls", t.TempDir()}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "no .pack files") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestDumpManifest(t *testing.T) {
	path := writeTestPack(t, t.TempDir())
	var m pack.Manifest
	if err := json.Unmarshal([]byte(runOK(t, "dump", path)), &m); err != nil || m.ID != "MM" {
		t.Errorf("manifest = %#v, err %v", m, err)
	}
}

func TestDumpIndex(t *testing.T) {
	path := writeTestPack(t, t.TempDir())
	lines := strings.Split(strings.TrimSpace(runOK(t, "dump", path, "--index")), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d index lines, want 3", len(lines))
	}
	var row pack.IndexRow
	if err := json.Unmarshal([]byte(lines[1]), &row); err != nil || row.Name != "Orc" || row.Kind != model.KindMonster {
		t.Errorf("row = %#v, err %v", row, err)
	}
	if !strings.Contains(lines[0], `"Kind":"monster"`) {
		t.Errorf("kind should marshal by name: %s", lines[0])
	}
}

func TestDumpEntity(t *testing.T) {
	path := writeTestPack(t, t.TempDir())
	out := runOK(t, "dump", "--entity", "goblin", path)
	if n := strings.Count(out, `"row"`); n != 2 {
		t.Errorf("expected both Goblins, got %d:\n%s", n, out)
	}
	out = runOK(t, "dump", path, "--entity", "GOBLIN", "--kind", "spell")
	if strings.Count(out, `"row"`) != 1 || !strings.Contains(out, `"Kind": "spell"`) {
		t.Errorf("kind filter failed:\n%s", out)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"dump", path, "--entity", "Dragon"}, &stdout, &stderr); code != 1 {
		t.Errorf("missing entity: exit %d", code)
	}
}

// ls notes a pack tntui would skip because its content schema is newer (T61).
func TestLsNewerSchema(t *testing.T) {
	dir := t.TempDir()
	var w pack.Writer
	w.SetManifest(pack.Manifest{ID: "FUT", Name: "Future", SchemaVersion: schema.Version + 1})
	if err := w.WriteFile(filepath.Join(dir, "FUT.pack")); err != nil {
		t.Fatal(err)
	}
	out := runOK(t, "ls", dir)
	if !strings.Contains(out, "FUT: tntui skips this pack: built by a newer tntui") {
		t.Errorf("ls output:\n%s", out)
	}
}

// T65: lock and unlock round-trip, keep the pack's content, and ls shows
// origin and lock.
func TestLockUnlock(t *testing.T) {
	dir := t.TempDir()
	path := writeTestPack(t, dir)
	if out := runOK(t, "ls", dir); !strings.Contains(out, "official  locked") {
		t.Errorf("unmarked pack should list as official and locked:\n%s", out)
	}
	if out := runOK(t, "unlock", "--dir", dir, "MM"); !strings.Contains(out, "MM.pack: unlocked") {
		t.Errorf("unlock: %s", out)
	}
	if out := runOK(t, "ls", dir); !strings.Contains(out, "official  -") {
		t.Errorf("after unlock:\n%s", out)
	}
	if out := runOK(t, "unlock", path); !strings.Contains(out, "already unlocked") {
		t.Errorf("second unlock: %s", out)
	}
	runOK(t, "lock", path)
	if out := runOK(t, "ls", dir); !strings.Contains(out, "official  locked") || !strings.Contains(out, "2 monster, 1 spell") {
		t.Errorf("after lock:\n%s", out)
	}
	r, err := pack.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	m, _ := r.Manifest()
	rows, _ := r.Index()
	var b struct{ Name string }
	if err := r.Body(rows[0], &b); err != nil || b.Name != rows[0].Name || m.Locked == nil || !*m.Locked {
		t.Errorf("after lock: body %+v (%v), manifest %+v", b, err, m)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"lock", "--dir", dir, "Nope"}, &stdout, &stderr); code == 0 {
		t.Error("locking a missing pack succeeded")
	}
}
