package adapters

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/builder/sources"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/textutil"
)

// Species loads races.json (T46): races, and subraces merged with their
// race as 5etools does (Renderer.race.mergeSubraces with isAddBaseRaces):
// "Elf (High)" is its own entity with the elf's traits merged in, and
// "Elf" stays an entity listing its subraces.
type Species struct {
	subraces []map[string]any // raw, merged in Derive
}

// Keys a species' data carries from Derive to Convert.
const (
	raceBaseEntries = "_baseRaceEntries" // set on a race with subraces: the entries its card shows
	raceParent      = "_raceParent"      // "Name|Source" of a merged subrace's base race
)

// Name implements builder.Adapter.
func (*Species) Name() string { return "species" }

// Files implements builder.Adapter.
func (a *Species) Files(string) ([]string, error) { return []string{"races.json"}, nil }

// Read implements builder.Adapter.
func (a *Species) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	a.subraces = nil
	for _, d := range docs {
		for _, v := range list(d.Root["subrace"]) {
			if m := obj(v); m != nil {
				a.subraces = append(a.subraces, m)
			}
		}
	}
	return builder.ExtractAll(docs, "race", model.KindSpecies), nil
}

// Derive implements builder.Deriver: it merges the subraces into their
// races, once the races' _copy references are resolved and before their
// _versions are expanded (a merged subrace keeps its own _versions).
func (a *Species) Derive(s *builder.Store, src *sources.Catalog) []builder.Problem {
	var problems []builder.Problem
	problem := func(ref model.Ref, format string, args ...any) {
		problems = append(problems, builder.Problem{Stage: "derive", Ref: ref, Msg: fmt.Sprintf(format, args...)})
	}
	subs := a.resolveSubraceCopies(problem)
	var races []*builder.RawEntity
	for _, e := range s.All() {
		if e.Kind == model.KindSpecies {
			races = append(races, e)
			prepareRace(e.Data)
		}
	}
	// Adopt the subraces (getPostProcessedSiteJson), in data order.
	byRace := map[*builder.RawEntity][]map[string]any{}
	for _, sr := range subs {
		ref := model.Ref{Kind: model.KindSpecies, Name: str(sr, "raceName"), Source: str(sr, "raceSource")}
		r, ok := s.Get(ref)
		if !ok || r.Name != ref.Name || r.Source != ref.Source { // 5etools matches exactly
			problem(ref, "subrace %q: race not found", str(sr, "name"))
			continue
		}
		byRace[r] = append(byRace[r], sr)
	}
	abbrev := model.SourceLabel // Parser.sourceJsonToAbv
	for _, r := range races {
		srs := byRace[r]
		if len(srs) == 0 {
			continue
		}
		race := r.Data
		for _, sr := range srs {
			if str(sr, "source") == "" {
				sr["source"] = str(race, "source")
			}
		}
		sort.SliceStable(srs, func(i, j int) bool {
			ni, nj := strings.ToLower(firstNonEmpty(str(srs[i], "name"), "_")), strings.ToLower(firstNonEmpty(str(srs[j], "name"), "_"))
			if ni != nj {
				return ni < nj
			}
			return strings.ToLower(abbrev(str(srs[i], "source"))) < strings.ToLower(abbrev(str(srs[j], "source")))
		})
		base := baseRace(race, srs, abbrev)
		merged := make([]map[string]any, 0, len(srs))
		nameless := -1
		for i, sr := range srs {
			m, err := mergeSubrace(race, sr)
			if err != nil {
				problem(r.Ref(), "subrace %q: %v", str(sr, "name"), err)
				continue
			}
			if str(sr, "name") == "" {
				nameless = i
			}
			merged = append(merged, m)
		}
		baseRef := r.Ref()
		if nameless >= 0 {
			// A subrace without a name takes the race's name (links to
			// "Dragonborn|PHB" land on it) and the race becomes
			// "Dragonborn (Base)". The subrace carries the reprint.
			delete(base, "reprintedAs")
			baseRef.Name = str(base, "name")
		}
		parent := baseRef.Name + "|" + baseRef.Source
		for _, m := range merged {
			m[raceParent] = parent
			if str(m, "name") == r.Name && str(m, "source") == r.Source {
				r.Data = m
				continue
			}
			e := &builder.RawEntity{Kind: model.KindSpecies, Name: str(m, "name"), Source: str(m, "source"), File: r.File, Data: m}
			if !s.Add(e) {
				problem(e.Ref(), "merged subrace has the name of an existing species; kept the species")
			}
		}
		if nameless >= 0 {
			e := &builder.RawEntity{Kind: model.KindSpecies, Name: baseRef.Name, Source: baseRef.Source, File: r.File, Data: base}
			if !s.Add(e) {
				problem(e.Ref(), "base race has the name of an existing species")
			}
		} else {
			r.Data = base
		}
	}
	return problems
}

