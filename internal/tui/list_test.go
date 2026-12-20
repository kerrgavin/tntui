package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/catalog"
	"tntui/internal/render"
	"tntui/internal/search"
)

// fakeList lists n results named "item 0".."item n-1"; the filter keeps
// names containing the text. formatted counts Cells calls.
func fakeList(n int, formatted *int) *List {
	l := &List{
		Columns: []Column{{Title: "Name"}, {Title: "N", Width: 4, Right: true}, {Title: "Wide", Width: 10, Hide: 60}},
		Cells: func(r search.Result) []string {
			*formatted++
			return []string{fmt.Sprintf("item %d", r.Group), fmt.Sprint(r.Group), "extra"}
		},
	}
	l.Query = func(text string) ([]search.Result, string) {
		if text == "!" {
			return nil, "bad filter"
		}
		var out []search.Result
		for i := 0; i < n; i++ {
			if strings.Contains(fmt.Sprintf("item %d", i), text) {
				out = append(out, search.Result{Group: catalog.GroupID(i), Entity: catalog.EntityID(i)})
			}
		}
		return out, ""
	}
	l.Refresh()
	return l
}

func sendList(l *List, ks ...string) {
	typeKeys(func(m tea.Msg) {
		if k, ok := m.(tea.KeyPressMsg); ok {
			l.Update(k)
		}
	}, ks...)
}

func TestListVirtualised(t *testing.T) {
	formatted := 0
	l := fakeList(5000, &formatted)
	out := l.View(40, 10, true)
	if formatted > 10 {
		t.Errorf("formatted %d rows for a 10-row view", formatted)
	}
	if lines := strings.Split(out, "\n"); len(lines) != 10 {
		t.Errorf("%d lines", len(lines))
	}
	if strings.Contains(ansi.Strip(out), "Wide") {
		t.Error("column hidden below width 60 is shown")
	}
	if !strings.Contains(ansi.Strip(l.View(80, 10, true)), "Wide") {
		t.Error("wide column missing at width 80")
	}
}

func TestListMovement(t *testing.T) {
	n := 0
	l := fakeList(100, &n)
	l.View(40, 10, true) // 1 header + 9 rows
	sendList(l, "j", "j", "k")
	if l.cursor != 1 {
		t.Errorf("cursor = %d, want 1", l.cursor)
	}
	sendList(l, "G")
	if l.cursor != 99 || l.offset != 91 {
		t.Errorf("G: cursor %d offset %d", l.cursor, l.offset)
	}
	sendList(l, "g", "g")
	if l.cursor != 0 || l.offset != 0 {
		t.Errorf("gg: cursor %d offset %d", l.cursor, l.offset)
	}
	sendList(l, "g", "j") // a lone g does nothing
	if l.cursor != 1 {
		t.Errorf("g j: cursor %d", l.cursor)
	}
	l.Update(press("ctrl+d"))
	if l.cursor != 5 {
		t.Errorf("ctrl+d: cursor %d, want 5", l.cursor)
	}
	l.Update(press("ctrl+u"))
	l.Update(press("ctrl+u"))
	if l.cursor != 0 {
		t.Errorf("ctrl+u: cursor %d", l.cursor)
	}
}

func TestListFilter(t *testing.T) {
	n := 0
	l := fakeList(100, &n)
	sendList(l, "/", "99")
	if !l.Filtering() || l.Len() != 1 {
		t.Fatalf("filtering %v, %d results", l.Filtering(), l.Len())
	}
	if out := ansi.Strip(l.View(40, 10, true)); !strings.Contains(out, "/99█") || !strings.Contains(out, "item 99") {
		t.Errorf("view:\n%s", out)
	}
	sendList(l, "backspace", "enter")
	if l.Filtering() || l.Len() != 19 { // "9" matches item 9, 19, 29…, 90–99
		t.Errorf("after enter: filtering %v, %d results", l.Filtering(), l.Len())
	}
	sendList(l, "j") // the list has the keys again
	if l.cursor != 1 {
		t.Errorf("cursor %d", l.cursor)
	}
	sendList(l, "esc")
	if f, _ := l.Filter(); f != "" || l.Len() != 100 {
		t.Errorf("esc: filter %q, %d results", f, l.Len())
	}
	sendList(l, "/", "!")
	if out := ansi.Strip(l.View(40, 10, true)); !strings.Contains(out, "bad filter") {
		t.Errorf("message not shown:\n%s", out)
	}
	sendList(l, "esc")
	if l.Filtering() || l.Len() != 100 {
		t.Error("esc in the filter should clear and close it")
	}
}

func TestListKeepsSelectionOnRefresh(t *testing.T) {
	n := 0
	l := fakeList(100, &n)
	l.View(40, 10, true)
	sendList(l, "j", "j", "j")
	l.Refresh()
	if r, _ := l.Selected(); r.Group != 3 {
		t.Errorf("selected %d after refresh, want 3", r.Group)
	}
}

func TestDetail(t *testing.T) {
	renders := 0
	d := &Detail{Render: func(id catalog.EntityID, w int) render.Doc {
		renders++
		var lines []string
		for i := 0; i < 50; i++ {
			lines = append(lines, fmt.Sprintf("entity %d line %d", id, i))
		}
		return render.Doc{Lines: lines}
	}}
	if d.View(40, 10) != "" {
		t.Error("empty detail should draw nothing")
	}
	d.Show(1)
	d.Show(2) // passed over: never rendered
	out := d.View(40, 10)
	if renders != 1 || !strings.HasPrefix(out, "entity 2 line 0") {
		t.Errorf("renders %d, view %q", renders, out)
	}
	for _, k := range []string{"j", "j", "ctrl+d"} {
		d.Update(press(k))
	}
	if out := d.View(40, 10); !strings.HasPrefix(out, "entity 2 line 7") {
		t.Errorf("scrolled view starts %q", strings.SplitN(out, "\n", 2)[0])
	}
	d.Update(press("G"))
	if out := d.View(40, 10); !strings.HasSuffix(out, "line 49") {
		t.Error("G should show the last line")
	}
	d.View(40, 10)
	d.View(60, 10) // new width: one more render
	d.View(40, 10) // cached
	if renders != 2 {
		t.Errorf("renders = %d, want 2", renders)
	}
	d.Show(2) // same entity: keeps the scroll position
	if off, _, _ := d.ScrollInfo(40); off == 0 {
		t.Error("Show of the same entity reset the scroll")
	}
	for i := 0; i < docCacheSize+10; i++ {
		d.cache.put(docKey{catalog.EntityID(100 + i), 40, 0}, render.Doc{})
	}
	if d.cache.ll.Len() != docCacheSize {
		t.Errorf("cache holds %d", d.cache.ll.Len())
	}
}
