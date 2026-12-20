package tui

import "charm.land/bubbles/v2/key"

// KeyMap is the central table of global keys. Contexts add their own keys
// through Context.Keys; the help overlay shows both.
type KeyMap struct {
	Quit        key.Binding
	ForceQuit   key.Binding
	Help        key.Binding
	NextPane    key.Binding
	PrevPane    key.Binding
	FocusPane   key.Binding
	Zoom        key.Binding
	Close       key.Binding
	Back        key.Binding
	JumpBack    key.Binding
	JumpForward key.Binding
	Edition     key.Binding
	Edit        key.Binding
	Command     key.Binding
}

// Keys is the global keymap.
var Keys = KeyMap{
	Quit:        key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
	ForceQuit:   key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit from anywhere")),
	Help:        key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "toggle help")),
	NextPane:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
	PrevPane:    key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous pane")),
	FocusPane:   key.NewBinding(key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("1-9", "focus pane by number")),
	Zoom:        key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "full screen: the focused pane alone; again for all")),
	Close:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close overlay")),
	Back:        key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "in a detail: back to where the link was followed from")),
	JumpBack:    key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "jump back (:jumps lists them)")),
	JumpForward: key.NewBinding(key.WithKeys("ctrl+i", "ctrl+n"), key.WithHelp("ctrl+i, ctrl+n", "jump forward")),
	Edition:     key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edition: both → 2024 → 2014 (:sources picks books)")),
	Edit:        key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "edit the card (homebrew in an unlocked pack; also :edit)")),
	Command:     key.NewBinding(key.WithKeys(":"), key.WithHelp(":", "command bar: switch context (tab completes)")),
}

// Global lists the global bindings in help order.
func (k KeyMap) Global() []key.Binding {
	return []key.Binding{k.Command, k.Help, k.NextPane, k.PrevPane, k.FocusPane, k.Zoom, k.Close, k.Back, k.JumpBack, k.JumpForward, k.Edition, k.Edit, k.Quit, k.ForceQuit}
}