// resolveSubraceCopies resolves the subraces' _copy references among the
// subraces (5etools identifies a subrace by name, source, race name and
// race source).
func (a *Species) resolveSubraceCopies(problem func(model.Ref, string, ...any)) []map[string]any {
	key := func(m map[string]any) string {
		return strings.ToLower(str(m, "name") + "|" + str(m, "source") + "|" + str(m, "raceName") + "|" + str(m, "raceSource"))
	}
	byKey := map[string]map[string]any{}
	for _, sr := range a.subraces {
		byKey[key(sr)] = sr
	}
	out := make([]map[string]any, 0, len(a.subraces))
	for _, raw := range a.subraces {
		sr := deepCopy(raw).(map[string]any)
		if c := obj(sr["_copy"]); c != nil {
			ref := model.Ref{Kind: model.KindSpecies, Name: str(sr, "name"), Source: str(sr, "source")}
			base := byKey[key(c)]
			if base == nil || base["_copy"] != nil {
				problem(ref, "subrace _copy target %s|%s not found", str(c, "name"), str(c, "source"))
				continue
			}
			for _, err := range builder.ApplyCopy(model.KindSpecies, base, sr) {
				problem(ref, "subrace _copy: %v", err)
			}
			delete(sr, "_copy")
		}
		out = append(out, sr)
	}
	return out
}

// prepareRace applies the start of mergeSubraces to a race: size as a
// list, and the ability scores and languages 2014 lineages (Van Richten's
// Guide's "VRGR", Unearthed Arcana's "UA1") are given.
func prepareRace(race map[string]any) {
	if s, ok := race["size"].(string); ok {
		race["size"] = []any{s}
	}
	lineage, _ := race["lineage"].(string)
	if lineage == "" || (str(race, "edition") != "classic" && race["edition"] != nil) {
		return
	}
	weighted := func(weights ...any) any {
		return map[string]any{"choose": map[string]any{"weighted": map[string]any{
			"from": []any{"str", "dex", "con", "int", "wis", "cha"}, "weights": weights}}}
	}
	if race["ability"] == nil {
		switch lineage {
		case "VRGR":
			race["ability"] = []any{weighted(2.0, 1.0), weighted(1.0, 1.0, 1.0)}
		case "UA1":
			race["ability"] = []any{weighted(2.0, 1.0)}
		}
	}
	if race["languageProficiencies"] == nil {
		race["entries"] = append(list(race["entries"]), map[string]any{"type": "entries", "name": "Languages",
			"entries": []any{"You know Common and one more language, which you and your DM choose together."}})
		race["languageProficiencies"] = []any{map[string]any{"common": true, "anyStandard": 1.0}}
	}
}

// baseRace returns the race's own card (isAddBaseRaces): its subraces as a
// list of links, then its traits.
func baseRace(race map[string]any, srs []map[string]any, abbrev func(string) string) map[string]any {
	base := deepCopy(race).(map[string]any)
	counts := map[string]int{}
	for _, sr := range srs {
		counts[strings.ToLower(firstNonEmpty(str(sr, "name"), "_"))]++
	}
	if counts["_"] > 0 {
		base["name"] = str(race, "name") + " (Base)"
	}
	items := make([]any, len(srs))
	for i, sr := range srs {
		id := subraceName(str(race, "name"), str(sr, "name"))
		link := "{@race " + id + "|" + str(sr, "source")
		if counts[strings.ToLower(firstNonEmpty(str(sr, "name"), "_"))] > 1 {
			link += "|" + id + " (" + abbrev(str(sr, "source")) + ")"
		}
		items[i] = link + "}"
	}
	ents := []any{map[string]any{"type": "section", "entries": []any{
		"This race has multiple subraces, as listed below:",
		map[string]any{"type": "list", "items": items},
	}}}
	if e := list(race["entries"]); e != nil {
		ents = append(ents, map[string]any{"type": "section", "entries": []any{
			map[string]any{"type": "entries", "entries": []any{
				map[string]any{"type": "entries", "name": "Traits", "entries": deepCopy(e)},
			}},
		}})
	}
	base[raceBaseEntries] = ents
	return base
}

