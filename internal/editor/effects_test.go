package editor

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/effect"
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

// A feat's effects: left to the text, taken from it, then changed.
func TestEffectsForm(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("feat", "feats")
	ft := ed.s.t.body().(*body.Feat)
	ft.Entries = entries.Nodes{entries.Text("You gain proficiency with shields.")}
	ed.refresh()
	form := func() string { return ansi.Strip(ed.View("form", 110, 60, true)) }
	if !strings.Contains(form(), "read from the text: Shields") {
		t.Errorf("not said what's read:\n%s", form())
	}
	to(t, ed, "effects")
	press(ed, "s", "s") // the second finds nothing new
	if len(ft.Effects) != 1 || ft.Effects[0].Grant == nil || ft.Effects[0].Grant.Armor[0] != "Shields" {
		t.Fatalf("suggested %+v", ft.Effects)
	}
	// Another: o asks what it does, then only its fields show.
	to(t, ed, "effects")
	press(ed, "o")
	if ed.s.pick == nil {
		t.Fatal("not asked what it does")
	}
	press(ed, "esc")
	pick(t, ed, "effects[1]", effect.KindBonus)
	pick(t, ed, "effects[1].bonus.to", "ac")
	if len(ft.Effects) != 2 || ft.Effects[1].Bonus == nil {
		t.Fatalf("%+v", ft.Effects)
	}
	ft.Effects[1].Bonus.To = []string{"ac"}
	ed.refresh()
	setRow(t, ed, "effects[1].bonus.add", "lots")
	if len(ed.s.problems) == 0 || ed.s.rows[ed.ownerOf(ed.s.problems[0].Path)].path != "effects[1].bonus.add" {
		t.Errorf("problems %+v", ed.s.problems)
	}
	setRow(t, ed, "effects[1].bonus.add", "pb / 2")
	for _, r := range ed.s.rows {
		if strings.HasPrefix(r.path, "effects[1].use") || strings.HasPrefix(r.path, "effects[1].grant") {
			t.Errorf("a bonus shows %s", r.path)
		}
	}
	if f := form(); !strings.Contains(f, "Adds to numbers  ac +pb / 2") {
		t.Errorf("no summary:\n%s", f)
	}
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
	want := []effect.Effect{{Grant: &effect.Grant{Armor: []string{"Shields"}}}, {Bonus: &effect.Bonus{To: []string{"ac"}, Add: "pb / 2"}}}
	if got := saved(t, dir, model.KindFeat).(*body.Feat).Effects; !reflect.DeepEqual(got, want) {
		t.Errorf("saved %+v", got)
	}
}

// None is not the same as not said: it's kept, and x takes it back.
func TestNoEffects(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("feat", "feats")
	ft := ed.s.t.body().(*body.Feat)
	ft.Entries = entries.Nodes{entries.Text("You gain proficiency with shields.")}
	ed.refresh()
	to(t, ed, "effects")
	press(ed, "s")
	to(t, ed, "effects[0]")
	press(ed, "dd")
	if ft.Effects == nil || len(ft.Effects) != 0 {
		t.Fatalf("after deleting the last: %#v", ft.Effects)
	}
	press(ed, "ctrl+s")
	if got := saved(t, dir, model.KindFeat).(*body.Feat).Effects; got == nil || len(got) != 0 {
		t.Errorf("saved %#v", got)
	}
	ed.Command("feat", "feats")
	ft = ed.s.t.body().(*body.Feat)
	ft.Effects = []effect.Effect{}
	ed.refresh()
	to(t, ed, "effects")
	press(ed, "x")
	if ft.Effects != nil {
		t.Errorf("after x: %#v", ft.Effects)
	}
}

// A class's features keep theirs.
func TestFeatureEffects(t *testing.T) {
	ed, dir := testEditor(t)
	ed.Command("class", "classes")
	f := ed.s.t.(*classTarget)
	f.f.Features = f.f.Features[:1]
	ed.refresh()
	to(t, ed, "features[0].effects")
	press(ed, "o", "esc")
	pick(t, ed, "features[0].effects[0]", effect.KindUse)
	setRow(t, ed, "features[0].effects[0].use.name", "Lamp")
	press(ed, "ctrl+s")
	if ed.s != nil {
		t.Fatalf("not saved: %s %v", ed.s.saveErr, ed.s.problems)
	}
	fb := saved(t, dir, model.KindClassFeature).(*body.ClassFeature)
	if len(fb.Effects) != 1 || fb.Effects[0].Use == nil || fb.Effects[0].Use.Name != "Lamp" || fb.Effects[0].Use.Reset != effect.ResetLong {
		t.Errorf("saved %+v", fb.Effects)
	}
}
