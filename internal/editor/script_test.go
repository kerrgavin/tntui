package editor

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/store"
)

func saved(t *testing.T, dir string, k model.Kind) any {
	t.Helper()
	p, err := store.Open(filepath.Join(dir, "Brew.pack"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range p.Entities() {
		if e.Row.Kind == k {
			got, _, err := p.Get(e.Row.Ref())
			if err != nil {
				t.Fatal(err)
			}
			return got.Body
		}
	}
	t.Fatalf("no %s saved", k)
	return nil
}

// A feat's script: left to the text, written from it, then changed.
func TestScriptForm(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("feat", "feats")
	ft := ed.s.t.body().(*body.Feat)
	ft.Entries = entries.Nodes{entries.Text("You gain proficiency with shields.")}
	ed.refresh()
	form := func() string { return ansi.Strip(ed.View("form", 110, 60, true)) }
	if !strings.Contains(form(), "read from the text: Shields") {
		t.Errorf("not said what's read:\n%s", form())
	}
	to(t, ed, "script")
	press(ed, "s")
	read := ft.Script
	if !strings.Contains(read, `c:grant{armor = {"Shields"}}`) {
		t.Fatalf("written from the text: %q", read)
	}
	if press(ed, "s"); ft.Script != read {
		t.Errorf("written again: %q", ft.Script)
	}
	if !strings.Contains(form(), "function character.sheet(c)  (+2 lines)") {
		t.Errorf("not shown:\n%s", form())
	}
	// What can't load stops it being saved; what goes wrong doesn't.
	ed.s.rows[ed.s.cur].setEditText(ft, "function character.shet(c) end")
	ed.refresh()
	if !strings.Contains(form(), "⚠ there's no character.shet to define") {
		t.Errorf("not checked:\n%s", form())
	}
	if press(ed, "ctrl+s"); ed.s == nil {
		t.Fatal("saved with a problem")
	}
	ed.s.rows[ed.s.cur].setEditText(ft, "function character.sheet(c)\n  c:bonus(\"armour\", 1)\nend")
	ed.refresh()
	if !strings.Contains(form(), `? line 2: c:bonus: bonus.to[0]: "armour"`) {
		t.Errorf("no doubt:\n%s", form())
	}
	press(ed, "x")
	if ft.Script != "" || !strings.Contains(form(), "read from the text") {
		t.Errorf("after x: %q", ft.Script)
	}
	// o adds a piece and goes into it.
	press(ed, "o")
	if ed.s.pick == nil {
		t.Fatal("no pieces to pick")
	}
	press(ed, "enter")
	if ed.s.area == nil || !strings.Contains(ft.Script, "c:bonus") {
		t.Fatalf("piece %q", ft.Script)
	}
	if press(ed, "ctrl+g"); !strings.Contains(ansi.Strip(ed.Overlay(100, 50)), "Functions a script can define") {
		t.Error("no help")
	}
	press(ed, "esc", "esc")
	want := ft.Script
	if press(ed, "ctrl+s"); ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
	if got := saved(t, dir, model.KindFeat).(*body.Feat).Script; got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
}

func TestSnippets(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("feat", "feats")
	ft := ed.s.t.body().(*body.Feat)
	for _, o := range snippets {
		ft.Script = o.Value + "\n"
		ed.refresh()
		for _, p := range ed.s.problems {
			if p.Path == "script" {
				t.Errorf("%s: %s", o.Label, p.Msg)
			}
		}
		if d := ed.s.doubts["script"]; len(d) > 0 {
			t.Errorf("%s: %s", o.Label, d)
		}
	}
}

// A class's features keep theirs.
func TestFeatureScript(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("class", "classes")
	f := ed.s.t.(*classTarget)
	f.f.Features = f.f.Features[:1]
	f.f.Features[0].Script = "function character.sheet(c) c:nope() end"
	ed.refresh()
	if len(ed.s.doubts["features[0].script"]) == 0 {
		t.Error("not tried")
	}
	f.f.Features[0].Script = "function ("
	ed.refresh()
	if ed.s.rows[ed.ownerOf("features[0].script")].kind != rowScript || !ed.hasProblem("features[0].script") {
		t.Errorf("problems %v", ed.s.problems)
	}
	f.f.Features[0].Script = "function character.sheet(c) c:note(\"lit\") end\n"
	ed.refresh()
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
	if got := saved(t, dir, model.KindClassFeature).(*body.ClassFeature).Script; got != f.f.Features[0].Script {
		t.Errorf("saved %q", got)
	}
}