// subraceName ports Renderer.race.getSubraceName: "Elf (High)", or
// "Elf (Variant; High)" when the race's name has brackets already.
func subraceName(race, sub string) string {
	if sub == "" {
		return race
	}
	if i := strings.LastIndex(race, "("); i >= 0 && strings.HasSuffix(race, ")") {
		// 5etools' lazy match puts the first "(" of the last bracket group
		// at the split; names have one group at most.
		i = strings.Index(race, "(")
		return race[:i] + "(" + race[i+1:len(race)-1] + "; " + sub + ")"
	}
	return race + " (" + sub + ")"
}

// mergeSubrace ports Renderer.race._getMergedSubrace.
func mergeSubrace(race, subrace map[string]any) (map[string]any, error) {
	cpy := deepCopy(race).(map[string]any)
	sr := deepCopy(subrace).(map[string]any)
	for _, k := range []string{"subraces", "srd", "srd52", "basicRules", "basicRules2024", "_versions",
		"hasFluff", "hasFluffImages", "reprintedAs"} {
		delete(cpy, k)
	}
	overwrite := obj(sr["overwrite"])
	if n := str(sr, "name"); n != "" {
		cpy["name"] = subraceName(str(cpy, "name"), n)
		delete(sr, "name")
	}
	if ab := list(sr["ability"]); ab != nil {
		if truthy(overwrite["ability"]) || cpy["ability"] == nil {
			fresh := make([]any, len(ab))
			for i := range fresh {
				fresh[i] = map[string]any{}
			}
			cpy["ability"] = fresh
		}
		cur := list(cpy["ability"])
		if len(cur) != len(ab) {
			return nil, fmt.Errorf("race and subrace ability array lengths differ")
		}
		for i, o := range ab {
			for k, v := range obj(o) {
				obj(cur[i])[k] = v
			}
		}
		delete(sr, "ability")
	}
	if se := list(sr["entries"]); se != nil {
		ents := list(cpy["entries"])
		for _, ent := range se {
			ow := str(obj(obj(ent)["data"]), "overwrite")
			if ow == "" {
				ents = append(ents, ent)
				continue
			}
			at := -1
			for i, x := range ents {
				if n := str(obj(x), "name"); n != "" && strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(ow)) {
					at = i
					break
				}
			}
			if at >= 0 {
				ents[at] = ent
			} else {
				ents = append(ents, ent)
			}
		}
		cpy["entries"] = ents
		delete(sr, "entries")
	}
	for _, k := range []string{"traitTags", "languageProficiencies"} {
		if v := list(sr[k]); v != nil {
			if truthy(overwrite[k]) {
				cpy[k] = v
			} else {
				cpy[k] = append(append([]any{}, list(cpy[k])...), v...)
			}
			delete(sr, k)
		}
	}
	if v := list(sr["skillProficiencies"]); v != nil {
		cur := list(cpy["skillProficiencies"])
		if cur == nil || truthy(overwrite["skillProficiencies"]) {
			cpy["skillProficiencies"] = v
		} else {
			if len(v) > 1 || len(cur) > 1 {
				return nil, fmt.Errorf("merging subrace skill proficiency choices is not supported")
			}
			for k, x := range obj(v[0]) {
				obj(cur[0])[k] = x
			}
		}
		delete(sr, "skillProficiencies")
	}
	for k, v := range sr {
		cpy[k] = v
	}
	for k, v := range cpy {
		if v == nil {
			delete(cpy, k)
		}
	}
	return cpy, nil
}

// Convert implements builder.Adapter.
func (*Species) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindSpecies {
		return pack.IndexRow{}, nil, fmt.Errorf("species adapter: unexpected kind %s", e.Kind)
	}
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	d := e.Data
	classic := e.Edition != model.EditionOne
	sp := &body.Species{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Attributes: entries.FromValue(raceAttributes(d, classic)),
		Darkvision: intField(d, "darkvision"),
	}
	for _, r := range list(d["resist"]) {
		if s, ok := r.(string); ok {
			sp.Resist = append(sp.Resist, s)
		} else {
			sp.ResistChoices = append(sp.ResistChoices, toStrings(obj(obj(r)["choose"])["from"])...)
		}
	}
	if be := list(d[raceBaseEntries]); be != nil {
		sp.Entries = entries.FromValue(be)
	} else {
		sp.Entries = entries.FromValue(list(d["entries"]))
		if hw := obj(d["heightAndWeight"]); hw != nil {
			sp.HeightWeight = entries.FromValue(heightWeightEntries(hw))
		}
	}
	speciesFilters(d, sp, classic)
	return speciesRow(e), sp, nil
}

