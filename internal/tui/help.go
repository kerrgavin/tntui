package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tntui/internal/render"
)

var (
	helpBorder  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightCyan).Padding(0, 1)
	helpHeading = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightCyan)
	helpKey     = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	legendTheme = render.DefaultTheme()
)

// helpBox renders the help overlay from the central keymap and the current
// context's keys, clipped to fit the screen.
func (a *App) helpBox() string {
	var lines []string
	section := func(title string, bs []key.Binding) {
		var rows [][2]string
		kw := 0
		for _, b := range bs {
			if !b.Enabled() || b.Help().Key == "" {
				continue
			}
			rows = append(rows, [2]string{b.Help().Key, b.Help().Desc})
			kw = max(kw, ansi.StringWidth(b.Help().Key))
		}
		if len(rows) == 0 {
			return
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, helpHeading.Render(title))
		for _, r := range rows {
			lines = append(lines, helpKey.Render(r[0]+strings.Repeat(" ", kw-ansi.StringWidth(r[0])))+"  "+r[1])
		}
	}
	section("Global", Keys.Global())
	section(a.ctxName(), a.Context().Keys())
	section("Command bar", []key.Binding{barKeys.Complete, barKeys.Run, barKeys.Cancel})
	maxW, maxH := max(a.w-4, 1), max(a.h-2, 1)
	lines = append(lines, "", helpHeading.Render("Colours"))
	lines = append(lines, legendTheme.Legend(min(maxW, 72))...)
	if len(lines) > maxH {
		lines = append(lines[:max(maxH-1, 0)], "…")
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, maxW, "…")
	}
	return helpBorder.Render(strings.Join(lines, "\n"))
}
