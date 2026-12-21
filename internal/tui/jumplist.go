package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// jumpCap is how many places the jumplist remembers.
const jumpCap = 100

// jumplist is vim's jumplist: places jumped from, oldest first. pos is the
// entry being shown, or len(entries) when at a place not yet recorded.
// Going back from there records the current place first, so forward can
// return to it; jumping somewhere new from the middle drops the entries
// after pos.
type jumplist struct {
	entries []crumb
	pos     int
}

// push records here as the place a jump leaves from.
func (j *jumplist) push(here crumb) {
	j.entries = append(j.entries[:j.pos], here)
	if n := len(j.entries); n > jumpCap {
		j.entries = append([]crumb(nil), j.entries[n-jumpCap:]...)
	}
	j.pos = len(j.entries)
}

// back returns the previous place; here is saved as the current one.
func (j *jumplist) back(here crumb) (crumb, bool) {
	if j.pos == 0 {
		return crumb{}, false
	}
	if j.pos == len(j.entries) {
		j.entries = append(j.entries, here)
	} else {
		j.entries[j.pos] = here
	}
	j.pos--
	return j.entries[j.pos], true
}

// forward returns the next place, if back was used.
func (j *jumplist) forward(here crumb) (crumb, bool) {
	if j.pos >= len(j.entries)-1 {
		return crumb{}, false
	}
	j.entries[j.pos] = here
	j.pos++
	return j.entries[j.pos], true
}

// jumpsBox draws the :jumps overlay: newest first, ▸ at the current place.
func (a *App) jumpsBox() string {
	lines := []string{pickerTitle.Render("Jumps"), ""}
	es := a.jumps.entries
	if len(es) == 0 {
		lines = append(lines, pickerDim.Render("no jumps yet"))
	}
	maxW := max(a.w-6, 10)
	if a.jumps.pos == len(es) && len(es) > 0 {
		lines = append(lines, pickerSel.Render(ansi.Truncate("▸ "+a.crumbLabel(a.here()), maxW, "…")))
	}
	for i := len(es) - 1; i >= 0 && len(lines) < max(a.h-6, 3); i-- {
		l := ansi.Truncate("  "+a.crumbLabel(es[i]), maxW, "…")
		if i == a.jumps.pos {
			l = pickerSel.Render(ansi.Truncate("▸ "+a.crumbLabel(es[i]), maxW, "…"))
		}
		lines = append(lines, l)
	}
	lines = append(lines, "", pickerDim.Render("ctrl+o back · ctrl+i forward · any key closes"))
	return pickerBox.Render(strings.Join(lines, "\n"))
}
