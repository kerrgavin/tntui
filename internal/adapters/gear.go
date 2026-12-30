package adapters

import (
	"strconv"
	"strings"
)

// Starting equipment as the character builder reads it (character.ReadGear):
// a line for each choice, its options separated by " / ", the things in one
// by "; ".

// gearKinds are 5etools' types of equipment to choose one of.
var gearKinds = map[string]string{
	"weaponSimple": "simple weapon", "weaponSimpleMelee": "simple melee weapon", "weaponSimpleRanged": "simple ranged weapon",
	"weaponMartial": "martial weapon", "weaponMartialMelee": "martial melee weapon", "weaponMartialRanged": "martial ranged weapon",
	"instrumentMusical": "musical instrument", "setGaming": "gaming set", "toolArtisan": "artisan's tools",
	"focusSpellcastingArcane": "arcane focus", "focusSpellcastingDruidic": "druidic focus", "focusSpellcastingHoly": "holy symbol",
}

// gearLines reads defaultData, or a background's startingEquipment: groups
// of options by letter, "_" for what isn't a choice.
func gearLines(groups []any) []string {
	var out []string
	for _, v := range groups {
		g := obj(v)
		var options []string
		for _, k := range sortedKeys(g) {
			var things []string
			for _, x := range list(g[k]) {
				things = append(things, gearThings(x)...)
			}
			if len(things) == 0 {
				continue
			}
			if s := strings.Join(things, "; "); k == "_" {
				out = append(out, s)
			} else {
				options = append(options, s)
			}
		}
		if len(options) > 0 {
			out = append(out, strings.Join(options, " / "))
		}
	}
	return out
}

func gearThings(x any) []string {
	link := func(uid, shown string) string {
		if shown != "" {
			if !strings.Contains(uid, "|") {
				uid += "|"
			}
			uid += "|" + shown
		}
		return "{@item " + uid + "}"
	}
	if s, ok := x.(string); ok {
		return []string{link(s, "")}
	}
	m := obj(x)
	n := intField(m, "quantity")
	count := func(s string) string {
		if n > 1 {
			return strconv.Itoa(n) + " " + s
		}
		return s
	}
	// The separators can't be part of a thing's name.
	plain := strings.NewReplacer(";", ",", " / ", "/").Replace
	var out []string
	switch {
	case str(m, "item") != "":
		out = append(out, count(link(str(m, "item"), plain(str(m, "displayName")))))
	case str(m, "special") != "":
		s := plain(str(m, "special"))
		if w := intField(m, "worthValue"); w > 0 {
			s += " worth " + strings.Join(coinText(w), ", ")
		}
		out = append(out, count(s))
	case m["equipmentType"] != nil || m["equipmentTypes"] != nil:
		var kinds []string
		for _, t := range append(strs(m, "equipmentTypes"), str(m, "equipmentType")) {
			if k := gearKinds[t]; k != "" {
				kinds = append(kinds, k)
			}
		}
		if len(kinds) > 0 {
			k := strings.Join(kinds, " or ")
			if n > 1 {
				k = strconv.Itoa(n) + " " + k + "s"
			}
			out = append(out, "any "+k)
		}
	}
	out = append(out, coinText(intField(m, "containsValue"))...)
	return append(out, coinText(intField(m, "value"))...)
}

// coinText is a value in copper pieces in coins: "15 gp", "5 sp".
func coinText(cp int) []string {
	var out []string
	for _, c := range []struct {
		worth int
		name  string
	}{{100, "gp"}, {10, "sp"}, {1, "cp"}} {
		if n := cp / c.worth; n > 0 {
			out = append(out, strconv.Itoa(n)+" "+c.name)
			cp %= c.worth
		}
	}
	return out
}
