package builder

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/effect"
	"tntui/internal/effect/extract"
	"tntui/internal/effect/tolua"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/textutil"
)

// What entries do to a character sheet (package effect) comes from three
// places, the later over the earlier about the same thing: the wording
// (package extract), the data's own fields (givenEffects), and what's
// written by hand in effects/, a file for each book, for the features that
// neither says enough about.

//go:embed effects/*.yaml
var effectFiles embed.FS

// handEffects reads effects/, by lower-cased source.
func handEffects() (map[string]effect.Table, error) {
	files, err := effectFiles.ReadDir("effects")
	if err != nil {
		return nil, err
	}
	out := map[string]effect.Table{}
	for _, f := range files {
		data, err := effectFiles.ReadFile(path.Join("effects", f.Name()))
		if err != nil {
			return nil, err
		}
		t, err := effect.ParseTable(data)
		if err != nil {
			return nil, fmt.Errorf("effects/%s: %w", f.Name(), err)
		}
		out[strings.ToLower(strings.TrimSuffix(f.Name(), ".yaml"))] = t
	}
	return out, nil
}

// Lua for what features do in play, which effects can't say: a file for each
// book, in parts.
//
//go:embed scripts/*.lua
var scriptFiles embed.FS

// handScripts reads scripts/, by lower-cased source and then effect.Key.
func handScripts() (map[string]map[string]string, error) {
	files, err := scriptFiles.ReadDir("scripts")
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]string{}
	for _, f := range files {
		data, err := scriptFiles.ReadFile(path.Join("scripts", f.Name()))
		if err != nil {
			return nil, err
		}
		parts := map[string]string{}
		for _, part := range strings.Split("\n"+string(data), "\n--- ")[1:] {
			title, src, _ := strings.Cut(part, "\n")
			group, name, ok := strings.Cut(strings.TrimSpace(title), "/")
			if !ok {
				return nil, fmt.Errorf("scripts/%s: %q isn't Group/Name", f.Name(), title)
			}
			k := effect.Key(group, name)
			if _, twice := parts[k]; twice {
				return nil, fmt.Errorf("scripts/%s: %s is there twice", f.Name(), title)
			}
			parts[k] = strings.TrimSpace(src) + "\n"
		}
		out[strings.ToLower(strings.TrimSuffix(f.Name(), ".lua"))] = parts
	}
	return out, nil
}

// EffectScan is what a build found of effects.
type EffectScan struct {
	Entries int // that can have effects
	With    int // that have some
	ByHand  int // of those, with some written by hand
	// Unread are the features that give a proficiency in words that aren't
	// understood, and Unused the hand-written entries that name nothing.
	Unread []string
	Unused []string
}

type effectSetter struct {
	hand    map[string]effect.Table
	scripts map[string]map[string]string
	used    map[string]bool
	scan    *EffectScan
}

// set gives a body its effects; an empty list when it has none.
func (s *effectSetter) set(e *RawEntity, b any) {
	field := extract.Field(b)
	if field == nil {
		return
	}
	src := strings.ToLower(e.Source)
	table, group, byHand := s.hand[src], effectGroup(e.Kind, b), false
	list, _ := extract.Of(b, func(name string) ([]effect.Effect, bool) {
		k := effect.Key(group, name)
		got, ok := table[k]
		if ok {
			s.used[src+" "+k], byHand = true, true
		}
		return got, ok
	}, givenEffects(e, b))
	if list == nil {
		list = []effect.Effect{}
	}
	*field = list
	if name, ok := entryName(b); ok {
		k := effect.Key(group, name)
		if src, ok := s.scripts[src][k]; ok { // with its effects, which it replaces
			*extract.ScriptField(b) = tolua.Script(list) + src
			s.used[strings.ToLower(e.Source)+" script "+k], byHand = true, true
		}
	}
	s.scan.Entries++
	if len(list) > 0 {
		s.scan.With++
	}
	if byHand {
		s.scan.ByHand++
	}
	for _, x := range list {
		if x.Note == extract.Unread {
			name := e.Ref().DisplayName()
			if x.Part != "" && x.Part != name {
				name += ", " + x.Part
			}
			s.scan.Unread = append(s.scan.Unread, group+": "+name+" ("+e.Source+")")
		}
	}
}

