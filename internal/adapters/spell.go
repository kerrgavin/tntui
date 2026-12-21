package adapters

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Spells loads spells/spells-*.json (listed in spells/index.json) and the
// class lists from generated/gendata-spell-source-lookup.json.
type Spells struct {
	// lookup is gendata: lower-case source → lower-case name → entry.
	lookup map[string]any
}

// Name implements builder.Adapter.
func (*Spells) Name() string { return "spells" }

const spellLookupFile = "generated/gendata-spell-source-lookup.json"

// Files implements builder.Adapter.
func (s *Spells) Files(dataDir string) ([]string, error) {
	files, err := builder.IndexFiles(dataDir, "spells")
	if err != nil {
		return nil, err
	}
	return append(files, spellLookupFile), nil
}

// Read implements builder.Adapter. Classes come from 5etools' lookup;
// a homebrew spell lists its own (classLists).
func (s *Spells) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	s.lookup = nil
	for _, d := range docs {
		if d.File == spellLookupFile {
			s.lookup = d.Root
		}
	}
	return builder.ExtractAll(docs, "spell", model.KindSpell), nil
}

// Convert implements builder.Adapter.
func (s *Spells) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindSpell {
		return pack.IndexRow{}, nil, fmt.Errorf("spells adapter: unexpected kind %s", e.Kind)
	}
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	sp := convertSpell(e.Data)
	sp.Classes, sp.Subclasses = s.classLists(sp.Name, sp.Source)
	if sp.Classes == nil && sp.Subclasses == nil {
		sp.Classes, sp.Subclasses = ownClassLists(e.Data)
	}
	sp.Aliases = strs(e.Data, "alias")
	return pack.IndexRow{}, sp, nil
}

func convertSpell(d map[string]any) *body.Spell {
	sp := &body.Spell{
		Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Level: intField(d, "level"), School: str(d, "school"),
		Ritual:  boolField(obj(d["meta"]), "ritual"),
		Entries: nodes(d, "entries"), HigherLevel: nodes(d, "entriesHigherLevel"),
		DamageInflict: strs(d, "damageInflict"), ConditionInflict: strs(d, "conditionInflict"),
		SavingThrow: strs(d, "savingThrow"), SpellAttack: strs(d, "spellAttack"), AbilityCheck: strs(d, "abilityCheck"),
	}
	for _, t := range list(d["time"]) {
		t := obj(t)
		sp.Time = append(sp.Time, body.CastTime{Number: intField(t, "number"), Unit: str(t, "unit"),
			Condition: str(t, "condition"), Note: str(t, "note")})
	}
	r := obj(d["range"])
	sp.Range = body.SpellRange{Type: str(r, "type")}
	if dist := obj(r["distance"]); dist != nil {
		sp.Range.Distance, sp.Range.Amount = str(dist, "type"), intField(dist, "amount")
	}
	c := obj(d["components"])
	sp.Components = body.Components{V: boolField(c, "v"), S: boolField(c, "s"), R: boolField(c, "r")}
	switch m := c["m"].(type) {
	case string:
		sp.Components.M = m
	case bool:
		sp.Components.HasM = m
	case map[string]any:
		sp.Components.M, sp.Components.MCost = str(m, "text"), intField(m, "cost")
		switch v := m["consume"].(type) {
		case bool:
			if v {
				sp.Components.MConsume = "true"
			}
		case string:
			sp.Components.MConsume = v
		}
	}
	for _, p := range list(d["duration"]) {
		p := obj(p)
		per := body.SpellPeriod{Type: str(p, "type"), Concentration: boolField(p, "concentration"), Ends: strs(p, "ends")}
		if dur := obj(p["duration"]); dur != nil {
			per.Unit, per.Amount, per.UpTo = str(dur, "type"), intField(dur, "amount"), boolField(dur, "upTo")
		}
		sp.Duration = append(sp.Duration, per)
	}
	sp.ScalingDice = scalingDice(d["scalingLevelDice"])
	return sp
}

