package tui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

func press(s string) tea.KeyPressMsg {
	switch s {
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "ctrl+c", "ctrl+d", "ctrl+u", "ctrl+w":
		return tea.KeyPressMsg{Code: rune(s[5]), Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

func newTest(t *testing.T, w, h int) *teatest.TestModel {
	return teatest.NewTestModel(t, New(DefaultRegistry()), teatest.WithInitialTermSize(w, h))
}

// waitFor waits until the output contains every string. Output is
// consumed, so pass everything one frame should show in one call.
func waitFor(t *testing.T, tm *teatest.TestModel, want ...string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		for _, w := range want {
			if !bytes.Contains(b, []byte(w)) {
				return false
			}
		}
		return true
	}, teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(5*time.Millisecond))
}

func final(t *testing.T, tm *teatest.TestModel) *App {
	t.Helper()
	tm.Send(press("ctrl+c"))
	return tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second)).(*App)
}

func TestStartup(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "welcome", "1 List", "2 Detail", "? help")
	a := final(t, tm)
	if a.Focused() != "list" {
		t.Errorf("focus = %q, want list", a.Focused())
	}
}

func TestFocus(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "Detail")
	tm.Send(press("tab"))
	tm.Send(press("tab")) // wraps around
	tm.Send(press("shift+tab"))
	tm.Send(press("j")) // goes to the detail pane, so the list cursor stays put
	tm.Send(press("1"))
	tm.Send(press("j"))
	tm.Send(press("9")) // no pane 9: ignored
	a := final(t, tm)
	if a.Focused() != "list" {
		t.Errorf("focus = %q, want list", a.Focused())
	}
	if p := a.Context().(*Placeholder); p.cursor != 1 {
		t.Errorf("cursor = %d, want 1", p.cursor)
	}
}

func TestHelp(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "Detail")
	tm.Send(press("?"))
	waitFor(t, tm, "previous pane", "next item") // global and context keys
	tm.Send(press("q"))                          // closes help instead of quitting
	tm.Send(press("?"))
	tm.Send(press("esc"))
	a := final(t, tm)
	if a.help {
		t.Error("help still open")
	}
}

func TestResize(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "Detail")
	tm.Send(tea.WindowSizeMsg{Width: 150, Height: 50})
	waitFor(t, tm, "Pane size")
	a := final(t, tm)
	if a.w != 150 || a.h != 50 {
		t.Errorf("size = %dx%d", a.w, a.h)
	}
}

// TestFits renders at many sizes, with help open and closed, and checks the
// frame never exceeds the terminal (trailing blanks are trimmed).
func TestFits(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 60}, {40, 10}, {20, 5}, {10, 3}, {5, 2}, {1, 1}} {
		for _, help := range []bool{false, true} {
			a := New(DefaultRegistry())
			a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			a.help = help
			lines := strings.Split(a.Render(), "\n")
			if len(lines) != sz[1] {
				t.Errorf("%v help=%v: %d lines", sz, help, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > sz[0] {
					t.Errorf("%v help=%v: line %d is %d wide: %q", sz, help, i, w, ansi.Strip(l))
				}
			}
		}
	}
}

func TestAllocate(t *testing.T) {
	tests := []struct {
		sizes []Size
		total int
		want  []int
	}{
		{[]Size{{Weight: 1}, {Weight: 2}}, 90, []int{30, 60}},
		{[]Size{{Weight: 1, Min: 40}, {Weight: 2}}, 90, []int{40, 50}},
		{[]Size{{Fixed: 10}, {Weight: 1}}, 50, []int{10, 40}},
		{[]Size{{Weight: 1, Min: 20}, {Weight: 2, Min: 20}}, 30, []int{20, 10}},
		{[]Size{{Weight: 1}, {Weight: 1}}, 7, []int{3, 4}},
		{[]Size{{Fixed: 10}}, 5, []int{5}},
	}
	for _, tc := range tests {
		got := allocate(tc.sizes, tc.total)
		sum := 0
		for i := range got {
			sum += got[i]
			if got[i] != tc.want[i] {
				t.Errorf("allocate(%v, %d) = %v, want %v", tc.sizes, tc.total, got, tc.want)
				break
			}
		}
		if sum != tc.total && len(tc.sizes) > 1 {
			t.Errorf("allocate(%v, %d) uses %d cells", tc.sizes, tc.total, sum)
		}
	}
}

// BenchmarkFirstFrame measures building the app and drawing its first frame
// at 80×24 (no data loading yet).
func BenchmarkFirstFrame(b *testing.B) {
	for b.Loop() {
		a := New(DefaultRegistry())
		a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		_ = a.Render()
	}
}
