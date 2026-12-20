package builder

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

// This file implements 5etools' _copy "_mod" modes on decoded JSON. The
// reference is DataUtil.generic.copyApplier in 5etools-src/js/utils.js; the
// comments name the JS behaviour each function mirrors, including its quirks.

// copyEntryProps are the properties a "*" mod applies to (COPY_ENTRY_PROPS).
var copyEntryProps = []string{
	"action", "bonus", "reaction", "trait", "legendary", "mythic", "variant", "spellcasting",
	"actionHeader", "bonusHeader", "reactionHeader", "legendaryHeader", "mythicHeader",
}

// modFunc applies one mod. path is the property path the mod targets, or nil
// for "_" mods, which address the entity root.
type modFunc func(to map[string]any, path []string, mod map[string]any) error

var modFuncs = map[string]modFunc{
	"prependArr":           modPrependArr,
	"appendArr":            modAppendArr,
	"appendIfNotExistsArr": modAppendIfNotExistsArr,
	"replaceArr": func(to map[string]any, path []string, mod map[string]any) error {
		_, err := modReplaceArr(to, path, mod, true)
		return err
	},
	"replaceOrAppendArr": modReplaceOrAppendArr,
	"insertArr":          modInsertArr,
	"removeArr":          modRemoveArr,
	"setProp":            modSetProp,
}

// modName returns a mod's mode: the string itself for bare-string mods like
// "remove", or the object's "mode".
func modName(mod any) string {
	switch m := mod.(type) {
	case string:
		return m
	case map[string]any:
		s, _ := m["mode"].(string)
		return s
	}
	return ""
}

// supportedMode reports whether mode is implemented.
func supportedMode(mode string) bool {
	_, ok := modFuncs[mode]
	return ok || mode == "remove"
}

// applyMod applies one mod at path.
func applyMod(to map[string]any, path []string, mod any) error {
	if s, ok := mod.(string); ok {
		if s != "remove" {
			return fmt.Errorf("unhandled mode %q", s)
		}
		if path != nil {
			deletePath(to, path)
		}
		return nil
	}
	m, ok := mod.(map[string]any)
	if !ok {
		return fmt.Errorf("mod is %T, not an object", mod)
	}
	fn, ok := modFuncs[modName(m)]
	if !ok {
		return fmt.Errorf("unhandled mode %q", modName(m))
	}
	return fn(to, path, m)
}

// items returns mod[key] as a slice; a single value becomes a one-element
// slice (_doEnsureArray). Values are deep-copied so the result never shares
// structure with the mod.
func items(mod map[string]any, key string) []any {
	v, ok := mod[key]
	if !ok {
		return nil
	}
	if arr, ok := v.([]any); ok {
		return deepCopy(arr).([]any)
	}
	return []any{deepCopy(v)}
}

// asArray treats a non-array value as a one-element array, matching how
// Array.concat treats a non-array argument.
func asArray(v any) []any {
	if arr, ok := v.([]any); ok {
		return arr
	}
	return []any{v}
}

// modPrependArr: existing ? items.concat(existing) : items.
func modPrependArr(to map[string]any, path []string, mod map[string]any) error {
	it := items(mod, "items")
	if existing, ok := getPath(to, path); ok && existing != nil {
		it = append(it, asArray(existing)...)
	}
	setPath(to, path, it)
	return nil
}

// modAppendArr: existing ? existing.concat(items) : items.
func modAppendArr(to map[string]any, path []string, mod map[string]any) error {
	it := items(mod, "items")
	if existing, ok := getPath(to, path); ok && existing != nil {
		it = append(append([]any{}, asArray(existing)...), it...)
	}
	setPath(to, path, it)
	return nil
}

// modAppendIfNotExistsArr appends the items not already present (deep
// equality).
func modAppendIfNotExistsArr(to map[string]any, path []string, mod map[string]any) error {
	it := items(mod, "items")
	existing, ok := getPath(to, path)
	if !ok || existing == nil {
		setPath(to, path, it)
		return nil
	}
	out := append([]any{}, asArray(existing)...)
	for _, x := range it {
		dup := false
		for _, y := range asArray(existing) {
			if reflect.DeepEqual(x, y) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, x)
		}
	}
	setPath(to, path, out)
	return nil
}

// modReplaceArr replaces one element, found by name (or the string itself),
// by regex on the name, or by index. It reports whether a replacement
// happened; when throw is set a miss is an error.
func modReplaceArr(to map[string]any, path []string, mod map[string]any, throw bool) (bool, error) {
	existingV, _ := getPath(to, path)
	existing, ok := existingV.([]any)
	if !ok {
		if throw {
			return false, fmt.Errorf("replaceArr: no %q array", strings.Join(path, "."))
		}
		return false, nil
	}
	ix := -1
	switch r := mod["replace"].(type) {
	case string:
		for i, el := range existing {
			if name := nameOf(el); name != "" {
				if name == r {
					ix = i
					break
				}
			} else if s, ok := el.(string); ok && s == r {
				ix = i
				break
			}
		}
	case map[string]any:
		if pattern, ok := r["regex"].(string); ok {
			re, err := jsRegexp(pattern, stringOf(r["flags"]))
			if err != nil {
				return false, fmt.Errorf("replaceArr: %w", err)
			}
			for i, el := range existing {
				if name := nameOf(el); name != "" {
					if re.MatchString(name) {
						ix = i
						break
					}
				} else if s, ok := el.(string); ok && re.MatchString(s) {
					ix = i
					break
				}
			}
		} else if n, ok := intOf(r["index"]); ok {
			ix = n
		}
	}
	if ix < 0 || ix >= len(existing) {
		if throw {
			return false, fmt.Errorf("replaceArr: no %q item matching %v", strings.Join(path, "."), mod["replace"])
		}
		return false, nil
	}
	out := append([]any{}, existing[:ix]...)
	out = append(out, items(mod, "items")...)
	out = append(out, existing[ix+1:]...)
	setPath(to, path, out)
	return true, nil
}

