package tui

import (
	"container/list"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
)

// Pager scrolls a rendered Doc (j/k, gg/G, Ctrl-d/u, page keys) and moves
// between its links (] and [); Enter or gd on a link follows it. Detail is
// a Pager over one entity; contexts with composed views use one directly.
type Pager struct {
	offset   int
	height   int
	pendingG bool
	doc      render.Doc // as last drawn
	link     int        // selected link group + 1; 0 = none
	seek     func(line string) bool
	drawn    bool // doc is what offset counts lines in

	// The place the user last scrolled to, and the offset as last drawn: at
	// another width the place is found again (T92), from here rather than
	// from wherever a width in between left it.
	place   render.Doc
	placeAt int
	last    int
}

// LinkKeys are the bindings for links in a detail pane.
var LinkKeys = struct{ Next, Prev, Follow key.Binding }{
	Next:   key.NewBinding(key.WithKeys("]"), key.WithHelp("] / [", "next / previous link")),
	Prev:   key.NewBinding(key.WithKeys("[")),
	Follow: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter, gd", "follow the link (esc comes back)")),
}

// FollowMsg asks the shell to show an entity in the context for its kind.
type FollowMsg struct{ Ref model.Ref }

// Follow returns a command that sends a FollowMsg.
func Follow(ref model.Ref) tea.Cmd { return func() tea.Msg { return FollowMsg{ref} } }

var linkSel = lipgloss.NewStyle().Reverse(true)

// Detail is a scrollable view of one entity's rendered Doc. The context
// supplies the renderer; rendered Docs are cached per (entity, width), so
// moving back to an entity or redrawing costs nothing.
type Detail struct {
	Pager
	// Render renders an entity at a width.
	Render func(id catalog.EntityID, width int) render.Doc
	// Mode picks what Render shows (e.g. the card or the lore, T52); it
	// is part of the cache key, so each mode's renders are kept.
	Mode int

	id    catalog.EntityID
	has   bool
	cache docCache
}

// Show switches to an entity, scrolled to the top. Rendering happens at
// the next View, so entities passed over between frames are never
// rendered.
func (d *Detail) Show(id catalog.EntityID) {
	if d.has && d.id == id {
		return
	}
	d.id, d.has = id, true
	d.Top()
}

// Clear shows nothing.
func (d *Detail) Clear() { d.has = false }

// Entity returns the entity shown.
func (d *Detail) Entity() (catalog.EntityID, bool) { return d.id, d.has }

// Invalidate drops cached renders, e.g. after a theme change.
func (d *Detail) Invalidate() { d.cache = docCache{} }

// ScrollTo puts line n of the Doc drawn next at the top (clamped then).
func (d *Pager) ScrollTo(n int) { d.offset, d.drawn = max(n, 0), false }

// Top scrolls back to the start and drops the link selection.
func (d *Pager) Top() { d.offset, d.link, d.seek, d.drawn = 0, 0, nil, false }

// Seek scrolls to the first line whose plain text matches, when the Doc is
// next drawn: where it is depends on the width (T85).
func (d *Pager) Seek(match func(line string) bool) { d.link, d.seek = 0, match }

// Offset is the first line shown.
func (d *Pager) Offset() int { return d.offset }

// Link returns the selected link's target.
func (d *Pager) Link() (model.Ref, bool) {
	gs := linkGroups(d.doc)
	if d.link < 1 || d.link > len(gs) {
		return model.Ref{}, false
	}
	return gs[d.link-1][0].Ref, true
}

// LinkIndex and SetLinkIndex save and restore the selection (0 = none).
func (d *Pager) LinkIndex() int     { return d.link }
func (d *Pager) SetLinkIndex(i int) { d.link = max(i, 0) }

// linkGroups merges a link's spans: one that wraps onto the next line is
// one link.
func linkGroups(doc render.Doc) [][]render.LinkSpan {
	var gs [][]render.LinkSpan
	for _, l := range doc.Links {
		if n := len(gs); n > 0 {
			last := gs[n-1][len(gs[n-1])-1]
			if last.Ref == l.Ref && l.Line == last.Line+1 {
				gs[n-1] = append(gs[n-1], l)
				continue
			}
		}
		gs = append(gs, []render.LinkSpan{l})
	}
	return gs
}

