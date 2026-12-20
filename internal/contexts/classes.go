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

// Classes is the class browser (PLAN §5): the class list and the selected
// class's subclasses on the left, the level table in the middle, and the
// selected level's features on the right. Choosing a subclass merges its
// features into the table, highlighted. Enter drills right, Esc goes back
// left; a level with several features opens a picker that jumps to one.
type Classes struct {
	env  *Env
	b    *tui.Browser // the class list; its detail is unused
	subs *tui.List

	row    int // 0 = overview, 1–20 = levels
	offset int // first table row shown
	detail tui.Pager
	seek   int // the level's feature to scroll to when next drawn, +1; 0 = none
	picker *featurePicker
	lore   bool // the detail shows the subclass's (or class's) lore (T52)

	// The shown class and subclass; bodies and renders are cached for them.
	cls, sub       catalog.EntityID
	hasCls, hasSub bool
	clsBody        *body.Class
	subBody        *body.Subclass
	table          map[int]render.Doc
	docs           map[detailKey]detailDoc
	optIDs         []catalog.EntityID // optional features, found once (T50)
}

type detailKey struct {
	row, width int
	lore       bool
}

type detailDoc struct {
	doc    render.Doc
	starts []int
	names  []string
}

// noSubclass is the subclass list's first row: the class alone.
const noSubclass = ^catalog.EntityID(0)

// ClassKeys are the classes context's own bindings.
var ClassKeys = struct{ In, Out, Options key.Binding }{
	In:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "drill in: class → subclass → level → feature")),
	Out:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back one pane")),
	Options: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "browse the level's options (invocations, maneuvers, …)")),
}

// NewClasses returns the classes context.
func NewClasses(env *Env) *Classes {
	c := &Classes{env: env}
	list := &tui.List{
		Columns: []tui.Column{{Title: "Name", Min: 8}, {Title: "Source", Width: 6}},
		Cells:   c.classCells,
		Query:   c.search,
	}
	c.subs = &tui.List{
		Columns: []tui.Column{{Title: "Subclass", Min: 8}, {Title: "Source", Width: 6}},
		Cells:   c.subCells,
		Query:   c.subQuery,
	}
	c.b = tui.NewBrowser(env.Catalog, list, nil)
	c.sync()
	return c
}

func (c *Classes) Name() string      { return "classes" }
func (c *Classes) Aliases() []string { return []string{"cl"} }

func (c *Classes) Keys() []key.Binding {
	return append(c.b.Keys(), ClassKeys.In, ClassKeys.Out, ClassKeys.Options, tui.BrowserKeys.Lore)
}

func (c *Classes) Layout() tui.Node {
	listTitle := "Classes"
	if s, _ := c.b.List.Filter(); s != "" {
		listTitle += " /" + s
	}
	subTitle := "Subclasses"
	if s, _ := c.subs.Filter(); s != "" {
		subTitle += " /" + s
	}
	cols := []tui.Item{
		{Size: tui.Size{Weight: 2, Min: 22}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 2, Min: 5}, Node: tui.Pane{ID: "classes", Title: listTitle}},
			tui.Item{Size: tui.Size{Weight: 3, Min: 5}, Node: tui.Pane{ID: "subclasses", Title: subTitle}},
		)},
		{Size: tui.Size{Weight: 4, Min: 34}, Node: tui.Pane{ID: "table", Title: c.tableTitle(), Short: c.tableShortTitle()}},
		{Size: tui.Size{Weight: 3, Min: 28}, Node: tui.Pane{ID: "detail", Title: c.detailTitle()}},
	}
	if c.lore { // it's the subclass's, not a level's: beside the lists
		cols = []tui.Item{cols[0], cols[2]}
	}
	return tui.Slide{All: allColumns, Items: cols}
}

// Path is the class, its subclass and the level (tui.Pather).
func (c *Classes) Path(focus string) []string {
	if !c.hasCls || focus == "classes" {
		return nil
	}
	path := []string{c.env.Catalog.Entity(c.cls).Row.Name}
	if focus == "subclasses" {
		return path
	}
	if c.hasSub {
		path = append(path, c.env.Catalog.Entity(c.sub).Row.Name)
	}
	if focus == "detail" && c.lore {
		path = append(path, "Lore")
	} else if focus == "detail" {
		path = append(path, c.detailTitle())
	}
	return path
}

