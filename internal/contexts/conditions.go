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

var conditionKinds = []model.Kind{model.KindCondition, model.KindDisease, model.KindStatus}

// Conditions is the conditions, diseases and statuses context: a short list
// with a kind column and the selected entry's card.
type Conditions struct {
	env *Env
	b   *tui.Browser
}

// NewConditions returns the conditions context.
func NewConditions(env *Env) *Conditions {
	c := &Conditions{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 12},
			{Title: "Kind", Width: 9, Hide: 30},
			{Title: "Source", Width: 6},
		},
		Cells: c.cells,
		Query: c.search,
	}
	c.b = newBrowser(env, list, c.render)
	return c
}

func (c *Conditions) Name() string        { return "conditions" }
func (c *Conditions) Aliases() []string   { return []string{"co"} }
func (c *Conditions) Keys() []key.Binding { return c.b.Keys() }

func (c *Conditions) Layout() tui.Node {
	listTitle := "Conditions"
	if s, _ := c.b.List.Filter(); s != "" {
		listTitle += " /" + s
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Pane{ID: "list", Title: listTitle}},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: c.b.DetailTitle(), Short: c.b.DetailShortTitle()}},
	)
}

func (c *Conditions) CapturesInput() bool     { return c.b.CapturesInput() }
func (c *Conditions) Overlay(w, h int) string { return c.b.Overlay(w, h) }

func (c *Conditions) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return c, c.b.Update(k, focus, "list", "detail")
	}
	return c, nil
}

func (c *Conditions) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !c.b.Focus(ref) {
		return c, nil, false
	}
	return c, tui.FocusPane("detail"), true
}

func (c *Conditions) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return c.b.ListView(w, h, focused)
	case "detail":
		return c.b.DetailView(w, h)
	}
	return ""
}

func (c *Conditions) search(text string) ([]search.Result, string) {
	q, _ := search.Parse(text)
	q.Kinds, q.NotKinds = narrowKinds(q, conditionKinds), false
	return c.env.Index.Search(q), ""
}

func (c *Conditions) cells(r search.Result) []string {
	row := &c.env.Catalog.Entity(r.Entity).Row
	return []string{row.Name, row.Kind.String(), c.env.Catalog.SourceBadge(row.Source)}
}

func (c *Conditions) render(id catalog.EntityID, w int) render.Doc {
	var cd body.Condition
	if err := c.env.Catalog.Body(id, &cd); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	kind := map[model.Kind]string{model.KindCondition: "Condition", model.KindDisease: "Disease",
		model.KindStatus: "Status"}[c.env.Catalog.Entity(id).Row.Kind]
	return c.env.Renderer.ConditionCard(&cd, kind, w)
}
