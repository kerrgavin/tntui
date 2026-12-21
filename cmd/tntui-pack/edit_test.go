package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
)

// squash collapses each line's runs of spaces, for checking table rows.
func squash(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.Join(lines, "\n")
}

func runErr(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code == 0 {
		t.Fatalf("tntui-pack %v succeeded: %s", args, stdout.String())
	}
	return stderr.String()
}

// T66: new creates an empty homebrew pack that tntui loads; ids that clash
// are refused.
func TestNew(t *testing.T) {
	dir := t.TempDir()
	writeTestPack(t, dir) // MM
	out := runOK(t, "new", "Brew", "--dir", dir, "--name", "Bob's Bestiary", "--abbrev", "BB", "--edition", "2024", "--data", dir)
	if !strings.Contains(out, "Brew.pack (homebrew, unlocked)") {
		t.Errorf("new: %s", out)
	}
	if ls := squash(runOK(t, "ls", dir)); !strings.Contains(ls, "Brew Bob's Bestiary homebrew - Brew -") {
		t.Errorf("ls:\n%s", ls)
	}
	if e := runErr(t, "new", "brew", "--dir", dir, "--name", "x", "--edition", "2014", "--data", dir); !strings.Contains(e, "taken by Brew.pack") {
		t.Errorf("clash: %s", e)
	}
	if e := runErr(t, "new", "MM", "--dir", dir, "--name", "x", "--edition", "2014", "--data", dir); !strings.Contains(e, "taken by MM.pack") {
		t.Errorf("clash: %s", e)
	}
	if e := runErr(t, "new", "X", "--dir", dir, "--name", "x", "--edition", "1e"); !strings.Contains(e, "not 2014 or 2024") {
		t.Errorf("edition: %s", e)
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	if s, ok := cat.Source("Brew"); !ok || !s.Homebrew() || s.Edition != model.EditionOne || cat.SourceBadge("Brew") != "BB" {
		t.Errorf("source %+v", s)
	}
}

// T66: restore puts back the previous save, and says what backups exist.
func TestRestore(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "new", "Brew", "--dir", dir, "--name", "Brew", "--edition", "2024", "--data", dir)
	path := filepath.Join(dir, "Brew.pack")
	p, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p.Put(store.Entity{Row: pack.IndexRow{Kind: model.KindMonster, Name: "Imp King", Source: "Brew"},
		Body: &body.Monster{Name: "Imp King", Source: "Brew", Type: body.CreatureType{Type: "fiend"}}})
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	if ls := runOK(t, "ls", dir); !strings.Contains(ls, "1 monster") {
		t.Errorf("after save:\n%s", ls)
	}
	if e := runErr(t, "restore", "--dir", dir, "Brew", "2"); !strings.Contains(e, "no backup 2; it has 1 (") {
		t.Errorf("restore 2: %s", e)
	}
	if out := runOK(t, "restore", "--dir", dir, "Brew"); !strings.Contains(out, "Restored") {
		t.Errorf("restore: %s", out)
	}
	if ls := squash(runOK(t, "ls", dir)); !strings.Contains(ls, "Brew Brew homebrew - Brew - ") {
		t.Errorf("after restore:\n%s", ls)
	}
	runOK(t, "lock", "--dir", dir, "Brew")
	if e := runErr(t, "restore", "--dir", dir, "Brew"); !strings.Contains(e, "unlock it first") {
		t.Errorf("restore locked: %s", e)
	}
}