func (c *Classes) CapturesInput() bool {
	return c.b.CapturesInput() || c.subs.Filtering() || c.picker != nil
}

func (c *Classes) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return c, nil
	}
	var cmd tea.Cmd
	switch {
	case c.picker != nil:
		if i, done := c.picker.update(k); done {
			c.picker = nil
			if i >= 0 {
				c.seek = i + 1
				cmd = tui.FocusPane("detail")
			}
		}
		return c, cmd
	case !c.b.CapturesInput() && !c.subs.Filtering() && key.Matches(k, tui.BrowserKeys.Lore):
		c.lore = !c.lore
		c.detail.Top()
	case focus == "subclasses" || c.subs.Filtering():
		switch {
		case !c.subs.Filtering() && key.Matches(k, ClassKeys.In):
			if cmd = tui.FocusPane("table"); c.lore {
				cmd = tui.FocusPane("detail")
			}
		case !c.subs.Filtering() && key.Matches(k, ClassKeys.Out):
			if f, _ := c.subs.Filter(); f != "" {
				c.subs.SetFilter("")
			} else {
				cmd = tui.FocusPane("classes")
			}
		default:
			c.subs.Update(k)
		}
	case (focus == "table" || focus == "detail") && key.Matches(k, ClassKeys.Options):
		cmd = c.optionsJump()
	case focus == "table":
		switch {
		case key.Matches(k, ClassKeys.In):
			cmd = c.openLevel()
		case key.Matches(k, ClassKeys.Out):
			cmd = tui.FocusPane("subclasses")
		default:
			c.moveRow(k)
		}
	case focus == "detail":
		if key.Matches(k, ClassKeys.Out) {
			if cmd = tui.FocusPane("table"); c.lore {
				cmd = tui.FocusPane("subclasses")
			}
		} else {
			cmd = c.detail.Update(k)
		}
	default: // the class list
		if !c.b.CapturesInput() && key.Matches(k, ClassKeys.In) {
			cmd = tui.FocusPane("subclasses")
		} else {
			cmd = c.b.Update(k, "classes", "classes", "")
		}
	}
	c.sync()
	return c, cmd
}

// sync follows the class and subclass selections, reloading bodies and
// dropping renders when either changes.
func (c *Classes) sync() {
	id, ok := c.b.Current()
	changed := ok != c.hasCls || id != c.cls
	if changed {
		c.cls, c.hasCls, c.clsBody = id, ok, nil
		if ok {
			var b body.Class
			if err := c.env.Catalog.Body(id, &b); err == nil {
				c.clsBody = &b
			}
		}
		c.subs.SetFilter("")
		c.subs.Refresh()
		c.row, c.offset = 0, 0
	}
	sub, ok := c.subs.Selected()
	has := ok && sub.Entity != noSubclass
	if changed || has != c.hasSub || (has && sub.Entity != c.sub) {
		c.sub, c.hasSub, c.subBody = sub.Entity, has, nil
		if has {
			var b body.Subclass
			if err := c.env.Catalog.Body(sub.Entity, &b); err == nil {
				c.subBody = &b
			}
		}
		c.table, c.docs = map[int]render.Doc{}, map[detailKey]detailDoc{}
		c.detail.Top()
	}
}

func (c *Classes) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	cat := c.env.Catalog
	id, ok := cat.Resolve(ref)
	if !ok || !cat.EntityEnabled(id) {
		return c, nil, false
	}
	// Walk up to the class: feature → (subclass →) class.
	chain := []catalog.EntityID{id}
	for {
		ps := cat.Parents(chain[len(chain)-1])
		if len(ps) == 0 {
			break
		}
		chain = append(chain, ps[0])
	}
	clsID := chain[len(chain)-1]
	if cat.Entity(clsID).Row.Kind != model.KindClass || !c.b.Focus(cat.Entity(clsID).Ref()) {
		return c, nil, false
	}
	c.sync()
	pane := "table"
	for _, e := range chain {
		row := cat.Entity(e).Row
		switch row.Kind {
		case model.KindSubclass:
			c.subs.SelectEntity(e)
			c.sync()
		case model.KindClassFeature, model.KindSubclassFeature:
			if v := row.Facet("level"); len(v) > 0 {
				c.row, _ = strconv.Atoi(v[0])
				pane = "detail"
				c.lore = false
			}
		}
	}
	if c.lore {
		pane = "detail"
	}
	c.detail.Top()
	return c, tui.FocusPane(pane), true
}

