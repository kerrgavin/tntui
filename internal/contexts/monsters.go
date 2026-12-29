package contexts

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Monsters is the monster lookup context: a list, the active filters and
// the selected creature's stat block, with version switching (tui.Browser).
type Monsters struct {
	env      *Env
	b        *tui.Browser
	query    search.Query
	queryErr string

	// templates maps a creature to the templates naming it as an example
	// or as a related stat block (T60); built on first render.
	templates map[catalog.EntityID]templateLinks
	rollBox
}

type templateLinks struct{ example, related []catalog.EntityID }

// NewMonsters returns the monsters context.
func NewMonsters(env *Env) *Monsters {
	m := &Monsters{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 10},
			{Title: "CR", Width: 4, Right: true},
			{Title: "Type", Width: 11, Hide: 44},
			{Title: "Source", Width: 6},
		},
		Cells: m.cells,
		Query: m.search,
	}
	m.b = newBrowser(env, list, m.render)
	return m
}

func (m *Monsters) Name() string      { return "monsters" }
func (m *Monsters) Aliases() []string { return []string{"mon"} }
func (m *Monsters) Keys() []key.Binding {
	return append(m.b.Keys(), rollKey, lairKey, addKeys.Add, addKeys.Other)
}

// addKeys put the monster shown in an encounter (T90).
var addKeys = struct{ Add, Other key.Binding }{
	Add:   key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add one to an encounter: asks which the first time")),
	Other: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "add one to another encounter, or a new one")),
}

// lairKey goes to the lair part of a stat block, which is at its end (T85).
var lairKey = key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "go to the monster's lair (lair actions, regional effects)"))

func (m *Monsters) Layout() tui.Node {
	listTitle := "Monsters"
	if f, _ := m.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: m.b.DetailTitle(), Short: m.b.DetailShortTitle()}},
	)
}

// CapturesInput is true while the filter or a picker is open.
func (m *Monsters) CapturesInput() bool {
	return m.b.CapturesInput() || m.env.Editor.Choosing() || m.roller != nil
}

// Overlay draws the version picker, or asks which encounter.
func (m *Monsters) Overlay(w, h int) string {
	if m.env.Editor.Choosing() {
		return m.env.Editor.Chooser(w, h)
	}
	if m.roller != nil {
		return m.roller.view(w, h)
	}
	return m.b.Overlay(w, h)
}

func (m *Monsters) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case m.env.Editor.Choosing():
			return m, m.env.Editor.ChooserKey(k)
		case m.roller != nil:
			return m, m.press(k)
		case m.CapturesInput():
		case key.Matches(k, rollKey):
			if id, ok := m.b.Current(); ok {
				return m, m.openFor(m.env, id)
			}
			return m, nil
		case key.Matches(k, lairKey):
			return m, m.toLair()
		case key.Matches(k, addKeys.Add, addKeys.Other):
			if id, ok := m.b.Current(); ok {
				return m, m.env.Editor.AddMonster(id, key.Matches(k, addKeys.Other))
			}
			return m, nil
		}
		return m, m.b.Update(k, focus, "list", "detail")
	}
	return m, nil
}

func (m *Monsters) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	lair := ref.Kind == model.KindLegendaryGroup
	if lair { // a lair shows on its monsters' cards (T83)
		id, ok := m.firstWithLair(ref)
		if !ok {
			return m, tui.Status(ref.Name + " is a lair no monster uses yet: pick it in a monster's Lair and region"), true
		}
		ref = m.env.Catalog.Entity(id).Ref()
	}
	if !m.b.Focus(ref) {
		return m, nil, false
	}
	if lair {
		return m, m.toLair(), true
	}
	return m, tui.FocusPane("detail"), true
}

// toLair scrolls the shown monster's card to its lair (T85).
func (m *Monsters) toLair() tea.Cmd {
	id, ok := m.b.Current()
	if !ok {
		return nil
	}
	names := lairSections(m.env.lairOf(id))
	if len(names) == 0 {
		return tui.Status(m.env.Catalog.Entity(id).Row.Name + " has no lair actions or regional effects")
	}
	m.b.SetLore(false)
	m.b.Detail.Seek(func(line string) bool { // "Regional Effects ─────"
		return strings.EqualFold(strings.TrimRight(line, " ─"), names[0])
	})
	return tui.FocusPane("detail")
}

