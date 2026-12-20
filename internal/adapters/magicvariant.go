package adapters

import (
	"regexp"
	"sort"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/textutil"
)

// Generic magic variants ("+1 Weapon", "Armor of Resistance") are stored as
// one entity each, shown like an item, with a list of the base items they
// apply to. The specific items ("+1 Longsword", "+1 Dagger", …) are built
// from them in specific.go (T45).

// inheritBlocklist are inherits properties a generic variant doesn't take
// on itself (Renderer.item._INHERITED_PROPS_BLOCKLIST).
var inheritBlocklist = map[string]bool{"entries": true, "propertyAdd": true, "namePrefix": true,
	"nameSuffix": true, "propertyRemove": true}

// convertVariant converts a generic variant.
func (a *Items) convertVariant(d map[string]any, classic bool) *body.Item {
	gv := a.variantAsItem(d)
	it := a.convertItem(gv, false, classic)

	inh := obj(d["inherits"])
	type applied struct{ baseName, baseSource, name string }
	var variants []applied
	for _, b := range a.baseItems {
		if b["packContents"] != nil || !editionMatch(str(b, "edition"), str(d, "edition")) {
			continue
		}
		if !hasRequired(b, list(d["requires"])) || reqMatch(b, obj(d["excludes"]), false) {
			continue
		}
		name := str(b, "name")
		if rm := str(inh, "nameRemove"); rm != "" {
			name = strings.ReplaceAll(name, rm, "")
		}
		name = str(inh, "namePrefix") + name + str(inh, "nameSuffix")
		variants = append(variants, applied{str(b, "name"), str(b, "source"), name})
	}
	sort.SliceStable(variants, func(i, j int) bool {
		x, y := variants[i], variants[j]
		if a, b := strings.ToLower(x.baseName), strings.ToLower(y.baseName); a != b {
			return a < b
		}
		return strings.ToLower(x.baseSource) < strings.ToLower(y.baseSource)
	})
	if len(variants) == 0 {
		return it
	}
	items := make([]any, len(variants))
	for i, v := range variants {
		items[i] = "{@item " + v.baseName + "|" + v.baseSource + "} ({@item " + v.name + "|" + str(inh, "source") + "})"
	}
	it.Entries = append(it.Entries, entries.FromValue([]any{map[string]any{
		"type": "entries", "name": "Base items",
		"entries": []any{"This item variant can be applied to the following base items:",
			map[string]any{"type": "list", "items": items}},
	}})...)
	return it
}

// variantAsItem ports _genericVariants_addInheritedPropertiesToSelf: the
// variant takes on its inherits, so it can be shown like an item.
func (a *Items) variantAsItem(d map[string]any) map[string]any {
	gv := make(map[string]any, len(d))
	for k, v := range d {
		gv[k] = v
	}
	inh := obj(d["inherits"])
	for k, v := range inh {
		if inheritBlocklist[k] {
			continue
		}
		switch cur := gv[k]; {
		case v == nil:
			delete(gv, k)
		case truthy(cur):
			if ca, ok := cur.([]any); ok {
				if va, ok := v.([]any); ok {
					gv[k] = append(append([]any{}, ca...), va...)
					continue
				}
			}
			gv[k] = v
		default:
			gv[k] = v
		}
	}
	if gv["entries"] == nil && inh["entries"] != nil {
		gv["entries"] = walkStrings(deepCopy(inh["entries"]).([]any), func(s string) string {
			return applyProperties(s, inh)
		})
	}
	if add := list(inh["propertyAdd"]); add != nil {
		gv["property"] = append(append([]any{}, list(gv["property"])...), add...)
	}
	return gv
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	}
	return true
}

var propertyRe = regexp.MustCompile(`{=([^}]+)}`)

// applyProperties ports Renderer.applyProperties: {=prop} and
// {=prop/modifiers} take a value from obj.
func applyProperties(s string, o map[string]any) string {
	if !strings.Contains(s, "{=") {
		return s
	}
	return propertyRe.ReplaceAllStringFunc(s, func(m string) string {
		path, mods, _ := strings.Cut(m[2:len(m)-1], "/")
		v, ok := o[path]
		if !ok || v == nil {
			return "undefined"
		}
		val := text(v)
		// In the order written: 5etools sorts the modifiers but iterates
		// the unsorted string, so "at" gives "an", then "An".
		for _, op := range mods {
			switch op {
			case 'l':
				val = strings.ToLower(val)
			case 't':
				val = textutil.TitleCase(val)
			case 'a':
				if val != "" && strings.ContainsRune("aeiou", rune(strings.ToLower(val)[0])) {
					val = "an"
				} else {
					val = "a"
				}
			case 'u':
				val = strings.ToUpper(val)
			}
		}
		return val
	})
}

// editionMatch ports _createSpecificVariants_isEditionMatch (outside a VTT):
// whether a generic variant of edition gv applies to a base item of
// edition base ("" when unset).
func editionMatch(base, gv string) bool {
	switch {
	case base == gv:
		return true
	case base == "classic":
		return false
	case base == "":
		return true
	}
	return gv != "classic" // base is "one"
}

// hasRequired reports whether the base item meets one of the requirement
// objects in full (_createSpecificVariants_hasRequiredProperty).
func hasRequired(base map[string]any, requires []any) bool {
	for _, r := range requires {
		if reqMatch(base, obj(r), true) {
			return true
		}
	}
	return false
}

// reqMatch ports _createSpecificVariants_isRequiresExcludesMatch: with every,
// all requirements must match; otherwise any one.
func reqMatch(cand, reqs map[string]any, every bool) bool {
	if cand == nil || reqs == nil {
		return false
	}
	for k, req := range reqs {
		ok := reqValueMatch(cand[k], req, every)
		if every && !ok {
			return false
		}
		if !every && ok {
			return true
		}
	}
	return every
}

func reqValueMatch(cand, req any, every bool) bool {
	if ra, ok := req.([]any); ok {
		if ca, ok := cand.([]any); ok {
			for _, c := range ca {
				if containsValue(ra, c) {
					return true
				}
			}
			return false
		}
		return containsValue(ra, cand)
	}
	if rm, ok := req.(map[string]any); ok {
		return reqMatch(obj(cand), rm, every)
	}
	if ca, ok := cand.([]any); ok {
		return containsValue(ca, req)
	}
	return jsEqual(req, cand)
}

func containsValue(list []any, v any) bool {
	for _, x := range list {
		if jsEqual(x, v) {
			return true
		}
	}
	return false
}

// jsEqual is === for decoded JSON scalars.
func jsEqual(a, b any) bool {
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case nil:
		return false
	}
	if _, ok := b.(string); ok {
		return false
	}
	if _, ok := b.(bool); ok || b == nil {
		return false
	}
	return numFloat(a) == numFloat(b)
}