// Refresh follows a change of editions or sources: the class list, then
// the subclasses (a disabled one gives way to the next).
func (c *Classes) Refresh() {
	c.b.Refresh()
	c.sync()
	keep := c.sub
	if !c.hasSub {
		keep = noSubclass
	}
	c.subs.Refresh()
	c.subs.SelectEntity(keep)
	c.sync()
}

type classesState struct {
	browser      tui.Snapshot
	sub          model.Ref // zero: none; a ref outlives the catalog (T67)
	row, offset  int
	scroll, link int
	lore         bool
}

// Snapshot saves the class, subclass, level and the detail's position.
func (c *Classes) Snapshot() tui.Snapshot {
	st := classesState{browser: c.b.Snapshot(), row: c.row, offset: c.offset,
		scroll: c.detail.Offset(), link: c.detail.LinkIndex(), lore: c.lore}
	title := st.browser.Title
	if c.hasSub {
		st.sub = c.env.Catalog.Entity(c.sub).Row.Ref()
		title += " (" + c.env.Catalog.Entity(c.sub).Row.Name + ")"
	}
	if c.row > 0 && title != "" {
		title += " L" + strconv.Itoa(c.row)
	}
	return tui.Snapshot{Title: title, State: st}
}

// Restore returns to a Snapshot.
func (c *Classes) Restore(s tui.Snapshot) {
	st, ok := s.State.(classesState)
	if !ok || st.browser.Unused() {
		return
	}
	c.b.Restore(st.browser)
	c.sync()
	sub, ok := c.env.Catalog.Resolve(st.sub)
	if !ok {
		sub = noSubclass
	}
	c.subs.SelectEntity(sub)
	c.sync()
	c.row, c.offset, c.lore = st.row, st.offset, st.lore
	c.detail.ScrollTo(st.scroll)
	c.detail.SetLinkIndex(st.link)
}

func (c *Classes) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "classes":
		return c.b.ListView(w, h, focused)
	case "subclasses":
		return c.subs.View(w, h, focused)
	case "table":
		return c.tableView(w, h, focused)
	case "detail":
		d, ok := c.detailDoc(w)
		if !ok {
			return ""
		}
		if i := c.seek - 1; i >= 0 && i < len(d.starts) {
			c.detail.ScrollTo(d.starts[i])
		}
		c.seek = 0
		return c.detail.View(d.doc, h)
	}
	return ""
}

func (c *Classes) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	if err != nil {
		return nil, err.Error()
	}
	q.Kinds, q.NotKinds = []model.Kind{model.KindClass}, false
	return c.env.Index.Search(q), ""
}

func (c *Classes) classCells(r search.Result) []string {
	row := &c.env.Catalog.Entity(r.Entity).Row
	return []string{row.Name, c.env.Catalog.SourceBadge(row.Source)}
}

// subQuery lists the shown class's subclasses from enabled sources, the
// class alone first; the filter matches names.
func (c *Classes) subQuery(text string) ([]search.Result, string) {
	if !c.hasCls {
		return nil, "no class selected"
	}
	cat := c.env.Catalog
	var out []search.Result
	if text == "" {
		out = append(out, search.Result{Entity: noSubclass, Group: ^catalog.GroupID(0)})
	}
	text = strings.ToLower(text)
	clsSrc := cat.Entity(c.cls).Row.Source
	for _, id := range cat.Children(c.cls, model.KindSubclass) {
		row := &cat.Entity(id).Row
		if text != "" && !strings.Contains(strings.ToLower(row.Name), text) {
			continue
		}
		r := search.Result{Entity: id, Group: cat.GroupOf(id)}
		// Of two same-name versions (Battle Master XPHB and the PHB one
		// re-attached to the 2024 Fighter), the class's own book first.
		if n := len(out); n > 0 && out[n-1].Entity != noSubclass && row.Source == clsSrc &&
			cat.Entity(out[n-1].Entity).Row.Name == row.Name {
			out = append(out[:n-1], r, out[n-1])
			continue
		}
		out = append(out, r)
	}
	return out, ""
}

