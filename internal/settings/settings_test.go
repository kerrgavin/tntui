package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tntui/internal/model"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tntui", "settings") // directory created on save
	for _, s := range []Settings{
		{},
		{Edition: model.EditionOne, Disabled: []string{"CoS", "ToA"}},
		{Edition: model.EditionClassic, Disabled: []string{"XGE"}},
		{BookFirst: true},
	} {
		if err := Save(path, s); err != nil {
			t.Fatal(err)
		}
		got, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if got.Edition != s.Edition || !reflect.DeepEqual(got.Disabled, s.Disabled) || got.BookFirst != s.BookFirst {
			t.Errorf("saved %+v, loaded %+v", s, got)
		}
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "edition = both\ndisabled = \nversions = book\n") {
		t.Errorf("file:\n%s", data)
	}
	// No temp files left behind.
	if ents, _ := os.ReadDir(filepath.Dir(path)); len(ents) != 1 {
		t.Errorf("%d files in the settings directory", len(ents))
	}
}

func TestLoadMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	if s, err := Load(filepath.Join(dir, "none")); err != nil || s.Edition != model.EditionUnknown || s.Disabled != nil {
		t.Errorf("missing file: %+v, %v", s, err)
	}
	for _, bad := range []string{"edition = 2020\n", "edition 2024\n"} {
		path := filepath.Join(dir, "bad")
		os.WriteFile(path, []byte(bad), 0o644)
		if s, err := Load(path); err == nil || s.Edition != model.EditionUnknown {
			t.Errorf("%q: %+v, %v", bad, s, err)
		}
	}
	// Comments, blank lines, unknown keys and spacing are fine.
	s, err := Parse([]byte("# hi\n\n  EDITION=x\nfuture = 1\nedition=2024\ndisabled = a,  b ,,\n"))
	if err != nil || s.Edition != model.EditionOne || !reflect.DeepEqual(s.Disabled, []string{"a", "b"}) {
		t.Errorf("lenient parse: %+v, %v", s, err)
	}
}

func TestSaveReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions not enforced")
	}
	dir := t.TempDir()
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if err := Save(filepath.Join(dir, "settings"), Settings{Edition: model.EditionOne}); err == nil {
		t.Error("saved into a read-only directory")
	}
}
