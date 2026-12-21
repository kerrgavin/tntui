package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/model"
)

// App is the root model: header, the current context's panes, bottom bar,
// the command bar and the help overlay.
type App struct {
	reg       *Registry
	cur       int               // current context's position in reg
	focus     map[string]string // focused pane ID per context name
	zoom      bool              // the focused pane alone (z)
	w, h      int
	help      bool
	bar       commandBar
	status    string
	trail     []crumb // followed links, oldest first; Esc pops one
	jumps     jumplist
	jumpsOpen bool // the :jumps overlay
	sources   *sourcePicker

	// Startup runs when the program starts (e.g. a status message).
	Startup tea.Cmd
	// SaveFilters, if set, is called after the edition or the enabled
	// sources change, to remember them (T44). An error shows in the
	// bottom bar.
	SaveFilters func() error
	// Reload and Watch reload packs that change while the app runs (T67,
	// see reload.go): Watch is how often to check; 0 never does.
	Reload    ReloadFunc
	Watch     time.Duration
	reloading bool
	waiting   []ReloadMsg // asked for meanwhile

	// Debug shows timings at the right of the bottom bar: the time from
	// Started to the first frame, then the last key's update and draw.
	Debug   bool
	Started time.Time

	firstFrame        time.Duration
	lastKey, lastDraw time.Duration
}

// New returns the app showing the first context in reg.
func New(reg *Registry) *App {
	return &App{reg: reg, focus: map[string]string{}}
}

func (a *App) Init() tea.Cmd { return tea.Batch(a.Startup, a.watch(firstWatch)) }

// Show switches to the context named name, without a jump: where the app
// starts, for tests that start elsewhere than home.
func (a *App) Show(name string) bool {
	i, ok := a.reg.Lookup(name)
	if ok {
		a.switchTo(i)
	}
	return ok
}

// Context returns the current context.
func (a *App) Context() Context { return a.reg.At(a.cur) }

// crumb is a place a link was followed from.
type crumb struct {
	ctx   int
	focus string
	snap  Snapshot
	has   bool // snap is set (the context is Stateful)
}

// here records the current place.
func (a *App) here() crumb {
	c := crumb{ctx: a.cur, focus: a.Focused()}
	if s, ok := a.Context().(Stateful); ok {
		c.snap, c.has = s.Snapshot(), true
	}
	return c
}

// goTo returns to a recorded place.
func (a *App) goTo(c crumb) {
	a.switchTo(c.ctx)
	if s, ok := a.Context().(Stateful); ok && c.has {
		s.Restore(c.snap)
	}
	a.setFocus(c.focus)
}

// follow shows ref in the context for its kind, remembering where it came
// from. Nothing changes if it can't be shown.
func (a *App) follow(ref model.Ref) tea.Cmd {
	name := ""
	if a.reg.Route != nil {
		name = a.reg.Route(ref.Kind)
	}
	i, ok := a.reg.Lookup(name)
	if name == "" || !ok {
		a.status = "no context shows " + ref.Kind.String() + " yet: " + ref.Name
		return nil
	}
	from := a.here()
	a.switchTo(i)
	ctx, cmd, ok := a.Context().Focus(ref)
	a.reg.set(a.cur, ctx)
	if !ok {
		a.goTo(from)
		a.status = "not loaded: " + ref.Name + " (" + ref.Source + ")"
		return nil
	}
	a.trail = append(a.trail, from)
	a.jumps.push(from)
	return cmd
}

// back returns to where the last link was followed from.
func (a *App) back() {
	n := len(a.trail)
	if n == 0 {
		return
	}
	c := a.trail[n-1]
	a.trail = a.trail[:n-1]
	a.goTo(c)
}

func (a *App) switchTo(i int) {
	a.cur = i
	a.setFocus(a.Focused()) // on a pane it has; laying it out also fills its list
}

func (a *App) ctxName() string { return a.Context().Name() }

// run executes a command-bar command.
func (a *App) run(cmd string) tea.Cmd {
	cmd = strings.TrimSpace(cmd)
	switch strings.ToLower(cmd) {
	case "":
		return nil
	case "q", "quit":
		return tea.Quit
	case "jumps", "ju":
		a.jumpsOpen = true
		return nil
	case "sources", "src":
		if a.reg.Catalog == nil {
			a.status = "no catalog"
		} else {
			a.sources = newSourcePicker(a.reg.Catalog)
		}
		return nil
	}
	if word, args, _ := strings.Cut(cmd, " "); a.reg.Commands != nil {
		if c, ok := a.reg.Commands[strings.ToLower(word)]; ok {
			return c.Run(strings.TrimSpace(args), a.ctxName())
		}
	}
	i, ok := a.reg.Lookup(cmd)
	if !ok {
		if cands := a.reg.Complete(strings.ToLower(cmd)); len(cands) > 1 {
			a.status = "ambiguous command: " + cmd + " (" + strings.Join(cands, ", ") + ")"
		} else {
			a.status = "unknown command: " + cmd
		}
		return nil
	}
	if i != a.cur {
		a.jumps.push(a.here())
	}
	a.trail = nil // a new start: the breadcrumbs begin here
	a.zoom = false
	a.switchTo(i)
	return nil
}

