package contexts

import (
	"strings"
	"testing"

	"tntui/internal/model"
	"tntui/internal/tui"
)

func newClasses(tb testing.TB, w, h int) (*tui.App, *Classes) {
	a, _ := newApp(tb, w, h)
	typeKeys(a, ":cl", "enter")
	return a, a.Context().(*Classes)
}

// The T37 walk-through: Fighter (XPHB) → Battle Master → level 3 → the
// picker → Combat Superiority.
func TestClassesDrillDown(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	typeKeys(a, "/fighter", "enter")
	screenHas(t, screen(a), "Fighter · Player's Handbook (2024)", "Lvl  PB Features", "Fighting Style, Second Wind", "Subclasses")
	typeKeys(a, "enter")
	if f := a.Focused(); f != "subclasses" {
		t.Fatalf("focus %q after enter on a class", f)
	}
	screenHas(t, screen(a), "(class only)", "Battle Master", "Psi Warrior", "Echo Knight")
	typeKeys(a, "/battle", "enter")
	if !c.hasSub || c.env.Catalog.Entity(c.sub).Row.Source != "XPHB" {
		t.Fatalf("subclass %v", c.env.Catalog.Entity(c.sub).Ref())
	}
	typeKeys(a, "enter")
	if f := a.Focused(); f != "table" {
		t.Fatalf("focus %q", f)
	}
	screenHas(t, screen(a), "+ Battle Master", "Fighter Subclass, Battl", "Maneuvers")
	if strings.Contains(screen(a), "Subclass Feature, Know Your Enemy") {
		t.Error("placeholder kept next to the subclass feature")
	}
	typeKeys(a, "jjj", "enter")
	if c.picker == nil {
		t.Fatal("no picker for level 3")
	}
	screenHas(t, screen(a), "Level 3 features", "1  Fighter Subclass", "2  Battle Master")
	typeKeys(a, "2")
	if f := a.Focused(); f != "detail" {
		t.Fatalf("focus %q after picking", f)
	}
	screenHas(t, screen(a), "Level 3", "Level 3: Battle Master", "Combat Superiority", "Superiority Dice")
	// Esc walks back left.
	typeKeys(a, "esc")
	if f := a.Focused(); f != "table" {
		t.Errorf("esc from detail: %q", f)
	}
	typeKeys(a, "esc")
	if f := a.Focused(); f != "subclasses" {
		t.Errorf("esc from table: %q", f)
	}
}

func TestClassesWizardAndVersions(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	typeKeys(a, "/wizard", "enter")
	screenHas(t, screen(a), "Wizard · Player's Handbook (2024)", "Cantrips", "Slots", "4 3 3 3 3 2 2 1 1")
	typeKeys(a, "v")
	screenHas(t, screen(a), "Wizard · Player's Handbook (2014)", "Arcane Recovery")
	if c.clsBody == nil || c.clsBody.Source != "PHB" {
		t.Errorf("class body after v: %+v", c.clsBody)
	}
	// A single-feature level goes straight to the detail.
	typeKeys(a, "tab", "tab", "j", "j", "enter")
	if f := a.Focused(); f != "detail" {
		t.Errorf("focus %q", f)
	}
	screenHas(t, screen(a), "Arcane Tradition")
}

func TestClassesFocusFeature(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	ref := model.SubclassFeatureRef("Combat Superiority", "Fighter", "XPHB", "Battle Master", "XPHB", 3, "XPHB")
	_, cmd, _ := c.Focus(ref)
	if cmd != nil {
		a.Update(cmd())
	}
	if c.row != 3 || !c.hasSub || c.env.Catalog.Entity(c.sub).Row.Name != "Battle Master" {
		t.Errorf("row %d sub %v", c.row, c.hasSub)
	}
	screenHas(t, screen(a), "Fighter · PHB'24", "+ Battle Master", "Level 3: Battle Master")
}

// Disabling a book drops its subclasses (T36 attachments).
func TestClassesSourceFilter(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	typeKeys(a, "/fighter", "enter")
	screenHas(t, screen(a), "Samurai")
	defer c.env.Catalog.SetEnabledSources(nil)
	c.env.Catalog.SetEnabledSources([]string{"PHB", "XPHB"})
	c.subs.Refresh()
	if strings.Contains(screen(a), "Samurai") {
		t.Error("XGE subclass shown with XGE disabled")
	}
}

