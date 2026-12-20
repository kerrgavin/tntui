// Package testutil holds helpers shared by tests, chiefly for locating the
// 5etools data. Tests that need the data skip (never fail) when it is absent.
package testutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// RepoRoot returns the repository root (the directory holding go.mod).
func RepoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

// DataDir returns the 5etools data directory, skipping the test if it is
// missing.
func DataDir(t testing.TB) string {
	t.Helper()
	dir := filepath.Join(RepoRoot(t), "5etools-src", "data")
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("5etools data not found at %s", dir)
	}
	return dir
}

// MVPFiles returns the data files holding Phase 1 (MVP) content, relative
// to the data directory.
func MVPFiles(t testing.TB) []string {
	t.Helper()
	dir := DataDir(t)
	files := []string{
		"bestiary/legendarygroups.json", "bestiary/template.json",
		"items.json", "items-base.json", "magicvariants.json", "feats.json",
		"conditionsdiseases.json", "variantrules.json", "generated/gendata-variantrules.json",
		"actions.json", "senses.json", "skills.json",
	}
	for _, glob := range []string{"bestiary/bestiary-*.json", "spells/spells-*.json", "class/class-*.json"} {
		matches, err := filepath.Glob(filepath.Join(dir, glob))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			rel, _ := filepath.Rel(dir, m)
			files = append(files, rel)
		}
	}
	return files
}

// ReadJSON decodes a data file (relative to DataDir) into an any, using
// json.Number for numbers.
func ReadJSON(t testing.TB, rel string) any {
	t.Helper()
	f, err := os.Open(filepath.Join(DataDir(t), rel))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return v
}
