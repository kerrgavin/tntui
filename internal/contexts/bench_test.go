package contexts

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/tui"
)

// The T41 interaction benchmarks: each iteration is one user action
// through the whole app (shell, context, render), with the frame drawn.

// BenchmarkAppFollowLink: Enter on a link in a stat block (Lich → Power
// Word Kill), then Esc back; one follow or one back per iteration.
func BenchmarkAppFollowLink(b *testing.B) {
	a, m := newApp(b, 120, 30)
	typeKeys(a, "/lich", "enter")
	a.Update(tui.FocusPaneMsg("detail"))
	for range 300 {
		a.Render()
		if ref, ok := m.b.Detail.Link(); ok && ref.Name == "Power Word Kill" {
			break
		}
		typeKeys(a, "]")
	}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	i := 0
	for b.Loop() {
		if i%2 == 0 {
			_, cmd := a.Update(enter) // returns Follow
			msg := cmd()
			_, cmd = a.Update(msg) // follows; returns FocusPane
			a.Update(cmd())
		} else {
			a.Update(esc)
		}
		i++
		a.Render()
	}
	if a.Context().Name() != "monsters" && a.Context().Name() != "spells" {
		b.Fatalf("ended in %s", a.Context().Name())
	}
}

// BenchmarkAppToggleEdition: e (both → 2024 → 2014 → both), refreshing
// every context in place.
func BenchmarkAppToggleEdition(b *testing.B) {
	a, _ := newApp(b, 120, 30)
	typeKeys(a, "/goblin", "enter")
	a.Render()
	e := tea.KeyPressMsg{Code: 'e', Text: "e"}
	for b.Loop() {
		a.Update(e)
		a.Render()
	}
}

// BenchmarkClassesLevel: j in the classes level table, showing the next
// level's features (Fighter + Battle Master).
func BenchmarkClassesLevel(b *testing.B) {
	a, c := newClasses(b, 160, 40)
	typeKeys(a, "/fighter", "enter", "enter", "/battle", "enter", "enter")
	j := tea.KeyPressMsg{Code: 'j', Text: "j"}
	for b.Loop() {
		if c.row == 20 {
			c.row = 0
		}
		a.Update(j)
		a.Render()
	}
}

// BenchmarkSlide: Enter and Esc between a table and its stat blocks, which
// changes both panes' widths (T92).
func BenchmarkSlide(b *testing.B) {
	a, _ := newTables(b, 150, 40)
	typeKeys(a, "/forest level:5", "enter", "enter", "8", "n", "n")
	i := 0
	for b.Loop() {
		if i++; i%2 == 1 {
			typeKeys(a, "enter")
		} else {
			typeKeys(a, "esc")
		}
		a.Render()
	}
}
