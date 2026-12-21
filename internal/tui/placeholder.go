package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
)

// Placeholder is a stand-in context with a list and a detail pane, used
// until real contexts exist.
type Placeholder struct {
	items  []string
	cursor int
}

var placeholderKeys = struct{ Up, Down key.Binding }{
	Up:   key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "previous item")),
	Down: key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "next item")),
}

// NewPlaceholder returns the placeholder context.
func NewPlaceholder() *Placeholder {
	return &Placeholder{items: []string{"Aboleth", "Beholder", "Goblin", "Lich", "Owlbear", "Red Dragon"}}
}

func (p *Placeholder) Name() string                             { return "welcome" }
func (p *Placeholder) Aliases() []string                        { return []string{"home"} }
func (p *Placeholder) Focus(model.Ref) (Context, tea.Cmd, bool) { return p, nil, false }

func (p *Placeholder) Layout() Node {
	return Row(
		Item{Size{Weight: 1, Min: 20}, Pane{ID: "list", Title: "List"}},
		Item{Size{Weight: 2}, Pane{ID: "detail", Title: "Detail"}},
	)
}

func (p *Placeholder) Keys() []key.Binding {
	return []key.Binding{placeholderKeys.Up, placeholderKeys.Down}
}

func (p *Placeholder) Update(msg tea.Msg, focus string) (Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && focus == "list" {
		switch {
		case key.Matches(k, placeholderKeys.Up):
			p.cursor = max(p.cursor-1, 0)
		case key.Matches(k, placeholderKeys.Down):
			p.cursor = min(p.cursor+1, len(p.items)-1)
		}
	}
	return p, nil
}

func (p *Placeholder) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		var b strings.Builder
		for i, it := range p.items {
			mark := "  "
			if i == p.cursor {
				mark = "> "
			}
			b.WriteString(mark + it + "\n")
		}
		return b.String()
	case "detail":
		return fmt.Sprintf("%s\n\nNothing to show yet: real contexts arrive in later tasks.\nPane size %d×%d.", p.items[p.cursor], w, h)
	}
	return ""
}