// raceAttributes ports Renderer.race.getRaceRenderableEntriesMeta's
// entryAttributes items.
func raceAttributes(d map[string]any, classic bool) []any {
	item := func(name string, entry any) map[string]any {
		return map[string]any{"type": "item", "name": name, "entry": entry}
	}
	var out []any
	if v := d["abilityEntry"]; v != nil {
		out = append(out, v)
	} else if ab := list(d["ability"]); ab != nil {
		out = append(out, item("Ability Scores:", abilityText(ab)))
	}
	if v := d["creatureTypesEntry"]; v != nil {
		out = append(out, v)
	} else {
		types := list(d["creatureTypes"])
		if classic {
			var filt []any
			for _, t := range types {
				if s, ok := t.(string); !ok || strings.ToLower(s) != "humanoid" {
					filt = append(filt, t)
				}
			}
			types = filt
		} else if types == nil {
			types = []any{"humanoid"}
		}
		if len(types) > 0 {
			out = append(out, item("Creature Type:", creatureTypesText(types)))
		}
	}
	if v := d["sizeEntry"]; v != nil {
		out = append(out, v)
	} else if d["size"] != nil {
		out = append(out, item("Size:", sizeText(toStrings(d["size"]))))
	}
	if v := d["speedEntry"]; v != nil {
		out = append(out, v)
	} else if d["speed"] != nil {
		out = append(out, item("Speed:", speedText(d["speed"], classic)))
	}
	return out
}

var sizeOrder = []string{"F", "D", "T", "S", "M", "L", "H", "G", "C", "V"}

// sizeText ports Renderer.utils.getRenderedSize.
func sizeText(sizes []string) string {
	s := append([]string{}, sizes...)
	sort.SliceStable(s, func(i, j int) bool { return indexOf(sizeOrder, s[i]) < indexOf(sizeOrder, s[j]) })
	for i, x := range s {
		if f := schema.SizeName(x); f != "" {
			s[i] = f
		}
	}
	return conjunct(s, ", ", " or ")
}

func indexOf(l []string, s string) int {
	for i, x := range l {
		if x == s {
			return i
		}
	}
	return len(l)
}

// creatureTypesText ports Parser.raceCreatureTypesToFull.
func creatureTypesText(types []any) string {
	sub := false
	parts := make([]string, 0, len(types))
	for _, t := range types {
		ch := toStrings(obj(t)["choose"])
		if ch == nil {
			parts = append(parts, textutil.TitleCase(text(t)))
			continue
		}
		sub = true
		ch = append([]string{}, ch...)
		sort.SliceStable(ch, func(i, j int) bool { return strings.ToLower(ch[i]) < strings.ToLower(ch[j]) })
		for i, c := range ch {
			ch[i] = textutil.TitleCase(c)
		}
		parts = append(parts, conjunct(ch, ", ", " or "))
	}
	if sub {
		return conjunct(parts, "; ", " and ")
	}
	return conjunct(parts, ", ", " and ")
}

// speedText ports Parser.getSpeedString with isLongForm.
func speedText(v any, classic bool) string {
	m := obj(v)
	if m == nil {
		if s := text(v); s == "Varies" {
			return s
		}
		return text(v) + " feet"
	}
	name := func(mode string) string {
		if mode == "walk" {
			return ""
		}
		if classic {
			return mode + " "
		}
		return textutil.TitleCase(mode) + " "
	}
	hidden := toStrings(m["hidden"])
	var stack []string
	add := func(mode string, sp any) {
		val, unit := "", " feet"
		switch {
		case sp == true && mode != "walk":
			val, unit = "equal to your walking speed", ""
		case sp == true:
			val, unit = "0", ""
		case obj(sp) != nil:
			val = text(obj(sp)["number"])
		default:
			val = text(sp)
		}
		cond := ""
		if c := str(obj(sp), "condition"); c != "" {
			cond = " " + c
		}
		stack = append(stack, name(mode)+val+unit+cond)
	}
	for _, mode := range speedModes {
		if contains(hidden, mode) {
			continue
		}
		if sp := m[mode]; truthy(sp) || mode == "walk" {
			if sp == nil {
				sp = 0.0
			}
			add(mode, sp)
		}
		for _, alt := range list(obj(m["alternate"])[mode]) {
			add(mode, alt)
		}
	}
	joiner := ", "
	if ch := obj(m["choose"]); ch != nil && !contains(hidden, "choose") {
		joiner = "; "
		from := append([]string{}, toStrings(ch["from"])...)
		sort.Strings(from)
		names := make([]string, len(from))
		for i, f := range from {
			names[i] = name(f)
		}
		s := conjunct(names, ", ", " or ") + " " + text(ch["amount"]) + " feet"
		if n := str(ch, "note"); n != "" {
			s += " " + n
		}
		stack = append(stack, s)
	}
	out := strings.Join(stack, joiner)
	if n := str(m, "note"); n != "" {
		out += " " + n
	}
	return out
}

