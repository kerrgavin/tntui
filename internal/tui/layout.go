package tui

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// A Node is part of a declarative pane layout: a Split or a Pane.
type Node interface{ node() }

// Pane is a leaf of the layout: a bordered, titled box.
type Pane struct {
	ID    string
	Title string
	// Short, if set, replaces Title when Title doesn't fit the border
	// (T59): "Goblin · MM'14 p166" for "Goblin · Monster Manual (2014), p. 166".
	Short string
}

// Split lays its items out side by side (Row) or stacked (Column).
type Split struct {
	Column bool
	Items  []Item
}

// Item is one child of a Split and its share of the space.
type Item struct {
	Size Size
	Node Node
}

// Size says how much of a split an item gets. Fixed cells come first; the
// rest is shared by Weight (default 1), but never below Min while space
// allows.
type Size struct {
	Weight int
	Min    int
	Fixed  int
}

// Slide is a row of columns that go deeper from left to right, each showing
// what's chosen in the one before (T92). Two are on screen at a time: the
// focused one and the next, or the last two, with the last one half
// as wide again as its neighbour. All of them show from All cells on. Only a layout's
// root slides.
type Slide struct {
	Items []Item
	All   int
}

// visible is the row of columns on screen when the pane with ID focus has
// the focus, w cells wide.
func (s Slide) visible(focus string, w int) Split {
	if w >= s.All || len(s.Items) < 3 {
		return Row(s.Items...)
	}
	at := 0
	for i, it := range s.Items {
		if slices.Contains(paneIDs(it.Node), focus) {
			at = i
		}
	}
	if last := len(s.Items) - 1; at == last {
		return Row(Item{Size: Size{Weight: 2}, Node: s.Items[last-1].Node}, Item{Size: Size{Weight: 3}, Node: s.Items[last].Node})
	}
	return Row(s.Items[at], s.Items[at+1])
}

// paneIDs lists the panes of n that fit a generous area, in layout order.
func paneIDs(n Node) []string {
	var ids []string
	for _, p := range Arrange(n, Rect{0, 0, 1000, 1000}) {
		ids = append(ids, p.ID)
	}
	return ids
}

func (Pane) node()  {}
func (Split) node() {}
func (Slide) node() {}

// Row and Col build splits.
func Row(items ...Item) Split { return Split{Items: items} }
func Col(items ...Item) Split { return Split{Column: true, Items: items} }

// Rect is a screen area.
type Rect struct{ X, Y, W, H int }

// Placed is a pane and where it goes.
type Placed struct {
	Pane
	Rect
}

// Arrange places every pane of n inside r, in layout order. Panes that get
// no space are dropped.
func Arrange(n Node, r Rect) []Placed {
	var out []Placed
	arrange(n, r, &out)
	return out
}

func arrange(n Node, r Rect, out *[]Placed) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	switch n := n.(type) {
	case Pane:
		*out = append(*out, Placed{n, r})
	case Slide: // the whole row; the shell picks the columns (App.arranged)
		arrange(Row(n.Items...), r, out)
	case Split:
		total := r.W
		if n.Column {
			total = r.H
		}
		sizes := make([]Size, len(n.Items))
		for i, it := range n.Items {
			sizes[i] = it.Size
		}
		pos := 0
		for i, sz := range allocate(sizes, total) {
			sub := Rect{r.X + pos, r.Y, sz, r.H}
			if n.Column {
				sub = Rect{r.X, r.Y + pos, r.W, sz}
			}
			arrange(n.Items[i].Node, sub, out)
			pos += sz
		}
	}
}

// allocate splits total cells between sizes: fixed sizes first, then
// minimums, then the remainder by weight. When space is short, later items
// lose out first, so the primary (leftmost/topmost) pane stays usable.
func allocate(sizes []Size, total int) []int {
	out := make([]int, len(sizes))
	left := total
	take := func(i, n int) {
		n = min(n, left)
		out[i] += n
		left -= n
	}
	for i, s := range sizes {
		if s.Fixed > 0 {
			take(i, s.Fixed)
		}
	}
	for i, s := range sizes {
		if s.Fixed == 0 && s.Min > 0 {
			take(i, s.Min)
		}
	}
	weight := 0
	for _, s := range sizes {
		if s.Fixed == 0 {
			weight += max(s.Weight, 1)
		}
	}
	if left <= 0 || weight == 0 {
		return out
	}
	// Each flexible item's ideal size is its weighted share of everything
	// not fixed; items already above it (because of Min) keep their size.
	flex := left
	for i, s := range sizes {
		if s.Fixed == 0 {
			flex += out[i]
		}
	}
	extra := make([]int, len(sizes))
	want := 0
	for i, s := range sizes {
		if s.Fixed == 0 {
			ideal := flex * max(s.Weight, 1) / weight
			extra[i] = max(ideal-out[i], 0)
			want += extra[i]
		}
	}
	if want > 0 {
		give := left
		for i := range sizes {
			n := extra[i] * give / want
			out[i] += n
			left -= n
		}
	}
	// Rounding leftovers go to the last flexible item.
	for i := len(sizes) - 1; i >= 0 && left > 0; i-- {
		if sizes[i].Fixed == 0 {
			out[i] += left
			left = 0
		}
	}
	return out
}

// Pane borders.
var (
	borderFocused = lipgloss.NewStyle().Foreground(lipgloss.BrightCyan)
	borderBlurred = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	titleFocused  = lipgloss.NewStyle().Foreground(lipgloss.BrightCyan).Bold(true)
	titleBlurred  = lipgloss.NewStyle().Foreground(lipgloss.White)
)

// renderPane draws a w×h box with a numbered title in the top border and
// content clipped to the inside. Boxes too small for a border show only the
// content.
func renderPane(p Placed, num int, content string, focused bool) string {
	w, h := p.W, p.H
	if w < 4 || h < 3 {
		return fitBlock(content, w, h)
	}
	bs, ts := borderBlurred, titleBlurred
	if focused {
		bs, ts = borderFocused, titleFocused
	}
	numbered := func(t string) string {
		if num > 0 && num <= 9 && t != "" {
			return strconv.Itoa(num) + " " + t
		}
		return t
	}
	title := numbered(p.Title)
	if p.Short != "" && ansi.StringWidth(title) > w-6 {
		title = numbered(p.Short)
	}
	title = ansi.Truncate(title, w-6, "…")
	var b strings.Builder
	used := 0
	b.WriteString(bs.Render("╭─"))
	if title != "" {
		b.WriteString(ts.Render(" " + title + " "))
		used = ansi.StringWidth(title) + 2
	}
	b.WriteString(bs.Render(strings.Repeat("─", max(w-3-used, 0)) + "╮"))
	side := bs.Render("│")
	for _, l := range strings.Split(fitBlock(content, w-2, h-2), "\n") {
		b.WriteString("\n" + side + l + side)
	}
	b.WriteString("\n" + bs.Render("╰"+strings.Repeat("─", w-2)+"╯"))
	return b.String()
}

// fitBlock clips or pads s to exactly w×h cells.
func fitBlock(s string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, l := range lines {
		l = ansi.Truncate(l, w, "")
		if pad := w - ansi.StringWidth(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}
