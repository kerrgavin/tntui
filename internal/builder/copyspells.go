package builder

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Monster-specific mod modes: skills, spellcasting and renames. These act on
// the entity root whatever property they are listed under, as in 5etools.

func init() {
	modFuncs["addSkills"] = modAddSkills
	modFuncs["addSpells"] = modAddSpells
	modFuncs["replaceSpells"] = modReplaceSpells
	modFuncs["removeSpells"] = modRemoveSpells
	modFuncs["renameArr"] = modRenameArr
}

var skillAbility = map[string]string{
	"athletics": "str", "acrobatics": "dex", "sleight of hand": "dex", "stealth": "dex",
	"arcana": "int", "history": "int", "investigation": "int", "nature": "int", "religion": "int",
	"animal handling": "wis", "insight": "wis", "medicine": "wis", "perception": "wis", "survival": "wis",
	"deception": "cha", "intimidation": "cha", "performance": "cha", "persuasion": "cha",
}

// modAddSkills mirrors _doMod_addSkills: each skill gets mode × PB + the
// ability modifier (mode 1 = proficient, 2 = expertise), unless the entity
// already has a higher bonus.
func modAddSkills(to map[string]any, _ []string, mod map[string]any) error {
	skills, _ := mod["skills"].(map[string]any)
	cur, ok := to["skill"].(map[string]any)
	if !ok {
		cur = map[string]any{}
		to["skill"] = cur
	}
	for _, skill := range sortedKeys(skills) {
		mode, _ := numberOf(skills[skill])
		ability, ok := skillAbility[skill]
		if !ok {
			return fmt.Errorf("addSkills: unknown skill %q", skill)
		}
		score, _ := numberOf(to[ability])
		total := int(mode)*crToPB(to["cr"]) + int(math.Floor((score-10)/2))
		var text any = json.Number(strconv.Itoa(total))
		if total >= 0 {
			text = "+" + strconv.Itoa(total)
		}
		if existing, ok := cur[skill]; ok && truthy(existing) {
			if n, ok := jsNumber(existing); ok && n < float64(total) {
				cur[skill] = text
			}
		} else {
			cur[skill] = text
		}
	}
	return nil
}

// crToPB mirrors Parser.crToPb; unknown or custom CRs give 0 (null × n in JS).
func crToPB(cr any) int {
	if m, ok := cr.(map[string]any); ok {
		cr = m["cr"]
	}
	s, ok := cr.(string)
	if !ok {
		return 0
	}
	var n float64
	parts := strings.Split(strings.TrimSpace(s), "/")
	switch len(parts) {
	case 1:
		v, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return 0
		}
		n = v
	case 2:
		a, err1 := strconv.ParseFloat(parts[0], 64)
		b, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 != nil || err2 != nil || b == 0 {
			return 0
		}
		n = a / b
	default:
		return 0
	}
	if n < 5 {
		return 2
	}
	return int(math.Ceil(n/4)) + 1
}

// spellUsesKey matches the per-frequency keys 5etools accepts ("1".."99",
// "1e".."99e").
var spellUsesKey = regexp.MustCompile(`^[1-9][0-9]?e?$`)

var spellFreqProps = []string{"recharge", "legendary", "charges", "rest", "restLong", "daily", "weekly", "monthly", "yearly"}

func spellcastingBlock(to map[string]any, name string) (map[string]any, error) {
	list, ok := to["spellcasting"].([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("no spellcasting")
	}
	if name == "" {
		sc, ok := list[0].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("spellcasting[0] is not an object")
		}
		return sc, nil
	}
	for _, el := range list {
		if nameOf(el) == name {
			return el.(map[string]any), nil
		}
	}
	return nil, fmt.Errorf("no spellcasting trait named %q", name)
}

// modAddSpells mirrors _doMod_addSpells.
func modAddSpells(to map[string]any, _ []string, mod map[string]any) error {
	sc, err := spellcastingBlock(to, stringOf(mod["name"]))
	if err != nil {
		return fmt.Errorf("addSpells: %w", err)
	}
	if add, ok := mod["spells"].(map[string]any); ok {
		spells, ok := sc["spells"].(map[string]any)
		if !ok {
			return fmt.Errorf("addSpells: spellcasting has no spells")
		}
		for _, lvl := range sortedKeys(add) {
			nu, _ := deepCopy(add[lvl]).(map[string]any)
			old, ok := spells[lvl].(map[string]any)
			if !ok || !truthy(spells[lvl]) {
				spells[lvl] = nu
				continue
			}
			for _, k := range sortedKeys(nu) {
				switch o := old[k].(type) {
				case nil:
					old[k] = nu[k]
				case []any:
					merged := append(append([]any{}, o...), asArray(nu[k])...)
					sortSpells(merged)
					old[k] = merged
				case map[string]any:
					return fmt.Errorf("addSpells: %s.%s is an object", lvl, k)
				default: // a scalar such as "slots": the new value wins
					old[k] = nu[k]
				}
			}
		}
	}
	for _, prop := range []string{"constant", "will", "ritual"} {
		if add, ok := mod[prop].([]any); ok {
			cur, _ := sc[prop].([]any)
			sc[prop] = append(append([]any{}, cur...), deepCopy(add).([]any)...)
		}
	}
	for _, prop := range spellFreqProps {
		add, ok := mod[prop].(map[string]any)
		if !ok {
			continue
		}
		for _, k := range sortedKeys(add) {
			if !spellUsesKey.MatchString(k) {
				continue
			}
			freq, ok := sc[prop].(map[string]any)
			if !ok {
				freq = map[string]any{}
				sc[prop] = freq
			}
			cur, _ := freq[k].([]any)
			freq[k] = append(append([]any{}, cur...), deepCopy(asArray(add[k])).([]any)...)
		}
	}
	return nil
}

