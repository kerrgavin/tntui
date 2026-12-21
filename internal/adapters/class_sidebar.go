package adapters

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/textutil"
)

// classSidebar ports 5etools' class sidebar (js/render-class.js and the
// Renderer.class helpers) as entries blocks: in the 2014 style "Hit
// Points", "Proficiencies" and "Starting Equipment"; in the 2024 style
// "Core Traits"; then "Multiclassing" in both.
func classSidebar(d map[string]any, classic bool) ([]any, error) {
	var out []any
	block := func(name string, ents []any) {
		if len(ents) > 0 {
			out = append(out, map[string]any{"type": "entries", "name": name, "entries": ents})
		}
	}
	line := func(label, value string) string { return "{@b " + label + ":} " + value }
	profs := obj(d["startingProficiencies"])
	hd := obj(d["hd"])
	name := str(d, "name")
	if classic {
		if hd != nil {
			block("Hit Points", []any{
				line("Hit Dice", hitDiceEntry(hd, true)),
				line("Hit Points at 1st Level", hpFirst(hd, true)),
				line("Hit Points at Higher Levels", hpHigher(name, hd, true)),
			})
		}
		or := func(v []any, f func([]any, bool) string) string {
			if v == nil {
				return "none"
			}
			return f(v, true)
		}
		saves := "none"
		if p := strs(d, "proficiency"); len(p) > 0 {
			saves = strings.Join(fullAbilities(p), ", ")
		}
		block("Proficiencies", []any{
			line("Armor", or(list(profs["armor"]), armorProfs)),
			line("Weapons", or(list(profs["weapons"]), weaponProfs)),
			line("Tools", or(list(profs["tools"]), toolProfs)),
			line("Saving Throws", saves),
			line("Skills", or(list(profs["skills"]), skillProfs)),
		})
		block("Starting Equipment", startingEquipment(obj(d["startingEquipment"]), true))
	} else {
		var core []any
		if pa := list(d["primaryAbility"]); pa != nil {
			var opts []string
			for _, o := range pa {
				m := obj(o)
				var abs []string
				for _, ab := range sortedAbilities(m) {
					if m[ab] == true {
						abs = append(abs, abilityName(ab))
					}
				}
				opts = append(opts, conjunct(abs, ", ", " and "))
			}
			core = append(core, line("Primary Ability", conjunct(opts, ", ", " or ")))
		}
		if hd != nil {
			core = append(core,
				line("Hit Point Die", hitDiceEntry(hd, false)+" per "+name+" level"),
				line("Hit Points at Level 1", hpFirst(hd, false)),
				line("Hit Points per additional "+name+" Level", hpHigher(name, hd, false)))
		}
		if p := strs(d, "proficiency"); len(p) > 0 {
			core = append(core, line("Saving Throw Proficiencies", strings.Join(fullAbilities(p), ", ")))
		}
		for _, p := range []struct {
			key, label string
			f          func([]any, bool) string
		}{{"skills", "Skill Proficiencies", skillProfs}, {"weapons", "Weapon Proficiencies", weaponProfs},
			{"tools", "Tool Proficiencies", toolProfs}, {"armor", "Armor Training", armorProfs}} {
			if v := list(profs[p.key]); v != nil {
				core = append(core, line(p.label, p.f(v, false)))
			}
		}
		core = append(core, startingEquipment(obj(d["startingEquipment"]), false)...)
		block("Core Traits", core)
	}
	block("Multiclassing", multiclassing(d, classic))
	return out, nil
}

func fullAbilities(abs []string) []string {
	out := make([]string, len(abs))
	for i, a := range abs {
		out[i] = abilityName(a)
	}
	return out
}

// hitDiceEntry ports Renderer.class.getHitDiceEntry.
func hitDiceEntry(hd map[string]any, classic bool) string {
	n, f := intField(hd, "number"), text(hd["faces"])
	roll := strconv.Itoa(n) + "d" + f
	if classic {
		return "{@dice " + roll + "||Hit die}"
	}
	disp := "D" + f
	if n != 1 {
		disp = strconv.Itoa(n) + disp
	}
	return "{@dice " + roll + "|" + disp + "|Hit die}"
}

func hpFirst(hd map[string]any, classic bool) string {
	hp := strconv.Itoa(intField(hd, "number") * intField(hd, "faces"))
	return hp + pick(classic, " + your Constitution modifier", " + Con. modifier")
}

