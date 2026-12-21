package builder

import (
	_ "embed"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"tntui/internal/builder/sources"
	"tntui/internal/model"
)

// Version signals (PLAN D14): each entity records the other entities that
// are "the same thing" (SameAs), from explicit links in the data plus a
// hand-reviewed override file. The catalog unions these links into version
// groups. Same-named entities left in different groups and not reviewed in
// the overrides are reported, so new books get looked at.

//go:embed versions_overrides.yaml
var defaultOverrides []byte

// Overrides is the parsed override file.
type Overrides struct {
	Reprints []ReprintRule   `yaml:"reprints"`
	Unlink   []OverrideEntry `yaml:"unlink"`
	Group    []OverrideEntry `yaml:"group"`
	Separate []OverrideEntry `yaml:"separate"`
}

// ReprintRule says that same-named entities of Kind in a From source and in
// the To source are the same thing: a reviewed book-level reprint that the
// data doesn't link entity by entity.
type ReprintRule struct {
	Kind string   `yaml:"kind"`
	From []string `yaml:"from"`
	To   string   `yaml:"to"`
	Why  string   `yaml:"why"`

	kind model.Kind
}

// OverrideEntry is one reviewed decision about a set of refs.
type OverrideEntry struct {
	Refs []string `yaml:"refs"`
	Why  string   `yaml:"why"`

	refs []model.Ref
}

// DefaultOverrides parses the override file built into the binary.
func DefaultOverrides() (*Overrides, error) { return ParseOverrides(defaultOverrides) }

// ParseOverrides parses an override file. Refs are written
// "kind:Name|Source", e.g. "monster:Zariel|MTF".
func ParseOverrides(data []byte) (*Overrides, error) {
	var o Overrides
	if err := yaml.Unmarshal(data, &o); err != nil {
		return nil, fmt.Errorf("overrides: %w", err)
	}
	for i := range o.Reprints {
		r := &o.Reprints[i]
		k, ok := model.ParseKind(r.Kind)
		if !ok || len(r.From) == 0 || r.To == "" || strings.TrimSpace(r.Why) == "" {
			return nil, fmt.Errorf("overrides: reprint rule %+v needs a known kind, from, to and why", *r)
		}
		r.kind = k
	}
	for _, e := range o.Unlink {
		if len(e.Refs) != 2 {
			return nil, fmt.Errorf("overrides: unlink entry %v needs exactly two refs", e.Refs)
		}
	}
	for _, list := range [][]OverrideEntry{o.Unlink, o.Group, o.Separate} {
		for i := range list {
			e := &list[i]
			if strings.TrimSpace(e.Why) == "" {
				return nil, fmt.Errorf("overrides: entry %v has no why", e.Refs)
			}
			if len(e.Refs) < 1 {
				return nil, fmt.Errorf("overrides: entry %q has no refs", e.Why)
			}
			for _, s := range e.Refs {
				r, err := parseKindRef(s)
				if err != nil {
					return nil, fmt.Errorf("overrides: %w", err)
				}
				e.refs = append(e.refs, r)
			}
		}
	}
	return &o, nil
}

func parseKindRef(s string) (model.Ref, error) {
	kindName, rest, ok := strings.Cut(s, ":")
	if !ok {
		return model.Ref{}, fmt.Errorf("ref %q: want kind:Name|Source", s)
	}
	kind, ok := model.ParseKind(kindName)
	if !ok {
		return model.Ref{}, fmt.Errorf("ref %q: unknown kind %q", s, kindName)
	}
	r, err := model.ParseRef(kind, rest)
	if err != nil {
		return model.Ref{}, fmt.Errorf("ref %q: %w", s, err)
	}
	return r, nil
}