// modReplaceSpells mirrors _doMod_replaceSpells: it swaps named spells in
// the first spellcasting block's slot levels and daily lists, re-sorting
// each list it touches.
func modReplaceSpells(to map[string]any, _ []string, mod map[string]any) error {
	sc, err := spellcastingBlock(to, "")
	if err != nil {
		return fmt.Errorf("replaceSpells: %w", err)
	}
	replace := func(holder map[string]any, key string, meta any) error {
		m, _ := meta.(map[string]any)
		list, ok := holder[key].([]any)
		if !ok {
			return fmt.Errorf("replaceSpells: no %q list", key)
		}
		for i, sp := range list {
			if strictEqual(sp, m["replace"]) {
				out := append(append([]any{}, list[:i]...), items(m, "with")...)
				out = append(out, list[i+1:]...)
				sortSpells(out)
				holder[key] = out
				return nil
			}
		}
		return fmt.Errorf("replaceSpells: spell %v not found", m["replace"])
	}
	if levels, ok := mod["spells"].(map[string]any); ok {
		spells, ok := sc["spells"].(map[string]any)
		if !ok {
			return fmt.Errorf("replaceSpells: spellcasting has no spells")
		}
		for _, lvl := range sortedKeys(levels) {
			holder, ok := spells[lvl].(map[string]any)
			if !ok {
				continue
			}
			for _, meta := range asArray(levels[lvl]) {
				if err := replace(holder, "spells", meta); err != nil {
					return err
				}
			}
		}
	}
	if daily, ok := mod["daily"].(map[string]any); ok {
		holder, ok := sc["daily"].(map[string]any)
		if !ok {
			return fmt.Errorf("replaceSpells: spellcasting has no daily spells")
		}
		for _, k := range sortedKeys(daily) {
			if !spellUsesKey.MatchString(k) {
				continue
			}
			for _, meta := range asArray(daily[k]) {
				if err := replace(holder, k, meta); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// modRemoveSpells mirrors _doMod_removeSpells. Its constant/will/ritual
// branch is a no-op in 5etools (the filtered list is discarded), so it is
// not implemented here either.
func modRemoveSpells(to map[string]any, _ []string, mod map[string]any) error {
	sc, err := spellcastingBlock(to, "")
	if err != nil {
		return fmt.Errorf("removeSpells: %w", err)
	}
	without := func(list []any, remove []any) []any {
		out := []any{}
		for _, sp := range list {
			drop := false
			for _, r := range remove {
				if strictEqual(sp, r) {
					drop = true
					break
				}
			}
			if !drop {
				out = append(out, sp)
			}
		}
		return out
	}
	if levels, ok := mod["spells"].(map[string]any); ok {
		spells, _ := sc["spells"].(map[string]any)
		for _, lvl := range sortedKeys(levels) {
			holder, ok := spells[lvl].(map[string]any)
			if !ok {
				continue
			}
			if list, ok := holder["spells"].([]any); ok {
				holder["spells"] = without(list, asArray(levels[lvl]))
			}
		}
	}
	for _, prop := range spellFreqProps {
		remove, ok := mod[prop].(map[string]any)
		if !ok {
			continue
		}
		freq, ok := sc[prop].(map[string]any)
		if !ok {
			freq = map[string]any{}
			sc[prop] = freq
		}
		for _, k := range sortedKeys(remove) {
			if !spellUsesKey.MatchString(k) {
				continue
			}
			list, ok := freq[k].([]any)
			if !ok {
				return fmt.Errorf("removeSpells: no %s %q list", prop, k)
			}
			freq[k] = without(list, asArray(remove[k]))
		}
	}
	return nil
}

// modRenameArr mirrors _doMod_renameArr: renames elements found by name.
func modRenameArr(to map[string]any, path []string, mod map[string]any) error {
	listV, _ := getPath(to, path)
	list, ok := listV.([]any)
	if !ok {
		return fmt.Errorf("renameArr: no %q array", strings.Join(path, "."))
	}
	for _, r := range items(mod, "renames") {
		rm, _ := r.(map[string]any)
		found := false
		for _, el := range list {
			if m, ok := el.(map[string]any); ok && nameOf(m) == stringOf(rm["rename"]) {
				m["name"] = rm["with"]
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("renameArr: no %q item named %v", strings.Join(path, "."), rm["rename"])
		}
	}
	return nil
}

// sortSpells mirrors sorting with SortUtil.ascSortLower: case-insensitive,
// with upper case first among otherwise equal strings. Non-strings keep
// their relative order.
func sortSpells(list []any) {
	sort.SliceStable(list, func(i, j int) bool {
		a, ok1 := list[i].(string)
		b, ok2 := list[j].(string)
		if !ok1 || !ok2 {
			return false
		}
		la, lb := strings.ToLower(a), strings.ToLower(b)
		if la != lb {
			return la < lb
		}
		return a < b // upper-case letters sort before lower-case in ASCII
	})
}

// strictEqual mirrors === for decoded JSON: objects and arrays are never
// equal (they are distinct references), scalars compare by value.
func strictEqual(a, b any) bool {
	return isPrimitive(a) && isPrimitive(b) && a == b
}

// numberOf reads a JSON number.
func numberOf(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	}
	return 0, false
}

// jsNumber mirrors Number(v) for the strings and numbers found in skill
// bonuses ("+5" → 5).
func jsNumber(v any) (float64, bool) {
	if n, ok := numberOf(v); ok {
		return n, true
	}
	s, ok := v.(string)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil
}
