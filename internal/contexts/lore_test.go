package contexts

import (
	"strings"
	"testing"
	"time"

	"tntui/internal/model"
	"tntui/internal/tui"
)

// T52: L swaps the detail between card and lore in every browser context,
// and the title says which is up.
func TestLoreToggle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		keys  []string
		title string
		lore  []string
	}{
		{"monster", []string{"/goblin warrior", "enter"}, "Goblin Warrior · Monster Manual (2025)",
			[]string{"Goblin warriors excel at causing mischief"}},
		{"species", []string{":race", "enter", "/dwarf", "enter"}, "Dwarf · Player's Handbook (2024)",
			[]string{"Dwarves were raised from the earth"}},
		{"item (pictures only)", []string{":items", "enter", "/bag of holding", "enter"}, "Bag of Holding · Dungeon Master's Guide (2024)",
			[]string{"No lore text.", "1 image (not shown)."}},
		{"background", []string{":bg", "enter", "/acolyte", "enter"}, "Acolyte · Player's Handbook (2024)",
			[]string{"You devoted yourself to service in a temple"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newApp(t, 140, 40)
			typeKeys(a, tc.keys...)
			card := screen(a)
			screenHas(t, card, tc.title)
			if strings.Contains(card, " · lore") {
				t.Fatal("lore shown before L")
			}
			typeKeys(a, "L")
			scr := screen(a)
			screenHas(t, scr, append([]string{" · lore"}, tc.lore...)...)
			typeKeys(a, "L")
			if scr := screen(a); strings.Contains(scr, " · lore") || strings.Contains(scr, tc.lore[0]) {
				t.Errorf("second L left the lore up:\n%s", scr)
			}
		})
	}
}

// The mode sticks while moving through the list; an entity without lore
// says so; the rules context has no lore view.
func TestLoreMissingAndSticky(t *testing.T) {
	a, m := newApp(t, 140, 40)
	typeKeys(a, "/goblin warrior", "enter", "L")
	m.b.SetFilter("cave bear")
	if !m.b.ShowingLore() {
		t.Fatal("lore mode lost when moving to another entry")
	}
	screenHas(t, screen(a), "Cave Bear · ", " · lore", "No lore for this entry.")

	typeKeys(a, ":rules", "enter", "L")
	if strings.Contains(screen(a), " · lore") {
		t.Error("rules toggled to lore")
	}
}

// Following a link from the lore and coming back returns to the lore, at
// the same link (the Snapshot holds the mode).
func TestLoreSnapshot(t *testing.T) {
	a, m := newApp(t, 140, 40)
	typeKeys(a, "/awakened shrub", "enter", "L")
	a.Update(tui.FocusPaneMsg("detail"))
	awaken := model.Ref{Kind: model.KindSpell, Name: "Awaken", Source: "XPHB"}
	selectLink(t, a, &m.b.Detail.Pager, awaken)
	link := m.b.Detail.LinkIndex()
	typeKeys(a, "enter")
	if _, ok := a.Context().(*Spells); !ok {
		t.Fatalf("enter on the lore link opened %T", a.Context())
	}
	typeKeys(a, "esc")
	screenHas(t, screen(a), "Awakened Shrub · ", " · lore")
	if !m.b.ShowingLore() || m.b.Detail.LinkIndex() != link {
		t.Errorf("back: lore %v, link %d (want %d)", m.b.ShowingLore(), m.b.Detail.LinkIndex(), link)
	}
}

// Opening lore cold (first lore read from a freshly loaded catalog: the
// location table, one block, the render) stays well under 10 ms.
func TestLoreOpenTime(t *testing.T) {
	env := loadEnv(t)
	id, ok := env.Catalog.Resolve(model.Ref{Kind: model.KindMonster, Name: "Beholder", Source: "MM"})
	if !ok {
		t.Fatal("no Beholder|MM")
	}
	start := time.Now()
	doc := env.loreCard(id, 80)
	d := time.Since(start)
	if len(doc.Lines) < 20 {
		t.Errorf("Beholder lore: %d lines", len(doc.Lines))
	}
	t.Logf("cold lore open: %s", d)
	if d > 10*time.Millisecond {
		t.Errorf("cold lore open took %s", d)
	}
}

func BenchmarkLoreOpenCold(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		env := loadEnv(b)
		id, _ := env.Catalog.Resolve(model.Ref{Kind: model.KindMonster, Name: "Beholder", Source: "MM"})
		b.StartTimer()
		env.loreCard(id, 80)
	}
}

// Classes: L shows the class's lore, or the subclass's once one is
// picked, and the snapshot keeps it.
func TestClassesLore(t *testing.T) {
	a, c := newClasses(t, 160, 40)
	if _, _, ok := c.Focus(model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "XPHB"}); !ok {
		t.Fatal("Focus(Fighter) failed")
	}
	typeKeys(a, "L")
	screenHas(t, screen(a), "Lore · Fighter", "Fighters rule many battlefields")
	snap := c.Snapshot()

	if _, _, ok := c.Focus(model.SubclassRef("Battle Master", "Fighter", "PHB", "PHB")); !ok {
		t.Fatal("Focus(Battle Master) failed")
	}
	screenHas(t, screen(a), "Lore · Battle Master")
	typeKeys(a, "L")
	if strings.Contains(screen(a), "Lore · ") {
		t.Error("second L left the lore up")
	}
	c.Restore(snap)
	screenHas(t, screen(a), "Lore · Fighter", "Fighters rule many battlefields")
}
