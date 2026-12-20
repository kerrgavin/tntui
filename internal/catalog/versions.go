package catalog

import (
	"fmt"
	"sort"
	"strings"

	"tntui/internal/model"
	"tntui/internal/pack"
)

// GroupID identifies a version group: entities that are the same thing
// printed in different sources (PLAN D12, D14).
type GroupID uint32

// sourceSlot is a source known to the catalog, with its enabled state.
type sourceSlot struct {
	info    model.SourceInfo
	enabled bool
}

// versionState is the catalog's version-group data.
type versionState struct {
	sources  []sourceSlot
	sourceIx map[string]int // lower-case source id -> index into sources
	entSrc   []int32        // per entity: index into sources, -1 if unknown

	groupOf  []GroupID    // per entity
	groups   [][]EntityID // members in display order (most preferred first)
	defaults []EntityID   // per group; noEntity when every member's source is disabled

	edition model.Edition // EditionUnknown = both editions
	// bookFirst turns off "prefer my versions" (T73): entries in homebrew
	// packs no longer come before the books' versions of the same thing.
	bookFirst bool
}

const noEntity = ^EntityID(0)

// buildVersions collects sources from the manifests, unions SameAs links
// into groups and computes defaults with every source enabled.
func (c *Catalog) buildVersions() {
	v := &c.versions
	v.sourceIx = map[string]int{}
	for _, p := range c.Packs {
		for _, s := range p.Manifest.Sources {
			if p.Manifest.Homebrew() {
				s.Group = model.GroupHomebrew // T65
			}
			key := strings.ToLower(s.ID)
			if _, dup := v.sourceIx[key]; !dup {
				v.sourceIx[key] = len(v.sources)
				v.sources = append(v.sources, sourceSlot{info: s, enabled: true})
			}
		}
	}
	n := len(c.Entities)
	v.entSrc = make([]int32, n)
	for i := range c.Entities {
		v.entSrc[i] = -1
		if ix, ok := v.sourceIx[strings.ToLower(c.Entities[i].Row.Source)]; ok {
			v.entSrc[i] = int32(ix)
		}
	}

	// Union-find over SameAs links; targets in packs that aren't loaded are
	// ignored.
	parent := make([]EntityID, n)
	for i := range parent {
		parent[i] = EntityID(i)
	}
	var find func(EntityID) EntityID
	find = func(x EntityID) EntityID {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for i := range c.Entities {
		for _, r := range c.Entities[i].Row.SameAs {
			if j, ok := c.Resolve(r); ok {
				a, b := find(EntityID(i)), find(j)
				if a != b {
					if a < b {
						parent[b] = a
					} else {
						parent[a] = b
					}
				}
			}
		}
	}

	// Groups are numbered in order of their first entity, so IDs are
	// deterministic.
	v.groupOf = make([]GroupID, n)
	rootGroup := map[EntityID]GroupID{}
	v.groups = v.groups[:0]
	for i := 0; i < n; i++ {
		root := find(EntityID(i))
		g, ok := rootGroup[root]
		if !ok {
			g = GroupID(len(v.groups))
			rootGroup[root] = g
			v.groups = append(v.groups, nil)
		}
		v.groupOf[i] = g
		v.groups[g] = append(v.groups[g], EntityID(i))
	}
	c.sortGroups()
	v.defaults = make([]EntityID, len(v.groups))
	c.recomputeDefaults()
}

// sortGroups puts each group's members in display order.
func (c *Catalog) sortGroups() {
	for _, members := range c.versions.groups {
		if len(members) > 1 {
			sort.SliceStable(members, func(a, b int) bool { return c.prefer(members[a], members[b]) })
		}
	}
}

// Mine reports whether an entity is the user's: from a homebrew pack,
// made in the app or with tntui-pack new (T73), and not imported from
// someone's 5etools homebrew file (T76).
func (c *Catalog) Mine(id EntityID) bool {
	p := c.Entities[id].Pack
	return p != nil && p.Manifest.Homebrew() && p.Manifest.CreatedBy != pack.CreatedByImport
}

// official reports whether an entity is from an official pack.
func (c *Catalog) official(id EntityID) bool {
	p := c.Entities[id].Pack
	return p == nil || !p.Manifest.Homebrew()
}

// PreferMine reports whether the user's versions come first in their
// groups (T73), as they do by default.
func (c *Catalog) PreferMine() bool { return !c.versions.bookFirst }

// Linked is the entry a link to ref opens: the one it names, or the user's
// own version of it when that's the one shown (T73).
func (c *Catalog) Linked(ref model.Ref) (EntityID, bool) {
	id, ok := c.Resolve(ref)
	if !ok {
		return 0, false
	}
	if d, ok := c.Default(c.GroupOf(id)); ok && c.Mine(d) && !c.Mine(id) && c.PreferMine() {
		return d, true
	}
	return id, true
}

// SetPreferMine puts the user's versions first in their groups, or among
// the others by the usual rules, and recomputes default versions.
func (c *Catalog) SetPreferMine(on bool) {
	if on == c.PreferMine() {
		return
	}
	c.versions.bookFirst = !on
	c.sortGroups()
	c.recomputeDefaults()
}

// Prefer reports whether a should be shown before b, among versions or
// entries of one name.
func (c *Catalog) Prefer(a, b EntityID) bool { return c.prefer(a, b) }

// prefer reports whether a should be shown before b (PLAN D15): the
// user's own version (T73, unless turned off), then an official one over
// homebrew that isn't the user's (T76), then the better source kind
// (rulebook > adventure > playtest), then the newer edition, then a core
// book (PHB, DMG, MM and their 2024 versions) over other books, then the
// newer source, then source id and entity order for determinism.
func (c *Catalog) prefer(a, b EntityID) bool {
	if !c.versions.bookFirst {
		if ma, mb := c.Mine(a), c.Mine(b); ma != mb {
			return ma
		}
	}
	if oa, ob := c.official(a), c.official(b); oa != ob {
		return oa // the books before others' homebrew (T76)
	}
	sa, sb := c.sourceInfo(a), c.sourceInfo(b)
	if ra, rb := sa.Kind.Rank(), sb.Kind.Rank(); ra != rb {
		return ra > rb
	}
	if ea, eb := c.edition(a, sa), c.edition(b, sb); ea != eb {
		return ea > eb
	}
	if ca, cb := sa.Group == "core", sb.Group == "core"; ca != cb {
		return ca
	}
	if !sa.Published.Equal(sb.Published) {
		return sa.Published.After(sb.Published)
	}
	if sa.ID != sb.ID {
		return sa.ID < sb.ID
	}
	return a < b
}

// edition is an entity's edition, or its source's when the entity has
// none. Newer editions compare greater.
func (c *Catalog) edition(id EntityID, src model.SourceInfo) model.Edition {
	if e := c.Entities[id].Row.Edition; e != model.EditionUnknown {
		return e
	}
	return src.Edition
}

func (c *Catalog) sourceInfo(id EntityID) model.SourceInfo {
	if ix := c.versions.entSrc[id]; ix >= 0 {
		return c.versions.sources[ix].info
	}
	return model.SourceInfo{ID: c.Entities[id].Row.Source}
}

// recomputeDefaults picks, for each group, the first member (in display
// order) whose source is enabled.
func (c *Catalog) recomputeDefaults() {
	v := &c.versions
	for g, members := range v.groups {
		v.defaults[g] = noEntity
		for _, id := range members {
			if c.entityEnabled(id) {
				v.defaults[g] = id
				break
			}
		}
	}
}

// EntityEnabled reports whether an entity is enabled: its source is, and
// it is of the edition chosen (if one is).
func (c *Catalog) EntityEnabled(id EntityID) bool { return c.entityEnabled(id) }

func (c *Catalog) entityEnabled(id EntityID) bool {
	if ed := c.versions.edition; ed != model.EditionUnknown {
		if e := c.Entities[id].Row.Edition; e != model.EditionUnknown && e != ed {
			return false
		}
	}
	ix := c.versions.entSrc[id]
	return ix < 0 || c.versions.sources[ix].enabled // unknown sources can't be toggled
}

// Edition is the edition shown; EditionUnknown means both.
func (c *Catalog) Edition() model.Edition { return c.versions.edition }

// SetEdition shows only one edition's entities (EditionUnknown: both) and
// recomputes default versions. Entities of no known edition always show.
func (c *Catalog) SetEdition(e model.Edition) {
	c.versions.edition = e
	c.recomputeDefaults()
}

// Sources returns every source the loaded packs hold, in manifest order.
func (c *Catalog) Sources() []model.SourceInfo {
	out := make([]model.SourceInfo, len(c.versions.sources))
	for i, s := range c.versions.sources {
		out[i] = s.info
	}
	return out
}

// Source returns a source's info.
func (c *Catalog) Source(id string) (model.SourceInfo, bool) {
	ix, ok := c.versions.sourceIx[strings.ToLower(id)]
	if !ok {
		return model.SourceInfo{}, false
	}
	return c.versions.sources[ix].info, true
}

// SetEnabledSources enables exactly the given sources (case-insensitive) and
// recomputes default versions; nil enables all. Enabling an anthology or
// boxed set (e.g. "TftYP") enables its parts.
func (c *Catalog) SetEnabledSources(ids []string) {
	c.setSources(ids)
	c.recomputeDefaults()
}

// SetFilter is SetEnabledSources and SetEdition at once, recomputing the
// defaults once.
func (c *Catalog) SetFilter(ids []string, e model.Edition) {
	c.setSources(ids)
	c.versions.edition = e
	c.recomputeDefaults()
}

// TopSources are the sources a user turns on and off: anthology and boxed
// set parts follow their parent (SetEnabledSources enables parts with
// it). Rulebooks come first, then adventures, playtests and others, then
// homebrew; by name within each.
func (c *Catalog) TopSources() []model.SourceInfo {
	all := c.Sources()
	known := map[string]bool{}
	for _, s := range all {
		known[strings.ToLower(s.ID)] = true
	}
	var top []model.SourceInfo
	for _, s := range all {
		if s.ParentID == "" || !known[strings.ToLower(s.ParentID)] {
			top = append(top, s)
		}
	}
	sort.SliceStable(top, func(i, j int) bool {
		if hi, hj := top[i].Homebrew(), top[j].Homebrew(); hi != hj {
			return hj
		}
		if ri, rj := top[i].Kind.Rank(), top[j].Kind.Rank(); ri != rj {
			return ri > rj
		}
		return strings.ToLower(top[i].Name) < strings.ToLower(top[j].Name)
	})
	return top
}

func (c *Catalog) setSources(ids []string) {
	var want map[string]bool
	if ids != nil {
		want = make(map[string]bool, len(ids))
		for _, id := range ids {
			want[strings.ToLower(id)] = true
		}
	}
	for i := range c.versions.sources {
		s := &c.versions.sources[i]
		s.enabled = want == nil || want[strings.ToLower(s.info.ID)] ||
			(s.info.ParentID != "" && want[strings.ToLower(s.info.ParentID)])
	}
}

// SourceEnabled reports whether a source is enabled. Unknown sources count
// as enabled.
func (c *Catalog) SourceEnabled(id string) bool {
	ix, ok := c.versions.sourceIx[strings.ToLower(id)]
	return !ok || c.versions.sources[ix].enabled
}

// GroupCount returns the number of version groups.
func (c *Catalog) GroupCount() int { return len(c.versions.groups) }

// GroupOf returns an entity's version group.
func (c *Catalog) GroupOf(id EntityID) GroupID { return c.versions.groupOf[id] }

// Group returns a group's members in display order: the preferred version
// first, regardless of which sources are enabled. Callers must not modify
// the slice.
func (c *Catalog) Group(g GroupID) []EntityID { return c.versions.groups[g] }

// Default returns the version to show for a group: the most preferred
// member from an enabled source. ok is false when no member's source is
// enabled, i.e. the group is hidden.
func (c *Catalog) Default(g GroupID) (EntityID, bool) {
	id := c.versions.defaults[g]
	return id, id != noEntity
}

// SourceBadge is the short label for a source in lists, titles and
// version footers, as 5etools shows it (model.SourceLabel): "PHB'24",
// "MM'14", "MPMM", "CoS". A homebrew source shows the abbreviation its
// pack gives.
func (c *Catalog) SourceBadge(src string) string {
	if info, ok := c.Source(src); ok && info.Homebrew() && info.Abbrev != "" {
		return info.Abbrev // T65
	}
	return model.SourceLabel(src)
}

// Versions returns a group's members from enabled sources, in display order
// (most preferred first).
func (c *Catalog) Versions(g GroupID) []EntityID {
	var out []EntityID
	for _, id := range c.Group(g) {
		if c.entityEnabled(id) {
			out = append(out, id)
		}
	}
	return out
}

// UpdatedAs returns the newer printings of id under another name (Drow|MM →
// Priest Acolyte|XMM, T57) that are loaded and enabled.
func (c *Catalog) UpdatedAs(id EntityID) []EntityID {
	var out []EntityID
	for _, r := range c.Entities[id].Row.UpdatedAs {
		if t, ok := c.Resolve(r); ok && c.entityEnabled(t) {
			out = append(out, t)
		}
	}
	return out
}

// Earlier returns the older entries, under another name, whose newer
// printing is id (Goblin|MM for Goblin Warrior|XMM, T59) that are enabled.
// It is UpdatedAs inverted, in load order, with one entry per version
// group: the group's default when it is among them (Path of the Totem
// Warrior is listed under both Barbarian classes).
func (c *Catalog) Earlier(id EntityID) []EntityID {
	c.earlierOnce.Do(c.buildEarlier)
	var out []EntityID
	at := map[GroupID]int{}
	for _, e := range c.earlier[id] {
		if !c.entityEnabled(e) {
			continue
		}
		g := c.GroupOf(e)
		if i, seen := at[g]; seen {
			if d, ok := c.Default(g); ok && d == e {
				out[i] = e
			}
			continue
		}
		at[g] = len(out)
		out = append(out, e)
	}
	return out
}

// buildEarlier inverts UpdatedAs. It is separate from the attachments so
// the first card doesn't wait for those: only a few hundred rows have
// UpdatedAs links.
func (c *Catalog) buildEarlier() {
	m := map[EntityID][]EntityID{}
	for i := range c.Entities {
		for _, ref := range c.Entities[i].Row.UpdatedAs {
			if t, ok := c.Resolve(ref); ok {
				m[t] = append(m[t], EntityID(i))
			}
		}
	}
	c.earlier = m
}

// CheckNewPackID reports whether id can name a new pack: a valid id
// (pack.CheckID) that is no loaded pack's id or source's, ignoring case
// (T65). known, if set, adds other ids to avoid, such as every 5etools
// source.
func (c *Catalog) CheckNewPackID(id string, known func(string) bool) error {
	if err := pack.CheckID(id); err != nil {
		return err
	}
	for _, p := range c.Packs {
		if strings.EqualFold(p.Manifest.ID, id) {
			return fmt.Errorf("pack id %q is taken by %s", id, packName(p))
		}
	}
	if s, ok := c.Source(id); ok {
		return fmt.Errorf("pack id %q is the id of source %s", id, s.Name)
	}
	if known != nil && known(id) {
		return fmt.Errorf("pack id %q is the id of a published source", id)
	}
	return nil
}