func modReplaceOrAppendArr(to map[string]any, path []string, mod map[string]any) error {
	if ok, _ := modReplaceArr(to, path, mod, false); !ok {
		return modAppendArr(to, path, mod)
	}
	return nil
}

// modInsertArr inserts items at index; -1 means the end. Like
// Array.splice, a negative index counts from the end and indexes past the
// end append.
func modInsertArr(to map[string]any, path []string, mod map[string]any) error {
	existingV, _ := getPath(to, path)
	existing, ok := existingV.([]any)
	if !ok {
		return fmt.Errorf("insertArr: no %q array", strings.Join(path, "."))
	}
	ix, ok := intOf(mod["index"])
	if !ok {
		return fmt.Errorf("insertArr: bad index %v", mod["index"])
	}
	switch {
	case ix == -1 || ix > len(existing):
		ix = len(existing)
	case ix < 0:
		ix = max(len(existing)+ix, 0)
	}
	out := append([]any{}, existing[:ix]...)
	out = append(out, items(mod, "items")...)
	out = append(out, existing[ix:]...)
	setPath(to, path, out)
	return nil
}

// modRemoveArr removes elements by name ("names", tolerating misses when
// "force" is set) or by strict equality ("items").
func modRemoveArr(to map[string]any, path []string, mod map[string]any) error {
	existingV, _ := getPath(to, path)
	existing, _ := existingV.([]any)
	existing = append([]any{}, existing...)
	remove := func(match func(any) bool) bool {
		for i, el := range existing {
			if match(el) {
				existing = append(existing[:i], existing[i+1:]...)
				return true
			}
		}
		return false
	}
	switch {
	case mod["names"] != nil:
		for _, n := range items(mod, "names") {
			name, _ := n.(string)
			if !remove(func(el any) bool { return nameOf(el) == name }) && !truthy(mod["force"]) {
				return fmt.Errorf("removeArr: no %q item named %q", strings.Join(path, "."), name)
			}
		}
	case mod["items"] != nil:
		for _, it := range items(mod, "items") {
			if !remove(func(el any) bool { return strictEqual(el, it) }) {
				return fmt.Errorf("removeArr: no %q item %v", strings.Join(path, "."), it)
			}
		}
	default:
		return fmt.Errorf("removeArr: one of names or items is required")
	}
	setPath(to, path, existing)
	return nil
}

// modSetProp sets path + mod.prop (dot-separated) to a copy of mod.value.
func modSetProp(to map[string]any, path []string, mod map[string]any) error {
	full := append([]string{}, path...)
	if len(full) == 1 && full[0] == "*" {
		full = nil
	}
	if p, _ := mod["prop"].(string); p != "" {
		full = append(full, strings.Split(p, ".")...)
	}
	if len(full) == 0 {
		return fmt.Errorf("setProp: empty property path")
	}
	setPath(to, full, deepCopy(mod["value"]))
	return nil
}

// --- JSON helpers -----------------------------------------------------------

// getPath mirrors MiscUtil.get: it walks objects and reports whether the
// final key exists.
func getPath(obj map[string]any, path []string) (any, bool) {
	var cur any = obj
	for _, k := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[k]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// setPath mirrors MiscUtil.set, creating intermediate objects as needed.
func setPath(obj map[string]any, path []string, v any) {
	cur := obj
	for _, k := range path[:len(path)-1] {
		next, ok := cur[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[k] = next
		}
		cur = next
	}
	cur[path[len(path)-1]] = v
}

// deletePath mirrors MiscUtil.delete.
func deletePath(obj map[string]any, path []string) {
	cur := obj
	for _, k := range path[:len(path)-1] {
		next, ok := cur[k].(map[string]any)
		if !ok {
			return
		}
		cur = next
	}
	delete(cur, path[len(path)-1])
}

// deepCopy copies decoded JSON (maps, slices and scalars).
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = deepCopy(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = deepCopy(x)
		}
		return out
	}
	return v
}

// nameOf returns el.name when el is an object with a non-empty string name
// (the JS truthiness test `it.name ? ... : ...`).
func nameOf(el any) string {
	m, ok := el.(map[string]any)
	if !ok {
		return ""
	}
	s, _ := m["name"].(string)
	return s
}

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

func intOf(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := strconv.Atoi(n.String())
		return i, err == nil
	case float64:
		return int(n), n == float64(int(n))
	case int:
		return n, true
	}
	return 0, false
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case json.Number:
		return t.String() != "0"
	}
	return true
}

func isPrimitive(v any) bool {
	switch v.(type) {
	case string, bool, json.Number, float64, nil:
		return true
	}
	return false
}

// jsRegexp compiles a JavaScript regular expression source with its flags.
// Only the i, m and s flags have Go equivalents; g and u do not change
// matching here, and others are rejected.
func jsRegexp(pattern, flags string) (*regexp.Regexp, error) {
	prefix := ""
	for _, f := range flags {
		switch f {
		case 'i', 'm', 's':
			prefix += string(f)
		case 'g', 'u':
		default:
			return nil, fmt.Errorf("unsupported regex flag %q", f)
		}
	}
	if prefix != "" {
		pattern = "(?" + prefix + ")" + pattern
	}
	return regexp.Compile(pattern)
}
