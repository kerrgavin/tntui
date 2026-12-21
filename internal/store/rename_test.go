package store

import (
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/model"
)

func TestRename(t *testing.T) {
	p, _ := Create(filepath.Join(t.TempDir(), "Brew.pack"), brewManifest())
	p.Put(queen("Goblin Queen", "3"))
	p.Put(queen("Bugbear King", "5"))
	if err := p.Rename(mref("Goblin Queen"), "bugbear king"); err == nil {
		t.Error("rename onto another entity's name succeeded")
	}
	if err := p.Rename(mref("Goblin Queen"), "Goblin Empress"); err != nil {
		t.Fatal(err)
	}
	e, ok, _ := p.Get(mref("Goblin Queen")) // the ref is unchanged
	if !ok || e.Row.Name != "Goblin Empress" || e.Row.RefName != "Goblin Queen" || e.Body.(*body.Monster).Name != "Goblin Empress" {
		t.Fatalf("after rename: ok %v row %+v", ok, e.Row)
	}
	if err := p.Rename(mref("Goblin Queen"), "Goblin Tsarina"); err != nil {
		t.Fatal(err)
	}
	e, _, _ = p.Get(mref("Goblin Queen"))
	if e.Row.RefName != "Goblin Queen" {
		t.Errorf("second rename changed the ref name: %+v", e.Row)
	}
	if err := p.Rename(mref("Goblin Queen"), "goblin queen"); err != nil { // and back
		t.Fatal(err)
	}
	e, _, _ = p.Get(mref("Goblin Queen"))
	if e.Row.Name != "Goblin Queen" || e.Row.RefName != "" {
		t.Errorf("renamed back: %+v", e.Row)
	}
	if err := p.Save(Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestRewriteLinks(t *testing.T) {
	target := model.Ref{Kind: model.KindMonster, Name: "Goblin Queen", Source: "Brew"}
	names := []string{"Goblin Queen", "Goblin Empress"}
	for in, want := range map[string]string{
		"See {@creature Goblin Queen|Brew}.":                                          "See {@creature Goblin Tsarina|Brew}.",
		"{@creature goblin queen|brew|the queen} and {@creature Goblin Empress|Brew}": "{@creature Goblin Tsarina|brew|the queen} and {@creature Goblin Tsarina|Brew}",
		"{@b {@creature Goblin Queen|Brew}}":                                          "{@b {@creature Goblin Tsarina|Brew}}",
		"{@creature Goblin Queen}":                                                    "{@creature Goblin Queen}", // MM, the default source
		"{@spell Goblin Queen|Brew}":                                                  "{@spell Goblin Queen|Brew}",
		"{@creature Goblin King|Brew} {@dice 1d6} {@b}":                               "{@creature Goblin King|Brew} {@dice 1d6} {@b}",
	} {
		got, n := rewriteLinks(in, target, names, "Goblin Tsarina")
		if got != want || (n == 0) != (in == want) {
			t.Errorf("%s\n got %s (%d)\nwant %s", in, got, n, want)
		}
	}
}

// T68 follow-up: a new entity can't reuse a renamed one's earlier name
// (it would replace it), or another's displayed name.
func TestNewEntityReusesName(t *testing.T) {
	p, _ := Create(filepath.Join(t.TempDir(), "Brew.pack"), brewManifest())
	p.Put(queen("Goblin Queen", "3"))
	if err := p.Rename(mref("Goblin Queen"), "Goblin Empress"); err != nil {
		t.Fatal(err)
	}
	err := p.Put(queen("Goblin Queen", "1"))
	if err == nil || !strings.Contains(err.Error(), `"Goblin Queen" was the name of the monster now called "Goblin Empress"`) {
		t.Errorf("reusing the earlier name: %v", err)
	}
	if err := p.Put(queen("goblin empress", "1")); err == nil || !strings.Contains(err.Error(), "already has a monster named") {
		t.Errorf("reusing the displayed name: %v", err)
	}
	e, _, _ := p.Get(mref("Goblin Queen"))
	if e.Row.Name != "Goblin Empress" || e.Body.(*body.Monster).CR.CR != "3" {
		t.Errorf("the renamed entity changed: %+v", e.Row)
	}
	// Editing the renamed entity itself is a replace, as is putting a new
	// entity again before saving.
	e.Body.(*body.Monster).CR.CR = "4"
	if err := p.Put(e); err != nil {
		t.Error(err)
	}
	p.Put(queen("Bugbear King", "5"))
	if err := p.Put(queen("Bugbear King", "6")); err != nil {
		t.Error(err)
	}
	// Once the renamed one is deleted, the name is free.
	p.Delete(mref("Goblin Queen"))
	if err := p.Put(queen("Goblin Queen", "1")); err != nil {
		t.Errorf("after delete: %v", err)
	}
}
