package adapters

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/builder"
	"tntui/internal/builder/sources"
	"tntui/internal/model"
	"tntui/internal/textutil"
)

// Specific magic variants (T45): each generic variant ("+1 Weapon") applied
// to each base item it fits ("Longsword") gives an item of its own ("+1
// Longsword"), with the base item's stats and the variant's properties and
// text. A port of Renderer.item._createSpecificVariants.

// Keys a specific variant's data carries from Derive to convertItem.
const (
	specEntries = "_specEntries" // the variant's entries, templates not yet applied
	specInject  = "_specInject"  // values for {=…} templates (Renderer.item._getInjectableProps)
	specNote    = "_specNote"    // "The base item can be found in …", for base items outside the core books
	specGeneric = "_specGeneric" // "Name|Source" of the generic variant
	specBase    = "_specBase"    // "Name|Source" of the base item
)

// Derive implements builder.Deriver: it adds the specific variants once the
// generic variants' _copy references are resolved.
func (a *Items) Derive(s *builder.Store, src *sources.Catalog) []builder.Problem {
	var generics []*builder.RawEntity
	for _, e := range s.All() {
		if e.Kind == model.KindMagicVariant {
			generics = append(generics, e)
		}
	}
	type made struct {
		e       *builder.RawEntity
		generic *builder.RawEntity
	}
	var all []made
	for _, b := range a.baseItems {
		if b["packContents"] != nil {
			continue // e.g. "Arrows (20)"
		}
		for _, g := range generics {
			gd := g.Data
			if !editionMatch(str(b, "edition"), str(gd, "edition")) ||
				!hasRequired(b, list(gd["requires"])) || reqMatch(b, obj(gd["excludes"]), false) {
				continue
			}
			sv := a.specificVariant(b, gd, src)
			sv[specGeneric] = g.Name + "|" + g.Source // the generic's source is in its inherits
			e := &builder.RawEntity{Kind: model.KindItem, Name: str(sv, "name"), Source: str(sv, "source"),
				File: magicVariantsFile, Data: sv}
			all = append(all, made{e, g})
		}
	}
	// Items that name a generic variant as their reprint ("Plate Armor of
	// Etherealness|DMG" → "Plate Armor of Etherealness (*)|XDMG").
	reprintedInto := map[string][]*builder.RawEntity{}
	for _, e := range s.All() {
		if e.Kind != model.KindItem {
			continue
		}
		for _, r := range list(e.Data["reprintedAs"]) {
			uid := text(r)
			if m := obj(r); m != nil {
				uid = str(m, "uid")
			}
			reprintedInto[strings.ToLower(uid)] = append(reprintedInto[strings.ToLower(uid)], e)
		}
	}
	byName := map[string][]*builder.RawEntity{}
	for _, m := range all {
		k := strings.ToLower(m.e.Name)
		byName[k] = append(byName[k], m.e)
	}
	var problems []builder.Problem
	for _, m := range all {
		// The generic's own reprintedAs ("+1 Weapon|XDMG") describes the
		// generic. A specific variant is the same thing as every other of
		// its name: same base item, same prefix or suffix, another book
		// ("+1 Longsword|DMG", "+1 Longsword|XDMG"). It is also the reprint
		// of an item that names its generic as reprint and has its name.
		var reprints []any
		for _, t := range byName[strings.ToLower(m.e.Name)] {
			if t != m.e {
				reprints = append(reprints, t.Name+"|"+t.Source)
			}
		}
		for _, t := range reprintedInto[strings.ToLower(m.generic.Name+"|"+m.generic.Source)] {
			if strings.EqualFold(t.Name, m.e.Name) {
				reprints = append(reprints, t.Name+"|"+t.Source)
			}
		}
		if reprints != nil {
			m.e.Data["reprintedAs"] = reprints
		} else {
			delete(m.e.Data, "reprintedAs")
		}
		if !s.Add(m.e) {
			problems = append(problems, builder.Problem{Stage: "derive", Ref: m.e.Ref(),
				Msg: "specific variant of " + str(m.e.Data, specGeneric) + " on " + str(m.e.Data, specBase) + " has the name of an existing item; kept the item"})
		}
	}
	return problems
}