func (c *Classes) subCells(r search.Result) []string {
	if r.Entity == noSubclass {
		return []string{"(class only)", ""}
	}
	row := &c.env.Catalog.Entity(r.Entity).Row
	return []string{row.Name, c.env.Catalog.SourceBadge(row.Source)}
}

func (c *Classes) tableTitle() string { return c.levelTableTitle(false) }

func (c *Classes) tableShortTitle() string { return c.levelTableTitle(true) }

func (c *Classes) levelTableTitle(short bool) string {
	if !c.hasCls {
		return "Level table"
	}
	t := c.b.DetailTitle()
	if short {
		t = c.b.DetailShortTitle()
	}
	if c.hasSub {
		t += " + " + c.env.Catalog.Entity(c.sub).Row.Name
	}
	return t
}

// loreEntity is the subclass shown, or else the class.
func (c *Classes) loreEntity() catalog.EntityID {
	if c.hasSub && c.sub != noSubclass {
		return c.sub
	}
	return c.cls
}

func (c *Classes) detailTitle() string {
	if c.lore && c.hasCls {
		return "Lore · " + c.env.Catalog.Entity(c.loreEntity()).Row.Name
	}
	if c.row == 0 {
		return "Overview"
	}
	return "Level " + strconv.Itoa(c.row)
}

// levelFeatures lists the features by level. With a subclass, its
// features are added (highlighted) and the class's later "Subclass
// Feature" placeholders dropped; the first, which explains choosing a
// subclass, stays.
func (c *Classes) levelFeatures() (feats [21][]render.LevelFeature, refs [21][]body.FeatureRef) {
	if c.clsBody == nil {
		return
	}
	firstGain := true
	for _, f := range c.clsBody.Features {
		if f.Level < 1 || f.Level > 20 {
			continue
		}
		if f.GainSubclass && c.subBody != nil {
			if !firstGain {
				continue
			}
			firstGain = false
		}
		feats[f.Level] = append(feats[f.Level], render.LevelFeature{Name: f.Name})
		refs[f.Level] = append(refs[f.Level], f)
	}
	if c.subBody != nil {
		for _, f := range c.subBody.Features {
			if f.Level < 1 || f.Level > 20 {
				continue
			}
			feats[f.Level] = append(feats[f.Level], render.LevelFeature{Name: f.Name, Subclass: true})
			refs[f.Level] = append(refs[f.Level], f)
		}
	}
	return
}

var (
	tableSel  = lipgloss.NewStyle().Reverse(true)
	tableBlur = lipgloss.NewStyle().Background(lipgloss.BrightBlack)
)