// lairOf is the legendary group of monster id; nil if it has none.
func (env *Env) lairOf(id catalog.EntityID) *body.LegendaryGroup {
	cat := env.Catalog
	if cat.Entity(id).Row.Kind != model.KindMonster {
		return nil
	}
	var mon struct {
		LegendaryGroup *model.Ref `json:"legendaryGroup"`
	}
	if cat.Body(id, &mon) != nil || mon.LegendaryGroup == nil {
		return nil
	}
	ref := *mon.LegendaryGroup
	ref.Kind = model.KindLegendaryGroup
	gid, ok := cat.Resolve(ref)
	if !ok {
		return nil
	}
	var lg body.LegendaryGroup
	if cat.Body(gid, &lg) != nil {
		return nil
	}
	return &lg
}

// lairSections names the sections a stat block shows for lair, in order.
func lairSections(lair *body.LegendaryGroup) []string {
	var out []string
	if lair != nil && len(lair.LairActions) > 0 {
		out = append(out, "lair actions")
	}
	if lair != nil && len(lair.RegionalEffects) > 0 {
		out = append(out, "regional effects")
	}
	return out
}

// firstWithLair is the first monster shown whose legendary group is lair.
func (m *Monsters) firstWithLair(lair model.Ref) (catalog.EntityID, bool) {
	cat := m.env.Catalog
	want, ok := cat.Resolve(lair)
	if !ok {
		return 0, false
	}
	for i := range cat.Entities {
		id := catalog.EntityID(i)
		if cat.Entities[i].Row.Kind != model.KindMonster || !cat.EntityEnabled(id) {
			continue
		}
		var mon struct {
			LegendaryGroup *model.Ref `json:"legendaryGroup"`
		}
		if cat.Body(id, &mon) != nil || mon.LegendaryGroup == nil {
			continue
		}
		r := *mon.LegendaryGroup
		r.Kind = model.KindLegendaryGroup
		if got, ok := cat.Resolve(r); ok && got == want {
			return id, true
		}
	}
	return 0, false
}

func (m *Monsters) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return m.b.ListView(w, h, focused)
	case "filters":
		return filtersView(m.query, m.queryErr, []string{"cr", "type", "env"}, m.env.tagsOf(model.KindMonster, model.KindMonsterTemplate), w)
	case "detail":
		return m.b.DetailView(w, h)
	}
	return ""
}

func (m *Monsters) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	m.queryErr = ""
	if err != nil {
		m.queryErr = err.Error() // the valid parts still apply
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindMonster, model.KindMonsterTemplate}, false
	m.query = q
	return m.env.Index.Search(q), ""
}

func (m *Monsters) cells(r search.Result) []string {
	row := m.env.Catalog.Entity(r.Entity).Row
	first := func(key string) string {
		if v := row.Facet(key); len(v) > 0 {
			return v[0]
		}
		return ""
	}
	cr := first("cr")
	if cr == "" {
		cr = "—"
	}
	return []string{row.Name, cr, first("type"), m.env.Catalog.SourceBadge(row.Source)}
}

func (m *Monsters) render(id catalog.EntityID, w int) render.Doc {
	cat := m.env.Catalog
	if cat.Entity(id).Row.Kind == model.KindMonsterTemplate {
		var t body.MonsterTemplate
		if err := cat.Body(id, &t); err != nil {
			return render.Doc{Lines: []string{"could not load: " + err.Error()}}
		}
		return m.env.Renderer.MonsterTemplateCard(&t, m.refLinks(t.Examples), m.refLinks(t.Related), w)
	}
	card := m.env.statBlock(id, w)
	tl := m.templatesOf(id)
	card = m.env.Renderer.WithLinks("Related template", m.env.versionLinks(tl.related), card, w)
	return m.env.Renderer.WithLinks("Template", m.env.versionLinks(tl.example), card, w)
}

// refLinks links to the refs that resolve.
func (m *Monsters) refLinks(refs []model.Ref) []render.VersionLink {
	var ids []catalog.EntityID
	for _, r := range refs {
		if id, ok := m.env.Catalog.Resolve(r); ok {
			ids = append(ids, id)
		}
	}
	return m.env.versionLinks(ids)
}

// templatesOf returns the templates that name id (T60).
func (m *Monsters) templatesOf(id catalog.EntityID) templateLinks {
	if m.templates == nil {
		cat := m.env.Catalog
		m.templates = map[catalog.EntityID]templateLinks{}
		for i := range cat.Entities {
			tid := catalog.EntityID(i)
			if cat.Entities[i].Row.Kind != model.KindMonsterTemplate {
				continue
			}
			var t body.MonsterTemplate
			if cat.Body(tid, &t) != nil {
				continue
			}
			for _, r := range t.Examples {
				if c, ok := cat.Resolve(r); ok {
					tl := m.templates[c]
					tl.example = append(tl.example, tid)
					m.templates[c] = tl
				}
			}
			for _, r := range t.Related {
				if c, ok := cat.Resolve(r); ok {
					tl := m.templates[c]
					tl.related = append(tl.related, tid)
					m.templates[c] = tl
				}
			}
		}
	}
	return m.templates[id]
}

