package tui

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/catalog"
	"tntui/internal/model"
)

// The edition toggle and source picker (PLAN D3, D15). Both change what
// the catalog counts as enabled; every context then refreshes in place,
// and App.SaveFilters remembers the choice.

// cycleEdition steps both → 2024 → 2014 → both.
func (a *App) cycleEdition() {
	cat := a.reg.Catalog
	next := map[model.Edition]model.Edition{
		model.EditionUnknown: model.EditionOne,
		model.EditionOne:     model.EditionClassic,
		model.EditionClassic: model.EditionUnknown,
	}[cat.Edition()]
	cat.SetEdition(next)
	a.refreshAll()
	a.status = "showing " + editionLabel(next)
	a.saveFilters()
}

// saveFilters remembers the filters; a failure replaces the status.
func (a *App) saveFilters() {
	if a.SaveFilters == nil {
		return
	}
	if err := a.SaveFilters(); err != nil {
		a.status = "settings not saved: " + err.Error()
	}
}

func editionLabel(e model.Edition) string {
	switch e {
	case model.EditionOne:
		return "2024 only"
	case model.EditionClassic:
		return "2014 only"
	}
	return "2014 & 2024"
}

// refreshAll refreshes every context after the enabled set changed.
func (a *App) refreshAll() {
	for i := range a.reg.Len() {
		if r, ok := a.reg.At(i).(Refresher); ok {
			r.Refresh()
		}
	}
}

// filterSummary is the header's "2024 only · 12/102 sources".
func (a *App) filterSummary() string {
	cat := a.reg.Catalog
	if cat == nil {
		return "all sources"
	}
	top := cat.TopSources()
	on := 0
	for _, s := range top {
		if cat.SourceEnabled(s.ID) {
			on++
		}
	}
	src := "all sources"
	if on < len(top) {
		src = strconv.Itoa(on) + "/" + strconv.Itoa(len(top)) + " sources"
	}
	return editionLabel(cat.Edition()) + " · " + src
}

// sourcePicker is the :sources overlay: every source with a checkbox,
// grouped by kind, homebrew last. Space toggles, a/n enable/disable every source shown,
// / filters by id or name, m switches whether the user's own versions come
// first (T73). Changes apply at once.
type sourcePicker struct {
	cat       *catalog.Catalog
	all       []model.SourceInfo
	shown     []int // indices into all that match the filter
	cursor    int   // index into shown
	offset    int   // first line drawn
	height    int   // lines available at the last view
	filter    string
	filtering bool
	pendingG  bool
}

func newSourcePicker(cat *catalog.Catalog) *sourcePicker {
	p := &sourcePicker{cat: cat, all: cat.TopSources()}
	p.apply()
	return p
}

// apply re-runs the filter.
func (p *sourcePicker) apply() {
	p.shown = p.shown[:0]
	f := strings.ToLower(p.filter)
	for i, s := range p.all {
		if f == "" || strings.Contains(strings.ToLower(s.ID+" "+s.Name+" "+p.cat.SourceBadge(s.ID)), f) {
			p.shown = append(p.shown, i)
		}
	}
	p.cursor = min(max(p.cursor, 0), max(len(p.shown)-1, 0))
}

// set enables exactly the sources in on (by id).
func (p *sourcePicker) set(on map[string]bool) {
	if len(on) == len(p.all) {
		p.cat.SetEnabledSources(nil)
		return
	}
	ids := make([]string, 0, len(on))
	for id := range on {
		ids = append(ids, id)
	}
	p.cat.SetEnabledSources(ids)
}

func (p *sourcePicker) enabled() map[string]bool {
	on := map[string]bool{}
	for _, s := range p.all {
		if p.cat.SourceEnabled(s.ID) {
			on[s.ID] = true
		}
	}
	return on
}

// update handles a key: changed when the enabled sources changed, done
// when the picker closes.
func (p *sourcePicker) update(k tea.KeyPressMsg) (changed, done bool) {
	if p.filtering {
		switch k.String() {
		case "enter":
			p.filtering = false
		case "esc":
			p.filtering, p.filter = false, ""
		case "backspace":
			if r := []rune(p.filter); len(r) > 0 {
				p.filter = string(r[:len(r)-1])
			}
		default:
			if k.Text != "" {
				p.filter += k.Text
			}
		}
		p.apply()
		return false, false
	}
	g := p.pendingG
	p.pendingG = false
	page := max(p.height/2, 1)
	switch {
	case key.Matches(k, ListKeys.Down):
		p.cursor++
	case key.Matches(k, ListKeys.Up):
		p.cursor--
	case k.String() == "g":
		if g {
			p.cursor = 0
		} else {
			p.pendingG = true
		}
	case key.Matches(k, ListKeys.Top):
		p.cursor = 0
	case key.Matches(k, ListKeys.Bottom):
		p.cursor = len(p.shown) - 1
	case key.Matches(k, ListKeys.HalfDown):
		p.cursor += page
	case key.Matches(k, ListKeys.HalfUp):
		p.cursor -= page
	case k.String() == "space", k.String() == "x":
		if len(p.shown) == 0 {
			return false, false
		}
		on := p.enabled()
		id := p.all[p.shown[p.cursor]].ID
		if on[id] {
			delete(on, id)
		} else {
			on[id] = true
		}
		p.set(on)
		changed = true
	case k.String() == "a", k.String() == "n":
		on := p.enabled()
		for _, i := range p.shown {
			if k.String() == "a" {
				on[p.all[i].ID] = true
			} else {
				delete(on, p.all[i].ID)
			}
		}
		p.set(on)
		changed = true
	case k.String() == "/":
		p.filtering = true
	case k.String() == "m":
		p.cat.SetPreferMine(!p.cat.PreferMine())
		changed = true
	case k.String() == "esc" && p.filter != "":
		p.filter = ""
		p.apply()
	case k.String() == "esc", k.String() == "enter", k.String() == "q":
		return false, true
	}
	p.cursor = min(max(p.cursor, 0), max(len(p.shown)-1, 0))
	return changed, false
}

