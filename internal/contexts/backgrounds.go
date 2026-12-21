package contexts

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/textutil"
	"tntui/internal/tui"
)

// Backgrounds is the background lookup context (T48): a list, the active
// filters and the selected background's card.
type Backgrounds struct {
	env      *Env
	b        *tui.Browser
	query    search.Query
	queryErr string
}

// NewBackgrounds returns the backgrounds context.
func NewBackgrounds(env *Env) *Backgrounds {
	g := &Backgrounds{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 12},
			{Title: "Skills", Min: 10, Hide: 40},
			{Title: "Feat", Width: 14, Hide: 52}, // 2024 backgrounds' origin feat
			{Title: "Source", Width: 6},
		},
		Cells: g.cells,
		Query: g.search,
	}
	g.b = newBrowser(env, list, g.render)
	return g
}

func (g *Backgrounds) Name() string        { return "backgrounds" }
func (g *Backgrounds) Aliases() []string   { return []string{"bg"} }
func (g *Backgrounds) Keys() []key.Binding { return g.b.Keys() }

func (g *Backgrounds) Layout() tui.Node {
	listTitle := "Backgrounds"
	if f, _ := g.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: g.b.DetailTitle(), Short: g.b.DetailShortTitle()}},
	)
}

func (g *Backgrounds) CapturesInput() bool     { return g.b.CapturesInput() }
func (g *Backgrounds) Overlay(w, h int) string { return g.b.Overlay(w, h) }

func (g *Backgrounds) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return g, g.b.Update(k, focus, "list", "detail")
	}
	return g, nil
}

func (g *Backgrounds) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !g.b.Focus(ref) {
		return g, nil, false
	}
	return g, tui.FocusPane("detail"), true
}

func (g *Backgrounds) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return g.b.ListView(w, h, focused)
	case "filters":
		return filtersView(g.query, g.queryErr, []string{"skill", "feat", "ability"}, g.env.tagsOf(model.KindBackground), w)
	case "detail":
		return g.b.DetailView(w, h)
	}
	return ""
}

func (g *Backgrounds) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	g.queryErr = ""
	if err != nil {
		g.queryErr = err.Error()
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindBackground}, false
	g.query = q
	return g.env.Index.Search(q), ""
}

func (g *Backgrounds) cells(r search.Result) []string {
	row := &g.env.Catalog.Entity(r.Entity).Row
	title := func(vs []string) string {
		out := make([]string, len(vs))
		for i, v := range vs {
			out[i] = textutil.TitleCase(v)
		}
		return strings.Join(out, ", ")
	}
	feat := "—"
	if v := row.Facet("feat"); len(v) > 0 {
		feat = title(v)
	}
	return []string{row.Name, title(row.Facet("skill")), feat, g.env.Catalog.SourceBadge(row.Source)}
}

func (g *Backgrounds) render(id catalog.EntityID, w int) render.Doc {
	var bg body.Background
	if err := g.env.Catalog.Body(id, &bg); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return g.env.Renderer.BackgroundCard(&bg, w)
}
