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

var ruleKinds = []model.Kind{model.KindVariantRule, model.KindAction, model.KindSense, model.KindSkill}

// ruleKindNames label the kinds in the list and on cards.
var ruleKindNames = map[model.Kind]string{model.KindVariantRule: "rule", model.KindAction: "action",
	model.KindSense: "sense", model.KindSkill: "skill"}

// Rules is the rules reference context: variant rules, actions, senses and
// skills in one list with a kind column, and the selected entry's card.
type Rules struct {
	env *Env
	b   *tui.Browser
}

// NewRules returns the rules context.
func NewRules(env *Env) *Rules {
	r := &Rules{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 12},
			{Title: "Kind", Width: 6, Hide: 30},
			{Title: "Source", Width: 6},
		},
		Cells: r.cells,
		Query: r.search,
	}
	r.b = newBrowser(env, list, r.render)
	r.b.Lore = nil // no rule kind has lore
	return r
}

func (r *Rules) Name() string        { return "rules" }
func (r *Rules) Aliases() []string   { return []string{"ru"} }
func (r *Rules) Keys() []key.Binding { return r.b.Keys() }

func (r *Rules) Layout() tui.Node {
	listTitle := "Rules"
	if s, _ := r.b.List.Filter(); s != "" {
		listTitle += " /" + s
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Pane{ID: "list", Title: listTitle}},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: r.b.DetailTitle(), Short: r.b.DetailShortTitle()}},
	)
}

func (r *Rules) CapturesInput() bool     { return r.b.CapturesInput() }
func (r *Rules) Overlay(w, h int) string { return r.b.Overlay(w, h) }

func (r *Rules) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return r, r.b.Update(k, focus, "list", "detail")
	}
	return r, nil
}

func (r *Rules) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !r.b.Focus(ref) {
		return r, nil, false
	}
	return r, tui.FocusPane("detail"), true
}

func (r *Rules) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return r.b.ListView(w, h, focused)
	case "detail":
		return r.b.DetailView(w, h)
	}
	return ""
}

func (r *Rules) search(text string) ([]search.Result, string) {
	q, _ := search.Parse(text)
	q.Kinds, q.NotKinds = narrowKinds(q, ruleKinds), false
	return r.env.Index.Search(q), ""
}

// narrowKinds keeps the kinds of a kind: filter that are among a context's
// own (k:action in rules), and otherwise returns all of them, so a context
// never lists other kinds. A negated filter (-k:skill) removes kinds.
func narrowKinds(q search.Query, own []model.Kind) []model.Kind {
	in := func(k model.Kind, ks []model.Kind) bool {
		for _, x := range ks {
			if x == k {
				return true
			}
		}
		return false
	}
	var out []model.Kind
	for _, k := range own {
		switch {
		case len(q.Kinds) == 0:
			out = append(out, k)
		case q.NotKinds && !in(k, q.Kinds):
			out = append(out, k)
		case !q.NotKinds && in(k, q.Kinds):
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return own
	}
	return out
}

func (r *Rules) cells(res search.Result) []string {
	row := &r.env.Catalog.Entity(res.Entity).Row
	return []string{row.Name, ruleKindNames[row.Kind], r.env.Catalog.SourceBadge(row.Source)}
}

func (r *Rules) render(id catalog.EntityID, w int) render.Doc {
	var ru body.Rule
	if err := r.env.Catalog.Body(id, &ru); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	kind := map[model.Kind]string{model.KindVariantRule: "Rule", model.KindAction: "Action",
		model.KindSense: "Sense", model.KindSkill: "Skill"}[r.env.Catalog.Entity(id).Row.Kind]
	return r.env.Renderer.RuleCard(&ru, kind, w)
}
