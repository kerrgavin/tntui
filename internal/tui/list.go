package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/catalog"
	"tntui/internal/search"
)

// Column is one column of a List.
type Column struct {
	Title string
	// Width is the column's width; 0 makes it flexible, sharing what the
	// fixed columns leave (at least Min).
	Width int
	Min   int
	Right bool // right-align
	// Hide drops the column when the list is narrower than this.
	Hide int
}

// List is a filterable, virtualised list of search results. It is
// kind-agnostic: the context supplies the columns, the cell text and the
// query function.
type List struct {
	Columns []Column
	// Cells fills one cell per column for a result. Called only for rows
	// on screen.
	Cells func(r search.Result) []string
	// Query runs the search for the filter text. It is called on every
	// keystroke in the filter. A non-empty message is shown instead of
	// results (e.g. a bad filter).
	Query func(text string) ([]search.Result, string)

	// Heading, if set, names the group a result is in. A heading is drawn
	// over each group's first row, and at the top for the group that's
	// scrolled past it. "" is none.
	Heading func(r search.Result) string

	results []search.Result
	message string
	cursor  int
	offset  int
	height  int // rows shown at the last View, for paging

	filter    string
	filtering bool
	pendingG  bool
}

// ListKeys are the list's bindings (also used by Detail for scrolling).
var ListKeys = struct {
	Up, Down, Top, Bottom, HalfDown, HalfUp, PageDown, PageUp, Filter, ClearFilter, Accept key.Binding
}{
	Up:          key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "up")),
	Down:        key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "down")),
	Top:         key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("gg/home", "top")),
	Bottom:      key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G/end", "bottom")),
	HalfDown:    key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "half page down")),
	HalfUp:      key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "half page up")),
	PageDown:    key.NewBinding(key.WithKeys("pgdown", "ctrl+f"), key.WithHelp("pgdn", "page down")),
	PageUp:      key.NewBinding(key.WithKeys("pgup", "ctrl+b"), key.WithHelp("pgup", "page up")),
	Filter:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter (syntax: docs/search.md)")),
	ClearFilter: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter")),
	Accept:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "keep filter, back to list")),
}

// Refresh re-runs the query, keeping the selection on the same group when
// it is still listed.
func (l *List) Refresh() {
	var keep search.Result
	had := false
	if r, ok := l.Selected(); ok {
		keep, had = r, true
	}
	l.results, l.message = l.Query(l.filter)
	l.cursor = 0
	if had && !l.filtering {
		for i, r := range l.results {
			if r.Group == keep.Group {
				l.cursor = i
				break
			}
		}
	}
	l.offset = 0
	l.clamp()
}

// Selected returns the selected result.
func (l *List) Selected() (search.Result, bool) {
	if l.cursor < 0 || l.cursor >= len(l.results) {
		return search.Result{}, false
	}
	return l.results[l.cursor], true
}

// SelectEntity moves the selection to an entity, if it is listed.
func (l *List) SelectEntity(id catalog.EntityID) bool {
	for i, r := range l.results {
		if r.Entity == id {
			l.cursor = i
			l.clamp()
			return true
		}
	}
	return false
}

// SelectGroup moves the selection to a group, if it is listed.
func (l *List) SelectGroup(g catalog.GroupID) bool {
	for i, r := range l.results {
		if r.Group == g {
			l.cursor = i
			l.clamp()
			return true
		}
	}
	return false
}

// Len returns the number of results.
func (l *List) Len() int { return len(l.results) }

// Filter returns the filter text and whether it is being edited.
func (l *List) Filter() (string, bool) { return l.filter, l.filtering }

// Filtering reports whether the filter input has the keyboard.
func (l *List) Filtering() bool { return l.filtering }

// SetFilter replaces the filter text and re-queries.
func (l *List) SetFilter(s string) {
	l.filter = s
	l.Refresh()
}

// Update handles a key. It returns true if the key was used.
func (l *List) Update(msg tea.KeyPressMsg) bool {
	if l.filtering {
		return l.updateFilter(msg)
	}
	g := l.pendingG
	l.pendingG = false
	page := max(l.height, 1)
	switch {
	case key.Matches(msg, ListKeys.Down):
		l.move(1)
	case key.Matches(msg, ListKeys.Up):
		l.move(-1)
	case msg.String() == "g":
		if g {
			l.cursor = 0
		} else {
			l.pendingG = true
		}
	case key.Matches(msg, ListKeys.Top):
		l.cursor = 0
	case key.Matches(msg, ListKeys.Bottom):
		l.cursor = len(l.results) - 1
	case key.Matches(msg, ListKeys.HalfDown):
		l.move(page / 2)
	case key.Matches(msg, ListKeys.HalfUp):
		l.move(-page / 2)
	case key.Matches(msg, ListKeys.PageDown):
		l.move(page)
	case key.Matches(msg, ListKeys.PageUp):
		l.move(-page)
	case key.Matches(msg, ListKeys.Filter):
		l.filtering = true
	case key.Matches(msg, ListKeys.ClearFilter) && l.filter != "":
		l.SetFilter("")
	default:
		return false
	}
	l.clamp()
	return true
}

