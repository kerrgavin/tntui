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
	"tntui/internal/tui"
)

// Species is the species (race) lookup context (T47): a list, the active
// filters and the selected species' card.
type Species struct {
	env      *Env
	b        *tui.Browser
	query    search.Query
	queryErr string
}

// NewSpecies returns the species context.
func NewSpecies(env *Env) *Species {
	s := &Species{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 12},
			{Title: "Size", Width: 6, Hide: 44},
			{Title: "Speed", Width: 5, Hide: 50},
			{Title: "ASI", Width: 11, Hide: 38},
			{Title: "Source", Width: 6},
		},
		Cells: s.cells,
		Query: s.search,
	}
	s.b = newBrowser(env, list, s.render)
	return s
}

func (s *Species) Name() string { return "species" }

// Aliases: "sp" is spells', so species take the 2014 name and a short form.
func (s *Species) Aliases() []string   { return []string{"race", "spc"} }
func (s *Species) Keys() []key.Binding { return s.b.Keys() }

func (s *Species) Layout() tui.Node {
	listTitle := "Species"
	if f, _ := s.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: s.b.DetailTitle(), Short: s.b.DetailShortTitle()}},
	)
}

func (s *Species) CapturesInput() bool     { return s.b.CapturesInput() }
func (s *Species) Overlay(w, h int) string { return s.b.Overlay(w, h) }

func (s *Species) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return s, s.b.Update(k, focus, "list", "detail")
	}
	return s, nil
}

func (s *Species) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !s.b.Focus(ref) {
		return s, nil, false
	}
	return s, tui.FocusPane("detail"), true
}

func (s *Species) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return s.b.ListView(w, h, focused)
	case "filters":
		return filtersView(s.query, s.queryErr, []string{"size", "type", "ability"}, s.env.tagsOf(model.KindSpecies), w)
	case "detail":
		return s.b.DetailView(w, h)
	}
	return ""
}

func (s *Species) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	s.queryErr = ""
	if err != nil {
		s.queryErr = err.Error()
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindSpecies}, false
	s.query = q
	return s.env.Index.Search(q), ""
}

var sizeShort = map[string]string{"tiny": "T", "small": "S", "medium": "M", "large": "L", "huge": "H",
	"gargantuan": "G", "varies": "V"}

func (s *Species) cells(r search.Result) []string {
	row := &s.env.Catalog.Entity(r.Entity).Row
	var sizes []string
	for _, v := range row.Facet("size") {
		sizes = append(sizes, firstNonEmpty(sizeShort[v], v))
	}
	speed := "—"
	if v := row.Facet("speed"); len(v) > 0 {
		speed = v[0]
	}
	// 2014 species give ability scores; 2024 ones leave them to the
	// background.
	asi := "—"
	if v := row.Facet("ability"); len(v) > 0 {
		abs := make([]string, len(v))
		for i, a := range v {
			abs[i] = strings.ToUpper(a[:1]) + a[1:]
		}
		asi = strings.Join(abs, "/")
	}
	return []string{row.Name, strings.Join(sizes, "/"), speed, asi, s.env.Catalog.SourceBadge(row.Source)}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func (s *Species) render(id catalog.EntityID, w int) render.Doc {
	var sp body.Species
	if err := s.env.Catalog.Body(id, &sp); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	return s.env.Renderer.SpeciesCard(&sp, w)
}
