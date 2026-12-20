package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
)

// Context is one screen of the app (monsters, spells, …). The shell owns
// the header, bottom bar, focus, help and command bar; a context supplies
// its panes and their content. Contexts live in a Registry and keep their
// state while another context is shown.
type Context interface {
	// Name is shown in the header and is the context's main command.
	Name() string
	// Aliases are other commands that open the context ("mon").
	Aliases() []string
	// Layout is the pane tree. Pane IDs must be unique.
	Layout() Node
	// Keys lists the context's own bindings for the help overlay.
	Keys() []key.Binding
	// Update handles a message the shell did not consume. focus is the ID
	// of the focused pane.
	Update(msg tea.Msg, focus string) (Context, tea.Cmd)
	// View renders a pane's content for a w×h interior.
	View(pane string, w, h int, focused bool) string
	// Focus shows an entity, e.g. when following a link to it, on that
	// exact version. ok is false if it can't be shown here (not loaded,
	// or its source is disabled).
	Focus(ref model.Ref) (ctx Context, cmd tea.Cmd, ok bool)
}

// Snapshot is a context's state at one moment, to come back to (Esc after
// following a link, the jumplist). Title names what was shown ("Lich").
type Snapshot struct {
	Title string
	State any // owned by the context
}

// JumpSource contexts mark some keys as jumps for the jumplist (starting a
// search). TakeJump reports whether the last key was one, and resets.
type JumpSource interface {
	TakeJump() bool
}

// Refresher contexts re-run their lists after the enabled editions or
// sources change, keeping the selection where they can.
type Refresher interface {
	Refresh()
}

// Stateful contexts can save and restore their state.
type Stateful interface {
	Snapshot() Snapshot
	Restore(Snapshot)
}

// StatusMsg shows a message in the bottom bar.
type StatusMsg string

// Status returns a command that shows a message in the bottom bar.
func Status(s string) tea.Cmd { return func() tea.Msg { return StatusMsg(s) } }

// OpenMsg switches to a context and, if Ref is set, focuses an entity in it.
// With Filter set, the context's list is filtered instead (a Filterer), and
// the switch is a step that esc (from the detail, where it lands) returns
// from, like a followed link (T50).
type OpenMsg struct {
	Context string
	Ref     *model.Ref
	Filter  string
}

// Open returns a command that sends an OpenMsg.
func Open(context string, ref *model.Ref) tea.Cmd {
	return func() tea.Msg { return OpenMsg{Context: context, Ref: ref} }
}

// OpenFiltered returns a command that opens a context with its list
// filtered: OpenFiltered("options", "ftype:ei level:<=5").
func OpenFiltered(context, filter string) tea.Cmd {
	return func() tea.Msg { return OpenMsg{Context: context, Filter: filter} }
}

// CommandMsg runs a command-bar command as if typed (Run), or opens the
// bar with Text in it to finish (the home screen, T84).
type CommandMsg struct {
	Text string
	Run  bool
}

// RunCommand returns a command that runs a command-bar command.
func RunCommand(text string) tea.Cmd {
	return func() tea.Msg { return CommandMsg{Text: text, Run: true} }
}

// Filterer is a context whose list can be filtered from outside.
type Filterer interface {
	SetFilter(string)
}

// Paster is a context with text fields of its own, which takes pasted text
// as it is (T91). Others get it as one line, typed.
type Paster interface {
	TakesPaste() bool
}

// InputCapturer is implemented by contexts that sometimes take typed text
// (a filter input). While CapturesInput is true the shell passes every key
// except Ctrl-c to the context, so "q" or ":" can be typed.
type InputCapturer interface {
	CapturesInput() bool
}

// KeyTaker contexts claim some keys before the shell acts on them: the
// digits that choose a pane, where the context wants a number (T88).
type KeyTaker interface {
	TakesKey(k tea.KeyPressMsg, focus string) bool
}

// BackPaner contexts have panes besides "detail" where Esc goes back to
// where a link was followed from: a table, which a link opens ready for a
// roll (T95).
type BackPaner interface {
	BacksFrom(focus string) bool
}

// Pather contexts name what was chosen on the way to the focused pane, for
// the header: "tables › Forest 5–10 › Roll 8" (T92). Columns that led there
// may be off screen.
type Pather interface {
	Path(focus string) []string
}

// FocusPaneMsg moves focus to a pane of the current context.
type FocusPaneMsg string

// FocusPane returns a command that focuses a pane by ID.
func FocusPane(id string) tea.Cmd { return func() tea.Msg { return FocusPaneMsg(id) } }

// Overlayer is implemented by contexts that sometimes draw a box over the
// panes (e.g. a picker). Overlay returns "" when there is none; the shell
// centres it.
type Overlayer interface {
	Overlay(w, h int) string
}