var kindTitles = map[model.SourceKind]string{
	model.SourceRulebook: "Rulebooks", model.SourceAdventure: "Adventures",
	model.SourcePlaytest: "Playtest", model.SourceUnknown: "Other",
}

// groupTitle is the picker heading a source falls under.
func groupTitle(s model.SourceInfo) string {
	if s.Homebrew() {
		return "Homebrew"
	}
	return kindTitles[s.Kind]
}

// versionsLabel says which versions come first in a group.
func versionsLabel(cat *catalog.Catalog) string {
	if cat.PreferMine() {
		return "my versions first"
	}
	return "book versions first"
}

// view draws the picker for a w×h screen.
func (p *sourcePicker) view(w, h int) string {
	inner := max(min(w-6, 76), 20)
	on := p.enabled()
	head := pickerTitle.Render("Sources") + pickerDim.Render("  "+strconv.Itoa(len(on))+"/"+strconv.Itoa(len(p.all))+" on · "+editionLabel(p.cat.Edition())+" · "+versionsLabel(p.cat))
	var filterLine string
	if p.filtering || p.filter != "" {
		filterLine = "/" + p.filter
		if p.filtering {
			filterLine += "█"
		}
	}
	// The list with group headers; cursorLine is the cursor's line.
	var body []string
	cursorLine := 0
	lastGroup := ""
	for n, i := range p.shown {
		s := p.all[i]
		if g := groupTitle(s); g != lastGroup {
			lastGroup = g
			body = append(body, pickerTitle.Render(g))
		}
		box := "[ ] "
		if on[s.ID] {
			box = "[x] "
		}
		label := p.cat.SourceBadge(s.ID)
		line := box + label + strings.Repeat(" ", max(8-ansi.StringWidth(label), 1)) + s.Name
		if y := s.Year(); y > 0 {
			line += pickerDim.Render("  " + strconv.Itoa(y))
		}
		line = ansi.Truncate(line, inner, "…")
		if n == p.cursor {
			cursorLine = len(body)
			line = pickerSel.Render(ansi.Strip(line) + strings.Repeat(" ", max(inner-ansi.StringWidth(ansi.Strip(line)), 0)))
		}
		body = append(body, line)
	}
	if len(p.shown) == 0 {
		body = append(body, pickerDim.Render("no sources match"))
	}
	fixed := 4 // title, blank, blank, hints
	if filterLine != "" {
		fixed++
	}
	// The cursor's source's licence notice, e.g. an SRD pack's CC-BY
	// attribution (T54).
	var license []string
	if p.cursor < len(p.shown) {
		if l := p.cat.License(p.all[p.shown[p.cursor]].ID); l != "" {
			license = strings.Split(ansi.Wordwrap(l, inner, " "), "\n")
			fixed += len(license) + 1
		}
	}
	p.height = max(h-4-fixed, 3) // border and padding
	if cursorLine < p.offset {
		p.offset = cursorLine
		if cursorLine > 0 && p.offset == cursorLine && !strings.HasPrefix(ansi.Strip(body[cursorLine-1]), "[") {
			p.offset-- // keep the group header in view
		}
	}
	if cursorLine >= p.offset+p.height {
		p.offset = cursorLine - p.height + 1
	}
	p.offset = min(p.offset, max(len(body)-p.height, 0))
	end := min(p.offset+p.height, len(body))

	lines := []string{head}
	if filterLine != "" {
		lines = append(lines, filterLine)
	}
	lines = append(lines, "")
	lines = append(lines, body[p.offset:end]...)
	if len(license) > 0 {
		lines = append(lines, "")
		for _, l := range license {
			lines = append(lines, pickerDim.Render(l))
		}
	}
	lines = append(lines, "", pickerDim.Render(ansi.Truncate("space toggle · a/n all/none shown · / filter · m my versions first or not · esc close", inner, "…")))
	return pickerBox.Width(inner + 4).Render(strings.Join(lines, "\n"))
}