// SetSignals sets each entity's Edition and SameAs, then reports override
// refs that match nothing, separate entries that the data links anyway,
// dangling reprint links and unreviewed same-name cases.
func SetSignals(s *Store, cat *sources.Catalog, o *Overrides) []Problem {
	var problems []Problem
	for _, e := range s.All() {
		e.Edition = entityEdition(e, cat)
		e.SameAs, e.UpdatedAs = nil, nil
	}

	// An unlink whose second ref doesn't exist drops a dangling reprint link
	// (a reprintedAs naming an entity that isn't in the data).
	danglingOK := map[string]int{} // "from key\x00lower target name|source" → unlink index
	for i, entry := range o.Unlink {
		if _, ok := s.Get(entry.refs[1]); !ok {
			r := entry.refs[1]
			danglingOK[entry.refs[0].Key()+"\x00"+strings.ToLower(r.Name+"|"+r.Source)] = i
		}
	}
	usedUnlink := map[int]bool{}

	// Explicit links in the data. A variant inherits its parent's
	// reprintedAs, which describes the parent; variants get their own links
	// from linkDerived instead (D18).
	for _, e := range s.All() {
		reprints := asArray(e.Data["reprintedAs"])
		if e.VersionOf != nil {
			if parent, ok := s.Get(*e.VersionOf); ok && reflect.DeepEqual(parent.Data["reprintedAs"], e.Data["reprintedAs"]) {
				reprints = nil
			}
		}
		for _, raw := range reprints {
			if raw == nil {
				continue
			}
			target, ok, err := reprintTarget(s, e.Kind, raw)
			switch {
			case err != nil:
				if i, skip := danglingOK[e.Ref().Key()+"\x00"+strings.ToLower(reprintUID(raw))]; skip {
					usedUnlink[i] = true
					continue
				}
				problems = append(problems, Problem{Stage: "signals", Ref: e.Ref(), Msg: err.Error()})
			case ok:
				// A reprint under another name is a different entry that
				// points at its update, not a version (D14).
				if t, found := s.Get(target); found && !sameName(e.Ref().DisplayName(), t.Ref().DisplayName()) {
					e.UpdatedAs = appendRef(e.UpdatedAs, target)
				} else {
					e.SameAs = appendRef(e.SameAs, target)
				}
			}
		}
		if e.CopiedFrom != nil && strings.EqualFold(e.CopiedFrom.DisplayName(), e.Ref().DisplayName()) {
			e.SameAs = appendRef(e.SameAs, *e.CopiedFrom)
		}
	}

	// Data links the overrides reject.
	for i, entry := range o.Unlink {
		a, b := entry.refs[0], entry.refs[1]
		found := usedUnlink[i]
		for _, pair := range [][2]model.Ref{{a, b}, {b, a}} {
			if e, ok := s.Get(pair[0]); ok {
				for _, links := range []*[]model.Ref{&e.SameAs, &e.UpdatedAs} {
					for i, r := range *links {
						if r.Key() == pair[1].Key() {
							*links = append((*links)[:i:i], (*links)[i+1:]...)
							found = true
							break
						}
					}
				}
			}
		}
		if !found && loadedKind(s, a.Kind) {
			problems = append(problems, Problem{Stage: "signals", Ref: a, Msg: fmt.Sprintf("unlink: the data doesn't link %s and %s", a, b)})
		}
	}

	// Reviewed book-level reprints.
	for _, rule := range o.Reprints {
		from := map[string]bool{}
		for _, f := range rule.From {
			from[strings.ToLower(f)] = true
		}
		for _, e := range s.All() {
			if e.Kind != rule.kind || !from[strings.ToLower(e.Source)] {
				continue
			}
			target := model.Ref{Kind: e.Kind, Name: e.Name, Source: rule.To}
			if t, ok := s.Get(target); ok {
				e.SameAs = appendRef(e.SameAs, t.Ref())
			}
		}
	}

	// Overrides. A ref that matches nothing is reported only when its kind
	// was loaded at all, so partial builds stay quiet.
	reviewed := map[string]bool{}
	for li, list := range [][]OverrideEntry{o.Unlink, o.Group, o.Separate} {
		for ei, entry := range list {
			for ri, r := range entry.refs {
				reviewed[r.Key()] = true
				if li == 0 && ri == 1 && usedUnlink[ei] {
					continue // the missing target of a dangling reprint
				}
				if _, ok := s.Get(r); !ok && loadedKind(s, r.Kind) {
					problems = append(problems, Problem{Stage: "signals", Ref: r, Msg: "override names an entity that doesn't exist"})
				}
			}
		}
	}
	for _, entry := range o.Group {
		for _, r := range entry.refs {
			e, ok := s.Get(r)
			if !ok {
				continue
			}
			for _, other := range entry.refs {
				if other.Key() != r.Key() {
					e.SameAs = appendRef(e.SameAs, other)
				}
			}
		}
	}

	groups := versionGroups(s)
	if linkDerived(s, groups) {
		groups = versionGroups(s)
	}
	for _, entry := range o.Separate {
		seen := map[int]model.Ref{}
		for _, r := range entry.refs {
			if _, ok := s.Get(r); !ok {
				continue
			}
			g := groups[r.Key()]
			if prev, dup := seen[g]; dup {
				problems = append(problems, Problem{Stage: "signals", Ref: r,
					Msg: fmt.Sprintf("override says separate from %s, but the data links them", prev)})
			}
			seen[g] = r
		}
	}

	for _, bucket := range UnlinkedSameNames(s, groups, reviewed) {
		refs := make([]string, len(bucket))
		for i, r := range bucket {
			refs[i] = r.String()
		}
		problems = append(problems, Problem{Stage: "signals", Ref: bucket[0],
			Msg: "same name, not linked and not in the overrides: " + strings.Join(refs, ", ")})
	}
	return problems
}

