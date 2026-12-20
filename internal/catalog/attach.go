package catalog

import (
	"sort"
	"strconv"

	"tntui/internal/model"
)

// Attachments connect children to parents across packs (PLAN §4): each
// row's Parents refs are resolved at load, so a subclass from XGE appears
// under Fighter|PHB whenever both packs are loaded. A child whose parent
// isn't loaded is an orphan: counted, never an error.
type attachState struct {
	children [][]EntityID // by parent: children, in display order
	parents  [][]EntityID // by child: parents
	orphans  []EntityID
}

func (c *Catalog) buildAttachments() {
	n := len(c.Entities)
	a := attachState{children: make([][]EntityID, n), parents: make([][]EntityID, n)}
	// Many children share a parent (a base item has a hundred specific
	// variants, T45), so each distinct ref is resolved once; Resolve builds
	// a lowercase key every time.
	type resolved struct {
		id EntityID
		ok bool
	}
	seen := map[model.Ref]resolved{}
	var withKids []EntityID
	for i := range c.Entities {
		id := EntityID(i)
		orphan := false
		for _, ref := range c.Entities[i].Row.Parents {
			r, hit := seen[ref]
			if !hit {
				r.id, r.ok = c.Resolve(ref)
				seen[ref] = r
			}
			if !r.ok {
				orphan = true
				continue
			}
			if a.children[r.id] == nil {
				withKids = append(withKids, r.id)
			}
			a.children[r.id] = append(a.children[r.id], id)
			a.parents[id] = append(a.parents[id], r.id)
		}
		if orphan {
			a.orphans = append(a.orphans, id)
		}
	}
	// Children sort by kind, then level (features), then name and source.
	// The keys carry what the comparisons need, so sorting doesn't reach
	// into the (large) rows; base items have hundreds of children (T45).
	type key struct {
		kind         model.Kind
		level        int
		name, source string
		id           EntityID
	}
	var keys []key
	for _, p := range withKids {
		kids := a.children[p]
		if len(kids) < 2 {
			continue
		}
		keys = keys[:0]
		for _, id := range kids {
			row := &c.Entities[id].Row
			k := key{kind: row.Kind, name: row.Name, source: row.Source, id: id}
			if k.kind == model.KindClassFeature || k.kind == model.KindSubclassFeature { // only these have a level
				k.level = rowLevel(row.Facet("level"))
			}
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			x, y := &keys[i], &keys[j]
			switch {
			case x.kind != y.kind:
				return x.kind < y.kind
			case x.level != y.level:
				return x.level < y.level
			case x.name != y.name:
				return x.name < y.name
			}
			return x.source < y.source
		})
		for i := range keys {
			kids[i] = keys[i].id
		}
	}
	c.attach = a
}

func rowLevel(v []string) int {
	if len(v) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(v[0])
	return n
}

// Children returns parent's children of the given kind (any kind for
// KindUnknown) from enabled sources: a class's subclasses or features, a
// subclass's features. Features come in level order.
func (c *Catalog) Children(parent EntityID, kind model.Kind) []EntityID {
	var out []EntityID
	c.attachOnce.Do(c.buildAttachments)
	if int(parent) >= len(c.attach.children) {
		return nil
	}
	for _, id := range c.attach.children[parent] {
		if (kind == model.KindUnknown || c.Entities[id].Row.Kind == kind) && c.entityEnabled(id) {
			out = append(out, id)
		}
	}
	return out
}

// Parents returns the loaded entities id attaches to.
func (c *Catalog) Parents(id EntityID) []EntityID {
	c.attachOnce.Do(c.buildAttachments)
	if int(id) >= len(c.attach.parents) {
		return nil
	}
	return c.attach.parents[id]
}

// Orphans returns the entities with a parent that isn't loaded.
func (c *Catalog) Orphans() []EntityID {
	c.attachOnce.Do(c.buildAttachments)
	return c.attach.orphans
}