func hpHigher(name string, hd map[string]any, classic bool) string {
	avg := jsNumber(float64(intField(hd, "number")*intField(hd, "faces"))/2 + 1)
	if classic {
		return hitDiceEntry(hd, true) + " (or " + avg + ") + your Constitution modifier per " + name + " level after 1st"
	}
	return hitDiceEntry(hd, false) + " + your Con. modifier, or, " + avg + " + your Con. modifier"
}

// armorProfs ports Renderer.class.getRenderedArmorProfs.
func armorProfs(v []any, classic bool) string {
	var types, other []string
	var typeVals []string
	for _, a := range v {
		if s, ok := a.(string); ok && (s == "light" || s == "medium" || s == "heavy") {
			typeVals = append(typeVals, s)
			continue
		}
		switch {
		case obj(a) != nil:
			other = append(other, str(obj(a), "full"))
		case text(a) == "shield":
			// 5etools' 2014 branch forgets to return, so both styles get this.
			other = append(other, "{@item shield|XPHB|Shields}")
		default:
			other = append(other, text(a))
		}
	}
	for i, a := range typeVals {
		disp := a
		if !classic {
			disp = textutil.TitleCase(a)
		}
		if classic || i == len(typeVals)-1 {
			disp += " armor"
		}
		types = append(types, "{@filter "+disp+"|items|type="+a+" armor}")
	}
	if classic {
		return strings.Join(append(types, other...), ", ")
	}
	return conjunct(nonEmpty(append([]string{conjunct(types, ", ", " and ")}, other...)...), ", ", " and ")
}

// weaponProfs ports Renderer.class.getRenderedWeaponProfs.
func weaponProfs(v []any, classic bool) string {
	var simple, other []string
	var vals []string
	for _, w := range v {
		if s, ok := w.(string); ok && (s == "simple" || s == "martial") {
			vals = append(vals, s)
			continue
		}
		if m := obj(w); m != nil {
			other = append(other, str(m, "proficiency"))
			continue
		}
		other = append(other, text(w))
	}
	for i, w := range vals {
		disp := w
		if !classic {
			disp = textutil.TitleCase(w)
		}
		if classic || i == len(vals)-1 {
			disp += " weapons"
		}
		simple = append(simple, "{@filter "+disp+"|items|type="+w+" weapon}")
	}
	pts := append(simple, other...)
	if classic {
		return strings.Join(pts, ", ")
	}
	return conjunct(pts, ", ", " and ")
}

// toolProfs ports Renderer.class.getRenderedToolProfs.
func toolProfs(v []any, classic bool) string {
	pts := toStrings(v)
	if classic {
		return strings.Join(pts, ", ")
	}
	return conjunct(pts, ", ", " and ")
}

var allSkills = []string{"athletics", "acrobatics", "sleight of hand", "stealth", "arcana", "history",
	"investigation", "nature", "religion", "animal handling", "insight", "medicine", "perception", "survival",
	"deception", "intimidation", "performance", "persuasion"}

