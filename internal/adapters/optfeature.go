package adapters

import (
	"fmt"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// OptionalFeatures loads optionalfeatures.json (T49).
type OptionalFeatures struct{}

// Name implements builder.Adapter.
func (OptionalFeatures) Name() string { return "optionalfeatures" }

// Files implements builder.Adapter.
func (OptionalFeatures) Files(string) ([]string, error) {
	return []string{"optionalfeatures.json"}, nil
}

// Read implements builder.Adapter.
func (OptionalFeatures) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	return builder.ExtractAll(docs, "optionalfeature", model.KindOptionalFeature), nil
}

// Convert implements builder.Adapter.
func (OptionalFeatures) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindOptionalFeature {
		return pack.IndexRow{}, nil, fmt.Errorf("optionalfeatures adapter: unexpected kind %s", e.Kind)
	}
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	d := e.Data
	classic := e.Edition != model.EditionOne
	pres := list(d["prerequisite"])
	pre, err := prereqText(pres, classic)
	if err != nil {
		return pack.IndexRow{}, nil, err
	}
	short, err := prereqShort(pres, classic)
	if err != nil {
		return pack.IndexRow{}, nil, err
	}
	of := &body.OptionalFeature{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Prerequisite: pre, Cost: optCost(d), Entries: entries.FromValue(list(d["entries"])), Type: optTypeText(d)}
	optFilters(d, of, short)
	return pack.IndexRow{}, of, nil
}

func optTypeFull(code string) string { return schema.OptFeatureTypeName(code) }

// optTypeText ports Renderer.optionalfeature.getTypeText: several types
// share their common leading words ("Fighting Style; Fighter/Paladin").
func optTypeText(d map[string]any) string {
	codes := toStrings(d["featureType"])
	full := make([]string, len(codes))
	for i, c := range codes {
		full[i] = optTypeFull(c)
	}
	prefix := ""
	if len(full) > 1 {
		prefix = commonPrefixWords(full)
	}
	rest := make([]string, len(full))
	for i, f := range full {
		rest[i] = f[len(prefix):]
	}
	parts := []string{}
	if p := strings.TrimSpace(prefix); p != "" {
		parts = append(parts, p)
	}
	if r := strings.Join(rest, "/"); r != "" {
		parts = append(parts, r)
	}
	return strings.Join(parts, " ")
}

// commonPrefixWords ports MiscUtil._findCommonPrefixSuffixWords (prefix):
// the shared leading space-separated words, with a trailing space unless
// it is a whole string.
func commonPrefixWords(ss []string) string {
	var prefix []string
	lenMax := 0
	for i, s := range ss {
		lenMax = max(lenMax, len(s))
		tks := strings.Split(s, " ")
		if i == 0 {
			prefix = tks
			continue
		}
		n := min(len(tks), len(prefix))
		prefix = prefix[:n]
		for j := 0; j < n; j++ {
			if prefix[j] != tks[j] {
				prefix = prefix[:j]
				break
			}
		}
	}
	if len(prefix) == 0 {
		return ""
	}
	out := strings.Join(prefix, " ")
	if len(out) == lenMax {
		return out
	}
	return out + " "
}

// optCost ports Renderer.optionalfeature.getCostEntry: "{@i Cost: 2
// Sorcery Points}".
func optCost(d map[string]any) string {
	c := obj(d["consumes"])
	name := str(c, "name")
	if name == "" {
		return ""
	}
	tks := strings.Fields(name)
	amtMax, hasMax := num(c["amountMax"])
	if !hasMax {
		amtMax, hasMax = num(c["amount"])
	}
	if hasMax && amtMax != 1 {
		tks[len(tks)-1] = pluralWord(tks[len(tks)-1])
	}
	unit := " " + strings.Join(tks, " ")
	if lo, ok := num(c["amountMin"]); ok {
		if hi, ok := num(c["amountMax"]); ok {
			return "{@i Cost: " + strconv.Itoa(lo) + "–" + strconv.Itoa(hi) + unit + "}"
		}
	}
	amt := 1
	if n, ok := num(c["amount"]); ok {
		amt = n
	}
	return "{@i Cost: " + strconv.Itoa(amt) + unit + "}"
}

// pluralWord is StrUtil.toPlural with the irregular words optional
// feature costs use.
func pluralWord(s string) string {
	switch strings.ToLower(s) {
	case "die":
		return "dice"
	}
	return plural(s)
}

// optFilters sets the feature's search and filter fields (T63) from the
// data and the short prerequisite summary.
func optFilters(d map[string]any, of *body.OptionalFeature, short string) {
	of.Aliases = strs(d, "alias")
	of.FeatureTypes = toStrings(d["featureType"])
	for _, p := range list(d["prerequisite"]) {
		switch l := obj(p)["level"].(type) {
		case map[string]any:
			if n, ok := num(l["level"]); ok {
				of.Level = n
			}
			if cl := strings.ToLower(str(obj(l["class"]), "name")); cl != "" && !contains(of.PrereqClasses, cl) {
				of.PrereqClasses = append(of.PrereqClasses, cl)
			}
		default:
			if n, ok := num(l); ok {
				of.Level = n
			}
		}
	}
	of.Consumes = str(obj(d["consumes"]), "name")
	of.PrereqSummary = short
}
