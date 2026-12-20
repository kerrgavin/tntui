package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
)

// Reloading packs while running (T67). With Watch and Reload set, the app
// checks the packs folder every Watch (catalog.Changed, off the UI
// thread). When packs were added, removed or changed it builds a new
// catalog and contexts with Reload, also off the UI thread, then swaps
// them in: every context keeps its filter, selection (by ref), version
// and scroll, and the trail and jumplist keep working, since snapshots
// hold refs.

// ReloadMsg asks the app to reload changed packs now, e.g. after saving
// one. Changed names the pack files; nil means find out (catalog.Changed).
// Then, if set, is delivered once the reload is done (or found nothing to
// do): the editor opens the saved entry with it.
type ReloadMsg struct {
	Changed []string
	Then    tea.Msg
}

// ReloadFunc builds the registry for a reloaded catalog: old.Reload(changed),
// then the contexts on it. It runs off the UI thread and mustn't touch
// the app.
type ReloadFunc func(old *catalog.Catalog, changed []string) (*Registry, error)

// watchMsg is a finished check: changed is empty when nothing changed.
type watchMsg struct {
	cat     *catalog.Catalog // the catalog it checked against
	changed []string
}

type reloadedMsg struct {
	reg     *Registry
	changed []string
	took    time.Duration
	err     error
	then    tea.Msg
}

// firstWatch is the delay before the first check: after the first frame
// (a pack overwritten since the catalog cache was written is caught here).
const firstWatch = 300 * time.Millisecond

// Catalog returns the catalog the app shows now; it changes on reload.
func (a *App) Catalog() *catalog.Catalog { return a.reg.Catalog }

// watch checks for changed packs after d.
func (a *App) watch(d time.Duration) tea.Cmd {
	if a.Watch <= 0 || a.Reload == nil || a.reg.Catalog == nil {
		return nil
	}
	cat := a.reg.Catalog
	return tea.Tick(d, func(time.Time) tea.Msg { return watchMsg{cat, cat.Changed()} })
}

// reload starts building the new catalog and contexts.
func (a *App) reload(changed []string) tea.Cmd { return a.reloadThen(changed, nil) }

// reloadThen is reload, delivering then when done.
func (a *App) reloadThen(changed []string, then tea.Msg) tea.Cmd {
	if a.Reload == nil || a.reg.Catalog == nil {
		return nil
	}
	a.reloading = true
	cat, build := a.reg.Catalog, a.Reload
	return func() tea.Msg {
		start := time.Now()
		if changed == nil {
			changed = cat.Changed()
		}
		if len(changed) == 0 {
			return reloadedMsg{then: then}
		}
		reg, err := build(cat, changed)
		return reloadedMsg{reg, changed, time.Since(start), err, then}
	}
}

// updateReload handles the reload messages; ok is false for others.
func (a *App) updateReload(msg tea.Msg) (cmd tea.Cmd, ok bool) {
	switch msg := msg.(type) {
	case watchMsg:
		switch {
		case msg.cat != a.reg.Catalog || a.reloading:
			return nil, true // a check from before a reload; the reload re-arms
		case len(msg.changed) > 0:
			return a.reload(msg.changed), true
		}
		return a.watch(a.Watch), true
	case ReloadMsg:
		if a.reloading {
			a.waiting = append(a.waiting, msg) // until the one under way is done
			return nil, true
		}
		if a.Reload == nil {
			return deliver(msg.Then), true
		}
		return a.reloadThen(msg.Changed, msg.Then), true
	case reloadedMsg:
		a.reloading = false
		switch {
		case msg.err != nil:
			a.status = "reload failed: " + msg.err.Error()
		case msg.reg != nil:
			a.swap(msg.reg)
			a.status = reloadStatus(msg.changed, msg.took, a.reg.Catalog.Skipped)
		}
		next := a.reloadWaiting()
		if next == nil {
			next = a.watch(a.Watch)
		}
		return tea.Batch(next, deliver(msg.then)), true
	case thenMsg:
		var cmds []tea.Cmd
		for _, m := range msg {
			_, cmd := a.Update(m)
			cmds = append(cmds, cmd)
		}
		return tea.Batch(cmds...), true
	}
	return nil, false
}

// thenMsg is what several reloads done as one deliver, in order.
type thenMsg []tea.Msg

// reloadWaiting does the reloads asked for while another was under way, as
// one: adding monsters to an encounter as fast as the key repeats (T90)
// takes a few reloads rather than one each. It's nil if there are none.
func (a *App) reloadWaiting() tea.Cmd {
	if len(a.waiting) == 0 {
		return nil
	}
	var changed []string
	var then thenMsg
	all := false
	for _, m := range a.waiting {
		all = all || m.Changed == nil
		for _, c := range m.Changed {
			if !slices.Contains(changed, c) {
				changed = append(changed, c)
			}
		}
		if m.Then != nil {
			then = append(then, m.Then)
		}
	}
	a.waiting = nil
	if all {
		changed = nil // find out
	}
	if len(then) == 0 {
		return a.reload(changed)
	}
	return a.reloadThen(changed, then)
}

// deliver returns a command that delivers msg, or nil.
func deliver(msg tea.Msg) tea.Cmd {
	if msg == nil {
		return nil
	}
	return func() tea.Msg { return msg }
}

func reloadStatus(changed []string, took time.Duration, skipped []string) string {
	what := changed[0]
	if len(changed) > 1 {
		what = fmt.Sprintf("%d packs (%s, …)", len(changed), changed[0])
	}
	s := fmt.Sprintf("reloaded %s in %.0f ms", what, float64(took.Microseconds())/1000)
	if len(skipped) > 0 {
		s += " · " + strings.Join(skipped, " · ")
	}
	return s
}

// swap replaces the registry with one built on a reloaded catalog,
// carrying over the filters and each context's state; the old catalog is
// closed.
func (a *App) swap(reg *Registry) {
	old := a.reg
	if reg.Catalog != nil && old.Catalog != nil {
		reg.Catalog.CopyFilter(old.Catalog)
	}
	for i := range old.Len() {
		from, ok := old.At(i).(Stateful)
		if !ok || i >= reg.Len() || reg.At(i).Name() != old.At(i).Name() {
			continue
		}
		if to, ok := reg.At(i).(Stateful); ok {
			to.Restore(from.Snapshot())
		}
	}
	a.reg = reg
	if a.sources != nil {
		a.sources = newSourcePicker(reg.Catalog)
	}
	a.setFocus(a.Focused())
	if old.Catalog != nil && old.Catalog != reg.Catalog {
		old.Catalog.Close()
	}
}
