package tui

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
)

// Browser is the list + detail pair most contexts are made of, with
// version handling (PLAN D12): a ⧉N badge on rows with other versions, a
// versions footer under the detail, v to cycle versions and V to pick one.
// A chosen version sticks while the selection stays on its group.
//
// The context owns the panes; it routes keys to Update and draws with
// ListView, DetailView and Overlay.
type Browser struct {
	Cat    *catalog.Catalog
	List   *List
	Detail *Detail

	// Lore renders an entity's lore (T52); nil: the browser has no lore
	// view. L swaps the detail between the card and the lore, and the
	// choice sticks while moving through the list.
	Lore func(id catalog.EntityID, width int) render.Doc
	lore bool

	chosen      catalog.EntityID
	chosenGroup catalog.GroupID
	hasChosen   bool
	picker      *versionPicker
	jumped      bool // the last key started a search
	// stale is set until the list is first filled: only the context on
	// screen needs its list at startup, and each fill is a search (T48).
	stale bool
}

// BrowserKeys are the browser's own bindings.
var BrowserKeys = struct{ Filter, Cycle, Pick, Lore key.Binding }{
	Filter: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter the list (syntax: docs/search.md)")),
	Cycle:  key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "next version")),
	Pick:   key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "pick a version")),
	Lore:   key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "lore ↔ card")),
}

// NewBrowser wires a list and a detail renderer together. A badge column
// is added to the list's columns.
func NewBrowser(cat *catalog.Catalog, list *List, renderer func(catalog.EntityID, int) render.Doc) *Browser {
	b := &Browser{Cat: cat, List: list}
	b.Detail = &Detail{Render: func(id catalog.EntityID, w int) render.Doc {
		if b.lore && b.Lore != nil {
			return b.Lore(id, w)
		}
		return renderer(id, w)
	}}
	cells := list.Cells
	list.Columns = append(list.Columns, Column{Title: "", Width: 3})
	list.Cells = func(r search.Result) []string { return append(cells(r), b.Badge(r.Group)) }
	b.stale = true
	return b
}

// ensure fills the list (and points the detail at its selection) on first
// use.
func (b *Browser) ensure() {
	if b.stale {
		b.stale = false
		b.List.Refresh()
		b.sync()
	}
}

// Keys lists the bindings for the help overlay.
func (b *Browser) Keys() []key.Binding {
	ks := []key.Binding{BrowserKeys.Filter, ListKeys.Accept, ListKeys.ClearFilter, ListKeys.Up, ListKeys.Down,
		ListKeys.Top, ListKeys.Bottom, ListKeys.HalfDown, ListKeys.HalfUp, BrowserKeys.Cycle, BrowserKeys.Pick,
		LinkKeys.Next, LinkKeys.Follow}
	if b.Lore != nil {
		ks = append(ks, BrowserKeys.Lore)
	}
	return ks
}

// ShowingLore reports whether the detail shows the lore (T52).
func (b *Browser) ShowingLore() bool { return b.lore && b.Lore != nil }

// SetLore shows the lore (true) or the card.
func (b *Browser) SetLore(on bool) {
	on = on && b.Lore != nil
	if on == b.lore {
		return
	}
	b.lore = on
	b.Detail.Mode = 0
	if on {
		b.Detail.Mode = 1
	}
	b.Detail.Top()
}