// statBlock renders monster id with its lair.
func (env *Env) statBlock(id catalog.EntityID, w int) render.Doc {
	cat := env.Catalog
	var mon body.Monster
	if err := cat.Body(id, &mon); err != nil {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	opt := render.StatBlockOptions{Edition: cat.Entity(id).Row.Edition}
	opt.LegendaryGroup = env.lairOf(id)
	return env.Renderer.StatBlock(&mon, opt, w)
}

var (
	filterLabel = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	filterOn    = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	filterErr   = lipgloss.NewStyle().Foreground(lipgloss.Red)
)

var facetLabels = map[string]string{"cr": "CR", "type": "Type", "env": "Env", "size": "Size", "align": "Align",
	"tag": "Tag", "flag": "Is", "rarity": "Rarity", "attune": "Attune", "magic": "Magic", "value": "Value",
	"weight": "Weight", "damage": "Damage", "category": "Category", "level": "Level",
	"creature": "Has", "item": "Has", "group": "Group", "location": "Location", "difficulty": "Difficulty", "ability": "Ability", "requires": "Requires", "prereq": "Prereq"}

// filtersView shows the active filters: the context's main facets always,
// any other facet when used, edition and sources, and queryErr if any.
// filtersView is a filter pane: the main facets and any others filtered
// on, then the edition and sources, and the tags in use (T74), lit when
// filtered on.
func filtersView(q search.Query, queryErr string, main, tags []string, w int) string {
	used := map[string][]string{}
	var extra []string
	for _, p := range q.Facets {
		if p.Key == "tags" {
			used[p.Key] = append(used[p.Key], predicateText(p))
			continue // on the second line
		}
		if !contains(main, p.Key) && !contains(extra, p.Key) {
			extra = append(extra, p.Key)
		}
		used[p.Key] = append(used[p.Key], predicateText(p))
	}
	item := func(key string) string {
		label := facetLabels[key]
		if label == "" {
			label = key
		}
		if v, ok := used[key]; ok {
			return filterLabel.Render(label+" ") + filterOn.Render(strings.Join(v, " "))
		}
		return filterLabel.Render(label + " any")
	}
	var line1 []string
	for _, k := range append(append([]string{}, main...), extra...) {
		line1 = append(line1, item(k))
	}
	ed := filterLabel.Render("Edition ") + filterLabel.Render("both")
	if q.Edition != model.EditionUnknown {
		ed = filterLabel.Render("Edition ") + filterOn.Render(q.Edition.Label())
	}
	src := filterLabel.Render("Sources all")
	if len(q.Sources) > 0 {
		src = filterLabel.Render("Sources ") + filterOn.Render(strings.Join(q.Sources, ","))
	}
	line2 := ed + "  " + src
	if len(tags) > 0 || len(used["tags"]) > 0 {
		var ts []string
		for _, t := range tags {
			if slices.ContainsFunc(q.Facets, func(p search.Predicate) bool { return p.Key == "tags" && !p.Negate && slices.Contains(p.Values, t) }) {
				ts = append(ts, filterOn.Render("#"+t))
			} else {
				ts = append(ts, filterLabel.Render("#"+t))
			}
		}
		for _, p := range q.Facets {
			if p.Key == "tags" && (p.Negate || !slices.ContainsFunc(p.Values, func(v string) bool { return slices.Contains(tags, v) })) {
				ts = append(ts, filterOn.Render(map[bool]string{true: "-#", false: "#"}[p.Negate]+strings.Join(p.Values, ",")))
			}
		}
		line2 += "  " + filterLabel.Render("Tags ") + strings.Join(ts, " ")
	}
	lines := []string{strings.Join(line1, "  "), line2}
	if queryErr != "" {
		lines[1] = filterErr.Render(queryErr)
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "…")
	}
	return strings.Join(lines, "\n")
}

func predicateText(p search.Predicate) string {
	num := func(f float64) string {
		switch f {
		case 0.125:
			return "1/8"
		case 0.25:
			return "1/4"
		case 0.5:
			return "1/2"
		}
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	var s string
	switch p.Op {
	case search.OpMatch:
		s = strings.Join(p.Values, ",")
	case search.OpLT:
		s = "<" + num(p.Lo)
	case search.OpLE:
		s = "≤" + num(p.Lo)
	case search.OpGT:
		s = ">" + num(p.Lo)
	case search.OpGE:
		s = "≥" + num(p.Lo)
	case search.OpRange:
		s = num(p.Lo) + "–" + num(p.Hi)
	}
	if p.Negate {
		s = "not " + s
	}
	return s
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
