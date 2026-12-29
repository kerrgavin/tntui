package editor

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/character"
	"tntui/internal/tui"
)

func typeCode(a *textArea, s string) {
	for _, r := range s {
		if r == '\n' {
			a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			continue
		}
		a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// Typed without any indentation, a script gets it.
func TestCodeIndent(t *testing.T) {
	a := newTextArea("")
	a.code = true
	typeCode(a, "function character.sheet(c)\nif c.armor then -- worn\nc:bonus(\"ac\", 1)\nelseif c.shield then\nc:grant{\nskills = {\"Stealth\"},\n}\nelse\nlocal ending = 1\nend\nend")
	want := `function character.sheet(c)
  if c.armor then -- worn
    c:bonus("ac", 1)
  elseif c.shield then
    c:grant{
      skills = {"Stealth"},
    }
  else
    local ending = 1
  end
end
`
	if got := a.Value(); got != want {
		t.Errorf("got\n%s", got)
	}
	typeCode(a, "\n    ")
	a.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if a.col != 2 {
		t.Errorf("backspace: %d", a.col)
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if a.col != 0 {
		t.Errorf("shift+tab: %d", a.col)
	}
	// Card text isn't code.
	b := newTextArea("")
	typeCode(b, "Then we do\nend")
	if b.Value() != "Then we do\nend\n" {
		t.Errorf("%q", b.Value())
	}
}

// Colours leave the text as it is.
func TestCodeStyles(t *testing.T) {
	for _, l := range []string{`if c.str >= 10.5 then x = "a \" b" end -- "no`, `'open`, `"\`, `é = _x1 -1`, ``, `--`} {
		for cur := -1; cur <= len([]rune(l)); cur++ {
			if got := strings.TrimSuffix(ansi.Strip(drawCode([]rune(l), codeStyles([]rune(l)), cur)), " "); got != strings.TrimSuffix(l, " ") {
				t.Errorf("%d: %q → %q", cur, l, got)
			}
		}
	}
	st := codeStyles([]rune(`end ending "end" -- end`))
	if st[0] != &codeWord || st[4] != nil || st[12] != &codeString || st[21] != &codeComment {
		t.Error(st)
	}
}

func TestJoinPiece(t *testing.T) {
	src := "function character.sheet(c)\n  c:bonus(\"ac\", 1)\nend\n"
	got, line := joinPiece(src, "function character.sheet(c)\n  c:use{name = \"Glow\"}\nend\nfunction character.actions(c)\n  c:action{}\nend")
	want := "function character.sheet(c)\n  c:bonus(\"ac\", 1)\n  c:use{name = \"Glow\"}\nend\n\nfunction character.actions(c)\n  c:action{}\nend\n"
	if got != want || line != 2 {
		t.Errorf("%d\n%s", line, got)
	}
	if got, line = joinPiece("", "function character.sheet(c)\nend"); got != "function character.sheet(c)\nend\n" || line != 0 {
		t.Errorf("%d %q", line, got)
	}
	// All the pieces together still load, and each function is there once.
	all := ""
	for _, o := range snippets {
		all, _ = joinPiece(all, o.Value)
	}
	if d := append(definedTwice(all), character.Try(all)...); len(d) > 0 {
		t.Errorf("%q\n%s", d, all)
	}
	if d := definedTwice(src + src); len(d) != 1 || !slices.Equal(problemLines(d[0], src+src), []int{1}) {
		t.Errorf("%q", d)
	}
}

// The line something's wrong with is marked, and where the cursor starts.
func TestScriptMarks(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("feat", "feats")
	ft := ed.s.t.body().(*body.Feat)
	form := func() string { return ansi.Strip(ed.View("form", 100, 40, true)) }
	to(t, ed, "script")
	ft.Script = "\nfunction character.sheet(c)\n  c:bonus(\"ac\", 1)\n  c:nope()\nend\n"
	ed.refresh()
	press(ed, "enter")
	if ed.s.area.row != 3 || !strings.Contains(form(), "? 4   c:nope()") {
		t.Errorf("row %d\n%s", ed.s.area.row, form())
	}
	press(ed, "esc")
	ft.Script = "function character.sheet(c)\n  c:bonus(\"ac\" 1)\nend\n"
	ed.refresh()
	press(ed, "enter")
	if ed.s.area.row != 1 || !strings.Contains(form(), "⚠ 2   c:bonus(") || !strings.Contains(form(), "  1 function") {
		t.Errorf("row %d\n%s", ed.s.area.row, form())
	}
}

func TestProblemLines(t *testing.T) {
	src := "-- c:nope\nfunction character.shet(c)\n  c:nope()\n  c.level = 2\n  local x = c.nope\nend"
	for msg, want := range map[string][]int{
		`line 3: something`: {3}, `on heal, line 12: x`: {12}, `c has no "nope"`: {3, 5}, `Warm glow, c has no "nope"`: {3, 5},
		`c.level can't be set`: {4}, `there's no character.shet to define: it's one of character.sheet`: {2}, `stopped: it ran for too long`: nil,
	} {
		if got := problemLines(msg, src); !slices.Equal(got, want) {
			t.Errorf("%s: %v", msg, got)
		}
	}
}

func TestTryScript(t *testing.T) {
	ed, _ := testEditor(t)
	ed.Command("feat", "feats")
	ft := ed.s.t.body().(*body.Feat)
	box := func() string { return ansi.Strip(ed.Overlay(100, 40)) }
	to(t, ed, "script")
	ft.Script = "function character.sheet(c)\n  c:bonus(\"ac\", 1)\nend\n"
	ed.refresh()
	if press(ed, "t"); ed.s.onChar != nil || ed.s.pick != nil { // nobody to try it on
		t.Error(box())
	}
	a, b := character.New("Ash", "2024"), character.New("Birch", "2014")
	ed.Characters = func() []*character.Character { return []*character.Character{a} }
	press(ed, "t")
	if got := box(); !strings.Contains(got, "Ash, as if they had") || !strings.Contains(got, "Armor Class: 10 → 11") {
		t.Error(got)
	}
	press(ed, "esc")
	if ed.s == nil || ed.s.onChar != nil {
		t.Fatal("not closed")
	}
	ed.Characters = func() []*character.Character { return []*character.Character{a, b} }
	press(ed, "t", "j", "enter")
	if !strings.Contains(box(), "Birch, as if") {
		t.Error(box())
	}
	press(ed, "esc", "enter") // the script, and from there on the last again
	ed.key(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	press(ed, "enter")
	if !strings.Contains(box(), "Birch, as if") {
		t.Error(box())
	}
	press(ed, "esc")
	if ed.s.area == nil {
		t.Error("left the script")
	}
	if _, ok := ed.Layout().(tui.Pane); !ok {
		t.Error("the script hasn't the screen")
	}
	press(ed, "esc")
	ft.Script = "function ("
	ed.refresh()
	if _, ok := ed.Layout().(tui.Pane); ok {
		t.Error("the preview isn't back")
	}
	if press(ed, "t"); ed.s.pick != nil || ed.s.onChar != nil {
		t.Error("tried what doesn't load")
	}
}