// abilityText ports Renderer.getAbilityData(...).asText.
func abilityText(abs []any) string {
	if len(abs) == 1 {
		return abilityOuter(obj(abs[0]))
	}
	parts := make([]string, len(abs))
	for i, a := range abs {
		parts[i] = "(" + string(rune('a'+i)) + ") " + abilityOuter(obj(a))
	}
	return "Choose one of: " + strings.Join(parts, " ")
}

func prettyBonus(n float64) string {
	if n < 0 {
		return "−" + jsNumber(-n)
	}
	return "+" + jsNumber(n)
}

func abilityOuter(ab map[string]any) string {
	if ab == nil {
		return ""
	}
	var texts, main []string
	// Abilities by bonus, highest first (a stable sort of the fixed order).
	order := append([]string{}, abilityOrder...)
	sort.SliceStable(order, func(i, j int) bool { return numFloat(ab[order[i]]) > numFloat(ab[order[j]]) })
	for _, k := range order {
		if ab[k] == nil {
			continue
		}
		texts = append(texts, abilityName(k)+" "+prettyBonus(numFloat(ab[k])))
		main = append(main, k)
	}
	ch := obj(ab["choose"])
	if w := obj(ch["weighted"]); w != nil {
		from := toStrings(w["from"])
		var weights []float64
		for _, x := range list(w["weights"]) {
			weights = append(weights, numFloat(x))
		}
		isAny := len(from) == 6
		allEqual := true
		for _, x := range weights {
			allEqual = allEqual && x == weights[0]
		}
		var inc, red []float64
		for _, x := range weights {
			if x >= 0 {
				inc = append(inc, x)
			} else {
				red = append(red, x)
			}
		}
		sort.Sort(sort.Reverse(sort.Float64Slice(inc)))
		sort.Sort(sort.Reverse(sort.Float64Slice(red)))
		processed := 0
		phrase := func(ws []float64, verb string, first bool) []string {
			if isAny && allEqual && len(weights) > 1 && first == (weights[0] >= 0) && len(ws) > 0 {
				lead := ""
				if processed > 0 {
					lead = "choose "
				}
				return []string{lead + numberToText(len(weights)) + " different " + prettyBonus(ws[0])}
			}
			var out []string
			for _, x := range ws {
				lead, other := "", ""
				if processed > 0 {
					lead, other = "choose ", "other "
				}
				if isAny {
					out = append(out, lead+"any "+other+prettyBonus(x))
				} else {
					amt := x
					if amt < 0 {
						amt = -amt
					}
					out = append(out, "one "+other+"ability to "+verb+" by "+jsNumber(amt))
				}
				processed++
			}
			return out
		}
		parts := append(phrase(inc, "increase", true), phrase(red, "decrease", false)...)
		if isAny {
			texts = append(texts, "Choose "+strings.Join(parts, "; "))
		} else {
			names := make([]string, len(from))
			for i, f := range from {
				names[i] = abilityName(f)
			}
			texts = append(texts, "From "+conjunct(names, ", ", " and ")+" choose "+conjunct(parts, ", ", " and "))
		}
	}
	if from := toStrings(ch["from"]); from != nil {
		var long []string
		amount := 1.0
		if ch["amount"] != nil {
			amount = numFloat(ch["amount"])
		}
		all := len(from) == 6
		seen := append([]string{}, main...)
		for _, f := range from {
			if !contains(seen, strings.ToLower(f)) {
				seen = append(seen, strings.ToLower(f))
			}
		}
		allWithParent := len(seen) == 6
		count := intField(ch, "count")
		switch {
		case all:
			long = append(long, "any")
		case allWithParent:
			long = append(long, "any other")
		}
		if count > 1 {
			long = append(long, numberToText(count))
		}
		if all || allWithParent {
			u := ""
			if count > 1 {
				u = "unique "
			}
			long = append(long, u+prettyBonus(amount))
		} else {
			names := make([]string, len(from))
			for i, f := range from {
				names[i] = abilityName(f)
			}
			long = append(long, conjunct(names, ", ", " or ")+" "+prettyBonus(amount))
		}
		texts = append(texts, "Choose "+strings.Join(long, " "))
	}
	return strings.Join(texts, "; ")
}

