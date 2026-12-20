package contexts

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/model"
	"tntui/internal/tui"
)

// onScreen is the pane numbers drawn, left to right.
func onScreen(a *tui.App) string {
	out := ""
	for _, l := range strings.Split(screen(a), "\n")[1:] {
		for rest := l; ; {
			_, after, ok := strings.Cut(rest, "╭─ ")
			if !ok {
				break
			}
			out += after[:1]
			rest = after
		}
	}
	return out
}

// T92 acceptance: two columns at a time, sliding with the focus; the
// header says what was chosen; a wide terminal shows every column.
func TestTablesSlide(t *testing.T) {
	a, _ := newTables(t, 150, 40)
	typeKeys(a, "/forest level:5", "enter")
	for _, step := range []struct{ key, panes, header string }{
		{"", "132", " tables │"}, // the filters are under the list
		{"enter", "34", " tables › Forest 5–10 │"},
		{"8", "34", " tables › Forest 5–10 │"},
		{"enter", "34", " tables › Forest 5–10 › Roll 8 │"},
		{"esc", "34", " tables › Forest 5–10 │"},
		{"esc", "132", " tables │"},
		{"tab", "132", " tables │"}, // the filters
		{"tab", "34", " tables › Forest 5–10 │"},
	} {
		if step.key != "" {
			typeKeys(a, step.key)
		}
		if got := onScreen(a); got != step.panes {
			t.Errorf("after %q: panes %s, want %s", step.key, got, step.panes)
		}
		if h := strings.SplitN(screen(a), "\n", 2)[0]; !strings.HasPrefix(h, step.header) {
			t.Errorf("after %q: header %q", step.key, h)
		}
	}
	a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	if got := onScreen(a); got != "1342" {
		t.Errorf("200 wide: panes %s", got)
	}
}

// What was at the top of the stat blocks stays there when they get wider,
// narrower or the whole screen.
func TestSlideKeepsPlace(t *testing.T) {
	a, _ := newTables(t, 130, 14)
	typeKeys(a, "/forest level:5", "enter", "enter", "8", "n", "n")
	top := func() string {
		a.Render()
		l := strings.Split(screen(a), "\n")[2]
		return l[strings.LastIndex(strings.TrimSuffix(l, "│"), "│")+len("│"):]
	}
	keys := []string{"", "enter", "z", "z", "esc"}
	for _, k := range keys {
		if k != "" {
			typeKeys(a, k)
		}
		if got := top(); !strings.HasPrefix(got, " Goblin  MM'14") {
			t.Errorf("after %q the top is %q", k, got)
		}
	}
	// A screen that fits it all has nothing to scroll, but coming back from
	// it finds the place again.
	a.Update(tea.WindowSizeMsg{Width: 130, Height: 200})
	a.Render()
	a.Update(tea.WindowSizeMsg{Width: 130, Height: 14})
	if got := top(); !strings.HasPrefix(got, " Goblin  MM'14") {
		t.Errorf("after a tall screen the top is %q", got)
	}
	// The same with a long monster, at a heading in the middle.
	typeKeys(a, ":monsters", "enter", "/lich src:XMM", "enter", "3")
	a.Render()
	for range 80 {
		if strings.HasPrefix(top(), "Actions ") {
			break
		}
		typeKeys(a, "j")
	}
	for _, w := range []int{100, 180, 90, 130} {
		a.Update(tea.WindowSizeMsg{Width: w, Height: 14})
		if got := top(); !strings.HasPrefix(got, "Actions ") {
			t.Errorf("%d wide, the top is %q", w, got)
		}
	}
}

// T92 acceptance: z shows the focused pane alone, on any screen, through a
// followed link and back, until z again or another screen is opened.
func TestZoom(t *testing.T) {
	a, m := newApp(t, 120, 30)
	typeKeys(a, "/lich src:XMM", "enter", "3", "z")
	if got := onScreen(a); got != "3" {
		t.Fatalf("zoomed: panes %s", got)
	}
	screenHas(t, screen(a), "Lich · Monster Manual (2025)", "z all panes")
	for i, l := range strings.Split(screen(a), "\n") {
		if n := ansi.StringWidth(l); n > 120 {
			t.Errorf("line %d is %d wide", i, n)
		}
	}
	selectLink(t, a, &m.b.Detail.Pager, spellRef("Power Word Kill", "XPHB"))
	typeKeys(a, "enter")
	if a.Context().Name() != "spells" || onScreen(a) != "3" {
		t.Errorf("followed a link zoomed: %s, panes %s", a.Context().Name(), onScreen(a))
	}
	typeKeys(a, "esc")
	if a.Context().Name() != "monsters" || onScreen(a) != "3" {
		t.Errorf("back: %s, panes %s", a.Context().Name(), onScreen(a))
	}
	typeKeys(a, "z")
	if got := onScreen(a); got != "132" {
		t.Errorf("z again: panes %s", got)
	}
	typeKeys(a, "z", ":spells", "enter")
	if got := onScreen(a); got != "132" {
		t.Errorf(":spells from a zoomed pane: panes %s", got)
	}
}

// In :classes, a feature picked from a full-screen table is scrolled to,
// and lore is beside the lists it follows.
func TestClassesSlide(t *testing.T) {
	a, c := newClasses(t, 150, 40)
	c.Focus(model.SubclassRef("Battle Master", "Fighter", "XPHB", "XPHB"))
	typeKeys(a, "3", "z", "jjj", "enter", "2")
	if got := onScreen(a); got != "4" {
		t.Fatalf("panes %s", got)
	}
	if l := strings.Split(screen(a), "\n")[2]; !strings.HasPrefix(l, "│Level 3: Battle Master") {
		t.Errorf("the picked feature isn't at the top: %q", l)
	}
	screenHas(t, screen(a), " classes › Fighter › Battle Master › Level 3 │")
	typeKeys(a, "z", "esc", "esc", "L")
	screenHas(t, screen(a), "Subclasses", "Lore · Battle Master")
	typeKeys(a, "enter")
	if a.Focused() != "detail" {
		t.Errorf("enter with lore: %s", a.Focused())
	}
	typeKeys(a, "esc", "L")
	if a.Focused() != "subclasses" || onScreen(a) != "132" {
		t.Errorf("lore off: %s, panes %s", a.Focused(), onScreen(a))
	}
}
