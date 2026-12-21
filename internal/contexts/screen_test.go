package contexts

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/tui"
)

func newScreen(tb testing.TB, w, h int) (*tui.App, *Screen) {
	a, _ := newApp(tb, w, h)
	typeKeys(a, ":screen", "enter")
	return a, a.Context().(*Screen)
}

// T53 acceptance: all 15 agreed sections, in order, and each renders at
// 80 columns (and at the detail width of an 80-column terminal) with no
// line wider than the pane, so no table is cut off. Every table caption
// shows.
func TestScreenSectionsFit(t *testing.T) {
	_, s := newScreen(t, 140, 40)
	rs, _ := s.search("")
	want := []string{"Actions in Combat", "Cover", "Improvising Damage", "Mobs and Areas", "Creature Size", "Chases",
		"Typical DCs", "Travel", "Light and Vision", "Objects", "Encounter XP Budget", "Magic Item Values",
		"Tracking", "Madness", "Poisons"}
	if len(rs) != len(want) {
		t.Fatalf("%d sections, want %d", len(rs), len(want))
	}
	tables := 0
	for i, r := range rs {
		id := r.Entity
		if got := s.env.Catalog.Entity(id).Row.Name; got != want[i] {
			t.Errorf("section %d is %q, want %q", i+1, got, want[i])
		}
		var ref body.Reference
		if err := s.env.Catalog.Body(id, &ref); err != nil {
			t.Fatal(err)
		}
		var captions []string
		for _, p := range ref.Parts {
			entries.Walk(p.Entries, func(n entries.Node) bool {
				if tb, ok := n.(entries.Table); ok && tb.Caption != "" {
					captions = append(captions, tb.Caption)
				}
				return true
			})
		}
		tables += len(captions)
		for _, w := range []int{80, 54} {
			doc := s.render(id, w)
			for j, l := range doc.Lines {
				if lw := ansi.StringWidth(l); lw > w {
					t.Errorf("%s at %d: line %d is %d wide: %q", want[i], w, j, lw, ansi.Strip(l))
				}
			}
			text := ansi.Strip(strings.Join(doc.Lines, "\n"))
			for _, c := range captions {
				if !strings.Contains(text, c) {
					t.Errorf("%s at %d lacks table %q", want[i], w, c)
				}
			}
		}
	}
	if tables < 20 {
		t.Errorf("only %d captioned tables found", tables)
	}
}

// Dense tables come first, and grouped headers (colLabelRows) label the
// columns.
func TestScreenTablesFirst(t *testing.T) {
	a, _ := newScreen(t, 140, 40)
	typeKeys(a, "/11", "enter")
	scr := screen(a)
	screenHas(t, scr, "Encounter XP Budget · Dungeon Master's Guide (2024)", "XP Budget per Character",
		"Party's Level", "Moderate")
	if strings.Index(scr, "XP Budget per Character") > strings.Index(scr, "Use the following guidelines") &&
		strings.Contains(scr, "Use the following guidelines") {
		t.Error("prose before the table")
	}
	// {@area …|x} shows its text alone.
	b, _ := newScreen(t, 140, 60)
	typeKeys(b, "/7", "enter")
	screenHas(t, screen(b), `(see "Calculated DCs" below)`)
}

// /N jumps to section N; a bad number says so; links are followable and
// esc comes back.
func TestScreenNavigation(t *testing.T) {
	a, s := newScreen(t, 140, 40)
	screenHas(t, screen(a), "Actions in Combat · Player's Handbook (2024)")
	typeKeys(a, "/14", "enter")
	screenHas(t, screen(a), "Madness · Dungeon Master's Guide (2014)", "Short-Term Madness")
	if rs, msg := s.search("99"); len(rs) != 0 || msg != "no section 99" {
		t.Errorf("/99: %d results, %q", len(rs), msg)
	}
	if rs, _ := s.search("chase"); len(rs) != 1 || s.env.Catalog.Entity(rs[0].Entity).Row.Name != "Chases" {
		t.Errorf("/chase: %v", rs)
	}

	b, s2 := newScreen(t, 140, 40)
	b.Update(tui.FocusPaneMsg("detail"))
	selectLink(t, b, &s2.b.Detail.Pager, model.Ref{Kind: model.KindAction, Name: "Dash", Source: "XPHB"})
	typeKeys(b, "enter")
	screenHas(t, screen(b), "Dash · Player's Handbook (2024)")
	typeKeys(b, "esc")
	screenHas(t, screen(b), "Actions in Combat · Player's Handbook (2024)")
}

// T53 acceptance: :screen opens (switch, list fill, first section
// rendered and drawn) in under 10 ms. It's the best of three fresh apps,
// so a busy machine (the other packages' tests run alongside) doesn't fail
// it.
func TestScreenOpenTime(t *testing.T) {
	d := time.Hour
	for range 3 {
		a, _ := newApp(t, 120, 40)
		a.Render()
		start := time.Now()
		typeKeys(a, ":screen", "enter")
		a.Render()
		d = min(d, time.Since(start))
	}
	t.Logf(":screen opened in %s", d)
	if d > 10*time.Millisecond {
		t.Errorf(":screen took %s", d)
	}
}

// Sections follow the edition toggle: 2024 only drops the 2014 group,
// 2014 only keeps just it.
func TestScreenEditions(t *testing.T) {
	a, s := newScreen(t, 120, 30)
	for _, want := range []int{12, 3, 15} { // 2024 only, 2014 only, both
		typeKeys(a, "e")
		if n := s.b.List.Len(); n != want {
			t.Errorf("after e: %d sections, want %d", n, want)
		}
	}
}