// heightWeightEntries ports Renderer.race.getHeightAndWeightEntries with
// isStatic. The instructions are our own words, not the book's.
func heightWeightEntries(hw map[string]any) []any {
	h := numFloat(hw["baseHeight"])
	ft, in := int(h)/12, h-float64(int(h)/12*12)
	height := ""
	if ft != 0 {
		height = strconv.Itoa(ft) + "'"
	}
	if in != 0 {
		height += jsNumber(in) + "\""
	}
	wmod := text(hw["weightMod"])
	if wmod == "" {
		wmod = "1"
	}
	return []any{
		"For a random height and weight, roll both modifiers. Add the height roll, in inches, to the base height. Multiply the height roll by the weight roll and add the result, in pounds, to the base weight.",
		map[string]any{"type": "table", "caption": "Random Height and Weight",
			"colLabels": []any{"Base Height", "Base Weight", "Height Modifier", "Weight Modifier"},
			"colStyles": []any{"col-2-3 text-center", "col-2-3 text-center", "col-2-3 text-center", "col-2 text-center"},
			"rows":      []any{[]any{height, text(hw["baseWeight"]) + " lb.", "+" + text(hw["heightMod"]), "× " + wmod + " lb."}},
		},
	}
}

// speciesRow is the row's relations: its race, or the species it is a
// version of.
func speciesRow(e *builder.RawEntity) pack.IndexRow {
	var row pack.IndexRow
	if p := str(e.Data, raceParent); p != "" {
		name, src, _ := strings.Cut(p, "|")
		row.Parents = append(row.Parents, model.Ref{Kind: model.KindSpecies, Name: name, Source: src})
	}
	if e.VersionOf != nil {
		row.Parents = append(row.Parents, *e.VersionOf)
	}
	return row
}

// speciesFilters sets the species' search and filter fields (T63) from
// the data.
func speciesFilters(d map[string]any, sp *body.Species, classic bool) {
	sp.Aliases = strs(d, "alias")
	sp.Sizes = toStrings(d["size"])
	switch speed := d["speed"].(type) {
	case map[string]any:
		walk := speed["walk"]
		if obj(walk) != nil {
			walk = obj(walk)["number"]
		}
		sp.Walk, _ = num(walk)
		for _, mode := range []string{"burrow", "climb", "fly", "swim"} {
			if truthy(speed[mode]) || obj(speed["alternate"])[mode] != nil {
				sp.SpeedModes = append(sp.SpeedModes, mode)
			}
		}
	default:
		sp.Walk, _ = num(speed)
	}
	if classic {
		sp.Abilities = raceAbilities(list(d["ability"]))
	}
	for _, t := range list(d["creatureTypes"]) {
		if s, ok := t.(string); ok {
			sp.CreatureTypes = append(sp.CreatureTypes, strings.ToLower(s))
		} else {
			for _, c := range toStrings(obj(t)["choose"]) {
				sp.CreatureTypes = append(sp.CreatureTypes, strings.ToLower(c))
			}
		}
	}
	sp.Lineage = truthy(d["lineage"])
	sp.Base = d[raceBaseEntries] != nil
	sp.Subrace = d[raceParent] != nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// raceAbilities lists the abilities a species can increase (asCollection).
func raceAbilities(abs []any) []string {
	var out []string
	for _, a := range abs {
		m := obj(a)
		for _, k := range abilityOrder {
			if n, ok := num(m[k]); ok && n > 0 && !contains(out, k) {
				out = append(out, k)
			}
		}
		ch := obj(m["choose"])
		from := toStrings(ch["from"])
		if w := obj(ch["weighted"]); w != nil {
			from = toStrings(w["from"])
		}
		for _, k := range from {
			if !contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}