// moveLink selects the next (d = 1) or previous link, starting from the
// first or last visible one when none is selected, and scrolls to it.
func (d *Pager) moveLink(dir int) {
	gs := linkGroups(d.doc)
	if len(gs) == 0 {
		return
	}
	i := d.link - 1
	if d.link == 0 {
		// The first link at or below the top (or above the bottom).
		i = -1
		bottom := d.offset + max(d.height, 1)
		if dir < 0 {
			i = len(gs)
		}
		for j, g := range gs {
			if dir > 0 && g[0].Line >= d.offset {
				i = j - 1
				break
			}
			if dir < 0 && g[0].Line < bottom {
				i = j + 1
			}
		}
	}
	i += dir
	if i < 0 || i >= len(gs) {
		return
	}
	d.link = i + 1
	g := gs[i]
	if first, last := g[0].Line, g[len(g)-1].Line; first < d.offset {
		d.offset = first
	} else if h := max(d.height, 1); last >= d.offset+h {
		d.offset = last - h + 1
	}
}

// Update scrolls or moves between links. It returns a command when a link
// is followed.
func (d *Pager) Update(msg tea.KeyPressMsg) tea.Cmd {
	g := d.pendingG
	d.pendingG = false
	page := max(d.height, 1)
	switch {
	case key.Matches(msg, LinkKeys.Next):
		d.moveLink(1)
		return nil
	case key.Matches(msg, LinkKeys.Prev):
		d.moveLink(-1)
		return nil
	case key.Matches(msg, LinkKeys.Follow), g && msg.String() == "d":
		if ref, ok := d.Link(); ok {
			return Follow(ref)
		}
		return nil
	case key.Matches(msg, ListKeys.Down):
		d.offset++
	case key.Matches(msg, ListKeys.Up):
		d.offset--
	case msg.String() == "g":
		if g {
			d.offset = 0
		} else {
			d.pendingG = true
		}
	case key.Matches(msg, ListKeys.Top):
		d.offset = 0
	case key.Matches(msg, ListKeys.Bottom):
		d.offset = 1 << 30
	case key.Matches(msg, ListKeys.HalfDown):
		d.offset += page / 2
	case key.Matches(msg, ListKeys.HalfUp):
		d.offset -= page / 2
	case key.Matches(msg, ListKeys.PageDown), msg.String() == "space":
		d.offset += page
	case key.Matches(msg, ListKeys.PageUp):
		d.offset -= page
	default:
		return nil
	}
	d.offset = max(d.offset, 0) // the bottom is clamped in View, which knows the length
	return nil
}

// Doc returns the rendered Doc for the shown entity at width w.
func (d *Detail) Doc(w int) (render.Doc, bool) {
	if !d.has || w <= 0 || d.Render == nil {
		return render.Doc{}, false
	}
	k := docKey{d.id, w, d.Mode}
	if doc, ok := d.cache.get(k); ok {
		return doc, true
	}
	doc := d.Render(d.id, w)
	d.cache.put(k, doc)
	return doc, true
}

// View draws the visible part of the Doc into w×h cells.
func (d *Detail) View(w, h int) string {
	doc, ok := d.Doc(w)
	if !ok {
		return ""
	}
	return d.Pager.View(doc, h)
}

