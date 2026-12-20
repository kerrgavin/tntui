package contexts

import (
	"bytes"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"tntui/internal/model"
	"tntui/internal/tui"
)

// probed wraps the app so tests can read its state through the program:
// messages are handled in order, so a probe answers after every key sent
// before it, without racing the program goroutine. (Waiting for text in
// the output is unreliable: the renderer only rewrites changed cells.)
type probed struct{ *tui.App }

type snapshot struct {
	screen  string
	current model.Ref
	overlay bool
}

type probe chan snapshot

func (p probed) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ch, ok := msg.(probe); ok {
		s := snapshot{screen: screen(p.App)}
		if bc, ok := p.Context().(browsing); ok {
			b := bc.browser()
			if id, ok := b.Current(); ok {
				s.current = b.Cat.Entity(id).Row.Ref()
			}
			s.overlay = b.Overlay(120, 30) != ""
		}
		ch <- s
		return p, nil
	}
	_, cmd := p.App.Update(msg)
	return p, cmd
}

func startApp(t *testing.T) *teatest.TestModel {
	env := loadEnv(t)
	app := tui.New(Registry(env))
	app.Show("monsters")
	tm := teatest.NewTestModel(t, probed{app}, teatest.WithInitialTermSize(120, 30))
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte("Monsters")) },
		teatest.WithDuration(15*time.Second), teatest.WithCheckInterval(5*time.Millisecond))
	t.Cleanup(func() {
		tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		tm.WaitFinished(t, teatest.WithFinalTimeout(15*time.Second))
	})
	return tm
}

func snap(t *testing.T, tm *teatest.TestModel) snapshot {
	t.Helper()
	ch := make(probe, 1)
	tm.Send(ch)
	select {
	case s := <-ch:
		return s
	case <-time.After(15 * time.Second):
		t.Fatal("app did not answer the probe")
	}
	return snapshot{}
}

func sendKeys(tm *teatest.TestModel, keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter":
			tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "esc":
			tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
		default:
			for _, r := range k {
				tm.Send(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
	}
}

func expect(t *testing.T, s snapshot, src string, onScreen ...string) {
	t.Helper()
	if s.current.Source != src {
		t.Errorf("showing %s|%s, want source %s", s.current.Name, s.current.Source, src)
	}
	for _, w := range onScreen {
		if !strings.Contains(s.screen, w) {
			t.Errorf("screen lacks %q:\n%s", w, s.screen)
		}
	}
}

func TestVersionsCycle(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, "/medusa", "enter")
	expect(t, snap(t, tm), "XMM", "Medusa · Monster Manual (2025)", "▸MM'25 · MM'14 · MOT", "⧉4")
	sendKeys(tm, "v")
	expect(t, snap(t, tm), "MM", "Medusa · Monster Manual (2014)", "MM'25 · ▸MM'14", "Lawful Evil")
	sendKeys(tm, "v", "v")
	expect(t, snap(t, tm), "WttHC")
	sendKeys(tm, "v") // back round to the default
	expect(t, snap(t, tm), "XMM", "Initiative")
}

func TestVersionsPicker(t *testing.T) {
	tm := startApp(t)
	sendKeys(tm, "/zariel", "enter", "V")
	s := snap(t, tm)
	if !s.overlay {
		t.Fatal("V did not open the picker")
	}
	expect(t, s, "MPMM", "1  MPMM   2022  Zariel ", "2  MTF    2018  Zariel ", "3  CoA    2023  Zariel ",
		"4  BGDIA  2019  Archduke Zariel of Avernus  adventure")
	sendKeys(tm, "2")
	s = snap(t, tm)
	if s.overlay {
		t.Error("picker still open")
	}
	expect(t, s, "MTF", "Zariel · Mordenkainen's Tome of Foes", "▸MTF")
}

// TestVersionsSticky: a chosen version stays while the selection is on its
// group and resets when the selection leaves.
func TestVersionsSticky(t *testing.T) {
	a, m := newApp(t, 120, 30)
	cat := m.env.Catalog
	src := func() string { id, _ := m.b.Current(); return cat.Entity(id).Row.Source }
	typeKeys(a, "/medusa", "enter", "v")
	if src() != "MM" {
		t.Fatalf("after v: %s", src())
	}
	typeKeys(a, "3", "jj") // scrolling the stat block keeps the version
	if src() != "MM" {
		t.Errorf("after scrolling: %s", src())
	}
	typeKeys(a, "1", "j", "k") // away and back
	if src() != "XMM" {
		t.Errorf("after leaving the group: %s, want the default XMM", src())
	}
	typeKeys(a, "V", "esc") // cancelled picker changes nothing
	if src() != "XMM" || m.b.CapturesInput() {
		t.Errorf("after a cancelled picker: %s", src())
	}
	typeKeys(a, "V", "j", "enter")
	if src() != "MM" {
		t.Errorf("picker j enter: %s", src())
	}
	if s := screen(a); !strings.Contains(s, "▸MM'14") {
		t.Errorf("footer does not mark MM'14:\n%s", s)
	}
	// Following a link to a non-default version shows that version.
	typeKeys(a, "esc")
	m.Focus(model.Ref{Kind: model.KindMonster, Name: "Medusa", Source: "MM"})
	if src() != "MM" {
		t.Errorf("Focus(Medusa|MM) shows %s", src())
	}
}
