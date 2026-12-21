package editor

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func areaKeys(t *textArea, keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter", "backspace", "up", "down", "end":
			t.Update(keyMsg(k))
		case "home":
			t.Update(tea.KeyPressMsg{Code: tea.KeyHome})
		default:
			for _, r := range k {
				t.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
	}
}

func TestWrapLine(t *testing.T) {
	got := wrapLine([]rune("aaa bbb ccc"), 8)
	want := [][2]int{{0, 8}, {8, 11}} // "aaa bbb " then "ccc"
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("wrap %v", got)
	}
	if got := wrapLine([]rune("abcdefghij"), 4); len(got) != 3 { // no spaces: hard breaks
		t.Errorf("hard wrap %v", got)
	}
}

func TestTextAreaEditing(t *testing.T) {
	a := newTextArea("**Name.** text\n  child\n")
	if a.row != 1 || a.col != 7 {
		t.Fatalf("cursor %d,%d", a.row, a.col)
	}
	areaKeys(a, "enter", "more") // keeps the indentation
	if a.Value() != "**Name.** text\n  child\n  more\n" {
		t.Errorf("%q", a.Value())
	}
	areaKeys(a, "home", "backspace") // joins with the line above
	if a.Value() != "**Name.** text\n  child  more\n" || a.row != 1 || a.col != 7 {
		t.Errorf("%q at %d,%d", a.Value(), a.row, a.col)
	}

	// Up and down move by screen line, keeping the column.
	b := newTextArea("aaa bbb ccc\nxy")
	b.width = 8
	b.row, b.col = 0, 9 // "c|cc" on the second screen line
	areaKeys(b, "up")
	if b.row != 0 || b.col != 1 {
		t.Errorf("up: %d,%d", b.row, b.col)
	}
	areaKeys(b, "down", "down")
	if b.row != 1 || b.col != 1 {
		t.Errorf("down: %d,%d", b.row, b.col)
	}
	if newTextArea("").Value() != "" || newTextArea("  \n").Value() != "" {
		t.Error("blank text isn't empty")
	}
}
