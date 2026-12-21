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

// Options is the optional feature lookup context (T49): invocations,
// maneuvers, metamagic and the like.
type Options struct {
	env      *Env
	b        *tui.Browser
	query    search.Query
	queryErr string
}

// NewOptions returns the optional features context.
func NewOptions(env *Env) *Options {
	o := &Options{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 12},
			{Title: "Type", Width: 12, Hide: 44},
			{Title: "Prerequisite", Min: 10, Hide: 56},
			{Title: "Source", Width: 6},
		},
		Cells: o.cells,
		Query: o.search,
	}
	o.b = newBrowser(env, list, o.render)
	return o
}

func (o *Options) Name() string        { return "options" }
func (o *Options) Aliases() []string   { return []string{"opt"} }
func (o *Options) Keys() []key.Binding { return o.b.Keys() }

func (o *Options) Layout() tui.Node {
	listTitle := "Options"
	if f, _ := o.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: o.b.DetailTitle(), Short: o.b.DetailShortTitle()}},
	)
}

func (o *Options) CapturesInput() bool     { return o.b.CapturesInput() }
func (o *Options) Overlay(w, h int) string { return o.b.Overlay(w, h) }

func (o *Options) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return o, o.b.Update(k, focus, "list", "detail")
	}
	return o, nil
}

func (o *Options) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !o.b.Focus(ref) {
		return o, nil, false
	}
	return o, tui.FocusPane("detail"), true
}

func (o *Options) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return o.b.ListView(w, h, focused)
	case "filters":
		return filtersView(o.query, o.queryErr, []string{"type", "class", "level"}, o.env.tagsOf(model.KindOptionalFeature), w)
	case "detail":
		return o.b.DetailView(w, h)
	}
	return ""
}

func (o *Options) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	o.queryErr = ""
	if err != nil {
		o.queryErr = err.Error()
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindOptionalFeature}, false
	o.query = q
	return o.env.Index.Search(q), ""
}

// optTypeShort shortens type names for the list column.
var optTypeShort = map[string]string{"elemental discipline": "discipline", "fighting style": "fight style"}

func (o *Options) cells(r search.Result) []string {
	row := &o.env.Catalog.Entity(r.Entity).Row
	var types []string
	for _, t := range row.Facet("type") {
		if s, ok := optTypeShort[t]; ok {
			t = s
		}
		types = append(types, textutil.TitleCase(t))
	}
	pre := "—"
	if v := row.Facet("prereq"); len(v) > 0 {
		pre = v[0]
	}
	return []string{row.Name, strings.Join(types, ", "), pre, o.env.Catalog.SourceBadge(row.Source)}
}

func (o *Options) render(id catalog.EntityID, w int) render.Doc {
	var of body.OptionalFeature
	if err := o.env.Catalog.Body(id, &of); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return o.env.Renderer.OptionalFeatureCard(&of, w)
}

// SetFilter implements tui.Filterer, for the classes context's jump (T50).
func (o *Options) SetFilter(s string) { o.b.SetFilter(s) }
