package adapters

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Feats loads feats.json.
type Feats struct{}

// Name implements builder.Adapter.
func (Feats) Name() string { return "feats" }

// Files implements builder.Adapter.
func (Feats) Files(string) ([]string, error) { return []string{"feats.json"}, nil }

// Read implements builder.Adapter.
func (Feats) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	return builder.ExtractAll(docs, "feat", model.KindFeat), nil
}

// Convert implements builder.Adapter.
func (Feats) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindFeat {
		return pack.IndexRow{}, nil, fmt.Errorf("feats adapter: unexpected kind %s", e.Kind)
	}
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	classic := e.Edition != model.EditionOne
	ft, err := convertFeat(e.Data, classic)
	if err != nil {
		return pack.IndexRow{}, nil, err
	}
	short, err := prereqShort(list(e.Data["prerequisite"]), classic)
	if err != nil {
		return pack.IndexRow{}, nil, err
	}
	featFilters(e.Data, ft, short)
	return pack.IndexRow{}, ft, nil
}

func convertFeat(d map[string]any, classic bool) (*body.Feat, error) {
	pre, err := prereqText(list(d["prerequisite"]), classic)
	if err != nil {
		return nil, err
	}
	ft := &body.Feat{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Header:  featHeader(str(d, "category"), pre),
		Entries: entries.FromValue(featFullEntries(d)),
	}
	if classic && !boolField(d, "repeatableHidden") && boolField(d, "repeatable") {
		note := str(d, "repeatableNote")
		if note == "" {
			note = "Yes"
		}
		ft.Repeatable = "{@b Repeatable:} " + note
	}
	return ft, nil
}

// featHeader ports Renderer.feat.getJoinedCategoryPrerequisites.
func featHeader(category, pre string) string {
	cat := ""
	if category != "" {
		cat = featCategoryName(category)
		if category != "FS:P" && category != "FS:R" {
			cat += " Feat"
		}
	}
	if cat != "" && pre != "" {
		return cat + " (" + pre + ")"
	}
	return cat + pre
}

// featFullEntries ports Renderer.feat.initFullEntries: the ability score
// increases go into the first top-level list (as items or as text), or as
// an "Ability Score Increase" block before the first named block.
func featFullEntries(d map[string]any) []any {
	ents, _ := deepCopy(d["entries"]).([]any)
	var abils []map[string]any
	for _, a := range list(d["ability"]) {
		if m := obj(a); m != nil && !boolField(m, "hidden") {
			abils = append(abils, m)
		}
	}
	if len(abils) == 0 {
		return ents
	}
	for _, e := range ents {
		l := obj(e)
		if str(l, "type") != "list" {
			continue
		}
		items := list(l["items"])
		allItems := true
		for _, it := range items {
			allItems = allItems && str(obj(it), "type") == "item"
		}
		for _, a := range abils {
			var v any = abilityIncreaseText(a)
			if allItems {
				v = map[string]any{"type": "item", "name": "Ability Score Increase.", "entry": v}
			}
			items = append([]any{v}, items...)
		}
		l["items"] = items
		return ents
	}
	texts := make([]any, len(abils))
	for i, a := range abils {
		texts[i] = abilityIncreaseText(a)
	}
	for i, e := range ents {
		if str(obj(e), "type") == "entries" {
			block := map[string]any{"type": "entries", "name": "Ability Score Increase", "entries": texts}
			return append(ents[:i], append([]any{block}, ents[i:]...)...)
		}
	}
	for _, t := range texts {
		ents = append([]any{t}, ents...)
	}
	return ents
}

// abilityIncreaseText ports Renderer.feat._mergeAbilityIncrease_getText.
func abilityIncreaseText(a map[string]any) string {
	maxScore := 20
	if n, ok := num(a["max"]); ok {
		maxScore = n
	}
	maxText := strconv.Itoa(maxScore)
	choose := obj(a["choose"])
	if choose == nil {
		var out []string
		for _, ab := range sortedAbilities(a, "max") {
			out = append(out, "Increase your "+abilityName(ab)+" score by "+text(a[ab])+", to a maximum of "+maxText+".")
		}
		return strings.Join(out, " ")
	}
	amount := "1"
	if v, ok := choose["amount"]; ok {
		amount = text(v)
	}
	if w := obj(choose["weighted"]); w != nil {
		var parts []string
		for i, adj := range list(w["weights"]) {
			n, _ := num(adj)
			p := pick(i == 0, "an", "another") + " ability score to " + pick(n > 0, "increase", "decrease") + " by " + strconv.Itoa(abs(n))
			parts = append(parts, p)
		}
		pts := conjunct(parts, ", ", " and ")
		from := toStrings(w["from"])
		if len(from) == 6 {
			return "Choose " + pts + "."
		}
		for i := range from {
			from[i] = abilityName(from[i])
		}
		return "Choose " + pts + " from among " + conjunct(from, ", ", " and ") + "."
	}
	from := toStrings(choose["from"])
	if len(from) == 6 {
		if e := str(choose, "entry"); e != "" {
			return e
		}
		return "Increase one ability score of your choice by " + amount + ", to a maximum of " + maxText + "."
	}
	for i := range from {
		from[i] = abilityName(from[i])
	}
	return "Increase your " + conjunct(from, ", ", " or ") + " by " + amount + ", to a maximum of " + maxText + "."
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// featAbilities lists the abilities a feat can increase (for the ability
// facet), as Renderer.getAbilityData's asCollection does.
func featAbilities(d map[string]any) []string {
	var out []string
	add := func(ab string) {
		if !contains(out, ab) {
			out = append(out, ab)
		}
	}
	for _, a := range list(d["ability"]) {
		m := obj(a)
		for _, ab := range sortedAbilities(m, "max", "choose", "hidden") {
			if n, _ := num(m[ab]); n > 0 {
				add(ab)
			}
		}
		ch := obj(m["choose"])
		from := toStrings(ch["from"])
		if w := obj(ch["weighted"]); w != nil {
			from = toStrings(w["from"])
		}
		for _, ab := range from {
			add(ab)
		}
	}
	return out
}

// featFilters sets the feat's filter fields (T63) from the data and the
// short prerequisite summary.
func featFilters(d map[string]any, ft *body.Feat, short string) {
	ft.Category, ft.PrereqSummary = str(d, "category"), short
	for _, p := range list(d["prerequisite"]) {
		m := obj(p)
		if lv, ok := m["level"]; ok {
			n, isNum := num(lv)
			if !isNum {
				n = intField(obj(lv), "level")
			}
			if !slices.Contains(ft.PrereqLevels, n) {
				ft.PrereqLevels = append(ft.PrereqLevels, n)
			}
		}
		for k := range m {
			if w := prereqKindWord(k); w != "" && !contains(ft.Requires, w) {
				ft.Requires = append(ft.Requires, w)
			}
		}
	}
	sort.Strings(ft.Requires) // map order is random
	ft.Abilities = featAbilities(d)
	ft.Repeats = boolField(d, "repeatable")
}

// prereqKindWord groups prerequisite keys for the requires facet.
func prereqKindWord(k string) string {
	switch k {
	case "level", "ability", "feat", "background", "proficiency", "campaign", "feature":
		return k
	case "race":
		return "species"
	case "spellcasting", "spellcasting2020", "spellcastingFeature", "spellcastingPrepared", "spellcastingFocus":
		return "spellcasting"
	case "exclusiveFeatCategory", "featCategory":
		return "category"
	case "other", "otherSummary":
		return "other"
	}
	return ""
}
