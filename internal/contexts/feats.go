package contexts

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Feats is the feat lookup context: a list, the active filters and the
// selected feat's card.
type Feats struct {
	env      *Env
	b        *tui.Browser
	query    search.Query
	queryErr string
}

// NewFeats returns the feats context.
func NewFeats(env *Env) *Feats {
	f := &Feats{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 12},
			{Title: "Category", Width: 9, Hide: 56}, // prerequisites matter more
			{Title: "Prerequisite", Min: 8, Hide: 38},
			{Title: "Source", Width: 6},
		},
		Cells: f.cells,
		Query: f.search,
	}
	f.b = newBrowser(env, list, f.render)
	return f
}

func (f *Feats) Name() string        { return "feats" }
func (f *Feats) Aliases() []string   { return []string{"ft"} }
func (f *Feats) Keys() []key.Binding { return f.b.Keys() }

func (f *Feats) Layout() tui.Node {
	listTitle := "Feats"
	if s, _ := f.b.List.Filter(); s != "" {
		listTitle += " /" + s
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: f.b.DetailTitle(), Short: f.b.DetailShortTitle()}},
	)
}

func (f *Feats) CapturesInput() bool     { return f.b.CapturesInput() }
func (f *Feats) Overlay(w, h int) string { return f.b.Overlay(w, h) }

func (f *Feats) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return f, f.b.Update(k, focus, "list", "detail")
	}
	return f, nil
}

func (f *Feats) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !f.b.Focus(ref) {
		return f, nil, false
	}
	return f, tui.FocusPane("detail"), true
}

func (f *Feats) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return f.b.ListView(w, h, focused)
	case "filters":
		return filtersView(f.query, f.queryErr, []string{"category", "level", "ability"}, f.env.tagsOf(model.KindFeat), w)
	case "detail":
		return f.b.DetailView(w, h)
	}
	return ""
}

func (f *Feats) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	f.queryErr = ""
	if err != nil {
		f.queryErr = err.Error()
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindFeat}, false
	f.query = q
	return f.env.Index.Search(q), ""
}

var shortCategories = map[string]string{"other": "", "fighting style": "fighting",
	"fighting style replacement (paladin)": "fighting", "fighting style replacement (ranger)": "fighting"}

func (f *Feats) cells(r search.Result) []string {
	row := &f.env.Catalog.Entity(r.Entity).Row
	first := func(key string) string {
		if v := row.Facet(key); len(v) > 0 {
			return v[0]
		}
		return ""
	}
	cat := first("category")
	if s, ok := shortCategories[cat]; ok {
		cat = s
	}
	pre := first("prereq")
	if pre == "none" {
		pre = "—"
	}
	return []string{row.Name, cat, pre, f.env.Catalog.SourceBadge(row.Source)}
}

func (f *Feats) render(id catalog.EntityID, w int) render.Doc {
	var ft body.Feat
	if err := f.env.Catalog.Body(id, &ft); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return f.env.Renderer.FeatCard(&ft, w)
}