// skillProfs ports Renderer.class.getRenderedSkillProfs
// (Parser.skillProficienciesToFull).
func skillProfs(v []any, classic bool) string {
	def := pick(classic, "PHB", "XPHB")
	skill := func(uid string) string {
		name, src, found := strings.Cut(uid, "|")
		if !found || src == "" {
			src = def
		}
		return "{@skill " + textutil.TitleCase(name) + "|" + src + "}"
	}
	var parts []string
	for _, x := range v {
		m := obj(x)
		if n, ok := num(m["any"]); ok {
			from := make([]any, len(allSkills))
			for i, s := range allSkills {
				from[i] = s
			}
			m = map[string]any{"choose": map[string]any{"from": from, "count": json.Number(strconv.Itoa(n))}}
		}
		var keys []string
		for k, val := range m {
			if k != "choose" && val != false && val != nil {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool { return strings.ToLower(keys[i]) < strings.ToLower(keys[j]) })
		var base []string
		for _, k := range keys {
			base = append(base, skill(k))
		}
		choose := ""
		if ch := obj(m["choose"]); ch != nil {
			count := 1
			if n, ok := num(ch["count"]); ok {
				count = n
			}
			from := toStrings(ch["from"])
			cs := strconv.Itoa(count)
			switch {
			case len(from) == 18 && classic:
				choose = "choose any " + pick(count == 1, "skill", cs)
			case len(from) == 18:
				choose = "{@i Choose any " + cs + " " + pick(count == 1, "skill", "skills") + "} (see {@book chapter 1|XPHB|1|Skill List})"
			default:
				names := make([]string, len(from))
				for i, f := range from {
					names[i] = skill(f)
				}
				if classic {
					choose = "choose " + cs + " from " + conjunct(names, ", ", " and ")
				} else {
					choose = "{@i Choose " + cs + ":} " + conjunct(names, ", ", " or ")
				}
			}
		}
		b := conjunct(base, ", ", " and ")
		switch {
		case b != "" && choose != "":
			parts = append(parts, b+"; and "+choose)
		case b != "":
			parts = append(parts, b)
		case choose != "":
			parts = append(parts, choose)
		}
	}
	return upperFirstStr(strings.Join(parts, " {@i or} ")) + "."
}

// startingEquipment ports Renderer.class.getHtmlPtStartingEquipment.
func startingEquipment(eq map[string]any, classic bool) []any {
	if eq == nil {
		return nil
	}
	def := list(eq["default"])
	if boolField(eq, "additionalFromBackground") && len(def) > 0 {
		out := []any{"You start with the following items, plus anything provided by your background.",
			map[string]any{"type": "list", "items": def}}
		if g, ok := eq["goldAlternative"]; ok && g != nil {
			out = append(out, "Alternatively, you may start with "+text(g)+" gp to buy your own equipment.")
		}
		return out
	}
	ents := list(eq["entries"])
	if classic || len(ents) == 0 {
		return ents
	}
	first, ok := ents[0].(string)
	if !ok {
		return ents
	}
	return append([]any{"{@b Starting Equipment:} " + first}, ents[1:]...)
}

// requirementsText ports _getPtRequirements' ability part: "Strength 13;
// Dexterity 13 or Strength 13".
func requirementsText(req map[string]any) []any {
	part := func(m map[string]any, joiner string) string {
		var out []string
		for _, ab := range sortedAbilities(m) {
			if _, ok := abilityFull[ab]; ok {
				out = append(out, abilityName(ab)+" "+text(m[ab]))
			}
		}
		return strings.Join(out, joiner)
	}
	var ors []string
	for _, o := range list(req["or"]) {
		ors = append(ors, part(obj(o), " or "))
	}
	ab := strings.Join(nonEmpty(strings.Join(ors, "; "), part(req, ", ")), "; ")
	var out []any
	if ab != "" {
		out = append(out, "{@b Ability Score Minimum:} "+ab)
	}
	return append(out, list(req["entries"])...)
}

// multiclassing ports _getCommonElements_multiclassing.
func multiclassing(d map[string]any, classic bool) []any {
	mc := obj(d["multiclassing"])
	if mc == nil {
		return nil
	}
	req := obj(mc["requirements"])
	special := str(mc, "requirementsSpecial")
	var out []any
	if d["primaryAbility"] != nil {
		out = append(out, "To qualify for a new class, you must have a score of at least 13 in the primary ability of the new class and your current classes.")
	} else if req != nil {
		out = append(out, requirementsText(req)...)
	}
	if special != "" {
		out = append(out, "To qualify for a new class, you must meet the prerequisites for both your current class and your new one.",
			"{@b Other Prerequisites:} "+special)
	}
	out = append(out, list(mc["entries"])...)
	gained := obj(mc["proficienciesGained"])
	if req != nil && gained != nil {
		out = append(out, "When you gain a level in a class other than your first, you gain only some of that class's starting proficiencies.")
	}
	type part struct {
		key, classicLabel, oneLabel string
		f                           func([]any, bool) string
	}
	parts := []part{{"armor", "Armor", "Armor Training", armorProfs}, {"weapons", "Weapons", "Weapon Proficiencies", weaponProfs},
		{"tools", "Tools", "Tool Proficiencies", toolProfs}, {"skills", "Skills", "Skill Proficiencies", skillProfs}}
	if !classic {
		parts = []part{parts[3], parts[1], parts[2], parts[0]}
	}
	for _, p := range parts {
		if v := list(gained[p.key]); v != nil {
			out = append(out, "{@b "+pick(classic, p.classicLabel, p.oneLabel)+":} "+p.f(v, classic))
		}
	}
	return out
}
