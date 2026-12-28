package contexts

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/testutil"
	"tntui/internal/tui"
)

// packsDir is ./packs, or $TNTUI_PACKS; the test is skipped without packs.
func packsDir(tb testing.TB) string {
	tb.Helper()
	dir := testutil.PacksDir(tb)
	if d := os.Getenv("TNTUI_PACKS"); d != "" {
		dir = d
	}
	m, _ := filepath.Glob(filepath.Join(dir, "*.pack"))
	if len(m) == 0 {
		tb.Skip("no built packs; run make packs")
	}
	return booksOnly(tb, dir, m)
}

var (
	booksOnce sync.Once
	booksDir  string
	booksTemp bool // booksDir was made for the run
)

func TestMain(m *testing.M) {
	code := m.Run()
	if booksTemp {
		os.RemoveAll(booksDir)
	}
	os.Exit(code)
}

// booksOnly leaves out homebrew made while trying the app, which would
// change the counts tests expect: if there is any, it returns a directory
// of links to the other packs.
func booksOnly(tb testing.TB, dir string, packs []string) string {
	booksOnce.Do(func() {
		booksDir = dir
		var keep []string
		for _, p := range packs {
			r, err := pack.Open(p)
			if err != nil {
				continue
			}
			man, err := r.Manifest()
			if err == nil && !man.Homebrew() {
				keep = append(keep, p)
			}
		}
		if len(keep) == len(packs) {
			return
		}
		tmp, err := os.MkdirTemp("", "tntui-books-*")
		if err != nil {
			return
		}
		for _, p := range keep {
			if os.Symlink(p, filepath.Join(tmp, filepath.Base(p))) != nil {
				return
			}
		}
		booksDir, booksTemp = tmp, true
	})
	return booksDir
}

func loadEnv(tb testing.TB) *Env {
	tb.Helper()
	c, err := catalog.Load(packsDir(tb))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { c.Close() })
	return NewEnv(c)
}

func newApp(tb testing.TB, w, h int) (*tui.App, *Monsters) {
	env := loadEnv(tb)
	a := tui.New(Registry(env))
	a.Show("monsters") // tests start where they did before home (T84)
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a, a.Context().(*Monsters)
}

func newSpells(tb testing.TB) (*tui.App, *Spells) {
	a, _ := newApp(tb, 120, 30)
	typeKeys(a, ":sp", "enter")
	return a, a.Context().(*Spells)
}

// typeKeys sends named keys as themselves and other strings rune by rune,
// running returned commands (focus changes, followed links) and the
// commands those return, like the program would.
func typeKeys(a *tui.App, keys ...string) {
	var send func(m tea.Msg, depth int)
	send = func(m tea.Msg, depth int) {
		_, cmd := a.Update(m)
		if cmd == nil || depth > 8 {
			return
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					if m := c(); m != nil {
						send(m, depth+1)
					}
				}
			}
			return
		}
		if _, isQuit := msg.(tea.QuitMsg); msg != nil && !isQuit {
			send(msg, depth+1)
		}
	}
	for _, k := range keys {
		switch k {
		case "enter":
			send(tea.KeyPressMsg{Code: tea.KeyEnter}, 0)
		case "esc":
			send(tea.KeyPressMsg{Code: tea.KeyEscape}, 0)
		case "left":
			send(tea.KeyPressMsg{Code: tea.KeyLeft}, 0)
		case "right":
			send(tea.KeyPressMsg{Code: tea.KeyRight}, 0)
		case "tab":
			send(tea.KeyPressMsg{Code: tea.KeyTab}, 0)
		case "backspace":
			send(tea.KeyPressMsg{Code: tea.KeyBackspace}, 0)
		default:
			for _, r := range k {
				send(tea.KeyPressMsg{Code: r, Text: string(r)}, 0)
			}
		}
	}
}

func screen(a *tui.App) string { return ansi.Strip(a.Render()) }

func TestMonstersLookup(t *testing.T) {
	a, m := newApp(t, 100, 30)
	typeKeys(a, "/gob", "enter")
	r, ok := m.b.List.Selected()
	if !ok || m.env.Catalog.Entity(r.Entity).Row.Name != "Goblin" {
		t.Fatalf("selected %+v", r)
	}
	// The 2014 goblin links to its 2024 update (T57).
	s := screen(a)
	for _, want := range []string{"Monsters /gob", "Goblin · Monster Manual (2014), p. 166", "Newer version: [Goblin Warrior] MM'25", "Scimitar."} {
		if !strings.Contains(s, want) {
			t.Errorf("screen lacks %q:\n%s", want, s)
		}
	}
	// "q" typed into the filter is text, not quit.
	typeKeys(a, "/", "q")
	if f, _ := m.b.List.Filter(); f != "gobq" {
		t.Errorf("filter = %q", f)
	}
}