// specificVariant ports _createSpecificVariants_createSpecificVariant.
func (a *Items) specificVariant(base, generic map[string]any, src *sources.Catalog) map[string]any {
	inh := obj(generic["inherits"])
	sv := deepCopy(base).(map[string]any)
	if sv["entries"] == nil {
		sv["entries"] = []any{}
	}
	sv[specBase] = str(base, "name") + "|" + str(base, "source")
	sv["baseItem"] = strings.ToLower(str(base, "name") + "|" + str(base, "source")) // DataUtil.proxy.getUid
	// Magic items don't take the mundane item's value, SRD flags, page,
	// reprints or lore.
	for _, k := range []string{"value", "srd", "srd52", "basicRules", "basicRules2024", "page",
		"reprintedAs", "referenceSources", "hasFluff", "hasFluffImages"} {
		delete(sv, k)
	}
	keys := make([]string, 0, len(inh))
	for k := range inh {
		keys = append(keys, k)
	}
	// Removes first (nameRemove before nameSuffix); otherwise the order
	// doesn't matter, as each key sets something different.
	sort.Slice(keys, func(i, j int) bool {
		ri, rj := strings.Contains(keys[i], "Remove"), strings.Contains(keys[j], "Remove")
		if ri != rj {
			return ri
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		val := inh[k]
		switch k {
		case "namePrefix":
			sv["name"] = text(val) + str(sv, "name")
		case "nameSuffix":
			sv["name"] = str(sv, "name") + text(val)
		case "nameRemove":
			sv["name"] = strings.ReplaceAll(str(sv, "name"), text(val), "")
		case "entries":
			sv[specEntries] = deepCopy(val)
		case "vulnerable", "resist", "immune":
			// below
		case "conditionImmune":
			sv[k] = uniqueAny(append(append([]any{}, list(sv[k])...), list(val)...))
		case "weightExpression", "valueExpression":
			if n, ok := evalExpression(text(val), base, sv); ok {
				sv[strings.TrimSuffix(k, "Expression")] = n
			}
		case "barding":
			sv["bardingType"] = base["type"]
		case "propertyAdd":
			props := list(sv["property"])
			for _, p := range list(val) {
				if !containsProperty(props, p) {
					props = append(props, p)
				}
			}
			sv["property"] = props
		case "propertyRemove":
			if props := list(sv["property"]); props != nil {
				var kept []any
				for _, p := range props {
					if !containsValue(list(val), propertyUID(p)) {
						kept = append(kept, p)
					}
				}
				if kept == nil {
					delete(sv, "property")
				} else {
					sv["property"] = kept
				}
			}
		default:
			sv[k] = deepCopy(val)
		}
	}
	mergeVulnResistImmune(sv, inh)
	if generic["hasFluff"] != nil {
		sv["hasFluff"] = generic["hasFluff"]
	}
	sv[specInject] = map[string]any{
		"baseName": base["name"], "dmgType": base["dmgType"],
		"bonusAc": inh["bonusAc"], "bonusWeapon": inh["bonusWeapon"], "bonusWeaponAttack": inh["bonusWeaponAttack"],
		"bonusWeaponDamage": inh["bonusWeaponDamage"], "bonusWeaponCritDamage": inh["bonusWeaponCritDamage"],
		"bonusSpellAttack": inh["bonusSpellAttack"], "bonusSpellSaveDc": inh["bonusSpellSaveDc"],
		"bonusSavingThrow": inh["bonusSavingThrow"],
	}
	if tables := toStrings(obj(a.linkedLoot[str(sv, "source")])[str(sv, "name")]); len(tables) > 0 {
		lt := list(sv["lootTables"])
		for _, t := range tables {
			lt = append(lt, t)
		}
		sv["lootTables"] = lt
	}
	switch bsrc := str(base, "source"); bsrc {
	case "PHB", "XPHB", "DMG", "XDMG":
	default:
		full := bsrc
		if src != nil {
			if info, ok := src.Lookup(bsrc); ok && info.Name != "" {
				full = info.Name
			}
		}
		page := ""
		if p := intField(base, "page"); p != 0 {
			page = ", page " + strconv.Itoa(p)
		}
		sv[specNote] = "{@note The {@item " + str(base, "name") + "|" + bsrc + "|base item} can be found in " + full + page + ".}"
	}
	return sv
}

// specificEntries returns a specific variant's data with its entries put
// together for the style: the base-item note, the variant's entries with
// their templates applied, then the base item's entries.
func specificEntries(d map[string]any, classic bool) map[string]any {
	inject := obj(d[specInject])
	vals := make(map[string]any, len(inject))
	for k, v := range inject {
		vals[k] = v
	}
	if code := str(inject, "dmgType"); code != "" {
		full := damageTypeNames[code]
		if !classic {
			full = textutil.TitleCase(full)
		}
		vals["dmgType"] = full
	}
	var ents []any
	if n := str(d, specNote); n != "" {
		ents = append(ents, n)
	}
	if se := list(d[specEntries]); se != nil {
		ents = append(ents, walkStrings(deepCopy(se).([]any), func(s string) string { return applyProperties(s, vals) })...)
	}
	ents = append(ents, list(d["entries"])...)
	out := make(map[string]any, len(d))
	for k, v := range d {
		out[k] = v
	}
	out["entries"] = ents
	return out
}

func propertyUID(p any) any {
	if m := obj(p); m != nil {
		return m["uid"]
	}
	return p
}

func containsProperty(props []any, p any) bool {
	for _, x := range props {
		if jsEqual(propertyUID(x), propertyUID(p)) {
			return true
		}
	}
	return false
}

// uniqueAny is Array.prototype.unique: strings and numbers by value, other
// values kept.
func uniqueAny(in []any) []any {
	var out []any
	for _, v := range in {
		switch v.(type) {
		case map[string]any, []any:
			out = append(out, v)
		default:
			if !containsValue(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// mergeVulnResistImmune ports _createSpecificVariants_mergeVulnerableResistImmune:
// a damage type the variant adds to one of the three lists leaves the
// others.
func mergeVulnResistImmune(sv, inh map[string]any) {
	props := []string{"vulnerable", "resist", "immune"}
	fromBase := map[string][]any{}
	for _, p := range props {
		if l, ok := sv[p].([]any); ok {
			fromBase[p] = append([]any{}, l...)
		}
	}
	for _, p := range props {
		val, present := inh[p]
		if !present {
			continue
		}
		if val == nil {
			delete(fromBase, p)
			continue
		}
		set := map[string]bool{}
		for _, it := range list(val) {
			if s, ok := it.(string); ok {
				set[s] = true
			}
			for _, sub := range list(obj(it)[p]) {
				if s, ok := sub.(string); ok {
					set[s] = true
				}
			}
		}
		for _, o := range props {
			fb, ok := fromBase[o]
			if o == p || !ok {
				continue
			}
			var kept []any
			for _, it := range fb {
				if s, ok := it.(string); ok {
					if !set[s] {
						kept = append(kept, it)
					}
					continue
				}
				if m := obj(it); m != nil && len(list(m[o])) > 0 {
					var sub []any
					for _, x := range list(m[o]) {
						if s, ok := x.(string); !ok || !set[s] {
							sub = append(sub, x)
						}
					}
					m[o] = sub
				}
				kept = append(kept, it)
			}
			if len(kept) == 0 {
				delete(fromBase, o)
			} else {
				fromBase[o] = kept
			}
		}
	}
	for _, p := range props {
		fb, ok := fromBase[p]
		if ok || truthy(inh[p]) {
			sv[p] = uniqueAny(append(append([]any{}, fb...), list(inh[p])...))
		} else {
			delete(sv, p)
		}
	}
}

var exprPathRe = regexp.MustCompile(`\[\[([^\]]+)]]`)

// evalExpression evaluates a weightExpression or valueExpression such as
// "[[baseItem.value]] * 4" (_createSpecificVariants_evaluateExpression and
// the arithmetic Renderer.dice.parseRandomise2 does on it). It fails when a
// path is missing, as 5etools' does.
func evalExpression(expr string, base, sv map[string]any) (float64, bool) {
	ok := true
	s := exprPathRe.ReplaceAllStringFunc(expr, func(m string) string {
		path := strings.Split(m[2:len(m)-2], ".")
		var from any = sv
		switch path[0] {
		case "item":
			path = path[1:]
		case "baseItem":
			from, path = base, path[1:]
		}
		for _, p := range path {
			from = obj(from)[p]
		}
		if from == nil {
			ok = false
			return "0"
		}
		return jsNumber(numFloat(from))
	})
	if !ok {
		return 0, false
	}
	return evalArith(s)
}

// evalArith evaluates + - * / and parentheses over numbers.
func evalArith(s string) (float64, bool) {
	p := &arith{s: strings.ReplaceAll(s, " ", "")}
	v, ok := p.sum()
	return v, ok && p.i == len(p.s)
}

type arith struct {
	s string
	i int
}

func (p *arith) sum() (float64, bool) {
	v, ok := p.product()
	for ok && p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
		op := p.s[p.i]
		p.i++
		var w float64
		w, ok = p.product()
		if op == '+' {
			v += w
		} else {
			v -= w
		}
	}
	return v, ok
}

func (p *arith) product() (float64, bool) {
	v, ok := p.atom()
	for ok && p.i < len(p.s) && (p.s[p.i] == '*' || p.s[p.i] == '/') {
		op := p.s[p.i]
		p.i++
		var w float64
		w, ok = p.atom()
		if op == '*' {
			v *= w
		} else {
			v /= w
		}
	}
	return v, ok
}

func (p *arith) atom() (float64, bool) {
	if p.i < len(p.s) && p.s[p.i] == '(' {
		p.i++
		v, ok := p.sum()
		if !ok || p.i >= len(p.s) || p.s[p.i] != ')' {
			return 0, false
		}
		p.i++
		return v, true
	}
	j := p.i
	for j < len(p.s) && (p.s[j] >= '0' && p.s[j] <= '9' || p.s[j] == '.' || j == p.i && p.s[j] == '-') {
		j++
	}
	v, err := strconv.ParseFloat(p.s[p.i:j], 64)
	if err != nil {
		return 0, false
	}
	p.i = j
	return v, true
}
