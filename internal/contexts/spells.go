package contexts

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Spells is the spell lookup context: a list, the classes that get the
// selected spell, and its card (PLAN §5).
type Spells struct {
	env      *Env
	b        *tui.Browser
	queryErr string

	// The classes pane needs the body of the shown spell; keep the last one.
	bodyID catalog.EntityID
	body   *body.Spell

	rollBox
}

// NewSpells returns the spells context.
func NewSpells(env *Env) *Spells {
	s := &Spells{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 10},
			{Title: "Lvl", Width: 3, Right: true},
			{Title: "School", Width: 6, Hide: 40},
			{Title: "", Width: 2, Hide: 36}, // R(itual) C(oncentration)
			{Title: "Source", Width: 6},
		},
		Cells: s.cells,
		Query: s.search,
	}
	s.b = newBrowser(env, list, s.render)
	return s
}

func (s *Spells) Name() string        { return "spells" }
func (s *Spells) Aliases() []string   { return []string{"sp"} }
func (s *Spells) Keys() []key.Binding { return append(s.b.Keys(), spellRollKey) }

func (s *Spells) Layout() tui.Node {
	listTitle := "Spells"
	if f, _ := s.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Weight: 1, Min: 5}, Node: tui.Pane{ID: "classes", Title: "Classes"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: s.b.DetailTitle(), Short: s.b.DetailShortTitle()}},
	)
}

func (s *Spells) CapturesInput() bool { return s.b.CapturesInput() || s.roller != nil }
func (s *Spells) Overlay(w, h int) string {
	if s.roller != nil {
		return s.roller.view(w, h)
	}
	return s.b.Overlay(w, h)
}

var spellRollKey = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "roll the spell's dice, at any slot level"))

// roll opens the box for the shown spell. Whose it is isn't known, so what
// its caster adds is only noted.
func (s *Spells) roll() tea.Cmd {
	id, ok := s.b.Current()
	if !ok {
		return nil
	}
	sp := s.spell(id)
	if sp == nil {
		return nil
	}
	rolls := func(level int) []character.Roll { return character.SpellRolls(sp, level, character.Creature{}) }
	level := max(sp.Level, 1) // a cantrip's caster's
	levels := character.SpellLevels(sp)
	if len(rolls(level)) == 0 && (len(levels) == 0 || len(rolls(levels[len(levels)-1])) == 0) {
		return tui.Status(sp.Name + " has no dice to roll")
	}
	s.roller = spellRoller(&s.env.rolls, sp.Name, level, levels, tui.Status, rolls)
	return nil
}

func (s *Spells) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case s.roller != nil:
			return s, s.press(k)
		case !s.b.CapturesInput() && key.Matches(k, spellRollKey):
			return s, s.roll()
		}
		return s, s.b.Update(k, focus, "list", "detail")
	}
	return s, nil
}

func (s *Spells) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !s.b.Focus(ref) {
		return s, nil, false
	}
	return s, tui.FocusPane("detail"), true
}

func (s *Spells) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return s.b.ListView(w, h, focused)
	case "classes":
		return s.classesView(w, h)
	case "detail":
		return s.b.DetailView(w, h)
	}
	return ""
}

func (s *Spells) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	s.queryErr = ""
	if err != nil {
		s.queryErr = err.Error()
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindSpell}, false
	return s.env.Index.Search(q), ""
}

func (s *Spells) cells(r search.Result) []string {
	row := s.env.Catalog.Entity(r.Entity).Row
	first := func(key string) string {
		if v := row.Facet(key); len(v) > 0 {
			return v[0]
		}
		return ""
	}
	lvl := first("level")
	if lvl == "0" {
		lvl = "C"
	}
	school := first("school")
	if len(school) > 4 {
		school = strings.ToUpper(school[:1]) + school[1:4]
	}
	marks := ""
	for _, f := range row.Facet("flag") {
		switch f {
		case "ritual":
			marks += "R"
		case "concentration":
			marks += "C"
		}
	}
	return []string{row.Name, lvl, school, marks, s.env.Catalog.SourceBadge(row.Source)}
}

func (s *Spells) spell(id catalog.EntityID) *body.Spell {
	if s.body != nil && s.bodyID == id {
		return s.body
	}
	var sp body.Spell
	if err := s.env.Catalog.Body(id, &sp); err != nil {
		return nil
	}
	s.bodyID, s.body = id, &sp
	return &sp
}

func (s *Spells) render(id catalog.EntityID, w int) render.Doc {
	sp := s.spell(id)
	if sp == nil {
		return render.Doc{Lines: []string{"could not load " + s.env.Catalog.Entity(id).Row.Name}}
	}
	return s.env.Renderer.SpellCard(sp, s.env.Catalog.Entity(id).Row.Edition, w)
}

// classesView lists the classes and subclasses with the shown spell, or the
// filter's parse error.
func (s *Spells) classesView(w, h int) string {
	if s.queryErr != "" {
		return filterErr.Render(ansi.Truncate(s.queryErr, w, "…"))
	}
	id, ok := s.b.Detail.Entity()
	if !ok {
		return ""
	}
	sp := s.spell(id)
	if sp == nil {
		return ""
	}
	d := s.env.Renderer.SpellClassDoc(sp, w)
	lines := d.Lines
	if len(lines) > h && h > 0 {
		lines = append(lines[:h-1], filterLabel.Render("… "+strconv.Itoa(len(d.Lines)-h+1)+" more lines"))
	}
	return strings.Join(lines, "\n")
}