// jump moves through the jumplist (dir -1 back, +1 forward). The trail of
// followed links is left behind: the breadcrumbs start again.
func (a *App) jump(dir int) {
	var c crumb
	var ok bool
	if dir < 0 {
		c, ok = a.jumps.back(a.here())
	} else {
		c, ok = a.jumps.forward(a.here())
	}
	if !ok {
		if dir < 0 {
			a.status = "at the start of the jumplist"
		} else {
			a.status = "at the end of the jumplist"
		}
		return
	}
	a.trail = nil
	a.goTo(c)
}

// crumbLabel names a place: "monsters › Lich".
func (a *App) crumbLabel(c crumb) string {
	s := a.reg.At(c.ctx).Name()
	if c.has && c.snap.Title != "" {
		s += " › " + c.snap.Title
	}
	return s
}

// arranged is the current layout on screen: every pane the focus can be
// on, in order (Tab and the pane numbers follow it), the focused one, and
// those drawn now. A Slide's columns can be off screen, and zoomed, only the
// focused pane is drawn.
type arranged struct {
	order []Pane
	focus int // in order; -1 when nothing fits
	drawn []Placed
}

func (a *App) arranged() arranged {
	r := Rect{0, 1, a.w, max(a.h-2, 0)}
	root := a.Context().Layout()
	var out arranged
	slide, slides := root.(Slide)
	if slides && a.w < slide.All {
		for _, it := range slide.Items {
			for _, p := range Arrange(it.Node, r) {
				out.order = append(out.order, p.Pane)
			}
		}
	} else {
		for _, p := range Arrange(root, r) {
			out.order = append(out.order, p.Pane)
		}
	}
	// A pane that's gone (the terminal shrank) gives way to the last.
	out.focus = len(out.order) - 1
	want := a.focus[a.ctxName()]
	for i, p := range out.order {
		if p.ID == want || want == "" {
			out.focus = i
			break
		}
	}
	if out.focus < 0 {
		return out
	}
	focused := out.order[out.focus]
	switch {
	case a.zoomed():
		out.drawn = []Placed{{focused, r}}
	case slides:
		out.drawn = Arrange(slide.visible(focused.ID, a.w), r)
	default:
		out.drawn = Arrange(root, r)
	}
	return out
}

// zoomed is whether the focused pane has the whole screen (z). Not in the
// editor, where z is typed and the form needs its preview.
func (a *App) zoomed() bool {
	return a.zoom && !hidden(a.Context())
}

// Focused returns the ID of the focused pane ("" if none is visible).
func (a *App) Focused() string {
	l := a.arranged()
	if l.focus < 0 {
		return ""
	}
	return l.order[l.focus].ID
}

// setFocus focuses a pane by ID.
func (a *App) setFocus(id string) {
	if id != "" {
		a.focus[a.ctxName()] = id
	}
}

