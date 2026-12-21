package contexts

import (
	"sort"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Screen is the DM screen (T53): the agreed quick-reference sections in a
// numbered index on the left, the section on the right. /7 jumps to
// section 7; any other filter searches the sections.
type Screen struct {
	env *Env
	b   *tui.Browser
}

// NewScreen returns the DM screen context.
func NewScreen(env *Env) *Screen {
	s := &Screen{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "#", Width: 2},
			{Title: "Section", Min: 14},
			{Title: "Group", Width: 22, Hide: 40},
			{Title: "Source", Width: 7, Hide: 30},
		},
		Cells: s.cells,
		Query: s.search,
	}
	s.b = newBrowser(env, list, s.render)
	s.b.Lore = nil // sections have no lore
	return s
}

func (s *Screen) Name() string        { return "screen" }
func (s *Screen) Aliases() []string   { return []string{"dm"} }
func (s *Screen) Keys() []key.Binding { return s.b.Keys() }

func (s *Screen) Layout() tui.Node {
	listTitle := "DM Screen"
	if f, _ := s.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 1, Min: 27}, Node: tui.Pane{ID: "list", Title: listTitle}},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: s.b.DetailTitle(), Short: s.b.DetailShortTitle()}},
	)
}

func (s *Screen) CapturesInput() bool     { return s.b.CapturesInput() }
func (s *Screen) Overlay(w, h int) string { return s.b.Overlay(w, h) }
func (s *Screen) Snapshot() tui.Snapshot  { return s.b.Snapshot() }
func (s *Screen) Restore(sn tui.Snapshot) { s.b.Restore(sn) }
func (s *Screen) SetFilter(f string)      { s.b.SetFilter(f) }
func (s *Screen) Refresh()                { s.b.Refresh() }
func (s *Screen) TakeJump() bool          { return s.b.TakeJump() }

func (s *Screen) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return s, s.b.Update(k, focus, "list", "detail")
	}
	return s, nil
}

func (s *Screen) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !s.b.Focus(ref) {
		return s, nil, false
	}
	return s, tui.FocusPane("detail"), true
}

func (s *Screen) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return s.b.ListView(w, h, focused)
	case "detail":
		return s.b.DetailView(w, h)
	}
	return ""
}

// order is a section's number on the screen.
func (s *Screen) order(id catalog.EntityID) int {
	for _, f := range s.env.Catalog.Entity(id).Row.Facets {
		if f.Key == "order" && len(f.Values) > 0 {
			n, _ := strconv.Atoi(f.Values[0])
			return n
		}
	}
	return 0
}

// search lists the sections in screen order; a bare number keeps only
// that section.
func (s *Screen) search(text string) ([]search.Result, string) {
	text = strings.TrimSpace(text)
	n, numErr := strconv.Atoi(text)
	q := search.Query{}
	if numErr != nil {
		q, _ = search.Parse(text)
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindReference}, false
	rs := s.env.Index.Search(q)
	sort.SliceStable(rs, func(i, j int) bool { return s.order(rs[i].Entity) < s.order(rs[j].Entity) })
	if numErr == nil {
		for _, r := range rs {
			if s.order(r.Entity) == n {
				return []search.Result{r}, ""
			}
		}
		return nil, "no section " + text
	}
	return rs, ""
}

func (s *Screen) cells(r search.Result) []string {
	row := &s.env.Catalog.Entity(r.Entity).Row
	group := ""
	for _, f := range row.Facets {
		if f.Key == "group" && len(f.Values) > 0 && f.Values[0] != "" {
			group = strings.ToUpper(f.Values[0][:1]) + f.Values[0][1:] // stored lowercase
		}
	}
	return []string{strconv.Itoa(s.order(r.Entity)), row.Name, group, s.env.Catalog.SourceBadge(row.Source)}
}

func (s *Screen) render(id catalog.EntityID, w int) render.Doc {
	var ref body.Reference
	if err := s.env.Catalog.Body(id, &ref); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return s.env.Renderer.ReferenceCard(&ref, s.env.Catalog.SourceBadge, w)
}