// Badge is "⧉N" for a group with N > 1 versions from enabled sources.
func (b *Browser) Badge(g catalog.GroupID) string {
	n := 0
	for _, id := range b.Cat.Group(g) {
		if b.Cat.EntityEnabled(id) {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return "⧉" + strconv.Itoa(n)
}

// Current returns the entity shown in the detail: the chosen version of
// the selected group, or the list's version.
func (b *Browser) Current() (catalog.EntityID, bool) {
	b.ensure()
	r, ok := b.List.Selected()
	if !ok {
		return 0, false
	}
	if b.hasChosen && b.chosenGroup == r.Group {
		return b.chosen, true
	}
	return r.Entity, true
}

// sync points the detail at the current entity and forgets a chosen
// version once the selection has left its group.
func (b *Browser) sync() {
	if r, ok := b.List.Selected(); !ok || r.Group != b.chosenGroup {
		b.hasChosen = false
	}
	if id, ok := b.Current(); ok {
		b.Detail.Show(id)
	} else {
		b.Detail.Clear()
	}
}

// CapturesInput is true while the filter or the version picker is open.
func (b *Browser) CapturesInput() bool { return b.List.Filtering() || b.picker != nil }

// Update handles a key. listPane and detailPane are the IDs of the panes
// the context gave the list and the detail; focus is the focused pane.
func (b *Browser) Update(k tea.KeyPressMsg, focus, listPane, detailPane string) tea.Cmd {
	b.ensure()
	var cmd tea.Cmd
	switch {
	case b.picker != nil:
		if id, done := b.picker.update(k); done {
			if id != nil {
				b.choose(*id)
			}
			b.picker = nil
		}
	case b.List.Filtering():
		b.List.Update(k)
	case key.Matches(k, BrowserKeys.Filter):
		b.jumped = true
		b.List.Update(k)
		if focus != listPane {
			cmd = FocusPane(listPane)
		}
	case key.Matches(k, BrowserKeys.Cycle):
		b.cycle()
	case key.Matches(k, BrowserKeys.Pick):
		b.openPicker()
	case key.Matches(k, BrowserKeys.Lore) && b.Lore != nil:
		b.SetLore(!b.lore)
	case focus == detailPane:
		cmd = b.Detail.Update(k)
	default:
		b.List.Update(k)
	}
	b.sync()
	return cmd
}

// browserState is a Browser's Snapshot. The entity is a ref, so a
// snapshot outlives the catalog it was taken in (T67).
type browserState struct {
	filter       string
	ref          model.Ref
	has          bool
	offset, link int
	lore         bool
	unused       bool // the list was never filled
}

// Refresh re-runs the list after the enabled editions or sources changed,
// keeping the shown version if it is still enabled.
func (b *Browser) Refresh() {
	if b.stale {
		return // the first fill uses the current editions and sources
	}
	keep, had := b.Current()
	b.List.Refresh()
	if had && b.Cat.EntityEnabled(keep) && b.List.SelectGroup(b.Cat.GroupOf(keep)) {
		b.choose(keep)
	}
	b.sync()
}

// SetFilter replaces the list's filter (tui.Filterer, T50).
func (b *Browser) SetFilter(s string) {
	b.ensure()
	b.List.SetFilter(s)
	b.sync()
}

// TakeJump reports whether the last key started a search (a jump for the
// jumplist), and resets.
func (b *Browser) TakeJump() bool {
	j := b.jumped
	b.jumped = false
	return j
}

// Snapshot saves the filter, the shown version and the detail's scroll
// and link selection.
func (b *Browser) Snapshot() Snapshot {
	if b.stale {
		return Snapshot{State: browserState{unused: true}}
	}
	st := browserState{offset: b.Detail.offset, link: b.Detail.link, lore: b.ShowingLore()}
	st.filter, _ = b.List.Filter()
	id, has := b.Current()
	title := ""
	if has {
		row := &b.Cat.Entity(id).Row
		st.ref, st.has, title = row.Ref(), true, row.Name
	}
	return Snapshot{Title: title, State: st}
}

// Unused reports whether a browser Snapshot was taken before its list
// was ever filled: restoring it changes nothing.
func (s Snapshot) Unused() bool {
	st, ok := s.State.(browserState)
	return ok && st.unused
}

// Restore returns to a Snapshot.
func (b *Browser) Restore(s Snapshot) {
	st, ok := s.State.(browserState)
	if !ok || st.unused && b.stale {
		return
	}
	b.ensure()
	if f, _ := b.List.Filter(); f != st.filter {
		b.List.SetFilter(st.filter)
	}
	if id, ok := b.Cat.Resolve(st.ref); st.has && ok && b.List.SelectGroup(b.Cat.GroupOf(id)) {
		b.choose(id)
	}
	b.SetLore(st.lore)
	b.sync()
	b.Detail.offset, b.Detail.link = st.offset, st.link
}

func (b *Browser) choose(id catalog.EntityID) {
	r, ok := b.List.Selected()
	if !ok {
		return
	}
	b.chosen, b.chosenGroup, b.hasChosen = id, r.Group, id != r.Entity
}

// cycle shows the next version of the selected group.
func (b *Browser) cycle() {
	r, ok := b.List.Selected()
	if !ok {
		return
	}
	vs := b.Cat.Versions(r.Group)
	if len(vs) < 2 {
		return
	}
	cur, _ := b.Current()
	next := vs[0]
	for i, id := range vs {
		if id == cur {
			next = vs[(i+1)%len(vs)]
		}
	}
	b.choose(next)
}

// Focus selects an entity's group (clearing the filter if it hides it) and
// shows that exact version.
func (b *Browser) Focus(ref model.Ref) bool {
	id, ok := b.Cat.Linked(ref)
	if !ok {
		return false
	}
	b.ensure()
	g := b.Cat.GroupOf(id)
	if !b.List.SelectGroup(g) {
		b.List.SetFilter("")
		if !b.List.SelectGroup(g) {
			return false // e.g. its source is disabled
		}
	}
	b.choose(id)
	b.sync()
	return true
}

// DetailTitle is "Name · Monster Manual (2025), p. 142" for the shown
// entity (T59); DetailShortTitle is "Name · XMM'25 p142", for panes too
// narrow for the book's name.
func (b *Browser) DetailTitle() string { return b.detailTitle(false) }

// DetailShortTitle: see DetailTitle.
func (b *Browser) DetailShortTitle() string { return b.detailTitle(true) }

func (b *Browser) detailTitle(short bool) string {
	b.ensure()
	id, ok := b.Detail.Entity()
	if !ok {
		return ""
	}
	row := b.Cat.Entity(id).Row
	src, page := b.Cat.SourceBadge(row.Source), " p"
	if info, ok := b.Cat.Source(row.Source); ok && info.Name != "" && !short {
		src, page = info.Name, ", p. "
	}
	t := row.Name + " · " + src
	if row.Page > 0 {
		t += page + strconv.Itoa(row.Page)
	}
	if b.ShowingLore() {
		t += " · lore"
	}
	return t
}

// ListView draws the list.
func (b *Browser) ListView(w, h int, focused bool) string {
	b.ensure()
	return b.List.View(w, h, focused)
}

var (
	footerStyle  = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	footerActive = lipgloss.NewStyle().Foreground(lipgloss.BrightCyan).Bold(true)
)

// DetailView draws the detail, with the versions footer on the last line
// when the group has other versions.
func (b *Browser) DetailView(w, h int) string {
	b.ensure()
	footer := b.footer(w)
	if footer == "" || h < 4 {
		return b.Detail.View(w, h)
	}
	body := b.Detail.View(w, h-1)
	if body == "" {
		return strings.Repeat("\n", h-1) + footer
	}
	lines := strings.Count(body, "\n") + 1
	return body + strings.Repeat("\n", h-lines) + footer
}

// footer is "Versions: ▸XMM'25 · MM'14 (Goblin)  v/V" or "" for a single
// version.
func (b *Browser) footer(w int) string {
	r, ok := b.List.Selected()
	if !ok {
		return ""
	}
	vs := b.Cat.Versions(r.Group)
	if len(vs) < 2 {
		return ""
	}
	cur, _ := b.Current()
	name := b.Cat.Entity(cur).Row.Name
	parts := make([]string, len(vs))
	for i, id := range vs {
		row := b.Cat.Entity(id).Row
		p := b.Cat.SourceBadge(row.Source)
		if row.Name != name {
			p += " (" + row.Name + ")"
		}
		if id == cur {
			parts[i] = footerActive.Render("▸" + p)
		} else {
			parts[i] = footerStyle.Render(p)
		}
	}
	s := footerStyle.Render("Versions: ") + strings.Join(parts, footerStyle.Render(" · "))
	return spread(ansi.Truncate(s, max(w-5, 1), "…"), footerStyle.Render("v/V"), w, lipgloss.NewStyle())
}

// --- version picker --------------------------------------------------------

type versionPicker struct {
	b      *Browser
	ids    []catalog.EntityID
	cursor int
}

func (b *Browser) openPicker() {
	r, ok := b.List.Selected()
	if !ok {
		return
	}
	vs := b.Cat.Versions(r.Group)
	if len(vs) < 2 {
		return
	}
	p := &versionPicker{b: b, ids: vs}
	cur, _ := b.Current()
	for i, id := range vs {
		if id == cur {
			p.cursor = i
		}
	}
	b.picker = p
}

// update handles a key; done is true when the picker closes, with the
// picked entity or nil when cancelled.
func (p *versionPicker) update(k tea.KeyPressMsg) (picked *catalog.EntityID, done bool) {
	switch {
	case key.Matches(k, ListKeys.Down), k.String() == "tab":
		p.cursor = (p.cursor + 1) % len(p.ids)
	case key.Matches(k, ListKeys.Up), k.String() == "shift+tab":
		p.cursor = (p.cursor + len(p.ids) - 1) % len(p.ids)
	case k.String() == "enter":
		return &p.ids[p.cursor], true
	case k.String() == "esc", k.String() == "q", key.Matches(k, BrowserKeys.Pick):
		return nil, true
	default:
		if n, err := strconv.Atoi(k.String()); err == nil && n >= 1 && n <= len(p.ids) {
			return &p.ids[n-1], true
		}
	}
	return nil, false
}

var (
	pickerBox   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightCyan).Padding(0, 1)
	pickerTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightCyan)
	pickerSel   = lipgloss.NewStyle().Reverse(true)
	pickerDim   = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
)