// View draws the visible part of doc in h lines.
func (d *Pager) View(doc render.Doc, h int) string {
	if h <= 0 {
		return ""
	}
	if d.drawn && d.offset != d.last {
		d.place, d.placeAt = d.doc, d.offset
	}
	if d.drawn && d.placeAt > 0 && (h != d.height || !sameDoc(d.doc, doc)) {
		if n, ok := reflowed(d.place, doc, d.placeAt); ok {
			d.offset = n
		} else { // another text
			d.drawn = false
		}
	}
	if d.seek != nil {
		for i, l := range doc.Lines {
			if d.seek(ansi.Strip(l)) {
				d.offset = i
				break
			}
		}
		d.seek, d.drawn = nil, false
	}
	if !d.drawn {
		d.place, d.placeAt = doc, d.offset
	}
	d.height, d.doc, d.drawn = h, doc, true
	d.offset = min(d.offset, max(len(doc.Lines)-h, 0))
	d.last = d.offset
	end := min(d.offset+h, len(doc.Lines))
	gs := linkGroups(doc)
	if d.link > len(gs) {
		d.link = 0
	}
	var sel []render.LinkSpan
	if d.link > 0 {
		sel = gs[d.link-1]
		// Scrolled away from the selected link: drop it.
		if sel[len(sel)-1].Line < d.offset || sel[0].Line >= end {
			d.link, sel = 0, nil
		}
	}
	if len(sel) == 0 {
		return strings.Join(doc.Lines[d.offset:end], "\n")
	}
	lines := append([]string(nil), doc.Lines[d.offset:end]...)
	for _, sp := range sel {
		if i := sp.Line - d.offset; i >= 0 && i < len(lines) {
			l := lines[i]
			lines[i] = ansi.Cut(l, 0, sp.Start) + "\x1b[0m" + linkSel.Render(ansi.Strip(ansi.Cut(l, sp.Start, sp.End))) +
				ansi.Cut(l, sp.End, ansi.StringWidth(l))
		}
	}
	return strings.Join(lines, "\n")
}

// sameDoc is whether two Docs are one render.
func sameDoc(a, b render.Doc) bool {
	return len(a.Lines) == len(b.Lines) && (len(a.Lines) == 0 || &a.Lines[0] == &b.Lines[0])
}

// reflowed is the line of b that shows what line n of a does, when b is a
// wrapped at another width: the pane slid, was zoomed, or the terminal
// changed size (T92). It counts the text before it, then looks nearby for a
// line starting the same way, as headings and paragraphs do. ok is false
// when b is another text.
func reflowed(a, b render.Doc, n int) (line int, ok bool) {
	from, to := strings.Split(a.Plain(), "\n"), strings.Split(b.Plain(), "\n")
	if len(from) != len(a.Lines) || len(to) != len(b.Lines) { // no plain text
		return n, false
	}
	n = min(n, len(from)-1)
	if n < len(to) && from[n] == to[n] {
		return n, true
	}
	squeeze := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r == ' ' || r == '─' {
				return -1
			}
			return r
		}, s)
	}
	total := func(ls []string) (sum int) {
		for _, l := range ls {
			sum += len(squeeze(l))
		}
		return sum
	}
	ta, tb := total(from), total(to)
	if ta == 0 || tb == 0 || ta*10 < tb*9 || tb*10 < ta*9 {
		return n, false
	}
	before := total(from[:n]) * tb / ta
	at, sum := len(to)-1, 0
	for i, l := range to {
		if sum += len(squeeze(l)); sum > before {
			at = i
			break
		}
	}
	start := []rune(squeeze(from[n]))
	if start = start[:min(len(start), 12)]; len(start) > 0 {
		for d := range 12 {
			for _, i := range []int{at - d, at + d} {
				if i >= 0 && i < len(to) && strings.HasPrefix(squeeze(to[i]), string(start)) {
					return i, true
				}
			}
		}
	}
	return at, true
}

// ScrollInfo returns the first visible line, the visible height and the
// Doc's length at the last View, e.g. for a scroll indicator.
func (d *Detail) ScrollInfo(w int) (offset, height, total int) {
	doc, _ := d.Doc(w)
	return d.offset, d.height, len(doc.Lines)
}

// docCache is a small LRU of rendered Docs.
type docCache struct {
	ll    *list.List
	items map[docKey]*list.Element
}

type docKey struct {
	id    catalog.EntityID
	width int
	mode  int
}

type docEntry struct {
	key docKey
	doc render.Doc
}

const docCacheSize = 64

func (c *docCache) get(k docKey) (render.Doc, bool) {
	if c.items == nil {
		return render.Doc{}, false
	}
	e, ok := c.items[k]
	if !ok {
		return render.Doc{}, false
	}
	c.ll.MoveToFront(e)
	return e.Value.(*docEntry).doc, true
}

func (c *docCache) put(k docKey, doc render.Doc) {
	if c.items == nil {
		c.ll, c.items = list.New(), map[docKey]*list.Element{}
	}
	c.items[k] = c.ll.PushFront(&docEntry{k, doc})
	for c.ll.Len() > docCacheSize {
		last := c.ll.Back()
		c.ll.Remove(last)
		delete(c.items, last.Value.(*docEntry).key)
	}
}