// sameName compares names ignoring case, spaces and punctuation, so "Fey
// Touched" and "Fey-Touched" are the same name.
func sameName(a, b string) bool {
	norm := func(s string) string {
		var out []rune
		for _, r := range strings.ToLower(s) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				out = append(out, r)
			}
		}
		return string(out)
	}
	return norm(a) == norm(b)
}

func loadedKind(s *Store, k model.Kind) bool {
	for _, e := range s.All() {
		if e.Kind == k {
			return true
		}
	}
	return false
}

// linkDerived adds links that follow from existing ones, and reports
// whether it added any:
//   - same-named variants (VersionOf) of linked parents are linked;
//   - legendary groups used by linked monsters are linked.
func linkDerived(s *Store, groups map[string]int) bool {
	buckets := map[string][]*RawEntity{}
	for _, e := range s.All() {
		if e.VersionOf != nil {
			if k := sameNameKey(e.Ref()); k != "" {
				b := fmt.Sprintf("variant %d %s", groups[e.VersionOf.Key()], k)
				buckets[b] = append(buckets[b], e)
			}
		}
		if e.Kind == model.KindMonster && e.VersionOf == nil {
			lg, ok := e.Data["legendaryGroup"].(map[string]any)
			if !ok {
				continue
			}
			ref := model.Ref{Kind: model.KindLegendaryGroup, Name: stringOf(lg["name"]), Source: stringOf(lg["source"])}
			if g, ok := s.Get(ref); ok {
				b := fmt.Sprintf("legendary %d", groups[e.Ref().Key()])
				buckets[b] = append(buckets[b], g)
			}
		}
	}
	added := false
	for _, k := range sortedKeys(buckets) {
		list := buckets[k]
		for _, a := range list {
			for _, b := range list {
				if a != b && groups[a.Ref().Key()] != groups[b.Ref().Key()] {
					before := len(a.SameAs)
					a.SameAs = appendRef(a.SameAs, b.Ref())
					added = added || len(a.SameAs) != before
				}
			}
		}
	}
	return added
}

// entityEdition is the entity's own "edition" field, else its source's.
func entityEdition(e *RawEntity, cat *sources.Catalog) model.Edition {
	if s, ok := e.Data["edition"].(string); ok {
		if ed, ok := model.ParseEdition(s); ok {
			return ed
		}
	}
	if cat != nil {
		if info, ok := cat.Lookup(e.Source); ok {
			return info.Edition
		}
	}
	return model.EditionUnknown
}

// reprintUID returns a reprintedAs entry's "Name|Source".
func reprintUID(raw any) string {
	if m, ok := raw.(map[string]any); ok {
		return stringOf(m["uid"])
	}
	return stringOf(raw)
}

// itemFamily are the kinds a reprint link tagged "item" may point at.
var itemFamily = []model.Kind{model.KindItem, model.KindBaseItem, model.KindMagicVariant}

