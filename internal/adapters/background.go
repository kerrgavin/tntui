package adapters

import (
	"fmt"
	"strings"
	"unicode"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Backgrounds loads backgrounds.json (T48).
type Backgrounds struct{}

// Name implements builder.Adapter.
func (Backgrounds) Name() string { return "backgrounds" }

// Files implements builder.Adapter.
func (Backgrounds) Files(string) ([]string, error) { return []string{"backgrounds.json"}, nil }

// Read implements builder.Adapter.
func (Backgrounds) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	return builder.ExtractAll(docs, "background", model.KindBackground), nil
}

// Convert implements builder.Adapter. 5etools renders a background
// generically (Renderer.generic.getCompactRenderedString): the
// prerequisite, then the entries, which begin with the data's own summary
// list.
func (Backgrounds) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindBackground {
		return pack.IndexRow{}, nil, fmt.Errorf("backgrounds adapter: unexpected kind %s", e.Kind)
	}
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	d := e.Data
	pre, err := prereqText(list(d["prerequisite"]), e.Edition != model.EditionOne)
	if err != nil {
		return pack.IndexRow{}, nil, err
	}
	bg := &body.Background{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Prerequisite: pre, Entries: entries.FromValue(list(d["entries"]))}
	bg.Aliases = strs(e.Data, "alias")
	bg.Skills = proficiencyNames(e.Data["skillProficiencies"])
	bg.Tools = proficiencyNames(e.Data["toolProficiencies"])
	bg.Feats = featNames(e.Data["feats"])
	bg.Abilities = raceAbilities(list(e.Data["ability"]))
	bg.StartingEquipment = gearLines(list(e.Data["startingEquipment"]))
	return pack.IndexRow{}, bg, nil
}

// proficiencyNames lists a proficiency list's choices ([{"insight": true},
// {"choose": {"from": [...]}}, {"anyGamingSet": 1}]) as lowercase words:
// "insight", "any gaming set".
func proficiencyNames(v any) []string {
	var out []string
	add := func(s string) {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	for _, p := range list(v) {
		for _, k := range sortedKeys(obj(p)) {
			switch {
			case k == "choose":
				for _, f := range toStrings(obj(obj(p)[k])["from"]) {
					add(strings.ToLower(f))
				}
			case strings.HasPrefix(k, "any"):
				add(camelWords(k))
			default:
				add(strings.ToLower(k))
			}
		}
	}
	return out
}

// camelWords turns "anyArtisansTool" into "any artisans tool".
func camelWords(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// featNames lists a background's feats by name: "magic initiate; cleric|xphb"
// gives "magic initiate".
func featNames(v any) []string {
	var out []string
	for _, f := range list(v) {
		for _, k := range sortedKeys(obj(f)) {
			name, _, _ := strings.Cut(k, "|")
			name, _, _ = strings.Cut(name, ";")
			if name = strings.TrimSpace(name); name != "" && !contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}