func TestClassesFits(t *testing.T) {
	for _, w := range []int{80, 120} {
		a, _ := newClasses(t, w, 24)
		typeKeys(a, "/fighter", "enter", "enter", "j", "enter", "jjj", "enter", "2")
		for i, l := range strings.Split(screen(a), "\n") {
			if n := len([]rune(l)); n > w {
				t.Errorf("width %d: line %d is %d wide", w, i, n)
			}
		}
	}
}

// T57: a renamed subclass keeps its own entry; the overview links to the
// newer one.
func TestClassesNewerSubclass(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	totem := model.SubclassRef("Totem Warrior", "Barbarian", "PHB", "PHB")
	if _, _, ok := c.Focus(totem); !ok {
		t.Fatal("Focus(Totem Warrior) failed")
	}
	a.Update(tui.FocusPaneMsg("table")) // as a followed link does
	screenHas(t, screen(a), "Newer version: [Path of the Wild Heart] PHB'24")
	if _, _, ok := c.Focus(model.SubclassRef("Wild Heart", "Barbarian", "XPHB", "XPHB")); !ok {
		t.Fatal("Focus(Wild Heart) failed")
	}
	screenHas(t, screen(a), "Earlier version: [Path of the Totem Warrior] PHB'14")
}

// T50: the level detail lists the options a level grants, filtered by the
// class's edition and the options' level prerequisite; o opens them in
// :options and esc comes back.
func TestClassesOptionChoices(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	typeKeys(a, "/warlock", "enter", "enter", "enter", "jjjjj")
	if c.row != 5 {
		t.Fatalf("row %d", c.row)
	}
	d, _ := c.detailDoc(80)
	text := d.doc.Plain()
	if !strings.Contains(text, "Eldritch Invocations: 5 known, 2 new") {
		t.Fatalf("level 5 detail:\n%s", text)
	}
	cat := c.env.Catalog
	n := 0
	for _, l := range d.doc.Links {
		if l.Ref.Kind != model.KindOptionalFeature {
			continue
		}
		n++
		id, _ := cat.Resolve(l.Ref)
		row := &cat.Entity(id).Row
		if row.Edition != model.EditionOne || atoi(row.Facet("level")[0]) > 5 || row.Facet("ftype")[0] != "ei" {
			t.Errorf("%s offered at warlock 5", row.Ref())
		}
	}
	if n < 15 {
		t.Errorf("%d invocations offered", n)
	}
	for _, name := range []string{"[Agonizing Blast]", "[Thirsting Blade]"} {
		if !strings.Contains(text, name) {
			t.Errorf("missing %s", name)
		}
	}
	if strings.Contains(text, "[Lifedrinker]") { // level 9
		t.Error("Lifedrinker offered at level 5")
	}

	typeKeys(a, "o")
	if a.Context().Name() != "options" {
		t.Fatalf("o opened %q", a.Context().Name())
	}
	screenHas(t, screen(a), "Options /ftype:ei level:<=5 ed:2024", "│Agonizing Blast")
	typeKeys(a, "esc")
	if a.Context().Name() != "classes" || c.row != 5 {
		t.Errorf("back to %q row %d", a.Context().Name(), c.row)
	}
}

func TestClassesManeuversAndMetamagic(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	typeKeys(a, "/fighter", "enter", "enter", "/battle", "enter", "enter", "jjj")
	d, _ := c.detailDoc(80)
	if text := d.doc.Plain(); !strings.Contains(text, "Maneuvers: 3 known") || !strings.Contains(text, "[Riposte]") {
		t.Errorf("battle master level 3:\n%s", text)
	}
	screenHas(t, screen(a), "Maneuvers")

	b, s := newClasses(t, 160, 40)
	typeKeys(b, "/sorcerer", "enter", "enter", "enter", "jj")
	d, _ = s.detailDoc(80)
	if text := d.doc.Plain(); !strings.Contains(text, "Metamagic: 2 known") || !strings.Contains(text, "[Quickened Spell]") {
		t.Errorf("sorcerer level 2:\n%s", text)
	}
}