// tableView draws the level table with the header pinned and the selected
// row highlighted, scrolled to keep it in view.
func (c *Classes) tableView(w, h int, focused bool) string {
	if c.clsBody == nil || w < 1 || h < 1 {
		return ""
	}
	doc, ok := c.table[w]
	if !ok {
		feats, _ := c.levelFeatures()
		doc = c.env.Renderer.ClassTable(c.clsBody, c.subBody, feats, w)
		c.table[w] = doc
	}
	if len(doc.Lines) < 2 {
		return ""
	}
	plain := strings.Split(doc.Plain(), "\n")
	rows := max(h-1, 1)
	c.offset = min(c.offset, c.row)
	if c.row >= c.offset+rows {
		c.offset = c.row - rows + 1
	}
	lines := []string{doc.Lines[0]}
	for i := c.offset; i < min(c.offset+rows, len(doc.Lines)-1); i++ {
		l := doc.Lines[i+1]
		if i == c.row {
			p := plain[i+1] + strings.Repeat(" ", max(w-ansi.StringWidth(plain[i+1]), 0))
			if focused {
				l = tableSel.Render(p)
			} else {
				l = tableBlur.Render(p)
			}
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

func (c *Classes) moveRow(k tea.KeyPressMsg) {
	switch {
	case key.Matches(k, tui.ListKeys.Down):
		c.row++
	case key.Matches(k, tui.ListKeys.Up):
		c.row--
	case key.Matches(k, tui.ListKeys.Top), k.String() == "g":
		c.row = 0
	case key.Matches(k, tui.ListKeys.Bottom):
		c.row = 20
	case key.Matches(k, tui.ListKeys.HalfDown):
		c.row += 5
	case key.Matches(k, tui.ListKeys.HalfUp):
		c.row -= 5
	default:
		return
	}
	c.row = min(max(c.row, 0), 20)
	c.detail.Top()
}

// openLevel moves to the detail, through a picker when the level has
// several features.
func (c *Classes) openLevel() tea.Cmd {
	_, refs := c.levelFeatures()
	if c.row > 0 && len(refs[c.row]) > 1 {
		names := make([]string, len(refs[c.row]))
		for i, f := range refs[c.row] {
			names[i] = f.Name
		}
		c.picker = &featurePicker{level: c.row, names: names}
		return nil
	}
	return tui.FocusPane("detail")
}

// detailDoc renders the selected row: the class overview, or every
// feature gained at the level.
func (c *Classes) detailDoc(w int) (detailDoc, bool) {
	if c.clsBody == nil || w < 1 {
		return detailDoc{}, false
	}
	k := detailKey{c.row, w, c.lore}
	if d, ok := c.docs[k]; ok {
		return d, true
	}
	if len(c.docs) > 64 {
		c.docs = map[detailKey]detailDoc{}
	}
	r := c.env.Renderer
	var d detailDoc
	if c.lore {
		d.doc = c.env.loreCard(c.loreEntity(), w)
	} else if c.row == 0 {
		// The overview is headed by the other printings of the subclass
		// shown, or else of the class (T57, T59).
		d.doc = r.ClassOverview(c.clsBody, w)
		if c.hasSub && c.sub != noSubclass {
			d.doc = c.env.withVersionLinks(c.sub, d.doc, w)
		} else if c.hasCls {
			d.doc = c.env.withVersionLinks(c.cls, d.doc, w)
		}
	} else {
		_, refs := c.levelFeatures()
		var fs []render.FeatureText
		for _, f := range refs[c.row] {
			ft := render.FeatureText{Name: f.Name, Level: f.Level}
			id, ok := c.env.Catalog.Resolve(f.Ref)
			if ok && f.Ref.Kind == model.KindSubclassFeature {
				var b body.SubclassFeature
				if c.env.Catalog.Body(id, &b) == nil {
					ft.Entries = b.Entries
				}
				if c.subBody != nil {
					ft.From = c.subBody.Name
				}
			} else if ok {
				var b body.ClassFeature
				if c.env.Catalog.Body(id, &b) == nil {
					ft.Entries = b.Entries
				}
			}
			fs = append(fs, ft)
			d.names = append(d.names, f.Name)
		}
		prefix := c.env.Catalog.Entity(c.cls).Row.Edition == model.EditionOne
		d.doc, d.starts = r.Features(fs, prefix, w)
		// The options the level lets the class choose (T50).
		for _, ch := range c.choicesAt(c.row) {
			if ch.gained > 0 {
				d.doc.Append(r.OptionChoices(ch.op.Name, ch.known, ch.gained, c.optionLinks(ch.op, c.row), w))
			}
		}
	}
	c.docs[k] = d
	return d, true
}

// featurePicker chooses one of a level's features.
type featurePicker struct {
	level  int
	names  []string
	cursor int
}

// update handles a key; done is true when the picker closes, with the
// picked index or -1 when cancelled.
func (p *featurePicker) update(k tea.KeyPressMsg) (int, bool) {
	switch {
	case key.Matches(k, tui.ListKeys.Down), k.String() == "tab":
		p.cursor = (p.cursor + 1) % len(p.names)
	case key.Matches(k, tui.ListKeys.Up), k.String() == "shift+tab":
		p.cursor = (p.cursor + len(p.names) - 1) % len(p.names)
	case k.String() == "enter":
		return p.cursor, true
	case k.String() == "esc", k.String() == "q":
		return -1, true
	default:
		if n, err := strconv.Atoi(k.String()); err == nil && n >= 1 && n <= len(p.names) {
			return n - 1, true
		}
	}
	return 0, false
}

var (
	pickBox   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightCyan).Padding(0, 1)
	pickTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightCyan)
	pickSel   = lipgloss.NewStyle().Reverse(true)
	pickDim   = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
)

// Overlay draws the version picker or the feature picker.
func (c *Classes) Overlay(w, h int) string {
	if s := c.b.Overlay(w, h); s != "" {
		return s
	}
	p := c.picker
	if p == nil {
		return ""
	}
	maxW := max(w-4, 10)
	lines := []string{pickTitle.Render("Level " + strconv.Itoa(p.level) + " features"), ""}
	for i, n := range p.names {
		l := ansi.Truncate(strconv.Itoa(i+1)+"  "+n, maxW, "…")
		if i == p.cursor {
			l = pickSel.Render(l)
		}
		lines = append(lines, l)
	}
	lines = append(lines, "", pickDim.Render(ansi.Truncate("j/k move · enter or 1-9 pick · esc cancel", maxW, "…")))
	return pickBox.Render(strings.Join(lines, "\n"))
}

// levelChoice is an option progression at one level: how many options are
// known, and how many of those are new at that level.
type levelChoice struct {
	op            body.OptionProgression
	known, gained int
}

// choicesAt lists the class's, then the subclass's, option progressions
// that have options known at level (T50).
func (c *Classes) choicesAt(level int) []levelChoice {
	if c.clsBody == nil || level < 1 || level > 20 {
		return nil
	}
	ops := c.clsBody.Options
	if c.subBody != nil {
		ops = append(slices.Clip(ops), c.subBody.Options...)
	}
	var out []levelChoice
	for _, op := range ops {
		known := op.Known[level-1]
		if known == 0 {
			continue
		}
		prev := 0
		if level > 1 {
			prev = op.Known[level-2]
		}
		out = append(out, levelChoice{op: op, known: known, gained: known - prev})
	}
	return out
}

// optionLinks lists the options of op's types a class of this edition can
// take at level: the level prerequisite is met and the source is enabled.
// Other prerequisites (a pact, a spell) are left to the option's card. One
// option per version group, by name.
func (c *Classes) optionLinks(op body.OptionProgression, level int) []render.OptionLink {
	cat := c.env.Catalog
	ed := cat.Entity(c.cls).Row.Edition
	if c.optIDs == nil {
		for i := 0; i < cat.Len(); i++ {
			if cat.Entity(catalog.EntityID(i)).Row.Kind == model.KindOptionalFeature {
				c.optIDs = append(c.optIDs, catalog.EntityID(i))
			}
		}
	}
	types := map[string]bool{}
	for _, t := range op.Types {
		types[strings.ToLower(t)] = true
	}
	seen := map[catalog.GroupID]bool{}
	var out []render.OptionLink
	for _, id := range c.optIDs {
		row := &cat.Entity(id).Row
		if !cat.EntityEnabled(id) || ed != model.EditionUnknown && row.Edition != ed || seen[cat.GroupOf(id)] {
			continue
		}
		ok := false
		for _, t := range row.Facet("ftype") {
			ok = ok || types[t]
		}
		if lv := row.Facet("level"); !ok || len(lv) > 0 && atoi(lv[0]) > level {
			continue
		}
		seen[cat.GroupOf(id)] = true
		out = append(out, render.OptionLink{Ref: row.Ref(), Name: row.Name})
	}
	slices.SortFunc(out, func(a, b render.OptionLink) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// optionsJump opens :options filtered to the choices at the selected level
// (the highest level from the overview): the progression gaining options
// there, else the first with any known.
func (c *Classes) optionsJump() tea.Cmd {
	level := c.row
	if level == 0 {
		level = 20
	}
	choices := c.choicesAt(level)
	if len(choices) == 0 {
		return tui.Status("no options to choose at this level")
	}
	ch := choices[0]
	for _, x := range choices {
		if x.gained > 0 {
			ch = x
			break
		}
	}
	codes := make([]string, len(ch.op.Types))
	for i, t := range ch.op.Types {
		codes[i] = strings.ToLower(t)
	}
	q := "ftype:" + strings.Join(codes, ",") + " level:<=" + strconv.Itoa(level)
	if l := c.env.Catalog.Entity(c.cls).Row.Edition.Label(); l != "" {
		q += " ed:" + l
	}
	return tui.OpenFiltered("options", q)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// card is what :edit, :copy and :delete act on: the subclass chosen, or
// else the class (T77).
func (c *Classes) card() (catalog.EntityID, bool) {
	if c.hasSub && c.sub != noSubclass {
		return c.sub, true
	}
	return c.cls, c.hasCls
}