// scalingDice reads scalingLevelDice: one {label, scaling} or a list.
func scalingDice(v any) []body.ScalingDice {
	var raw []any
	switch t := v.(type) {
	case map[string]any:
		raw = []any{t}
	case []any:
		raw = t
	}
	var out []body.ScalingDice
	for _, r := range raw {
		r := obj(r)
		sd := body.ScalingDice{Label: str(r, "label")}
		for lvl, dice := range obj(r["scaling"]) {
			n, err := strconv.Atoi(lvl)
			if err != nil {
				continue
			}
			sd.Steps = append(sd.Steps, body.DiceAtLevel{Level: n, Dice: text(dice)})
		}
		sort.Slice(sd.Steps, func(i, j int) bool { return sd.Steps[i].Level < sd.Steps[j].Level })
		out = append(out, sd)
	}
	return out
}

// classLists reads the spell's entry in the gendata lookup:
//
//	class:        {classSource: {Class: true | {definedInSources}}}
//	classVariant: same shape, for optional expanded lists
//	subclass:     {classSource: {Class: {subclassSource: {short: {name, subSubclasses}}}}}
func (s *Spells) classLists(name, source string) ([]body.SpellClass, []body.SpellSubclass) {
	entry := obj(obj(s.lookup[strings.ToLower(source)])[strings.ToLower(name)])
	if entry == nil {
		return nil, nil
	}
	var classes []body.SpellClass
	for _, variant := range []bool{false, true} {
		key := "class"
		if variant {
			key = "classVariant"
		}
		for _, cs := range sortedKeys(obj(entry[key])) {
			byClass := obj(obj(entry[key])[cs])
			for _, cn := range sortedKeys(byClass) {
				c := body.SpellClass{Name: cn, Source: cs, Variant: variant}
				if info := obj(byClass[cn]); info != nil {
					c.DefinedIn = strs(info, "definedInSources")
				}
				classes = append(classes, c)
			}
		}
	}
	var subs []body.SpellSubclass
	sc := obj(entry["subclass"])
	for _, cs := range sortedKeys(sc) {
		for _, cn := range sortedKeys(obj(sc[cs])) {
			bySrc := obj(obj(sc[cs])[cn])
			for _, ss := range sortedKeys(bySrc) {
				for _, short := range sortedKeys(obj(bySrc[ss])) {
					info := obj(obj(bySrc[ss])[short])
					subs = append(subs, body.SpellSubclass{Class: cn, ClassSource: cs, Name: str(info, "name"),
						ShortName: short, Source: ss, SubSubclasses: strs(info, "subSubclasses")})
				}
			}
		}
	}
	return classes, subs
}

// ownClassLists reads the class lists a spell holds itself, as homebrew
// spells do (T76): classes.fromClassList, fromClassListVariant and
// fromSubclass.
func ownClassLists(d map[string]any) ([]body.SpellClass, []body.SpellSubclass) {
	cl := obj(d["classes"])
	var classes []body.SpellClass
	for _, variant := range []bool{false, true} {
		key := "fromClassList"
		if variant {
			key = "fromClassListVariant"
		}
		for _, v := range list(cl[key]) {
			c := obj(v)
			if str(c, "name") != "" {
				classes = append(classes, body.SpellClass{Name: str(c, "name"), Source: orPHB(str(c, "source")), Variant: variant})
			}
		}
	}
	var subs []body.SpellSubclass
	for _, v := range list(cl["fromSubclass"]) {
		c, sc := obj(obj(v)["class"]), obj(obj(v)["subclass"])
		if str(c, "name") == "" || str(sc, "name") == "" {
			continue
		}
		short := str(sc, "shortName")
		if short == "" {
			short = str(sc, "name")
		}
		subs = append(subs, body.SpellSubclass{Class: str(c, "name"), ClassSource: orPHB(str(c, "source")),
			Name: str(sc, "name"), ShortName: short, Source: orPHB(str(sc, "source"))})
	}
	return classes, subs
}

// orPHB is a source, or PHB, 5etools' default, if it's empty.
func orPHB(s string) string {
	if s == "" {
		return "PHB"
	}
	return s
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
