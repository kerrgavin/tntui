package adapters

import (
	"fmt"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/textutil"
)

// Rules loads variant rules (including the generated ones), actions, senses
// and skills: the rules text monsters and spells link to.
type Rules struct{}

// Name implements builder.Adapter.
func (Rules) Name() string { return "rules" }

var ruleFiles = []struct {
	file, prop string
	kind       model.Kind
}{
	{"variantrules.json", "variantrule", model.KindVariantRule},
	// Rules 5etools generates from book sections (most 2024 DMG rules);
	// its variant rules page merges them in.
	{"generated/gendata-variantrules.json", "variantrule", model.KindVariantRule},
	{"actions.json", "action", model.KindAction},
	{"senses.json", "sense", model.KindSense},
	{"skills.json", "skill", model.KindSkill},
}

// Files implements builder.Adapter.
func (Rules) Files(string) ([]string, error) {
	files := make([]string, len(ruleFiles))
	for i, f := range ruleFiles {
		files[i] = f.file
	}
	return files, nil
}

// Read implements builder.Adapter: each official file for its kind, then
// every kind from other documents.
func (Rules) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	official := map[string]bool{}
	for _, f := range ruleFiles {
		official[f.file] = true
	}
	var out []builder.RawEntity
	for _, f := range ruleFiles {
		for _, d := range docs {
			if d.File == f.file {
				out = append(out, builder.Extract(d.Root, f.prop, f.kind, d.File)...)
			}
		}
	}
	seen := map[string]bool{}
	for _, f := range ruleFiles {
		if seen[f.prop] {
			continue
		}
		seen[f.prop] = true
		for _, d := range docs {
			if !official[d.File] {
				out = append(out, builder.Extract(d.Root, f.prop, f.kind, d.File)...)
			}
		}
	}
	return out, nil
}

// Convert implements builder.Adapter.
func (Rules) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	d := e.Data
	r := &body.Rule{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Entries: nodes(d, "entries")}
	switch e.Kind {
	case model.KindVariantRule:
		// 5etools puts "{@i Optional Rule}" first in the entries.
		r.RuleType = str(d, "ruleType")
		if t := schema.RuleTypeName(r.RuleType); t != "" {
			r.Subtitle = t + " Rule"
		}
	case model.KindAction:
		var times, units []string
		for _, t := range list(d["time"]) {
			if s, ok := t.(string); ok {
				times = append(times, s)
				units = append(units, strings.ToLower(s))
				continue
			}
			m := obj(t)
			times = append(times, timeText(m, e.Edition != model.EditionOne))
			units = append(units, str(m, "unit"))
		}
		r.Subtitle = strings.Join(times, "/")
		r.TimeUnits = units
		for _, a := range strs(d, "seeAlsoAction") {
			r.SeeAlso = append(r.SeeAlso, "{@action "+textutil.TitleCase(a)+"}")
		}
		r.FromVariant = boolField(d, "fromVariant") || d["fromVariant"] != nil
	case model.KindSkill:
		if ab := str(d, "ability"); ab != "" {
			r.Subtitle = "Ability: " + abilityName(ab)
			r.Ability = ab
		}
	case model.KindSense:
	default:
		return pack.IndexRow{}, nil, fmt.Errorf("rules adapter: unexpected kind %s", e.Kind)
	}
	return pack.IndexRow{}, r, nil
}

// timeText ports Parser.getTimeToFull: "1 action" (2014), "Action" or
// "Bonus Action" (2024; one action, bonus action or reaction drops the 1).
func timeText(t map[string]any, classic bool) string {
	n := intField(t, "number")
	unit := str(t, "unit")
	if unit == "bonus" {
		unit = "bonus action"
	}
	num := ""
	if n != 0 {
		num = fmt.Sprintf("%d ", n)
	}
	if !classic && n == 1 && (unit == "action" || unit == "bonus action" || unit == "reaction") {
		num = ""
	}
	if !classic && num == "" {
		unit = textutil.TitleCase(unit)
	}
	s := num + unit
	if n > 1 {
		s += "s"
	}
	return s
}