// entryName is the name in a body that can have effects.
func entryName(b any) (string, bool) {
	f := reflect.ValueOf(b).Elem().FieldByName("Name")
	return f.String(), f.IsValid()
}

func effectGroup(k model.Kind, b any) string {
	switch b := b.(type) {
	case *body.ClassFeature:
		return b.ClassName
	case *body.SubclassFeature:
		return b.ClassName
	case *body.OptionalFeature:
		return "Option"
	}
	return map[model.Kind]string{model.KindFeat: "Feat", model.KindSpecies: "Species", model.KindBackground: "Background"}[k]
}

// unused lists the hand-written entries of books that were read but name
// none of their features.
func (s *effectSetter) unused(store *Store) {
	read := map[string]bool{}
	for _, e := range store.All() {
		read[strings.ToLower(e.Source)] = true
	}
	for src, t := range s.hand {
		if !read[src] {
			s.scan.Unused = append(s.scan.Unused, src+": no such book")
			continue
		}
		for k := range t {
			if !s.used[src+" "+k] {
				s.scan.Unused = append(s.scan.Unused, src+": "+k)
			}
		}
	}
	for src, parts := range s.scripts {
		for k := range parts {
			if read[src] && !s.used[src+" script "+k] {
				s.scan.Unused = append(s.scan.Unused, src+": script "+k)
			}
		}
	}
	sort.Strings(s.scan.Unused)
	sort.Strings(s.scan.Unread)
}

// The data's own fields.

type fields = map[string]any

func fieldList(v any) []any { l, _ := v.([]any); return l }

func fieldMap(v any) fields { m, _ := v.(map[string]any); return m }

func fieldInt(v any) int {
	switch v := v.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	case bool:
		if v {
			return 1
		}
	case string:
		n, _ := strconv.Atoi(strings.TrimPrefix(v, "+"))
		return n
	}
	return 0
}

