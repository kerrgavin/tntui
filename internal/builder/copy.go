package builder

import (
	"fmt"
	"sort"
	"strings"

	"tntui/internal/model"
)

// This file resolves 5etools "_copy" entities: an entity that names another
// (same kind) as its base, inherits its properties and then applies "_mod"
// edits. The reference is DataUtil.generic._pMergeCopy and
// copyApplier.getCopy in 5etools-src/js/utils.js.

// preserveBase lists properties a copy does not inherit unless its
// "_preserve" names them (_MERGE_REQUIRES_PRESERVE_BASE).
var preserveBase = set("page", "otherSources", "referenceSources", "srd", "srd52", "basicRules",
	"basicRules2024", "reprintedAs", "hasFluff", "hasFluffImages", "hasToken", "tokenCredit",
	"tokenCustom", "foundryTokenScale", "altArt", "_versions")

// preserveByKind adds the per-kind lists (each DataUtil.<prop>._MERGE_REQUIRES_PRESERVE).
// Base items and magic variants merge through DataUtil.item, so share its list.
var preserveByKind = map[model.Kind]map[string]bool{
	model.KindMonster:      set("legendaryGroup", "environment", "soundClip", "altArt", "variant", "dragonCastingColor", "familiar"),
	model.KindItem:         set("lootTables", "tier"),
	model.KindBaseItem:     set("lootTables", "tier"),
	model.KindMagicVariant: set("lootTables", "tier"),
}

// ResolveCopies resolves every _copy entity in the store in place: Data
// becomes the complete entity and CopiedFrom records the base. Entities
// that cannot be resolved keep their raw data (with "_copy") and are
// reported.
func ResolveCopies(s *Store, templates Templates) []Problem {
	r := &copyResolver{store: s, templates: templates, state: map[*RawEntity]resolveState{}}
	for _, e := range s.All() {
		r.resolve(e)
	}
	return r.problems
}

type resolveState uint8

const (
	unvisited resolveState = iota
	visiting
	resolved
	failed
)

type copyResolver struct {
	store     *Store
	templates Templates
	state     map[*RawEntity]resolveState
	problems  []Problem
}

func (r *copyResolver) fail(e *RawEntity, format string, args ...any) bool {
	r.state[e] = failed
	r.problems = append(r.problems, Problem{Stage: "copy", Ref: e.Ref(), Msg: fmt.Sprintf(format, args...)})
	return false
}

// resolve resolves e (and, first, its base). It reports whether e is now a
// complete entity.
func (r *copyResolver) resolve(e *RawEntity) bool {
	switch r.state[e] {
	case resolved:
		return true
	case failed:
		return false
	case visiting:
		return false // the caller reports the cycle
	}
	c, ok := e.Data["_copy"].(map[string]any)
	if !ok {
		r.state[e] = resolved
		return true
	}
	r.state[e] = visiting

	target, err := RefOf(e.Kind, c)
	if err != nil {
		return r.fail(e, "_copy: %v", err)
	}
	if target.Key() == e.Ref().Key() {
		return r.fail(e, "_copy references itself")
	}
	base, ok := r.store.Get(target)
	if !ok {
		return r.fail(e, "_copy target %s not found", target)
	}
	if r.state[base] == visiting {
		return r.fail(e, "_copy cycle through %s", target)
	}
	if !r.resolve(base) {
		return r.fail(e, "_copy target %s is unresolved", target)
	}
	if missing := unsupported(c); len(missing) > 0 {
		return r.fail(e, "unsupported _mod modes: %s", strings.Join(missing, ", "))
	}
	if missing := r.templates.missing(e.Kind, c); len(missing) > 0 {
		return r.fail(e, "templates not found: %s", strings.Join(missing, ", "))
	}

	errs := applyCopy(e.Kind, deepCopy(base.Data).(map[string]any), e.Data, r.templates)
	for _, err := range errs {
		r.problems = append(r.problems, Problem{Stage: "copy", Ref: e.Ref(), Msg: err.Error()})
	}
	e.CopiedFrom = &target
	r.state[e] = resolved
	return true
}

// ApplyCopy resolves to's "_copy" against base (already resolved) in
// place, for entities an adapter keeps outside the store, such as
// subraces, whose names alone don't identify them (T46). Templates are not
// supported.
func ApplyCopy(kind model.Kind, base, to map[string]any) []error {
	c, _ := to["_copy"].(map[string]any)
	if missing := unsupported(c); len(missing) > 0 {
		return []error{fmt.Errorf("unsupported _mod modes: %s", strings.Join(missing, ", "))}
	}
	return applyCopy(kind, deepCopy(base).(map[string]any), to, nil)
}