// reprintTarget resolves one reprintedAs entry: "Name|Source" of the same
// kind, or {uid, tag} naming another kind. ok is false (with no error) for
// targets of kinds the tool doesn't model, such as hazards.
func reprintTarget(s *Store, kind model.Kind, raw any) (model.Ref, bool, error) {
	uid, tag := "", ""
	switch v := raw.(type) {
	case string:
		uid = v
	case map[string]any:
		uid, tag = stringOf(v["uid"]), stringOf(v["tag"])
	}
	if uid == "" {
		return model.Ref{}, false, fmt.Errorf("reprintedAs entry %v has no uid", raw)
	}
	kinds := []model.Kind{kind}
	if tag != "" {
		k, ok := model.ParseKind(tag)
		if !ok {
			return model.Ref{}, false, nil // a kind we don't model, e.g. hazard
		}
		kinds = []model.Kind{k}
	}
	if kinds[0] == model.KindItem || kinds[0] == model.KindBaseItem || kinds[0] == model.KindMagicVariant {
		kinds = itemFamily
	}
	var first model.Ref
	for i, k := range kinds {
		r, err := parseReprintUID(k, uid)
		if err != nil {
			return model.Ref{}, false, fmt.Errorf("reprintedAs %q: %w", uid, err)
		}
		if i == 0 {
			first = r
		}
		if e, ok := s.Get(r); ok {
			return e.Ref(), true, nil
		}
	}
	return model.Ref{}, false, fmt.Errorf("reprintedAs %s: no such %s", first, first.Kind)
}

// parseReprintUID parses a reprint uid. Subclasses are written
// "Short|Class|ClassSource|Source"; everything else "Name|Source".
func parseReprintUID(kind model.Kind, uid string) (model.Ref, error) {
	if kind == model.KindSubclass {
		parts := strings.Split(uid, "|")
		for len(parts) < 4 {
			parts = append(parts, "")
		}
		return model.SubclassRef(parts[0], parts[1], parts[2], parts[3]), nil
	}
	return model.ParseRef(kind, uid)
}

func appendRef(list []model.Ref, r model.Ref) []model.Ref {
	for _, x := range list {
		if x.Key() == r.Key() {
			return list
		}
	}
	return append(list, r)
}

// versionGroups numbers the version groups: entities connected by SameAs in
// either direction share a number.
func versionGroups(s *Store) map[string]int {
	parent := map[string]string{}
	var find func(string) string
	find = func(k string) string {
		if p, ok := parent[k]; ok && p != k {
			root := find(p)
			parent[k] = root
			return root
		}
		parent[k] = k
		return k
	}
	for _, e := range s.All() {
		k := e.Ref().Key()
		find(k)
		for _, r := range e.SameAs {
			if _, ok := s.Get(r); ok {
				parent[find(r.Key())] = find(k)
			}
		}
	}
	ids := map[string]int{}
	out := map[string]int{}
	for _, e := range s.All() {
		k := e.Ref().Key()
		root := find(k)
		if _, ok := ids[root]; !ok {
			ids[root] = len(ids)
		}
		out[k] = ids[root]
	}
	return out
}

// sameNameKey is the key under which entities count as "the same name", or
// "" for kinds that aren't checked. Subclasses compare short name and class;
// class and subclass features are versioned with their class, so they are
// not checked on their own.
func sameNameKey(r model.Ref) string {
	switch r.Kind {
	case model.KindClassFeature, model.KindSubclassFeature:
		return ""
	case model.KindSubclass:
		parts := strings.SplitN(r.Name, "|", 3)
		if len(parts) < 2 {
			return ""
		}
		return r.Kind.String() + ":" + model.NameKey(parts[0]) + "|" + model.NameKey(parts[1])
	}
	return r.Kind.String() + ":" + model.NameKey(r.Name)
}

// UnlinkedSameNames returns, sorted, each set of same-named entities that
// spans more than one version group where some group has no member that an
// override mentions. (A group counts as reviewed once any member is: an
// entity that joins it through a data link needs no new entry.)
func UnlinkedSameNames(s *Store, groups map[string]int, reviewed map[string]bool) [][]model.Ref {
	buckets := map[string][]model.Ref{}
	for _, e := range s.All() {
		if k := sameNameKey(e.Ref()); k != "" {
			buckets[k] = append(buckets[k], e.Ref())
		}
	}
	var out [][]model.Ref
	for _, k := range sortedKeys(buckets) {
		refs := buckets[k]
		groupReviewed := map[int]bool{}
		for _, r := range refs {
			g := groups[r.Key()]
			groupReviewed[g] = groupReviewed[g] || reviewed[r.Key()]
		}
		unreviewed := false
		for _, ok := range groupReviewed {
			unreviewed = unreviewed || !ok
		}
		if len(groupReviewed) > 1 && unreviewed {
			sort.Slice(refs, func(i, j int) bool { return refs[i].Source < refs[j].Source })
			out = append(out, refs)
		}
	}
	return out
}
