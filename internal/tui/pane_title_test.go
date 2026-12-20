package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// T59: a title too wide for the border falls back to the short one.
func TestPaneShortTitle(t *testing.T) {
	p := Pane{ID: "detail", Title: "Goblin · Monster Manual (2014), p. 166", Short: "Goblin · MM'14 p166"}
	top := func(w int) string {
		return ansi.Strip(strings.SplitN(renderPane(Placed{Pane: p, Rect: Rect{W: w, H: 5}}, 3, "", false), "\n", 2)[0])
	}
	if got := top(60); !strings.Contains(got, "3 Goblin · Monster Manual (2014), p. 166") {
		t.Errorf("wide: %q", got)
	}
	if got := top(30); !strings.Contains(got, "3 Goblin · MM'14 p166") {
		t.Errorf("narrow: %q", got)
	}
	if got := top(14); !strings.Contains(got, "…") {
		t.Errorf("very narrow: %q", got)
	}
}
