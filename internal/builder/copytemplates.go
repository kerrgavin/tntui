package builder

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/model"
)

// Monster templates (bestiary/template.json): a copy may list "_templates",
// whose "apply._mod" edits are appended to its own and whose "apply._root"
// properties are set after inheritance. Template mods may contain
// <$variable$> placeholders, resolved against the entity before mods apply.
// Reference: copyApplier.getCopy and DataUtil.generic.variableResolver in
// 5etools-src/js/utils.js.

// Templates holds the templates for each kind that supports them.
type Templates map[model.Kind][]map[string]any

// LoadTemplates reads bestiary/template.json and resolves the templates'
// own copies. A missing file gives no templates.
func LoadTemplates(dataDir string) (Templates, error) {
	root, err := ReadJSON(filepath.Join(dataDir, "bestiary", "template.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Templates{}, nil
	}
	if err != nil {
		return nil, err
	}
	t := Templates{}
	for kind, key := range map[model.Kind]string{model.KindMonster: "monsterTemplate", model.KindLegendaryGroup: "legendaryGroupTemplate"} {
		// Templates can themselves be copies (e.g. Hill Dwarf copies Mountain
		// Dwarf and changes the creature type). They resolve like any copy,
		// with only the base preserve list.
		store := &Store{byKey: map[string]*RawEntity{}}
		for _, e := range Extract(root, key, model.KindUnknown, "bestiary/template.json") {
			store.add(&e)
		}
		if problems := ResolveCopies(store, nil); len(problems) > 0 {
			return nil, fmt.Errorf("%s: %s", key, problems[0])
		}
		for _, e := range store.All() {
			t[kind] = append(t[kind], e.Data)
		}
	}
	return t, nil
}

// find returns a deep copy of the template with the given name and source
// (case-insensitive, trimmed).
func (t Templates) find(kind model.Kind, name, source string) (map[string]any, bool) {
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	for _, tpl := range t[kind] {
		if norm(stringOf(tpl["name"])) == norm(name) && norm(stringOf(tpl["source"])) == norm(source) {
			return deepCopy(tpl).(map[string]any), true
		}
	}
	return nil, false
}

// missingTemplates lists the templates c names that t lacks, as
// "name|source".
func (t Templates) missing(kind model.Kind, c map[string]any) []string {
	var out []string
	refs, _ := c["_templates"].([]any)
	for _, r := range refs {
		rm, _ := r.(map[string]any)
		if _, ok := t.find(kind, stringOf(rm["name"]), stringOf(rm["source"])); !ok {
			out = append(out, fmt.Sprintf("%s|%s", stringOf(rm["name"]), stringOf(rm["source"])))
		}
	}
	return out
}

// expandTemplates appends the mods of c's templates to c["_mod"], records
// them on the entity as "_copy_templates" (as 5etools does) and returns
// their "_root" property sets in order. Callers check missing() first.
func expandTemplates(t Templates, kind model.Kind, c, to map[string]any) []map[string]any {
	refs, _ := c["_templates"].([]any)
	if len(refs) == 0 {
		return nil
	}
	var roots []map[string]any
	var recorded []any
	mods, _ := c["_mod"].(map[string]any)
	for _, r := range refs {
		rm, _ := r.(map[string]any)
		name, source := stringOf(rm["name"]), stringOf(rm["source"])
		recorded = append(recorded, map[string]any{"name": rm["name"], "source": rm["source"]})
		tpl, ok := t.find(kind, name, source)
		if !ok {
			continue
		}
		apply, _ := tpl["apply"].(map[string]any)
		if tm, ok := apply["_mod"].(map[string]any); ok {
			if mods == nil {
				mods = map[string]any{}
			}
			for k, v := range tm {
				if cur, ok := mods[k]; ok {
					mods[k] = append(append([]any{}, asArray(cur)...), asArray(v)...)
				} else {
					mods[k] = asArray(v)
				}
			}
		}
		if root, ok := apply["_root"].(map[string]any); ok {
			roots = append(roots, root)
		}
	}
	if mods != nil {
		c["_mod"] = mods
	}
	to["_copy_templates"] = recorded
	delete(c, "_templates")
	return roots
}

// --- template-only modes ------------------------------------------------------

func init() {
	modFuncs["addSenses"] = modAddSenses
	modFuncs["scalarAddHit"] = modScalarAddHit
	modFuncs["scalarAddDc"] = modScalarAddDc
	modFuncs["scalarAddProp"] = func(to map[string]any, path []string, mod map[string]any) error {
		return modScalarProp(to, path, mod, func(v, s float64) float64 { return v + s })
	}
	modFuncs["scalarMultProp"] = func(to map[string]any, path []string, mod map[string]any) error {
		return modScalarProp(to, path, mod, func(v, s float64) float64 {
			if truthy(mod["floor"]) {
				return math.Floor(v * s)
			}
			return v * s
		})
	}
	modFuncs["scalarMultXp"] = modScalarMultXp
	modFuncs["maxSize"] = modMaxSize
	modFuncs["prefixSuffixStringProp"] = modPrefixSuffixStringProp
}

// modAddSenses mirrors _doMod_addSenses: a sense is added, or raised if the
// creature has a shorter one of the same type.
func modAddSenses(to map[string]any, _ []string, mod map[string]any) error {
	senses, _ := to["senses"].([]any)
	if senses == nil {
		senses = []any{}
	}
	for _, s := range items(mod, "senses") {
		sm, _ := s.(map[string]any)
		typ := stringOf(sm["type"])
		rng, _ := numberOf(sm["range"])
		re, err := regexp.Compile("(?i)" + typ + ` (\d+)`)
		if err != nil {
			return fmt.Errorf("addSenses: %w", err)
		}
		text := fmt.Sprintf("%s %s ft.", typ, formatNumber(rng))
		found := false
		for i, cur := range senses {
			str, ok := cur.(string)
			if !ok {
				continue
			}
			if m := re.FindStringSubmatch(str); m != nil {
				found = true
				if n, _ := strconv.ParseFloat(m[1], 64); n < rng {
					senses[i] = text
				}
				break
			}
		}
		if !found {
			senses = append(senses, text)
		}
	}
	to["senses"] = senses
	return nil
}

var (
	hitTagRE = regexp.MustCompile(`{@hit ([-+]?\d+)}`)
	dcTagRE  = regexp.MustCompile(`{@dc (\d+)(?:\|[^}]+)?}`)
)

// modScalarAddHit adds the scalar to every {@hit n} under path.
func modScalarAddHit(to map[string]any, path []string, mod map[string]any) error {
	return rewriteTags(to, path, mod, hitTagRE, "hit")
}

// modScalarAddDc adds the scalar to every {@dc n} under path (dropping any
// display text, as 5etools does).
func modScalarAddDc(to map[string]any, path []string, mod map[string]any) error {
	return rewriteTags(to, path, mod, dcTagRE, "dc")
}

func rewriteTags(to map[string]any, path []string, mod map[string]any, re *regexp.Regexp, tag string) error {
	v, ok := getPath(to, path)
	if !ok || !truthy(v) {
		return nil
	}
	scalar, _ := numberOf(mod["scalar"])
	setPath(to, path, mapStrings(v, func(s string) string {
		return re.ReplaceAllStringFunc(s, func(m string) string {
			n, _ := strconv.ParseFloat(re.FindStringSubmatch(m)[1], 64)
			return fmt.Sprintf("{@%s %s}", tag, formatNumber(n+scalar))
		})
	}))
	return nil
}

// modScalarProp mirrors _doMod_scalarAddProp / _doMod_scalarMultProp: it
// updates tgt[prop] (or every key for "*"), keeping signed strings
// ("+5") as strings.
func modScalarProp(to map[string]any, path []string, mod map[string]any, op func(v, scalar float64) float64) error {
	tv, _ := getPath(to, path)
	tgt, ok := tv.(map[string]any)
	if !ok {
		return nil
	}
	scalar, _ := numberOf(mod["scalar"])
	apply := func(k string) {
		v, ok := jsNumber(tgt[k])
		out := math.NaN()
		if ok {
			out = op(v, scalar)
		}
		if _, isString := tgt[k].(string); isString {
			sign := ""
			if out >= 0 {
				sign = "+"
			}
			tgt[k] = sign + formatNumber(out)
		} else if math.IsNaN(out) {
			tgt[k] = nil
		} else {
			tgt[k] = json.Number(formatNumber(out))
		}
	}
	if p := stringOf(mod["prop"]); p == "*" {
		for _, k := range sortedKeys(tgt) {
			apply(k)
		}
	} else {
		apply(p)
	}
	return nil
}

// modScalarMultXp mirrors _doMod_scalarMultXp: it scales the creature's XP,
// turning a plain CR into {cr, xp}.
func modScalarMultXp(to map[string]any, _ []string, mod map[string]any) error {
	scalar, _ := numberOf(mod["scalar"])
	scale := func(xp float64) any {
		out := xp * scalar
		if truthy(mod["floor"]) {
			out = math.Floor(out)
		}
		return json.Number(formatNumber(out))
	}
	if cr, ok := to["cr"].(map[string]any); ok && truthy(cr["xp"]) {
		xp, _ := numberOf(cr["xp"])
		cr["xp"] = scale(xp)
		return nil
	}
	crText := to["cr"]
	if cr, ok := to["cr"].(map[string]any); ok {
		crText = cr["cr"]
	}
	xpInt, ok := model.CRToXP(stringOf(crText))
	xp := float64(xpInt)
	if !ok {
		return fmt.Errorf("scalarMultXp: no XP for CR %v", crText)
	}
	cr, ok := to["cr"].(map[string]any)
	if !ok || !truthy(cr["cr"]) {
		cr = map[string]any{"cr": to["cr"]}
		to["cr"] = cr
	}
	cr["xp"] = scale(xp)
	return nil
}

var sizeOrder = []string{"T", "S", "M", "L", "H", "G", "V"}

func sizeIndex(s string) int {
	for i, x := range sizeOrder {
		if x == s {
			return i
		}
	}
	return -1
}

// modMaxSize mirrors _doMod_maxSize: sizes above the maximum are dropped,
// and if none remain the maximum is used.
func modMaxSize(to map[string]any, _ []string, mod map[string]any) error {
	maxIx := sizeIndex(stringOf(mod["max"]))
	if maxIx < 0 {
		return fmt.Errorf("maxSize: unhandled size %v", mod["max"])
	}
	var ixs []int
	for _, s := range asArray(to["size"]) {
		ix := sizeIndex(stringOf(s))
		if ix < 0 {
			return fmt.Errorf("maxSize: unhandled size %v", s)
		}
		ixs = append(ixs, ix)
	}
	sortInts(ixs)
	var out []any
	for _, ix := range ixs {
		if ix <= maxIx {
			out = append(out, sizeOrder[ix])
		}
	}
	if len(out) == 0 {
		out = []any{sizeOrder[maxIx]}
	}
	to["size"] = out
	return nil
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// modPrefixSuffixStringProp wraps a string property in a prefix and suffix.
func modPrefixSuffixStringProp(to map[string]any, path []string, mod map[string]any) error {
	full := append([]string{}, path...)
	if len(full) == 1 && full[0] == "*" {
		full = nil
	}
	if p := stringOf(mod["prop"]); p != "" {
		full = append(full, strings.Split(p, ".")...)
	}
	if len(full) == 0 {
		return nil
	}
	if s, ok := getPath(to, full); ok {
		if str, ok := s.(string); ok {
			setPath(to, full, stringOf(mod["prefix"])+str+stringOf(mod["suffix"]))
		}
	}
	return nil
}

// formatNumber prints a float the way JavaScript's String(n) does for the
// values found here (integers without a decimal point).
func formatNumber(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}
