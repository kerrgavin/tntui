package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
)

// typeKeys sends keys: named keys ("tab", "enter") as themselves, other
// words one character at a time.
func typeKeys(send func(tea.Msg), keys ...string) {
	for _, k := range keys {
		switch k {
		case "tab", "esc", "enter", "backspace":
			send(press(k))
		default:
			for _, r := range k {
				send(press(string(r)))
			}
		}
	}
}

func TestCommandSwitch(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "1 List")
	typeKeys(tm.Send, ":", "mon", "enter")
	waitFor(t, tm, "monsters context is coming soon")
	a := final(t, tm)
	if got := a.Context().Name(); got != "monsters" {
		t.Errorf("context = %q, want monsters", got)
	}
}

func TestCommandAutocomplete(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "1 List")
	typeKeys(tm.Send, ":", "sp")
	waitFor(t, tm, "spells") // the completion shows as a ghost while typing
	typeKeys(tm.Send, "esc", ":", "cond", "tab", "enter")
	waitFor(t, tm, "conditions context is coming soon")
	a := final(t, tm)
	if got := a.Context().Name(); got != "conditions" {
		t.Errorf("context = %q, want conditions", got)
	}
}

func TestCommandUnknown(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "1 List")
	typeKeys(tm.Send, ":", "zzz", "enter")
	waitFor(t, tm, "unknown command: zzz")
	a := final(t, tm)
	if got := a.Context().Name(); got != "welcome" {
		t.Errorf("context = %q, want welcome", got)
	}
}

func TestCommandKeepsState(t *testing.T) {
	tm := newTest(t, 80, 24)
	waitFor(t, tm, "1 List")
	typeKeys(tm.Send, "j", "j", "tab") // cursor on item 2, focus on the detail pane
	typeKeys(tm.Send, ":", "sp", "enter")
	waitFor(t, tm, "spells context is coming soon")
	typeKeys(tm.Send, ":", "home", "enter")
	waitFor(t, tm, "Goblin")
	a := final(t, tm)
	p := a.Context().(*Placeholder)
	if p.cursor != 2 {
		t.Errorf("cursor = %d, want 2", p.cursor)
	}
	if a.Focused() != "detail" {
		t.Errorf("focus = %q, want detail", a.Focused())
	}
}

// TestCommandBarKeys drives the bar directly: completion and cycling, the
// editing keys, and keys that must not leak to the context.
func TestCommandBarKeys(t *testing.T) {
	a := New(DefaultRegistry())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	send := func(keys ...string) { typeKeys(func(m tea.Msg) { a.Update(m) }, keys...) }
	send(":", "c", "tab")
	if a.bar.text != "classes" {
		t.Errorf("tab on c = %q, want classes (first candidate)", a.bar.text)
	}
	send("tab")
	if a.bar.text != "conditions" {
		t.Errorf("second tab = %q, want conditions", a.bar.text)
	}
	send("esc", ":", "j", "backspace", "backspace")
	if a.bar.open {
		t.Error("backspace on an empty bar should close it")
	}
	if p := a.Context().(*Placeholder); p.cursor != 0 {
		t.Error("keys typed in the bar reached the context")
	}
	send(":", "c", "enter")
	if a.status == "" || a.Context().Name() != "welcome" {
		t.Errorf("ambiguous command: status %q, context %q", a.status, a.Context().Name())
	}
	send("j") // any key clears the message
	if a.status != "" {
		t.Errorf("status not cleared: %q", a.status)
	}
	// Following a link switches context.
	_, _ = a.Update(OpenMsg{Context: "spells", Ref: &model.Ref{Kind: model.KindSpell, Name: "Wish", Source: "XPHB"}})
	if a.Context().Name() != "spells" {
		t.Errorf("OpenMsg: context = %q", a.Context().Name())
	}
}

func TestRegistry(t *testing.T) {
	r := DefaultRegistry()
	for cmd, want := range map[string]string{"mon": "monsters", "MONSTERS": "monsters", "spe": "spells", "ru": "rules", "home": "welcome"} {
		i, ok := r.Lookup(cmd)
		if !ok || r.At(i).Name() != want {
			t.Errorf("Lookup(%q) = %v %v, want %s", cmd, i, ok, want)
		}
	}
	for _, cmd := range []string{"c", "", "zzz"} {
		if _, ok := r.Lookup(cmd); ok {
			t.Errorf("Lookup(%q) should fail", cmd)
		}
	}
	got := r.Complete("c")
	want := []string{"classes", "conditions", "cl", "co"}
	if len(got) != len(want) {
		t.Fatalf("Complete(c) = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Complete(c) = %v, want %v", got, want)
		}
	}
}

func TestCompleteCommands(t *testing.T) {
	r := DefaultRegistry()
	r.Commands = map[string]Command{"new": {
		Run: func(string, string) tea.Cmd { return nil },
		Args: func(done []string) []string {
			switch len(done) {
			case 0:
				return []string{"pack", "spell", "monster"}
			case 1:
				return []string{"brew", "home"}
			}
			return nil
		},
	}}
	for prefix, want := range map[string][]string{
		"n":           {"new"},
		"new ":        {"new pack", "new spell", "new monster"},
		"new s":       {"new spell"},
		"new spell ":  {"new spell brew", "new spell home"},
		"new spell h": {"new spell home"},
		"nope ":       nil,
	} {
		if got := r.Complete(prefix); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("Complete(%q) = %v, want %v", prefix, got, want)
		}
	}
	var b commandBar
	b.start()
	b.text = "ne"
	b.complete(r)
	b.text += " sp"
	b.complete(r)
	if b.text != "new spell" {
		t.Errorf("tab completion = %q", b.text)
	}
}
