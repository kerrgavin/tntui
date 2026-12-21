package contexts

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
	"tntui/internal/tui"
)

// reloadable wires an app to reload as tntui does.
func reloadable(a *tui.App) {
	a.Reload = func(old *catalog.Catalog, changed []string) (*tui.Registry, error) {
		cat, err := old.Reload(changed)
		if err != nil {
			return nil, err
		}
		return Registry(NewEnv(cat)), nil
	}
}

// sendMsg delivers a message and the messages its commands return.
func sendMsg(a *tui.App, msg tea.Msg) {
	_, cmd := a.Update(msg)
	for cmd != nil {
		m := cmd()
		if m == nil {
			return
		}
		_, cmd = a.Update(m)
	}
}

// T67 acceptance: saving an entry shows the new card without a restart,
// keeping the list filter and position, the trail and the jumplist.
func TestReloadAfterSave(t *testing.T) {
	dir := brewDir(t)
	a := appFrom(envFrom(t, dir), 140, 40)
	reloadable(a)
	typeKeys(a, ":sp", "enter", "/fireball", "enter")     // a jump to come back to
	typeKeys(a, ":mon", "enter", "/goblin", "enter", "j") // the second of six goblins
	if got := detailTitle(screen(a)); got != "Goblin Queen" {
		t.Fatalf("selected %q", got)
	}
	screenHas(t, screen(a), "The queen is regal.")

	p, err := store.Open(filepath.Join(dir, "Brew.pack"))
	if err != nil {
		t.Fatal(err)
	}
	ref := model.Ref{Kind: model.KindMonster, Name: "Goblin Queen", Source: "Brew"}
	e, _, _ := p.Get(ref)
	e.Body.(*body.Monster).Traits = entries.Nodes{entries.Entries{Name: "Regal", Children: entries.Nodes{entries.Text("The queen is very regal.")}}}
	if err := p.Put(e); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	sendMsg(a, tui.ReloadMsg{})
	scr := screen(a)
	screenHas(t, scr, "The queen is very regal.", "/goblin  ")
	if got := detailTitle(scr); got != "Goblin Queen" {
		t.Errorf("selection %q after reload", got)
	}
	if !regexp.MustCompile(`reloaded Brew\.pack in \d+ ms`).MatchString(scr) {
		t.Errorf("no reload report:\n%s", scr)
	}
	// The list position is kept: one more j moves on to the next goblin.
	typeKeys(a, "j")
	if got := detailTitle(screen(a)); got != "Goblin Minion" {
		t.Errorf("after j: %q", got)
	}
	// The jumplist still works across the reload: back to the list
	// before the /goblin search, then to the spell.
	a.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if got := detailTitle(screen(a)); got != "Aboleth" {
		t.Errorf("first jump back after reload: %q", got)
	}
	a.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if got := detailTitle(screen(a)); got != "Fireball" {
		t.Errorf("jump back after reload: %q\n%s", got, screen(a))
	}
}

// detailTitle is the detail pane's title: the selected entity's name.
func detailTitle(scr string) string {
	m := detailTitleRe.FindStringSubmatch(scr)
	if m == nil {
		return ""
	}
	return m[1]
}

var detailTitleRe = regexp.MustCompile(`╭─ 3 (.+?) · `)

// T67 acceptance: a pack copied into the folder while tntui runs is added,
// by the watcher; one removed goes.
func TestReloadNewPack(t *testing.T) {
	dir := brewDir(t)
	a := appFrom(envFrom(t, dir), 140, 40)
	reloadable(a)
	a.Watch = time.Millisecond
	typeKeys(a, "/imp king")
	if strings.Contains(screen(a), "Imp King") {
		t.Fatal("Imp King before the pack exists")
	}
	m := pack.Manifest{ID: "More", Name: "More Monsters", Origin: pack.OriginHomebrew,
		Sources: []model.SourceInfo{{ID: "More", Name: "More Monsters", Abbrev: "MO", Kind: model.SourceRulebook}}}
	p, err := store.Create(filepath.Join(dir, "More.pack"), m)
	if err != nil {
		t.Fatal(err)
	}
	p.Put(store.Entity{Row: pack.IndexRow{Kind: model.KindMonster, Name: "Imp King", Source: "More"},
		Body: &body.Monster{Name: "Imp King", Source: "More", Type: body.CreatureType{Type: "fiend"}}})
	if err := p.Save(store.Options{}); err != nil {
		t.Fatal(err)
	}
	// One check of the watch loop (Init's first check runs after a short
	// delay), which finds the pack and reloads.
	init := a.Init()
	msg := init()
	if b, ok := msg.(tea.BatchMsg); ok {
		for _, c := range b {
			if c != nil {
				msg = c()
			}
		}
	}
	_, cmd := a.Update(msg)
	if cmd == nil {
		t.Fatal("the watcher didn't start a reload")
	}
	_, _ = a.Update(cmd()) // the reload; it re-arms the watch, not run here
	scr := screen(a)
	screenHas(t, scr, "Imp King", "MO", "reloaded More.pack in")

	os.Remove(filepath.Join(dir, "More.pack"))
	a.Watch = 0 // sendMsg follows commands; a watching app's never end
	sendMsg(a, tui.ReloadMsg{})
	if strings.Contains(screen(a), "Imp King  ") {
		t.Error("Imp King still listed after its pack was removed")
	}
}

// T67: the classes context keeps its class, subclass and level across a
// reload (its snapshot holds refs).
func TestReloadKeepsClass(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	reloadable(a)
	ref := model.SubclassFeatureRef("Combat Superiority", "Fighter", "XPHB", "Battle Master", "XPHB", 3, "XPHB")
	if _, cmd, _ := c.Focus(ref); cmd != nil {
		a.Update(cmd())
	}
	sendMsg(a, tui.ReloadMsg{Changed: []string{"XPHB.pack"}})
	n := a.Context().(*Classes)
	if n == c {
		t.Fatal("not reloaded")
	}
	if n.row != 3 || !n.hasSub || n.env.Catalog.Entity(n.sub).Row.Name != "Battle Master" {
		t.Errorf("after reload: row %d sub %v", n.row, n.hasSub)
	}
	screenHas(t, screen(a), "Fighter · PHB'24", "+ Battle Master", "Level 3: Battle Master", "reloaded XPHB.pack")
}

// BenchmarkReload is T67's reload after one pack changed, on the full
// packs, with two contexts in use: the new catalog (that pack read from
// disk, the rest from the cache, which is rewritten), the search index
// and contexts, and the swap. Target: no slower than BenchmarkStartup.
func BenchmarkReload(b *testing.B) {
	a, _ := newApp(b, 120, 40)
	reloadable(a)
	typeKeys(a, "/goblin", "enter", ":sp", "enter", "/fire", "enter")
	for b.Loop() {
		_, cmd := a.Update(tui.ReloadMsg{Changed: []string{"ABH.pack"}})
		a.Update(cmd())
		a.Render()
	}
}
