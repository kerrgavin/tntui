package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoPacks(t *testing.T) {
	for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		var out, errOut bytes.Buffer
		if code := run([]string{"-packs", dir}, &out, &errOut); code != 1 {
			t.Errorf("%s: exit %d", dir, code)
		}
		if !strings.Contains(errOut.String(), "srd-packs") {
			t.Errorf("%s: message %q", dir, errOut.String())
		}
	}
}

func TestVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-version"}, &out, &errOut); code != 0 || !strings.HasPrefix(out.String(), "tntui ") {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

func TestResetSettings(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	path := filepath.Join(cfg, "tntui", "settings")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("edition = 2024\n"), 0o644)
	var out, errOut bytes.Buffer
	run([]string{"-reset-settings", "-packs", t.TempDir()}, &out, &errOut) // no packs: exits after resetting
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("settings kept: %v", err)
	}
}

// The packs in use: ./packs, else the installed ones, else the SRD packs in
// the source. A folder without packs is passed over.
func TestDefaultPacks(t *testing.T) {
	t.Setenv("TNTUI_PACKS", "")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	installed := filepath.Join(os.Getenv("XDG_DATA_HOME"), "tntui", "packs")
	add := func(dir string) {
		t.Helper()
		os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, "A.pack"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := func(dir string) {
		t.Helper()
		if got := defaultPacks(); got != dir {
			t.Errorf("packs from %q, want %q", got, dir)
		}
	}
	want("packs") // nothing anywhere: the message names the usual folder
	os.MkdirAll(installed, 0o755)
	add("srd-packs")
	want("srd-packs")
	add(installed)
	want(installed)
	add("packs")
	want("packs")
	t.Setenv("TNTUI_PACKS", "elsewhere")
	want("elsewhere")
}
