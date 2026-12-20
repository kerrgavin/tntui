package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/model"
)

// ComingSoon stands in for a context that is not built yet.
type ComingSoon struct {
	name    string
	aliases []string
}

// NewComingSoon returns a placeholder context.
func NewComingSoon(name string, aliases ...string) *ComingSoon {
	return &ComingSoon{name: name, aliases: aliases}
}

func (c *ComingSoon) Name() string        { return c.name }
func (c *ComingSoon) Aliases() []string   { return c.aliases }
func (c *ComingSoon) Keys() []key.Binding { return nil }
func (c *ComingSoon) Layout() Node        { return Pane{ID: "main", Title: c.name} }
func (c *ComingSoon) Update(tea.Msg, string) (Context, tea.Cmd) {
	return c, nil
}
func (c *ComingSoon) Focus(model.Ref) (Context, tea.Cmd, bool) { return c, nil, false }
func (c *ComingSoon) View(_ string, _, _ int, _ bool) string {
	return "The " + c.name + " context is coming soon.\n\nPress : to switch to another context."
}

// DefaultRegistry is every context of the app, the welcome screen first.
func DefaultRegistry() *Registry {
	return NewRegistry(
		NewPlaceholder(),
		NewComingSoon("monsters", "mon"),
		NewComingSoon("spells", "sp"),
		NewComingSoon("items", "it"),
		NewComingSoon("classes", "cl"),
		NewComingSoon("feats", "ft"),
		NewComingSoon("conditions", "co"),
		NewComingSoon("rules", "ru"),
	)
}
