package search

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"tntui/internal/catalog"
	"tntui/internal/model"
)

// Index searches a catalog's version groups. Build it once after the
// catalog loads; it reads the catalog's enabled sources at search time.
type Index struct {
	cat   *catalog.Catalog
	names []nameEntry
	// groupNames[g] is the range of names belonging to group g.
	groupNames [][2]int32
	sortKey    []string // per entity: folded name
	rank       []int32  // per entity: position in alphabetical order of sortKey
	// kindGroups[k] lists, in order, the groups with a version of kind k:
	// a context's query has one or two kinds, so it needn't visit the
	// others' groups (T45 added 3,500 items to every context's startup).
	kindGroups [][]catalog.GroupID
}

// nameEntry is one searchable name: an entity's name or one of its
// aliases.
type nameEntry struct {
	entity catalog.EntityID
	text   string // as displayed
	key    string // folded
	alias  bool
}

// New indexes every name and alias of every entity in c.
func New(c *catalog.Catalog) *Index {
	ix := &Index{cat: c, groupNames: make([][2]int32, c.GroupCount()), sortKey: make([]string, c.Len())}
	for i := range c.Entities {
		ix.sortKey[i] = fold(c.Entities[i].Row.Name)
	}
	order := make([]int32, c.Len())
	for i := range order {
		order[i] = int32(i)
	}
	// Leading punctuation does not count: "The Demogorgon" (quoted) sorts
	// under T, not before A. Trimmed once here, not in every comparison.
	trimmed := make([]string, c.Len())
	for i, k := range ix.sortKey {
		trimmed[i] = strings.TrimLeftFunc(k, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	slices.SortStableFunc(order, func(a, b int32) int {
		return strings.Compare(trimmed[a], trimmed[b])
	})
	ix.rank = make([]int32, c.Len())
	for pos, id := range order {
		ix.rank[id] = int32(pos)
	}
	total := c.Len()
	for i := range c.Entities {
		total += len(c.Entities[i].Row.Aliases)
	}
	ix.names = make([]nameEntry, 0, total)
	for g := 0; g < c.GroupCount(); g++ {
		start := int32(len(ix.names))
		for _, id := range c.Group(catalog.GroupID(g)) {
			row := &c.Entity(id).Row
			ix.names = append(ix.names, nameEntry{entity: id, text: row.Name, key: ix.sortKey[id]})
			for _, a := range row.Aliases {
				ix.names = append(ix.names, nameEntry{entity: id, text: a, key: fold(a), alias: true})
			}
		}
		ix.groupNames[g] = [2]int32{start, int32(len(ix.names))}
	}
	for g := 0; g < c.GroupCount(); g++ {
		var seen [64]bool
		for _, id := range c.Group(catalog.GroupID(g)) {
			k := c.Entity(id).Row.Kind
			if int(k) >= len(seen) || seen[k] {
				continue
			}
			seen[k] = true
			for len(ix.kindGroups) <= int(k) {
				ix.kindGroups = append(ix.kindGroups, nil)
			}
			ix.kindGroups[k] = append(ix.kindGroups[k], catalog.GroupID(g))
		}
	}
	return ix
}

// candidates calls fn with each group that can pass f's kinds, in group
// order.
func (ix *Index) candidates(f *filter, fn func(g catalog.GroupID)) {
	if f.anyKind || f.notKinds {
		for g := range ix.groupNames {
			fn(catalog.GroupID(g))
		}
		return
	}
	var gs []catalog.GroupID
	for _, k := range f.kindList {
		if int(k) < len(ix.kindGroups) {
			if gs == nil {
				gs = ix.kindGroups[k]
			} else {
				// A group with versions of two of the kinds is visited once.
				gs = slices.Compact(slices.Sorted(slices.Values(append(slices.Clip(gs), ix.kindGroups[k]...))))
			}
		}
	}
	for _, g := range gs {
		fn(g)
	}
}

// Result is one matching version group.
type Result struct {
	Group  catalog.GroupID
	Entity catalog.EntityID // the version to show (see Index.Search)
	Tier   Tier
	Score  int
	// Name is the name or alias that matched, and Positions the rune
	// indices in it of the matched characters, for highlighting. Both are
	// empty for an empty query.
	Name      string
	Positions []int
	// ViaOther is set when the match was on another version's name or an
	// alias rather than the shown version's own name.
	ViaOther bool
}

// Search returns the groups matching q, best first.
//
// Filters apply per version: a group is listed when at least one version
// from an enabled source passes them, and the shown version is the
// preferred such version (PLAN D15). The text matches every name and
// alias of every version, so "goblin" finds Goblin Warrior|XMM through
// Goblin|MM. Ranking is by tier (exact, prefix, word start, fuzzy), then
// fuzzy score, then matches on the shown version's own name, then
// alphabetical order. An empty text lists every visible group
// alphabetically.
func (ix *Index) Search(q Query) []Result {
	f := ix.newFilter(q)
	mt := newMatcher(q.Text)
	out := make([]Result, 0, 256)
	if q.Text == "" && f.anyKind {
		out = make([]Result, 0, len(ix.groupNames))
	}
	ix.candidates(f, func(g catalog.GroupID) {
		shown, ok := ix.shown(g, f)
		if !ok {
			return
		}
		r := Result{Group: g, Entity: shown, Tier: tierNone}
		if q.Text == "" {
			r.Tier = TierExact
			out = append(out, r)
			return
		}
		var best match
		var bestName *nameEntry
		span := ix.groupNames[g]
		for i := span[0]; i < span[1]; i++ {
			n := &ix.names[i]
			m := mt.match(n.key)
			if m.tier == tierNone {
				continue
			}
			via := n.entity != shown || n.alias
			if bestName == nil || better(m, via, best, r.ViaOther) {
				best, bestName, r.ViaOther = m, n, via
			}
		}
		if bestName == nil {
			return
		}
		r.Tier, r.Score, r.Name = best.tier, best.score, bestName.text
		r.Positions = runePositions(bestName.key, best.pos)
		out = append(out, r)
	})
	if q.Text == "" {
		return ix.alphabetical(out)
	}
	// Sort small indexes rather than Results, which are large and hold
	// pointers.
	order := make([]int32, len(out))
	for i := range order {
		order[i] = int32(i)
	}
	slices.SortFunc(order, func(i, j int32) int {
		a, b := &out[i], &out[j]
		if a.Tier != b.Tier {
			return int(a.Tier) - int(b.Tier)
		}
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if a.ViaOther != b.ViaOther {
			if a.ViaOther {
				return 1
			}
			return -1
		}
		// Alphabetical by shown name. Equal names in different kinds go
		// in kind order, so "goblin" lists the monster before the DMG's
		// Goblin species (T46); otherwise entity order, which the rank
		// already encodes.
		if ix.sortKey[a.Entity] == ix.sortKey[b.Entity] {
			if ka, kb := ix.cat.Entity(a.Entity).Row.Kind, ix.cat.Entity(b.Entity).Row.Kind; ka != kb {
				return int(ka) - int(kb)
			}
		}
		return int(ix.rank[a.Entity]) - int(ix.rank[b.Entity])
	})
	sorted := make([]Result, len(out))
	for k, i := range order {
		sorted[k] = out[i]
	}
	return sorted
}

// alphabetical orders results by their shown entity's rank: in linear
// time over all entities, or by sorting when there are few results.
func (ix *Index) alphabetical(out []Result) []Result {
	if len(out) < len(ix.rank)/16 {
		order := make([]int32, len(out))
		for i := range order {
			order[i] = int32(i)
		}
		slices.SortFunc(order, func(a, b int32) int {
			return int(ix.rank[out[a].Entity]) - int(ix.rank[out[b].Entity])
		})
		sorted := make([]Result, len(out))
		for i, j := range order {
			sorted[i] = out[j]
		}
		return sorted
	}
	slot := make([]int32, len(ix.rank))
	for i := range slot {
		slot[i] = -1
	}
	for i := range out {
		slot[ix.rank[out[i].Entity]] = int32(i)
	}
	sorted := make([]Result, 0, len(out))
	for _, i := range slot {
		if i >= 0 {
			sorted = append(sorted, out[i])
		}
	}
	return sorted
}

func better(m match, via bool, best match, bestVia bool) bool {
	if m.tier != best.tier {
		return m.tier < best.tier
	}
	if m.score != best.score {
		return m.score > best.score
	}
	return !via && bestVia
}

// runePositions converts byte offsets in s to rune indices.
func runePositions(s string, pos []int) []int {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return pos
	}
	out := make([]int, len(pos))
	for i, p := range pos {
		out[i] = utf8.RuneCountInString(s[:p])
	}
	return out
}

// filter is a Query's per-entity filters, prepared for speed.
type filter struct {
	cat      *catalog.Catalog
	kinds    [64]bool
	anyKind  bool
	notKinds bool
	kindList []model.Kind // q.Kinds, when not negated
	edition  model.Edition
	sources  map[string]bool
	facets   []Predicate
	trivial  bool // no filters beyond enabled sources
}

func (ix *Index) newFilter(q Query) *filter {
	f := &filter{cat: ix.cat, anyKind: len(q.Kinds) == 0, edition: q.Edition, facets: q.Facets}
	for _, k := range q.Kinds {
		f.kinds[k] = true
	}
	f.notKinds = q.NotKinds
	f.kindList = q.Kinds
	if q.NotKinds {
		for i := range f.kinds {
			f.kinds[i] = !f.kinds[i]
		}
	}
	if q.Sources != nil {
		f.sources = map[string]bool{}
		for _, s := range q.Sources {
			f.sources[s] = true
		}
	}
	f.trivial = f.anyKind && f.edition == model.EditionUnknown && f.sources == nil && len(f.facets) == 0
	return f
}

// shown returns the version of group g to show under f: the catalog's
// default when nothing beyond enabled sources filters, otherwise the first
// version (in display order) that passes.
func (ix *Index) shown(g catalog.GroupID, f *filter) (catalog.EntityID, bool) {
	if f.trivial {
		return ix.cat.Default(g)
	}
	for _, id := range ix.cat.Group(g) {
		if f.pass(id) {
			return id, true
		}
	}
	return 0, false
}

func (f *filter) pass(id catalog.EntityID) bool {
	row := &f.cat.Entity(id).Row
	if !f.cat.EntityEnabled(id) {
		return false
	}
	if !f.anyKind && !f.kinds[row.Kind] {
		return false
	}
	if f.edition != model.EditionUnknown && row.Edition != f.edition {
		return false
	}
	if f.sources != nil && !f.sources[strings.ToLower(row.Source)] {
		info, ok := f.cat.Source(row.Source)
		if !ok || !f.sources[strings.ToLower(info.ParentID)] {
			return false
		}
	}
	for i := range f.facets {
		if !f.facets[i].matches(row.Facet(f.facets[i].Key)) {
			return false
		}
	}
	return true
}

// Names returns every searchable name of a group's versions, for display
// ("also known as").
func (ix *Index) Names(g catalog.GroupID) []string {
	var out []string
	span := ix.groupNames[g]
	for i := span[0]; i < span[1]; i++ {
		if !slices.Contains(out, ix.names[i].text) {
			out = append(out, ix.names[i].text)
		}
	}
	return out
}
