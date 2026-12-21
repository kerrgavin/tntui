package tui

import (
	"os"
	"path/filepath"
	"testing"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/testutil"
)

// listDetail is a bare list + stat block context over the real catalog,
// to measure keystroke → frame latency of the components.
type listDetail struct {
	list   *List
	detail *Detail
}

func newListDetail(tb testing.TB) *listDetail {
	dir := filepath.Join(testutil.RepoRoot(tb), "packs")
	if d := os.Getenv("TNTUI_PACKS"); d != "" {
		dir = d
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.pack")); len(m) == 0 {
		tb.Skip("no built packs; run make packs")
	}
	cat, err := catalog.Load(dir)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { cat.Close() })
	ix := search.New(cat)
	r := render.NewRenderer()
	c := &listDetail{
		list: &List{
			Columns: []Column{{Title: "Name"}, {Title: "CR", Width: 4, Right: true}, {Title: "Source", Width: 6}},
			Cells: func(res search.Result) []string {
				row := cat.Entity(res.Entity).Row
				cr := row.Facet("cr")
				if len(cr) == 0 {
					cr = []string{"—"}
				}
				return []string{row.Name, cr[0], row.Source}
			},
			Query: func(text string) ([]search.Result, string) {
				q, err := search.Parse(text)
				if err != nil {
					return nil, err.Error()
				}
				q.Kinds = []model.Kind{model.KindMonster}
				return ix.Search(q), ""
			},
		},
		detail: &Detail{Render: func(id catalog.EntityID, w int) render.Doc {
			var m body.Monster
			if err := cat.Body(id, &m); err != nil {
				return render.Doc{}
			}
			return r.StatBlock(&m, render.StatBlockOptions{Edition: cat.Entity(id).Row.Edition}, w)
		}},
	}
	c.list.Refresh()
	return c
}

// frame draws both panes at 80×24 proportions, as the app would after a key.
func (c *listDetail) frame() {
	if r, ok := c.list.Selected(); ok {
		c.detail.Show(r.Entity)
	}
	_ = c.list.View(30, 20, true)
	_ = c.detail.View(46, 20)
}

// BenchmarkKeyMoveSelection: j through the full monster list, each step
// rendering a new stat block (the uncached worst case).
func BenchmarkKeyMoveSelection(b *testing.B) {
	c := newListDetail(b)
	c.frame()
	j := press("j")
	for b.Loop() {
		if !c.list.Update(j) || c.list.cursor == c.list.Len()-1 {
			c.list.cursor = 0
		}
		c.frame()
	}
}

// BenchmarkKeyFilterTyping: typing a character into the filter re-queries
// the whole monster catalog.
func BenchmarkKeyFilterTyping(b *testing.B) {
	c := newListDetail(b)
	c.list.Update(press("/"))
	c.frame()
	word := []string{"g", "o", "b", "l", "i", "n"}
	i := 0
	for b.Loop() {
		if i == len(word) {
			c.list.SetFilter("")
			i = 0
		}
		c.list.Update(press(word[i]))
		i++
		c.frame()
	}
}

// BenchmarkKeyFilterFacet: a facet filter over every monster.
func BenchmarkKeyFilterFacet(b *testing.B) {
	c := newListDetail(b)
	for b.Loop() {
		c.list.SetFilter("cr:>5 type:dragon")
		c.frame()
	}
}

// BenchmarkKeyScrollDetail: scrolling a cached stat block.
func BenchmarkKeyScrollDetail(b *testing.B) {
	c := newListDetail(b)
	c.list.SetFilter("lich")
	c.frame()
	j := press("j")
	for b.Loop() {
		c.detail.Update(j)
		c.frame()
	}
}
