package contexts

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/testutil"
	"tntui/internal/tui"
)

// srdDir is ./srd-packs (make srd-packs); tests skip without it.
func srdDir(tb testing.TB) string {
	tb.Helper()
	dir := filepath.Join(testutil.RepoRoot(tb), "srd-packs")
	if m, _ := filepath.Glob(filepath.Join(dir, "*.pack")); len(m) == 0 {
		tb.Skip("no SRD packs; run make srd-packs")
	}
	return dir
}

func envFrom(tb testing.TB, dir string) *Env {
	tb.Helper()
	c, err := catalog.Load(dir)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { c.Close() })
	return NewEnv(c)
}

func appFrom(env *Env, w, h int) *tui.App {
	a := tui.New(Registry(env))
	a.Show("monsters") // tests start where they did before home (T84)
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

// mixedDir links the full packs and the SRD packs into one directory.
func mixedDir(tb testing.TB) string {
	tb.Helper()
	srd, full := srdDir(tb), packsDir(tb)
	dir := tb.TempDir()
	for _, from := range []string{full, srd} {
		ms, _ := filepath.Glob(filepath.Join(from, "*.pack"))
		for _, m := range ms {
			if err := os.Symlink(m, filepath.Join(dir, filepath.Base(m))); err != nil {
				tb.Fatal(err)
			}
		}
	}
	return dir
}

// T54 acceptance: with only the SRD packs, every link on every card
// resolves (links outside the SRD were made plain text).
func TestSRDOnlyLinksResolve(t *testing.T) {
	env := envFrom(t, srdDir(t))
	renders := map[model.Kind]func(catalog.EntityID, int) render.Doc{}
	add := func(f func(catalog.EntityID, int) render.Doc, kinds ...model.Kind) {
		for _, k := range kinds {
			renders[k] = f
		}
	}
	add(NewMonsters(env).render, model.KindMonster)
	add(NewSpells(env).render, model.KindSpell)
	add(NewItems(env).render, model.KindItem, model.KindBaseItem, model.KindMagicVariant)
	add(NewFeats(env).render, model.KindFeat)
	add(NewConditions(env).render, model.KindCondition, model.KindDisease, model.KindStatus)
	add(NewRules(env).render, model.KindVariantRule, model.KindAction, model.KindSense, model.KindSkill,
		model.KindItemMastery)
	add(NewOptions(env).render, model.KindOptionalFeature)
	add(NewSpecies(env).render, model.KindSpecies)
	add(NewBackgrounds(env).render, model.KindBackground)
	cat := env.Catalog
	cards, links := 0, 0
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		f := renders[cat.Entity(id).Row.Kind]
		if f == nil {
			continue
		}
		cards++
		for _, l := range f(id, 100).Links {
			links++
			if _, ok := cat.Resolve(l.Ref); !ok {
				t.Errorf("%v links to %v, which doesn't resolve", cat.Entity(id).Ref(), l.Ref)
			}
		}
	}
	t.Logf("%d cards, %d links", cards, links)
	if cards < 4000 || links < 5000 {
		t.Errorf("only %d cards, %d links checked", cards, links)
	}
}

// With only the SRD packs the app works: SRD names, sources in titles,
// classes with their features and SRD subclass.
func TestSRDOnlyApp(t *testing.T) {
	env := envFrom(t, srdDir(t))
	a := appFrom(env, 140, 40)
	typeKeys(a, "/goblin", "enter")
	screenHas(t, screen(a), "│Goblin ", "SRD5.1", "Goblin · System Reference Document 5.1")

	// Renamed: the SRD's name, and the book's name isn't there.
	// Both releases have it; 5.2 is the newer edition, so the default.
	typeKeys(a, ":sp", "enter", "/arcane hand", "enter")
	screenHas(t, screen(a), "Arcane Hand · System Reference Document 5.2", "⧉2")
	if strings.Contains(screen(a), "p. ") {
		t.Error("SRD copies show the book's page")
	}
	sp := a.Context().(*Spells)
	if rs, _ := sp.search("bigby"); len(rs) != 0 {
		t.Errorf("bigby: %d results in the SRD", len(rs))
	}

	// Classes: the class's feature refs name the PHB, and resolve to the
	// SRD's copies.
	b, c := newClassesIn(t, env, 160, 40)
	if _, _, ok := c.Focus(model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "PHB"}); !ok {
		t.Fatal("Focus(Fighter|PHB) failed with only the SRD")
	}
	screenHas(t, screen(b), "Fighter · System Reference Document 5.1", "Second Wind", "Champion")
}

func newClassesIn(tb testing.TB, env *Env, w, h int) (*tui.App, *Classes) {
	a := appFrom(env, w, h)
	typeKeys(a, ":classes", "enter")
	return a, a.Context().(*Classes)
}

// T54 acceptance: with the full and the SRD packs loaded, Goblin is one
// row whose versions include the SRD, and the book stays the default.
func TestSRDMixedGroups(t *testing.T) {
	env := envFrom(t, mixedDir(t))
	a := appFrom(env, 140, 40)
	typeKeys(a, "/goblin", "enter")
	scr := screen(a)
	screenHas(t, scr, "Goblin · Monster Manual (2014)", "Versions: ▸MM'14 · SRD5.1")
	if n := len(regexp.MustCompile(`│Goblin +1/4`).FindAllString(scr, -1)); n != 1 {
		t.Errorf("%d Goblin rows", n)
	}
	typeKeys(a, ":sp", "enter", "/fireball", "enter")
	scr = screen(a)
	screenHas(t, scr, "Fireball · Player's Handbook (2024)", "⧉4", "SRD5.1", "SRD5.2")
	if n := len(regexp.MustCompile(`│Fireball +3`).FindAllString(scr, -1)); n != 1 {
		t.Errorf("%d Fireball rows", n)
	}
	// Renamed in the SRD: one row under the book's name, the SRD's copy a
	// version of it.
	typeKeys(a, "/", "ctrl+u")
	sp := a.Context().(*Spells)
	sp.b.SetFilter("bigby's hand")
	screenHas(t, screen(a), "Bigby's Hand · Player's Handbook (2024)", "SRD5.1")
}

// :sources shows an SRD pack's CC-BY attribution for the source under the
// cursor.
func TestSRDSourcesAttribution(t *testing.T) {
	a := appFrom(envFrom(t, srdDir(t)), 140, 40)
	typeKeys(a, ":sources", "enter")
	scr := screen(a)
	screenHas(t, scr, "SRD5.1", "System Reference Document 5.1", "Creative Commons Attribution 4.0")
}