func (l *List) updateFilter(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, ListKeys.ClearFilter):
		l.filtering = false
		l.SetFilter("")
		return true
	case key.Matches(msg, ListKeys.Accept):
		l.filtering = false
		return true
	case key.Matches(msg, ListKeys.Down), msg.String() == "ctrl+n":
		if msg.Text == "" { // arrows move the selection while typing
			l.move(1)
			l.clamp()
			return true
		}
	case key.Matches(msg, ListKeys.Up), msg.String() == "ctrl+p":
		if msg.Text == "" {
			l.move(-1)
			l.clamp()
			return true
		}
	case msg.String() == "ctrl+w":
		t := strings.TrimRight(l.filter, " ")
		l.SetFilter(t[:strings.LastIndex(t, " ")+1])
		return true
	case msg.String() == "ctrl+u":
		l.SetFilter("")
		return true
	case msg.Code == tea.KeyBackspace:
		if l.filter == "" {
			l.filtering = false
			return true
		}
		_, n := utf8.DecodeLastRuneInString(l.filter)
		l.SetFilter(l.filter[:len(l.filter)-n])
		return true
	}
	if msg.Text != "" {
		l.SetFilter(l.filter + msg.Text)
	}
	return true // the filter swallows every key while open
}

func (l *List) move(d int) { l.cursor += d }

func (l *List) clamp() {
	l.cursor = min(max(l.cursor, 0), max(len(l.results)-1, 0))
	if l.height > 0 {
		if l.cursor < l.offset {
			l.offset = l.cursor
		}
		if l.cursor >= l.offset+l.height {
			l.offset = l.cursor - l.height + 1
		}
	}
	l.offset = min(max(l.offset, 0), max(len(l.results)-l.height, 0))
}

var (
	listHead     = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack).Bold(true)
	listSelected = lipgloss.NewStyle().Reverse(true)
	listSelBlur  = lipgloss.NewStyle().Background(lipgloss.BrightBlack)
	listGroup    = lipgloss.NewStyle().Foreground(lipgloss.Cyan).Bold(true)
	listFilter   = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	listMessage  = lipgloss.NewStyle().Foreground(lipgloss.Red)
	listCount    = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
)

// View draws the list into w×h cells. Only rows on screen are formatted.
func (l *List) View(w, h int, focused bool) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	var lines []string
	if l.filtering || l.filter != "" {
		f := "/" + l.filter
		if l.filtering {
			f += "█"
		}
		count := listCount.Render(" " + strconv.Itoa(len(l.results)))
		lines = append(lines, spread(listFilter.Render(f), count, w, lipgloss.NewStyle()))
	}
	cols, widths := l.layout(w)
	if len(cols) > 1 && h-len(lines) > 2 {
		head := make([]string, len(cols))
		for i, c := range cols {
			head[i] = c.Title
		}
		lines = append(lines, listHead.Render(formatRow(cols, widths, head, w)))
	}
	if l.message != "" {
		lines = append(lines, listMessage.Render(ansi.Truncate(l.message, w, "…")))
		return strings.Join(lines, "\n")
	}
	if len(l.results) == 0 {
		lines = append(lines, listCount.Render("no matches"))
		return strings.Join(lines, "\n")
	}
	l.height = max(h-len(lines), 1)
	l.clamp()
	heading := func(i int) string {
		if l.Heading == nil || l.height < 2 {
			return ""
		}
		if hd := l.Heading(l.results[i]); i == l.offset || hd != l.Heading(l.results[i-1]) {
			return hd
		}
		return ""
	}
	// Headings take lines too: scroll on until the cursor's row fits.
	for ; l.offset < l.cursor; l.offset++ {
		used := 0
		for i := l.offset; i <= l.cursor; i++ {
			if used++; heading(i) != "" {
				used++
			}
		}
		if used <= l.height {
			break
		}
	}
	full := len(lines) + l.height
	for i := l.offset; i < len(l.results) && len(lines) < full; i++ {
		if hd := heading(i); hd != "" {
			if lines = append(lines, listGroup.Render(ansi.Truncate(hd, w, "…"))); len(lines) == full {
				break
			}
		}
		cells := l.Cells(l.results[i])
		picked := make([]string, len(cols))
		for j, c := range cols {
			if c.idx < len(cells) {
				picked[j] = cells[c.idx]
			}
		}
		row := formatRow(cols, widths, picked, w)
		if i == l.cursor {
			if focused {
				row = listSelected.Render(row)
			} else {
				row = listSelBlur.Render(row)
			}
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

type shownCol struct {
	Column
	idx int
}

// layout picks the columns that fit in w and their widths.
func (l *List) layout(w int) ([]shownCol, []int) {
	var cols []shownCol
	for i, c := range l.Columns {
		if c.Hide == 0 || w >= c.Hide {
			cols = append(cols, shownCol{c, i})
		}
	}
	widths := make([]int, len(cols))
	fixed, flex := 0, 0
	for i, c := range cols {
		if c.Width > 0 {
			widths[i] = c.Width
			fixed += c.Width
		} else {
			flex++
		}
		if i > 0 {
			fixed++ // gap
		}
	}
	if flex > 0 {
		share := max((w-fixed)/flex, 0)
		for i, c := range cols {
			if c.Width == 0 {
				widths[i] = max(share, c.Min)
			}
		}
	}
	return cols, widths
}

// formatRow pads/truncates cells to their widths, one space apart, clipped
// to w.
func formatRow(cols []shownCol, widths []int, cells []string, w int) string {
	var b strings.Builder
	for i, c := range cols {
		if i > 0 {
			b.WriteByte(' ')
		}
		cell := ansi.Truncate(cells[i], widths[i], "…")
		pad := strings.Repeat(" ", max(widths[i]-ansi.StringWidth(cell), 0))
		if c.Right {
			b.WriteString(pad + cell)
		} else {
			b.WriteString(cell + pad)
		}
	}
	s := ansi.Truncate(b.String(), w, "")
	if pad := w - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}