func TestMonstersFacetFilter(t *testing.T) {
	a, m := newApp(t, 100, 30)
	typeKeys(a, "/cr:>5 type:dragon", "enter")
	if m.b.List.Len() < 50 {
		t.Fatalf("only %d dragons above CR 5", m.b.List.Len())
	}
	cat := m.env.Catalog
	res, _ := m.search("cr:>5 type:dragon")
	for _, r := range res {
		row := cat.Entity(r.Entity).Row
		cr, _ := model.CRNumber(row.Facet("cr")[0])
		if cr <= 5 || !contains(row.Facet("type"), "dragon") {
			t.Errorf("%s (cr %v, type %v) passed the filter", row.Name, row.Facet("cr"), row.Facet("type"))
		}
	}
	if s := screen(a); !strings.Contains(s, "CR >5  Type dragon  Env any") {
		t.Errorf("filters pane:\n%s", s)
	}
	typeKeys(a, "/", "zz:1")
	if s := screen(a); !strings.Contains(s, "zz") {
		t.Errorf("unknown facet not shown:\n%s", s)
	}
}

func TestMonstersDetailScrollAndFocus(t *testing.T) {
	a, m := newApp(t, 100, 30)
	typeKeys(a, "/lich", "enter", "3") // focus the detail pane
	if a.Focused() != "detail" {
		t.Fatalf("focus %q", a.Focused())
	}
	before := screen(a)
	typeKeys(a, "jjjj")
	if screen(a) == before {
		t.Error("j in the detail pane did not scroll")
	}
	typeKeys(a, "/") // "/" from the detail pane focuses the list filter
	if a.Focused() != "list" || !m.b.List.Filtering() {
		t.Errorf("focus %q filtering %v", a.Focused(), m.b.List.Filtering())
	}
	typeKeys(a, "esc")
	// Following a link opens the entity.
	_, cmd, _ := m.Focus(model.Ref{Kind: model.KindMonster, Name: "Adult Red Dragon", Source: "XMM"})
	if cmd != nil {
		a.Update(cmd())
	}
	if s := screen(a); !strings.Contains(s, "Adult Red Dragon · Monster Manual (2025)") {
		t.Errorf("Focus did not show the dragon:\n%s", s)
	}
}

func TestMonstersFits(t *testing.T) {
	a, _ := newApp(t, 80, 24)
	for _, sz := range [][2]int{{80, 24}, {60, 20}, {40, 12}, {200, 60}} {
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		for i, l := range strings.Split(a.Render(), "\n") {
			if w := ansi.StringWidth(l); w > sz[0] {
				t.Errorf("%v: line %d is %d wide", sz, i, w)
			}
		}
	}
}

// BenchmarkAppKey: one j through the whole app (shell + list + uncached
// stat block) at 80×24, the keystroke → frame cost.
func BenchmarkAppKey(b *testing.B) {
	a, m := newApp(b, 80, 24)
	a.Render()
	j := tea.KeyPressMsg{Code: 'j', Text: "j"}
	last, _ := m.b.List.Selected()
	for b.Loop() {
		a.Update(j) // at the end of the list j stays put and the frame is cached
		if r, _ := m.b.List.Selected(); r.Group == last.Group {
			typeKeys(a, "gg")
		}
		last, _ = m.b.List.Selected()
		a.Render()
	}
}

// BenchmarkAppTypeFilter: typing into the filter through the whole app.
func BenchmarkAppTypeFilter(b *testing.B) {
	a, m := newApp(b, 80, 24)
	typeKeys(a, "/")
	word := "goblin"
	i := 0
	for b.Loop() {
		if i == len(word) {
			m.b.List.SetFilter("")
			i = 0
		}
		a.Update(tea.KeyPressMsg{Code: rune(word[i]), Text: word[i : i+1]})
		i++
		a.Render()
	}
}

// BenchmarkStartup: loading the catalog, building the index and drawing
// the first frame (the in-process part of launch).
func BenchmarkStartup(b *testing.B) {
	dir := packsDir(b)
	for b.Loop() {
		c, err := catalog.Load(dir)
		if err != nil {
			b.Fatal(err)
		}
		a := tui.New(Registry(NewEnv(c)))
		a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		a.Render()
		c.Close()
	}
}
