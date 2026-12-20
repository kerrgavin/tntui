package tui

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/model"
)

// Registry holds every context, in registration order, and resolves
// commands (names and aliases) to them.
type Registry struct {
	// Route names the context that shows a kind's entities, for links;
	// "" if none does.
	Route func(model.Kind) string
	// Catalog, when set, enables the edition toggle and source picker.
	Catalog *catalog.Catalog
	// Commands are commands that take arguments, by their first word
	// (":new spell"). They complete in the command bar like contexts.
	Commands map[string]Command

	ctxs  []Context
	index map[string]int // lower-case name or alias → position
}

// NewRegistry registers ctxs in order. A command claimed twice keeps its
// first owner.
func NewRegistry(ctxs ...Context) *Registry {
	r := &Registry{index: map[string]int{}}
	for _, c := range ctxs {
		r.Register(c)
	}
	return r
}

// Register adds a context.
func (r *Registry) Register(c Context) {
	i := len(r.ctxs)
	r.ctxs = append(r.ctxs, c)
	for _, cmd := range append([]string{c.Name()}, c.Aliases()...) {
		cmd = strings.ToLower(cmd)
		if _, taken := r.index[cmd]; !taken {
			r.index[cmd] = i
		}
	}
}

// Hidden contexts (the editor) open only by their exact name or from
// another context, not by a prefix or completion.
type Hidden interface{ Hidden() bool }

func hidden(c Context) bool {
	h, ok := c.(Hidden)
	return ok && h.Hidden()
}

// Len returns the number of contexts.
func (r *Registry) Len() int { return len(r.ctxs) }

// At returns the context at position i.
func (r *Registry) At(i int) Context { return r.ctxs[i] }

// set stores a context's updated value.
func (r *Registry) set(i int, c Context) { r.ctxs[i] = c }

// Command is a command that takes arguments.
type Command struct {
	// Run is passed the rest of the line and the name of the context it
	// was run from.
	Run func(args, from string) tea.Cmd
	// Args, when set, offers the words that can follow the arguments
	// already typed (done), for completion.
	Args func(done []string) []string
}

// Lookup resolves a command: an exact name or alias, otherwise a prefix
// that matches exactly one context.
func (r *Registry) Lookup(cmd string) (int, bool) {
	cmd = strings.ToLower(strings.TrimSpace(cmd))
	if cmd == "" {
		return 0, false
	}
	if i, ok := r.index[cmd]; ok {
		return i, true
	}
	found := -1
	for c, i := range r.index {
		if strings.HasPrefix(c, cmd) && !hidden(r.ctxs[i]) {
			if found >= 0 && found != i {
				return 0, false
			}
			found = i
		}
	}
	return found, found >= 0
}

// Complete returns the commands starting with prefix: context names first,
// in registration order, then commands taking arguments, then aliases
// alphabetically. After a command's first word it completes the command's
// arguments instead.
func (r *Registry) Complete(prefix string) []string {
	prefix = strings.ToLower(prefix)
	if word, rest, ok := strings.Cut(prefix, " "); ok {
		return r.completeArgs(word, rest)
	}
	var names, cmds, aliases []string
	for i, c := range r.ctxs {
		if n := strings.ToLower(c.Name()); strings.HasPrefix(n, prefix) && r.index[n] == i && !hidden(c) {
			names = append(names, n)
		}
	}
	for w := range r.Commands {
		if strings.HasPrefix(w, prefix) {
			cmds = append(cmds, w)
		}
	}
	sort.Strings(cmds)
	for _, c := range r.ctxs {
		if hidden(c) {
			continue
		}
		for _, a := range c.Aliases() {
			if a = strings.ToLower(a); strings.HasPrefix(a, prefix) && !contains(aliases, a) && !contains(cmds, a) {
				aliases = append(aliases, a)
			}
		}
	}
	sort.Strings(aliases)
	return append(append(names, cmds...), aliases...)
}

// completeArgs completes the last word of a command's arguments, returning
// whole lines.
func (r *Registry) completeArgs(word, rest string) []string {
	c, ok := r.Commands[word]
	if !ok || c.Args == nil {
		return nil
	}
	done := strings.Fields(rest)
	cur := ""
	if len(done) > 0 && !strings.HasSuffix(rest, " ") {
		cur, done = done[len(done)-1], done[:len(done)-1]
	}
	line := strings.Join(append([]string{word}, done...), " ") + " "
	var out []string
	for _, a := range c.Args(done) {
		if a = strings.ToLower(a); strings.HasPrefix(a, cur) {
			out = append(out, line+a)
		}
	}
	return out
}

// commonPrefix returns the longest prefix shared by all of ss.
func commonPrefix(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	p := ss[0]
	for _, s := range ss[1:] {
		for !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
	}
	return p
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