// Overlay draws the version picker, or "" when it is closed.
func (b *Browser) Overlay(w, h int) string {
	p := b.picker
	if p == nil {
		return ""
	}
	type row struct{ num, badge, year, name, kind string }
	rows := make([]row, len(p.ids))
	wid := [5]int{}
	for i, id := range p.ids {
		e := b.Cat.Entity(id).Row
		r := row{num: strconv.Itoa(i + 1), badge: b.Cat.SourceBadge(e.Source), name: e.Name}
		if s, ok := b.Cat.Source(e.Source); ok {
			if s.Year() > 0 {
				r.year = strconv.Itoa(s.Year())
			}
			r.kind = s.Kind.String()
		}
		rows[i] = r
		for j, v := range []string{r.num, r.badge, r.year, r.name, r.kind} {
			wid[j] = max(wid[j], ansi.StringWidth(v))
		}
	}
	pad := func(s string, n int) string { return s + strings.Repeat(" ", max(n-ansi.StringWidth(s), 0)) }
	maxW := max(w-4, 10)
	lines := []string{pickerTitle.Render("Versions"), ""}
	for i, r := range rows {
		l := pad(r.num, wid[0]) + "  " + pad(r.badge, wid[1]) + "  " + pad(r.year, wid[2]) + "  " + pad(r.name, wid[3]) + "  " + pickerDim.Render(pad(r.kind, wid[4]))
		l = ansi.Truncate(l, maxW, "…")
		if i == p.cursor {
			l = pickerSel.Render(ansi.Strip(l))
		}
		lines = append(lines, l)
	}
	lines = append(lines, "", pickerDim.Render(ansi.Truncate("j/k move · enter or 1-9 pick · esc cancel", maxW, "…")))
	if len(lines) > h-2 && h > 4 {
		lines = lines[:h-2]
	}
	return pickerBox.Render(strings.Join(lines, "\n"))
}
