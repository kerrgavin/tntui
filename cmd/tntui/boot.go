package main

import (
	tea "charm.land/bubbletea/v2"

	"tntui/internal/tui"
)

// loaded is the result of loading the packs in the background.
type loaded struct {
	app *tui.App
	err error
}

// boot is the program's model until the packs are loaded: the terminal
// setup and the loading run at the same time (T41). It draws an empty
// screen, keeps the window size and any keys typed meanwhile, then hands
// over to the app and replays them.
type boot struct {
	ready <-chan loaded
	size  *tea.WindowSizeMsg
	keys  []tea.Msg // keys and status messages, replayed to the app
	err   error     // a load error, reported after the program exits
	app   *tui.App  // its catalog is closed after the program exits
}

func (b *boot) Init() tea.Cmd {
	return func() tea.Msg { return <-b.ready }
}

func (b *boot) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loaded:
		if msg.err != nil {
			b.err = msg.err
			return b, tea.Quit
		}
		app := msg.app
		b.app = app
		if b.size != nil {
			app.Update(*b.size)
		}
		cmds := []tea.Cmd{app.Init()}
		for _, k := range b.keys {
			if _, cmd := app.Update(k); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return app, tea.Batch(cmds...)
	case tea.WindowSizeMsg:
		b.size = &msg
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return b, tea.Quit
		}
		b.keys = append(b.keys, msg)
	case tui.StatusMsg:
		b.keys = append(b.keys, msg)
	}
	return b, nil
}

func (b *boot) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.WindowTitle = "tntui"
	return v
}