func fieldTexts(v any) []string {
	var out []string
	for _, x := range fieldList(v) {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// countOrNone leaves out a count of 1, which is what none means.
func countOrNone(n int) effect.Amount {
	if n <= 1 {
		return ""
	}
	return effect.Number(n)
}

func choose(what string, n int, from []string) effect.Effect {
	return effect.Effect{Choose: &effect.Choose{What: what, Count: countOrNone(n), From: from}}
}

// givenEffects reads the fields of an entry's data. nil when it has none,
// or they're of no use to a sheet; for items, whose fields are complete, an
// empty list.
func givenEffects(e *RawEntity, b any) []effect.Effect {
	d := e.Data
	var out []effect.Effect
	switch e.Kind {
	case model.KindFeat, model.KindSpecies, model.KindBackground, model.KindOptionalFeature:
	case model.KindItem, model.KindBaseItem, model.KindMagicVariant:
		return itemEffects(e, b.(*body.Item))
	default:
		return nil
	}
	if e.Kind == model.KindFeat {
		out = append(out, abilityEffects(fieldList(d["ability"]))...)
	}
	if e.Kind != model.KindBackground { // its skills are a field of the body
		out = append(out, proficiencies(d["skillProficiencies"], effect.Skill, skillName, func(g *effect.Grant) *[]string { return &g.Skills })...)
	}
	out = append(out, proficiencies(d["toolProficiencies"], effect.Tool, titleName, func(g *effect.Grant) *[]string { return &g.Tools })...)
	if !hasKey(d["languageProficiencies"], "other") { // the text names it
		out = append(out, proficiencies(d["languageProficiencies"], effect.Language, titleName, func(g *effect.Grant) *[]string { return &g.Languages })...)
	}
	out = append(out, proficiencies(d["armorProficiencies"], "", armorName, func(g *effect.Grant) *[]string { return &g.Armor })...)
	out = append(out, proficiencies(d["weaponProficiencies"], effect.Training, weaponName, func(g *effect.Grant) *[]string { return &g.Weapons })...)
	out = append(out, proficiencies(d["expertise"], effect.Expertise, skillName, func(g *effect.Grant) *[]string { return &g.Expertise })...)
	out = append(out, proficiencies(d["savingThrowProficiencies"], effect.Save, strings.ToLower, func(g *effect.Grant) *[]string { return &g.Saves })...)
	if l := fieldList(d["skillToolLanguageProficiencies"]); len(l) == 1 && e.Kind != model.KindBackground {
		for _, c := range fieldList(fieldMap(l[0])["choose"]) {
			out = append(out, choose(effect.SkillTool, max(fieldInt(fieldMap(c)["count"]), 1), nil))
		}
	}
	if e.Kind == model.KindSpecies {
		for range fieldList(d["feats"]) {
			out = append(out, choose(effect.Feat, 1, nil))
		}
	} else { // a species' own fields
		var senses []string
		for _, s := range fieldList(d["senses"]) {
			for _, k := range sortedKeys(fieldMap(s)) {
				senses = append(senses, fmt.Sprintf("%s %d ft.", k, fieldInt(fieldMap(s)[k])))
			}
		}
		if len(senses) > 0 {
			out = append(out, effect.Effect{Grant: &effect.Grant{Senses: senses}})
		}
	}
	var resist []string
	for _, r := range fieldList(d["resist"]) {
		if s, ok := r.(string); ok {
			resist = append(resist, s)
		} else if c := fieldMap(fieldMap(r)["choose"]); c != nil {
			out = append(out, choose(effect.Resistance, max(fieldInt(c["count"]), 1), fieldTexts(c["from"])))
		}
	}
	if len(resist) > 0 && e.Kind != model.KindSpecies {
		out = append(out, effect.Effect{Grant: &effect.Grant{Resist: resist}})
	}
	return append(out, spellEffects(fieldList(d["additionalSpells"]))...)
}

func hasKey(v any, key string) bool {
	return slices.ContainsFunc(fieldList(v), func(m any) bool { _, ok := fieldMap(m)[key]; return ok })
}

// abilityEffects are a feat's increases. Of several ways to take them (the
// Ability Score Improvement) there's none here: they have their own step.
func abilityEffects(l []any) []effect.Effect {
	if len(l) != 1 {
		return nil
	}
	m := fieldMap(l[0])
	top := fieldInt(m["max"])
	if top == 20 {
		top = 0
	}
	var out []effect.Effect
	for _, a := range effect.Abilities {
		if n := fieldInt(m[a]); n != 0 {
			out = append(out, effect.Effect{Ability: &effect.Ability{Of: []string{a}, Add: n, Max: top}})
		}
	}
	if c := fieldMap(m["choose"]); c != nil && c["weighted"] == nil {
		from := fieldTexts(c["from"])
		if len(from) == len(effect.Abilities) {
			from = nil
		}
		add := fieldInt(c["amount"])
		if add == 1 {
			add = 0
		}
		x := choose(effect.Score, max(fieldInt(c["count"]), 1), from)
		x.Choose.Add, x.Choose.Max = add, top
		out = append(out, x)
	}
	return out
}

func skillName(s string) string {
	for _, k := range effect.Skills {
		if strings.EqualFold(k, s) {
			return k
		}
	}
	return ""
}

func titleName(s string) string { return textutil.TitleCase(s) }

func armorName(s string) string {
	switch s {
	case "light", "medium", "heavy":
		return strings.ToUpper(s[:1]) + s[1:] + " armor"
	case "shield", "shields":
		return "Shields"
	}
	return ""
}

func weaponName(s string) string {
	s, _, _ = strings.Cut(s, "|")
	switch s {
	case "simple", "martial":
		return strings.ToUpper(s[:1]) + s[1:] + " weapons"
	case "":
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// anyOf are the data's words for a choice of a type.
var anyOf = map[string]struct {
	what string // empty: what the field is of
	from []string
}{
	"any": {}, "anySkill": {}, "anyStandard": {}, "anyLanguage": {}, "anyTool": {}, "anyProficientSkill": {}, "anyExotic": {}, "anyRare": {},
	"anyArtisansTool":      {from: []string{"artisan's tools"}},
	"anyGamingSet":         {from: []string{"gaming set"}},
	"anyMusicalInstrument": {from: []string{"instrument"}},
}

// proficiencies reads a field of them: a list of alternatives, each a set
// of names and choices. Of several, the player's isn't known: a note.
func proficiencies(v any, what string, name func(string) string, to func(*effect.Grant) *[]string) []effect.Effect {
	l := fieldList(v)
	if len(l) == 0 {
		return nil
	}
	var out []effect.Effect
	if len(l) > 1 {
		return []effect.Effect{{Note: "gives one of several sets of proficiencies: set yours under Details"}}
	}
	m := fieldMap(l[0])
	var names []string
	for _, k := range sortedKeys(m) {
		if a, ok := anyOf[k]; ok && what != "" {
			out = append(out, choose(what, fieldInt(m[k]), a.from))
			continue
		}
		if k == "choose" && what != "" {
			c := fieldMap(m[k])
			var from []string
			for _, f := range fieldTexts(c["from"]) {
				if a, ok := anyOf[f]; ok {
					from = append(from, a.from...)
				} else if n := name(f); n != "" {
					from = append(from, n)
				}
			}
			out = append(out, choose(what, max(fieldInt(c["count"]), 1), from))
			continue
		}
		if n := name(k); n != "" && m[k] == true {
			names = append(names, n)
		}
	}
	if len(names) > 0 {
		g := &effect.Grant{}
		*to(g) = names
		out = append([]effect.Effect{{Grant: g}}, out...)
	}
	return out
}

// spellEffects are the spells a feat, species or option gives by name, and
// how often they're cast without a slot. Those the player picks are a note.
func spellEffects(l []any) []effect.Effect {
	if len(l) == 0 {
		return nil
	}
	const picks = "gives spells of your choice: add them under Spells"
	if len(l) > 1 {
		return []effect.Effect{{Note: picks}}
	}
	var out []effect.Effect
	chosen := false
	m := fieldMap(l[0])
	for _, kind := range []string{"innate", "known", "prepared"} {
		by := fieldMap(m[kind])
		for _, lv := range sortedKeys(by) {
			from := fieldInt(lv)
			if from == 0 && lv != "_" {
				continue // by spell slot, for those who can cast it
			}
			if from == 1 {
				from = 0
			}
			give := func(v any) []string {
				var names, refs []string
				for _, x := range fieldList(v) {
					s, ok := x.(string)
					if !ok {
						chosen = true
						continue
					}
					s, _, _ = strings.Cut(s, "#")
					n, src, ok := strings.Cut(s, "|")
					if !ok {
						src = model.KindSpell.DefaultSource()
					}
					names = append(names, textutil.TitleCase(n))
					refs = append(refs, n+"|"+strings.ToUpper(src))
				}
				if len(refs) > 0 {
					out = append(out, effect.Effect{From: from, Grant: &effect.Grant{Spells: refs}})
				}
				return names
			}
			if _, plain := by[lv].([]any); plain {
				give(by[lv])
				continue
			}
			how := fieldMap(by[lv])
			for _, k := range sortedKeys(how) {
				reset := map[string]string{"daily": effect.ResetLong, "rest": effect.ResetShort}[k]
				if reset == "" {
					if k != "resource" { // paid for with points
						give(how[k])
					}
					continue
				}
				for _, n := range sortedKeys(fieldMap(how[k])) {
					names := give(fieldMap(how[k])[n])
					num, each := strings.CutSuffix(n, "e")
					use := func(name string) {
						out = append(out, effect.Effect{From: from, Use: &effect.Use{Name: name, Max: effect.Amount(num), Reset: reset}})
					}
					switch {
					case len(names) == 0:
					case each:
						for _, x := range names {
							use(x)
						}
					default:
						use(strings.Join(names, " or "))
					}
				}
			}
		}
	}
	if chosen {
		out = append(out, effect.Effect{Note: picks})
	}
	return out
}

var (
	bonusSentence = map[string]*regexp.Regexp{
		"ac":    regexp.MustCompile(`(?i)bonus to (?:your )?(?:AC|Armor Class)\b`),
		"saves": regexp.MustCompile(`(?i)bonus to [^.]*saving throws`),
	}
	alwaysRe   = regexp.MustCompile(`(?i)\b(?:while|when|if|as long as) (?:(?:you(?:'re| are| have)?|the \w+ is|it's|it is|this) )?(?:both )?(?:wear(?:ing)?|hold(?:ing)?|carry(?:ing)?|attuned|wield(?:ing)?|on your person|in your possession|worn|using)\b`)
	noArmorRe  = regexp.MustCompile(`(?i)if you(?:'re| are) wearing no armor(?: and using no shield| and (?:aren't|not) (?:using|wielding) a shield)?`)
	sometimeRe = regexp.MustCompile(`(?i)\b(?:while|when|whenever|if|against|until|for (?:1|10|the next|one)|as an? (?:action|bonus action|reaction)|first|instead|made to|as long as)\b`)
	sentenceRe = regexp.MustCompile(`[^.]+\.?`)
)

// sometimes looks at how an item's text words a bonus: under a condition
// the sheet knows, or one it doesn't.
func sometimes(text, key string) (when []string, unknown bool) {
	for _, s := range sentenceRe.FindAllString(text, -1) {
		if !bonusSentence[key].MatchString(s) {
			continue
		}
		if m := noArmorRe.FindString(s); m != "" {
			when = []string{"no armor"}
			if strings.Contains(m, "shield") {
				when = append(when, "no shield")
			}
			s = strings.Replace(s, m, "", 1)
		}
		return when, sometimeRe.MatchString(alwaysRe.ReplaceAllString(s, ""))
	}
	return nil, false
}

// brieflyRe is an item that has to be used, for a while.
var brieflyRe = regexp.MustCompile(`(?i)\b(?:for (?:up to )?(?:\d+|one|the next) (?:\w+ )?(?:minutes?|hours?)|as an? (?:magic |bonus )?action|command word|bonus action|magic action|expend|when you drink)\b`)

// speedEffects reads how an item changes speeds. What has to be used first
// is a switch.
func speedEffects(name, text string, sp map[string]any) []effect.Effect {
	var out []effect.Effect
	var when []string
	if len(text) > 3500 || strings.Contains(text, "piety") { // it does too much to tell when it holds
		return []effect.Effect{{Note: "changes how fast you move: see its card"}}
	}
	if strings.HasPrefix(name, "Potion") {
		when = []string{effect.WhenActive(name)}
	}
	last := ""
	for _, s := range sentenceRe.FindAllString(text, -1) {
		if low := strings.ToLower(s); strings.Contains(low, "speed") && brieflyRe.MatchString(last+s) {
			when = []string{effect.WhenActive(name)}
		}
		last = s
	}
	var speeds []string
	equal, static := fieldMap(sp["equal"]), fieldMap(sp["static"])
	for _, mode := range []string{"walk", "burrow", "climb", "fly", "swim"} {
		if n := fieldInt(static[mode]); n > 0 {
			speeds = append(speeds, fmt.Sprintf("%s %d ft.", mode, n))
		} else if equal[mode] != nil {
			speeds = append(speeds, mode)
		}
	}
	if len(speeds) > 0 {
		out = append(out, effect.Effect{When: when, Grant: &effect.Grant{Speeds: speeds}})
	}
	if n := fieldInt(fieldMap(sp["bonus"])["*"]) + fieldInt(fieldMap(sp["bonus"])["walk"]); n != 0 {
		out = append(out, effect.Effect{When: when, Bonus: &effect.Bonus{To: []string{"speed"}, Add: effect.Number(n)}})
	}
	if sp["multiply"] != nil {
		out = append(out, effect.Effect{Note: "changes how fast you move: see its card"})
	}
	return out
}

// itemEffects reads an item's fields: what it adds while it's worn or held.
func itemEffects(e *RawEntity, it *body.Item) []effect.Effect {
	d := e.Data
	if inh := fieldMap(d["inherits"]); inh != nil { // a generic variant
		d = inh
	}
	get := func(k string) int {
		if n := fieldInt(d[k]); n != 0 {
			return n
		}
		return fieldInt(fieldMap(d["_specInject"])[k])
	}
	out := []effect.Effect{}
	var b strings.Builder
	for _, ns := range []entries.Nodes{it.Entries, it.AdditionalEntries} {
		for _, n := range ns {
			b.WriteString(extract.Text(n) + ". ")
		}
	}
	text := b.String()
	weapon := slices.Contains(it.Types, "melee weapon") || slices.Contains(it.Types, "ranged weapon")
	if all := get("bonusWeapon"); weapon {
		if hit, dmg := all+get("bonusWeaponAttack"), all+get("bonusWeaponDamage"); hit != 0 || dmg != 0 {
			a := &effect.Attack{Weapons: []string{effect.ThisWeapon}}
			if hit != 0 {
				a.Hit = effect.Number(hit)
			}
			if dmg != 0 {
				a.Damage = effect.Number(dmg)
			}
			out = append(out, effect.Effect{Attack: a})
		}
	}
	add := func(n int, to string) {
		if n != 0 {
			out = append(out, effect.Effect{Bonus: &effect.Bonus{To: []string{to}, Add: effect.Number(n)}})
		}
	}
	for _, x := range []struct{ field, key, label string }{{"bonusAc", "ac", "Armor Class"}, {"bonusSavingThrow", "saves", "saving throws"}} {
		n := get(x.field)
		if n == 0 {
			continue
		}
		when, unknown := sometimes(text, x.key)
		if unknown {
			out = append(out, effect.Effect{Note: fmt.Sprintf("its %+d to %s isn't always on, so it isn't counted", n, x.label)})
			continue
		}
		out = append(out, effect.Effect{When: when, Bonus: &effect.Bonus{To: []string{x.key}, Add: effect.Number(n)}})
	}
	add(get("bonusSpellAttack"), "spell-attack")
	add(get("bonusSpellSaveDc"), "spell-dc")
	add(get("bonusAbilityCheck"), "checks")
	if a := fieldMap(d["ability"]); a != nil {
		if set := fieldMap(a["static"]); set != nil {
			for _, k := range effect.Abilities {
				if n := fieldInt(set[k]); n > 0 {
					out = append(out, effect.Effect{Ability: &effect.Ability{Of: []string{k}, Set: n}})
				}
			}
		}
		for _, k := range effect.Abilities {
			if fieldInt(a[k]) != 0 || a["choose"] != nil { // up to a maximum the data doesn't give, or for good
				out = append(out, effect.Effect{Note: "raises an ability score: set it under Abilities"})
				break
			}
		}
	}
	if r := fieldTexts(d["resist"]); len(r) > 0 && !strings.Contains(strings.ToLower(it.Name), "potion") {
		out = append(out, effect.Effect{Grant: &effect.Grant{Resist: r}})
	}
	if sp := fieldMap(d["modifySpeed"]); sp != nil {
		out = append(out, speedEffects(it.Name, text, sp)...)
	}
	if d["stealth"] == true {
		out = append(out, effect.Effect{Advantage: &effect.Advantage{On: []string{"Stealth"}, Disadvantage: true}})
	}
	return append(out, chargeEffects(d, it.Name, text)...)
}

// chargeEffects are an item's charges, what its spells take of them, and
// those it casts so many times a day.
func chargeEffects(d fields, name, text string) []effect.Effect {
	var out []effect.Effect
	use := func(u *effect.Use) { out = append(out, effect.Effect{Use: u}) }
	resets := map[string]string{"dawn": effect.ResetDawn, "dusk": effect.ResetDawn, "midnight": effect.ResetDawn, "restLong": effect.ResetLong, "restShort": effect.ResetShort}
	var charges *effect.Use
	if n := fieldInt(d["charges"]); n > 0 {
		charges = &effect.Use{Name: name, Max: effect.Number(n), Reset: effect.ResetNone}
		if when, ok := d["recharge"].(string); ok && resets[when] != "" {
			charges.Reset = resets[when]
			if s, ok := d["rechargeAmount"].(string); ok && charges.Reset == effect.ResetDawn {
				charges.Back = extract.Refill(markup.Plain(s), n)
			} else if k := fieldInt(d["rechargeAmount"]); k > 0 && charges.Reset == effect.ResetDawn {
				charges.Back = extract.Refill(strconv.Itoa(k), n)
			}
		} else if u := extract.Charges(name, text); u != nil {
			charges = u
		}
		use(charges)
	} else if _, rolled := d["charges"].(string); rolled {
		out = append(out, effect.Effect{Note: "has a number of charges that's rolled: add a counter for them in the tracker"})
	} else if charges = extract.Charges(name, text); charges != nil {
		use(charges)
	}
	by := fieldMap(d["attachedSpells"])
	names := func(v any) []string {
		var l []string
		for _, s := range fieldTexts(v) {
			s, _, _ = strings.Cut(s, "|")
			s, _, _ = strings.Cut(s, "#")
			l = append(l, textutil.TitleCase(s))
		}
		return l
	}
	if charges != nil {
		costs := fieldMap(by["charges"])
		for _, k := range sortedKeys(costs) {
			n, err := strconv.Atoi(k)
			if err != nil || n < 1 {
				continue // free
			}
			for _, s := range names(costs[k]) {
				x := &effect.Spend{Name: s, From: name}
				if n > 1 {
					x.Cost = effect.Number(n)
				}
				out = append(out, effect.Effect{Spend: x})
			}
		}
	}
	for _, x := range []struct{ key, reset string }{{"daily", effect.ResetDawn}, {"rest", effect.ResetShort}, {"limited", effect.ResetNone}} {
		times := fieldMap(by[x.key])
		for _, k := range sortedKeys(times) {
			num, each := strings.CutSuffix(k, "e")
			n, err := strconv.Atoi(num)
			l := names(times[k])
			if err != nil || n < 1 || len(l) == 0 {
				continue
			}
			if !each {
				l = []string{strings.Join(l, " or ")}
			}
			for _, s := range l {
				use(&effect.Use{Name: s + " (" + name + ")", Max: effect.Number(n), Reset: x.reset})
			}
		}
	}
	return out
}

// trimEffects takes out of an SRD pack's effects what names something
// outside the release.
func trimEffects(b any, in map[string]bool) {
	f := extract.Field(b)
	if f == nil {
		return
	}
	out := []effect.Effect{}
	for _, e := range *f {
		if slices.ContainsFunc(e.When, func(w string) bool { _, ok := effect.NeedsFeature(w); return ok }) {
			continue
		}
		if e.Grant != nil && len(e.Grant.Spells) > 0 {
			e.Grant.Spells = slices.DeleteFunc(e.Grant.Spells, func(s string) bool {
				n, src, _ := strings.Cut(s, "|")
				return !inRelease(model.Ref{Kind: model.KindSpell, Name: n, Source: src}, in)
			})
			if e.Grant.Empty() {
				continue
			}
		}
		out = append(out, e)
	}
	*f = out
}
