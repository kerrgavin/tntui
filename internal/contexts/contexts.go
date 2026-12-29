// Package contexts holds the app's contexts (monsters, spells, …) and the
// registry that wires them into the TUI shell.
package contexts

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/editor"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// Env is what contexts share: the loaded catalog, its search index and the
// renderer.
type Env struct {
	Catalog  *catalog.Catalog
	Index    *search.Index
	Renderer *render.Renderer
	// Editor is the editor context (T69), which contexts open on an entry.
	Editor *editor.Editor
	// CharacterDir is the folder of character files; "" for none. It's set
	// before Registry.
	CharacterDir string

	tags map[string][]string // tagsOf's answers, by kinds
	// foundOn is the item whose "Found On:" link is being followed, so
	// :loot can choose its row (T95).
	foundOn *model.Ref
	rolls   rollLog
}

// tagsOf lists the tags (T74) on entries of the kinds, sorted, for the
// filter pane. A reload makes a new Env, so the answers can be kept.
func (env *Env) tagsOf(kinds ...model.Kind) []string {
	key := fmt.Sprint(kinds)
	if t, ok := env.tags[key]; ok {
		return t
	}
	seen := map[string]bool{}
	var out []string
	for i := range env.Catalog.Entities {
		row := &env.Catalog.Entities[i].Row
		if !slices.Contains(kinds, row.Kind) {
			continue
		}
		for _, t := range row.Facet("tags") {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	slices.Sort(out)
	if env.tags == nil {
		env.tags = map[string][]string{}
	}
	env.tags[key] = out
	return out
}

// NewEnv builds the search index and renderer for a catalog.
func NewEnv(c *catalog.Catalog) *Env {
	r := render.NewRenderer()
	env := &Env{Catalog: c, Index: search.New(c), Renderer: r, Editor: editor.New(c, r)}
	env.Editor.Characters = func() []*character.Character {
		st := character.Store{Dir: env.CharacterDir}
		st.Sync()
		var out []*character.Character
		for _, e := range st.Entries {
			if e.C != nil {
				out = append(out, e.C)
			}
		}
		return out
	}
	return env
}

// Registry returns every context, home first: the app opens on it (T84).
func Registry(env *Env) *tui.Registry {
	home := NewHome(env)
	chars := NewCharacters(env)
	reg := tui.NewRegistry(
		home,
		NewMonsters(env),
		NewSpells(env),
		NewItems(env),
		NewClasses(env),
		NewFeats(env),
		NewSpecies(env),
		NewBackgrounds(env),
		NewOptions(env),
		NewConditions(env),
		NewRules(env),
		NewEncounters(env),
		NewTables(env),
		NewLoot(env),
		NewScreen(env),
		chars,
		env.Editor,
	)
	reg.Commands = map[string]tui.Command{
		"new":    newCommand(env, chars),
		"edit":   editCommand(env, reg),
		"delete": onCard(reg, "delete", env.Editor.Delete), // T73
		"copy":   onCard(reg, "copy", env.Editor.Copy),     // T81
		"roll":   rollCommand(env),
	}
	reg.Route = func(k model.Kind) string { return linkContexts[k] }
	reg.Catalog = env.Catalog
	home.reg = reg
	return reg
}

// allColumns is how wide the terminal must be for screens whose panes slide
// (T92) to show every column.
const allColumns = 200

// linkContexts names the context a link to each kind opens in.
var linkContexts = func() map[model.Kind]string {
	m := map[model.Kind]string{
		model.KindMonster: "monsters",
		model.KindSpell:   "spells",
		model.KindFeat:    "feats",
		model.KindSpecies: "species", model.KindBackground: "backgrounds",
		model.KindOptionalFeature: "options",
		model.KindReference:       "screen",
		model.KindEncounterTable:  "tables",
		model.KindLootTable:       "loot",
		model.KindEncounter:       "encounters",
		model.KindMonsterTemplate: "monsters",
		model.KindLegendaryGroup:  "monsters", // the first monster with it (T83)
		model.KindClass:           "classes", model.KindSubclass: "classes",
		model.KindClassFeature: "classes", model.KindSubclassFeature: "classes",
	}
	for ks, name := range map[*[]model.Kind]string{&itemKinds: "items", &conditionKinds: "conditions", &ruleKinds: "rules"} {
		for _, k := range *ks {
			m[k] = name
		}
	}
	return m
}()

// browsing is implemented by contexts built on a tui.Browser.
type browsing interface{ browser() *tui.Browser }

// carding is a context whose card isn't its list's current entry: in
// :classes, the subclass chosen (T77).
type carding interface {
	card() (catalog.EntityID, bool)
}

func (m *Monsters) browser() *tui.Browser    { return m.b }
func (s *Spells) browser() *tui.Browser      { return s.b }
func (it *Items) browser() *tui.Browser      { return it.b }
func (f *Feats) browser() *tui.Browser       { return f.b }
func (s *Species) browser() *tui.Browser     { return s.b }
func (g *Backgrounds) browser() *tui.Browser { return g.b }
func (o *Options) browser() *tui.Browser     { return o.b }
func (c *Conditions) browser() *tui.Browser  { return c.b }
func (r *Rules) browser() *tui.Browser       { return r.b }
func (c *Classes) browser() *tui.Browser     { return c.b }

// Browser contexts refresh their list when editions or sources change.
func (m *Monsters) Refresh()    { m.b.Refresh() }
func (s *Spells) Refresh()      { s.b.Refresh() }
func (it *Items) Refresh()      { it.b.Refresh() }
func (f *Feats) Refresh()       { f.b.Refresh() }
func (s *Species) Refresh()     { s.b.Refresh() }
func (g *Backgrounds) Refresh() { g.b.Refresh() }
func (o *Options) Refresh()     { o.b.Refresh() }
func (c *Conditions) Refresh()  { c.b.Refresh() }
func (r *Rules) Refresh()       { r.b.Refresh() }

// Starting a search in a browser is a jump (tui.JumpSource).
func (m *Monsters) TakeJump() bool    { return m.b.TakeJump() }
func (s *Spells) TakeJump() bool      { return s.b.TakeJump() }
func (it *Items) TakeJump() bool      { return it.b.TakeJump() }
func (f *Feats) TakeJump() bool       { return f.b.TakeJump() }
func (s *Species) TakeJump() bool     { return s.b.TakeJump() }
func (g *Backgrounds) TakeJump() bool { return g.b.TakeJump() }
func (o *Options) TakeJump() bool     { return o.b.TakeJump() }
func (c *Conditions) TakeJump() bool  { return c.b.TakeJump() }
func (r *Rules) TakeJump() bool       { return r.b.TakeJump() }
func (c *Classes) TakeJump() bool     { return c.b.TakeJump() }

// Browser contexts save and restore their browser's state.
func (m *Monsters) Snapshot() tui.Snapshot    { return m.b.Snapshot() }
func (m *Monsters) Restore(s tui.Snapshot)    { m.b.Restore(s) }
func (s *Spells) Snapshot() tui.Snapshot      { return s.b.Snapshot() }
func (s *Spells) Restore(st tui.Snapshot)     { s.b.Restore(st) }
func (it *Items) Snapshot() tui.Snapshot      { return it.b.Snapshot() }
func (it *Items) Restore(s tui.Snapshot)      { it.b.Restore(s) }
func (f *Feats) Snapshot() tui.Snapshot       { return f.b.Snapshot() }
func (f *Feats) Restore(s tui.Snapshot)       { f.b.Restore(s) }
func (s *Species) Snapshot() tui.Snapshot     { return s.b.Snapshot() }
func (s *Species) Restore(st tui.Snapshot)    { s.b.Restore(st) }
func (g *Backgrounds) Snapshot() tui.Snapshot { return g.b.Snapshot() }
func (g *Backgrounds) Restore(s tui.Snapshot) { g.b.Restore(s) }
func (o *Options) Snapshot() tui.Snapshot     { return o.b.Snapshot() }
func (o *Options) Restore(s tui.Snapshot)     { o.b.Restore(s) }
func (c *Conditions) Snapshot() tui.Snapshot  { return c.b.Snapshot() }
func (c *Conditions) Restore(s tui.Snapshot)  { c.b.Restore(s) }
func (r *Rules) Snapshot() tui.Snapshot       { return r.b.Snapshot() }
func (r *Rules) Restore(s tui.Snapshot)       { r.b.Restore(s) }

// newBrowser is tui.NewBrowser with each card headed by links to the
// entity's printings under other names: newer (T57) and earlier (T59).
func newBrowser(env *Env, list *tui.List, card func(catalog.EntityID, int) render.Doc) *tui.Browser {
	b := tui.NewBrowser(env.Catalog, list, func(id catalog.EntityID, w int) render.Doc {
		return env.withVersionLinks(id, card(id, w), w)
	})
	b.Lore = env.loreCard
	return b
}

// loreCard renders an entity's lore (T52), or says it has none.
func (env *Env) loreCard(id catalog.EntityID, w int) render.Doc {
	var l body.Lore
	has, err := env.Catalog.Lore(id, &l)
	if err != nil {
		return render.Doc{Lines: []string{"could not load lore: " + err.Error()}}
	}
	lp := &l
	if !has {
		lp = nil
	}
	return env.Renderer.LoreCard(env.Catalog.Entity(id).Row.Name, lp, w)
}

// withVersionLinks heads a card with id's newer and earlier printings.
func (env *Env) withVersionLinks(id catalog.EntityID, card render.Doc, w int) render.Doc {
	return env.Renderer.WithVersionLinks(env.versionLinks(env.Catalog.UpdatedAs(id)),
		env.versionLinks(env.Catalog.Earlier(id)), card, w)
}

func (env *Env) versionLinks(ids []catalog.EntityID) []render.VersionLink {
	var out []render.VersionLink
	for _, t := range ids {
		row := &env.Catalog.Entity(t).Row
		out = append(out, render.VersionLink{Ref: row.Ref(), Name: row.Name, Badge: env.Catalog.SourceBadge(row.Source)})
	}
	return out
}

// newCommand is :new: a character, or an entry in a homebrew pack.
func newCommand(env *Env, chars *Characters) tui.Command {
	return tui.Command{Run: func(args, from string) tea.Cmd {
		if strings.EqualFold(strings.TrimSpace(args), "character") {
			return chars.New()
		}
		return env.Editor.Command(args, from)
	}, Args: func(done []string) []string {
		out := env.Editor.CommandArgs(done)
		if len(done) == 0 {
			out = append(out, "character")
		}
		return out
	}}
}

// editCommand is ":edit" (and Ctrl-e): it opens the entry the context
// shows in the editor (T78).
func editCommand(env *Env, reg *tui.Registry) tui.Command {
	return onCard(reg, "edit", env.Editor.Edit)
}

// onCard is a command acting on the card shown in the context it's run
// from: :edit, :delete, :copy.
func onCard(reg *tui.Registry, what string, run func(catalog.EntityID, string) tea.Cmd) tui.Command {
	return tui.Command{Run: func(_, from string) tea.Cmd {
		i, ok := reg.Lookup(from)
		if !ok {
			return nil
		}
		if c, ok := reg.At(i).(*Characters); ok { // files, not entries
			return c.command(what)
		}
		if c, ok := reg.At(i).(carding); ok {
			if id, ok := c.card(); ok {
				return run(id, from)
			}
		}
		c, ok := reg.At(i).(browsing)
		if !ok {
			return tui.Status("nothing to " + what + " here: open a card first")
		}
		id, ok := c.browser().Current()
		if !ok {
			return tui.Status("nothing to " + what + " here: select a card first")
		}
		return run(id, from)
	}}
}