// unsupported lists the _mod modes c uses that have no implementation,
// sorted.
func unsupported(c map[string]any) []string {
	found := map[string]bool{}
	mods, _ := c["_mod"].(map[string]any)
	for _, v := range mods {
		for _, m := range asArray(v) {
			if mode := modName(m); !supportedMode(mode) {
				found[mode] = true
			}
		}
	}
	return sortedKeys(found)
}

// applyCopy merges base (a private deep copy of the resolved base entity)
// into to and applies to's _mod. Mod errors are returned but do not stop
// the remaining mods; 5etools would refuse to load the file instead.
func applyCopy(kind model.Kind, base, to map[string]any, templates Templates) []error {
	c, _ := to["_copy"].(map[string]any)
	preserve, _ := c["_preserve"].(map[string]any)

	ownProps := map[string]bool{}
	for k := range to {
		ownProps[k] = true
	}
	roots := expandTemplates(templates, kind, c, to)

	// Inherit what the copy doesn't set. An explicit null in the copy deletes
	// the property instead.
	for k, v := range base {
		cur, has := to[k]
		switch {
		case has && cur == nil:
			delete(to, k)
		case !has:
			if preserveBase[k] || preserveByKind[kind][k] {
				if !truthy(preserve["*"]) && !truthy(preserve[k]) {
					continue
				}
			}
			to[k] = v
		}
	}

	// Template root properties, unless the copy sets them itself.
	for _, root := range roots {
		for k, v := range root {
			if !ownProps[k] {
				to[k] = v
			}
		}
	}

	var errs []error
	mods, _ := c["_mod"].(map[string]any)
	for k, v := range mods {
		resolved, err := resolveVariables(v, to)
		if err != nil {
			errs = append(errs, fmt.Errorf("_mod %s: %w", k, err))
		}
		mods[k] = resolved
	}
	for _, prop := range modOrder(mods) {
		var paths [][]string
		switch prop {
		case "*":
			for _, p := range copyEntryProps {
				paths = append(paths, []string{p})
			}
		case "_":
			paths = [][]string{nil}
		default:
			paths = [][]string{strings.Split(prop, ".")}
		}
		for _, path := range paths {
			for _, m := range asArray(mods[prop]) {
				if err := applyMod(to, path, m); err != nil {
					errs = append(errs, fmt.Errorf("_mod %s: %w", prop, err))
				}
			}
		}
	}
	delete(to, "_copy")
	return errs
}

// modOrder returns the mod properties in application order: ordinary
// properties, then "_", then "*" (copyApplier._sortProps). 5etools keeps the
// JSON key order for ordinary properties; decoded maps lose it, so they are
// sorted by name instead. No MVP entity has two ordinary mod properties that
// touch the same data, so the order does not change any result.
func modOrder(mods map[string]any) []string {
	var props []string
	for k := range mods {
		if k != "_" && k != "*" {
			props = append(props, k)
		}
	}
	sort.Strings(props)
	for _, tail := range []string{"_", "*"} {
		if _, ok := mods[tail]; ok {
			props = append(props, tail)
		}
	}
	return props
}

// RefOf returns the ref an object identifies: an entity's own ref, or the
// target of a "_copy" (which uses the same field names). Class-family kinds
// identify themselves with extra fields, encoded as in model's class refs.
// Like SourceUtil.getEntitySource, a missing source falls back to
// inherits.source (magic variants).
func RefOf(kind model.Kind, c map[string]any) (model.Ref, error) {
	name, source := stringOf(c["name"]), stringOf(c["source"])
	if inh, ok := c["inherits"].(map[string]any); ok && source == "" {
		source = stringOf(inh["source"])
	}
	level := func() (int, error) {
		n, ok := intOf(c["level"])
		if !ok {
			return 0, fmt.Errorf("bad level %v", c["level"])
		}
		return n, nil
	}
	var ref model.Ref
	switch kind {
	case model.KindSubclass:
		ref = model.SubclassRef(stringOf(c["shortName"]), stringOf(c["className"]), stringOf(c["classSource"]), source)
	case model.KindClassFeature:
		lvl, err := level()
		if err != nil {
			return ref, err
		}
		ref = model.ClassFeatureRef(name, stringOf(c["className"]), stringOf(c["classSource"]), lvl, source)
	case model.KindSubclassFeature:
		lvl, err := level()
		if err != nil {
			return ref, err
		}
		ref = model.SubclassFeatureRef(name, stringOf(c["className"]), stringOf(c["classSource"]),
			stringOf(c["subclassShortName"]), stringOf(c["subclassSource"]), lvl, source)
	default:
		ref = model.Ref{Kind: kind, Name: name, Source: source}
	}
	if ref.Name == "" {
		return ref, fmt.Errorf("no name")
	}
	return ref, nil
}

func set(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}