// moveFocus focuses the pane d after the focused one, around the ends.
func (a *App) moveFocus(d int) {
	l := a.arranged()
	if n := len(l.order); n > 0 {
		a.setFocus(l.order[((l.focus+d)%n+n)%n].ID)
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if a.Debug {
		switch msg.(type) {
		case tea.KeyPressMsg, FollowMsg:
			t := time.Now()
			defer func() { a.lastKey = time.Since(t) }()
		}
	}
	return a.update(msg)
}

func (a *App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if cmd, ok := a.updateReload(msg); ok {
		return a, cmd
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		return a, nil
	case StatusMsg:
		a.status = string(msg)
		return a, nil
	case CommandMsg:
		if msg.Run {
			return a, a.run(msg.Text)
		}
		a.bar.start()
		a.bar.text = msg.Text
		return a, nil
	case FocusPaneMsg:
		for _, p := range a.arranged().order {
			if p.ID == string(msg) {
				a.setFocus(p.ID)
			}
		}
		return a, nil
	case OpenMsg:
		i, ok := a.reg.Lookup(msg.Context)
		if !ok {
			a.status = "unknown context: " + msg.Context
			return a, nil
		}
		a.help = false
		if msg.Filter != "" {
			f, ok := a.reg.At(i).(Filterer)
			if !ok {
				a.status = msg.Context + " can't be filtered"
				return a, nil
			}
			from := a.here()
			a.switchTo(i)
			f.SetFilter(msg.Filter)
			a.trail = append(a.trail, from)
			a.jumps.push(from)
			// Land on the first match's detail, as a followed link does, so
			// esc returns; the filtered list is beside it.
			return a, FocusPane("detail")
		}
		a.switchTo(i)
		if msg.Ref == nil {
			return a, nil
		}
		ctx, cmd, ok := a.Context().Focus(*msg.Ref)
		a.reg.set(a.cur, ctx)
		if !ok {
			a.status = "not found: " + msg.Ref.Name
		}
		return a, cmd
	case FollowMsg:
		return a, a.follow(msg.Ref)
	case tea.PasteMsg:
		if p, ok := a.Context().(Paster); ok && p.TakesPaste() {
			break
		}
		// Everything else that takes text takes one line: as if typed.
		ic, ok := a.Context().(InputCapturer)
		if text := strings.Join(strings.Fields(msg.Content), " "); text != "" && (a.bar.open || ok && ic.CapturesInput()) {
			return a.update(tea.KeyPressMsg{Code: tea.KeyExtended, Text: text})
		}
		return a, nil
	case tea.KeyPressMsg:
		if key.Matches(msg, Keys.ForceQuit) {
			return a, tea.Quit
		}
		if ic, ok := a.Context().(InputCapturer); ok && ic.CapturesInput() {
			break // straight to the context
		}
		if a.bar.open {
			text := a.bar.text
			if a.bar.update(msg, a.reg) == barRun {
				return a, a.run(text)
			}
			return a, nil
		}
		a.status = ""
		if a.help {
			if key.Matches(msg, Keys.Help, Keys.Close, Keys.Quit) {
				a.help = false
			}
			return a, nil
		}
		if a.jumpsOpen {
			a.jumpsOpen = false // any key closes it
			return a, nil
		}
		if a.sources != nil {
			changed, done := a.sources.update(msg)
			if changed {
				a.refreshAll()
				a.saveFilters()
			}
			if done {
				a.sources = nil
			}
			return a, nil
		}
		if kt, ok := a.Context().(KeyTaker); ok && kt.TakesKey(msg, a.Focused()) {
			break // the context's own
		}
		switch {
		case key.Matches(msg, Keys.Back) && len(a.trail) > 0 && (a.Focused() == "detail" || backsFrom(a.Context(), a.Focused())):
			a.back()
			return a, nil
		case key.Matches(msg, Keys.Edition) && a.reg.Catalog != nil:
			a.cycleEdition()
			return a, nil
		case key.Matches(msg, Keys.Edit) && a.reg.Commands["edit"].Run != nil:
			return a, a.reg.Commands["edit"].Run("", a.ctxName())
		case key.Matches(msg, Keys.JumpBack):
			a.jump(-1)
			return a, nil
		case key.Matches(msg, Keys.JumpForward):
			a.jump(1)
			return a, nil
		case key.Matches(msg, Keys.Quit):
			return a, tea.Quit
		case key.Matches(msg, Keys.Help):
			a.help = true
			return a, nil
		case key.Matches(msg, Keys.Command):
			a.bar.start()
			return a, nil
		case key.Matches(msg, Keys.NextPane):
			a.moveFocus(1)
			return a, nil
		case key.Matches(msg, Keys.PrevPane):
			a.moveFocus(-1)
			return a, nil
		case key.Matches(msg, Keys.FocusPane):
			if ps, i := a.arranged().order, int(msg.String()[0]-'1'); i < len(ps) {
				a.setFocus(ps[i].ID)
			}
			return a, nil
		case key.Matches(msg, Keys.Zoom):
			a.zoom = !a.zoom
			return a, nil
		}
	}
	// A context can mark a key as a jump (starting a search): record the
	// place before it.
	js, isJS := a.Context().(JumpSource)
	var pre crumb
	if _, isKey := msg.(tea.KeyPressMsg); isKey && isJS {
		pre = a.here()
	}
	ctx, cmd := a.Context().Update(msg, a.Focused())
	a.reg.set(a.cur, ctx)
	if isJS && js.TakeJump() {
		a.jumps.push(pre)
	}
	return a, cmd
}

var (
	headerStyle = lipgloss.NewStyle().Background(lipgloss.Blue).Foreground(lipgloss.BrightWhite)
	headerName  = headerStyle.Bold(true)
	barStyle    = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
)

func (a *App) View() tea.View {
	v := tea.NewView(a.Render())
	v.AltScreen = true
	v.WindowTitle = "tntui · " + a.ctxName()
	return v
}

// Render draws the whole screen as a string.
func (a *App) Render() string {
	if a.w <= 0 || a.h <= 0 {
		return ""
	}
	drawStart := time.Now()
	layers := []*lipgloss.Layer{lipgloss.NewLayer(a.header())}
	l := a.arranged()
	for _, p := range l.drawn {
		i := slices.IndexFunc(l.order, func(o Pane) bool { return o.ID == p.ID })
		on := i == l.focus
		content := a.Context().View(p.ID, max(p.W-2, 0), max(p.H-2, 0), on)
		layers = append(layers, lipgloss.NewLayer(renderPane(p, i+1, content, on)).X(p.X).Y(p.Y))
	}
	if a.h >= 2 || a.bar.open {
		bottom := a.bottom()
		if a.bar.open {
			bottom = a.bar.view(a.reg, a.w)
		}
		layers = append(layers, lipgloss.NewLayer(bottom).Y(a.h-1).Z(2))
	}
	if o, ok := a.Context().(Overlayer); ok {
		if box := o.Overlay(a.w, a.h); box != "" {
			bw, bh := lipgloss.Width(box), lipgloss.Height(box)
			layers = append(layers, lipgloss.NewLayer(box).X(max((a.w-bw)/2, 0)).Y(max((a.h-bh)/2, 0)).Z(1))
		}
	}
	if a.sources != nil {
		box := a.sources.view(a.w, a.h)
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		layers = append(layers, lipgloss.NewLayer(box).X(max((a.w-bw)/2, 0)).Y(max((a.h-bh)/2, 0)).Z(3))
	}
	if a.jumpsOpen {
		box := a.jumpsBox()
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		layers = append(layers, lipgloss.NewLayer(box).X(max((a.w-bw)/2, 0)).Y(max((a.h-bh)/2, 0)).Z(3))
	}
	if a.help {
		box := a.helpBox()
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		layers = append(layers, lipgloss.NewLayer(box).X(max((a.w-bw)/2, 0)).Y(max((a.h-bh)/2, 0)).Z(3))
	}
	out := lipgloss.NewCanvas(a.w, a.h).Compose(lipgloss.NewCompositor(layers...)).Render()
	if a.Debug {
		a.lastDraw = time.Since(drawStart)
	}
	if a.firstFrame == 0 && !a.Started.IsZero() {
		a.firstFrame = time.Since(a.Started)
	}
	return out
}

// header: context name, the way to the focused pane, edition/source summary, key hints.
func (a *App) header() string {
	name := " " + a.ctxName() + " "
	if p, ok := a.Context().(Pather); ok {
		for _, s := range p.Path(a.Focused()) {
			name += "› " + s + " "
		}
	}
	left := headerName.Render(name) + headerStyle.Render("│ "+a.filterSummary()+" ")
	hints := " : command  ? help  q quit "
	if a.zoomed() {
		hints = " z all panes  ? help  q quit "
	}
	right := headerStyle.Render(hints)
	return spread(left, right, a.w, headerStyle)
}

// bottom: breadcrumbs on the left, the latest message on the right.
func (a *App) bottom() string {
	left := barStyle.Render(" " + a.Breadcrumbs())
	right := ""
	if a.status != "" {
		right = statusStyle.Render(a.status + " ")
	}
	if a.Debug {
		t := "first frame " + msText(a.firstFrame)
		if a.lastKey > 0 {
			t = "key " + msText(a.lastKey) + " · draw " + msText(a.lastDraw)
		}
		right += barStyle.Render(t + " ")
	}
	return spread(left, right, a.w, lipgloss.NewStyle())
}

// Breadcrumbs is the trail of followed links ending at the current
// context, e.g. "monsters › Lich › spells › Power Word Kill"; just the
// context's name when no link has been followed.
func (a *App) Breadcrumbs() string {
	if len(a.trail) == 0 {
		return a.ctxName()
	}
	var parts []string
	add := func(ctx Context) {
		parts = append(parts, ctx.Name())
		if s, ok := ctx.(Stateful); ok {
			if t := s.Snapshot().Title; t != "" {
				parts = append(parts, t)
			}
		}
	}
	for _, c := range a.trail {
		parts = append(parts, a.reg.At(c.ctx).Name())
		if c.has && c.snap.Title != "" {
			parts = append(parts, c.snap.Title)
		}
	}
	add(a.Context())
	return strings.Join(parts, " › ")
}

func msText(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000)
	}
	return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000)
}

// spread puts left and right at the edges of a w-wide line, truncating the
// left side first.
func spread(left, right string, w int, fill lipgloss.Style) string {
	rw := ansi.StringWidth(right)
	if rw > w {
		right, rw = ansi.Truncate(right, w, ""), w
	}
	left = ansi.Truncate(left, w-rw, "…")
	gap := w - rw - ansi.StringWidth(left)
	return left + fill.Render(strings.Repeat(" ", max(gap, 0))) + right
}

// backsFrom reports whether Esc in pane focus goes back (BackPaner).
func backsFrom(c Context, focus string) bool {
	b, ok := c.(BackPaner)
	return ok && b.BacksFrom(focus)
}
