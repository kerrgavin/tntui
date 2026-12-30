package adapters

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Classes loads class/class-*.json (listed in class/index.json): classes,
// subclasses and their features. The class files mix many sources; each entity goes
// to the pack of its own source like any other.
type Classes struct {
	// features holds class and subclass features by ref key, for
	// dereferencing refClassFeature / refSubclassFeature entries.
	features map[string]map[string]any
}

// Name implements builder.Adapter.
func (*Classes) Name() string { return "classes" }

// Files implements builder.Adapter.
func (a *Classes) Files(dataDir string) ([]string, error) {
	return builder.IndexFiles(dataDir, "class")
}

// Read implements builder.Adapter.
func (a *Classes) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	a.features = map[string]map[string]any{}
	var out []builder.RawEntity
	for _, d := range docs {
		out = append(out, builder.Extract(d.Root, "class", model.KindClass, d.File)...)
		out = append(out, builder.Extract(d.Root, "subclass", model.KindSubclass, d.File)...)
		feats := builder.Extract(d.Root, "classFeature", model.KindClassFeature, d.File)
		feats = append(feats, builder.Extract(d.Root, "subclassFeature", model.KindSubclassFeature, d.File)...)
		out = append(out, feats...)
		for _, f := range feats {
			a.features[f.Ref().Key()] = f.Data
		}
	}
	return out, nil
}

// Convert implements builder.Adapter.
func (a *Classes) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	switch e.Kind {
	case model.KindClass:
		cls, err := convertClass(e.Data, e.Edition != model.EditionOne)
		if err != nil {
			return pack.IndexRow{}, nil, err
		}
		classFilters(e.Data, cls)
		cls.StartingEquipment = gearLines(list(obj(e.Data["startingEquipment"])["defaultData"]))
		return pack.IndexRow{}, cls, nil
	case model.KindClassFeature:
		d := e.Data
		f := &body.ClassFeature{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
			ClassName: str(d, "className"), ClassSource: str(d, "classSource"), Level: intField(d, "level")}
		if f.ClassSource == "" {
			f.ClassSource = "PHB"
		}
		f.Entries = entries.FromValue(a.deref(list(d["entries"]), 0))
		row := pack.IndexRow{Name: f.Name, RefName: e.Name,
			Parents: []model.Ref{{Kind: model.KindClass, Name: f.ClassName, Source: f.ClassSource}}}
		return row, f, nil
	case model.KindSubclass:
		sc := convertSubclass(e.Data)
		sc.Caster = str(e.Data, "casterProgression")
		row := pack.IndexRow{Name: sc.Name, RefName: e.Name,
			Parents: []model.Ref{{Kind: model.KindClass, Name: sc.ClassName, Source: sc.ClassSource}}}
		return row, sc, nil
	case model.KindSubclassFeature:
		d := e.Data
		f := &body.SubclassFeature{ClassFeature: body.ClassFeature{Name: str(d, "name"), Source: str(d, "source"),
			Page: intField(d, "page"), ClassName: str(d, "className"), ClassSource: str(d, "classSource"),
			Level: intField(d, "level")},
			SubclassShortName: str(d, "subclassShortName"), SubclassSource: str(d, "subclassSource")}
		if f.ClassSource == "" {
			f.ClassSource = "PHB"
		}
		if f.SubclassSource == "" {
			f.SubclassSource = "PHB"
		}
		f.Entries = entries.FromValue(a.deref(list(d["entries"]), 0))
		parent := model.SubclassRef(f.SubclassShortName, f.ClassName, f.ClassSource, f.SubclassSource)
		row := pack.IndexRow{Name: f.Name, RefName: e.Name, Parents: []model.Ref{parent}}
		return row, f, nil
	}
	return pack.IndexRow{}, nil, fmt.Errorf("classes adapter: unexpected kind %s", e.Kind)
}

func convertSubclass(d map[string]any) *body.Subclass {
	sc := &body.Subclass{Name: str(d, "name"), ShortName: str(d, "shortName"), Source: str(d, "source"),
		Page: intField(d, "page"), ClassName: str(d, "className"), ClassSource: str(d, "classSource")}
	if sc.ClassSource == "" {
		sc.ClassSource = "PHB"
	}
	for _, x := range list(d["subclassFeatures"]) {
		p := uidParts(text(x), 7)
		lvl, _ := strconv.Atoi(p[5])
		sc.Features = append(sc.Features, body.FeatureRef{Name: p[0], Level: lvl,
			Ref: model.SubclassFeatureRef(p[0], p[1], p[2], p[3], p[4], lvl, p[6])})
	}
	for _, g := range list(d["subclassTableGroups"]) {
		sc.Table = append(sc.Table, tableGroup(obj(g)))
	}
	sc.Options = optionProgressions(d, list(d["subclassTableGroups"]))
	sc.AdditionalSpells = additionalSpells(list(d["additionalSpells"]))
	return sc
}

// additionalSpells flattens a subclass's always-prepared, known and
// expanded spell lists by level. Only named spells are kept; choices
// ("any 1st-level enchantment spell") are left to the feature text, which
// states them anyway.
func additionalSpells(v []any) []body.SpellGrant {
	var out []body.SpellGrant
	for _, alt := range v {
		m := obj(alt)
		for _, kind := range []string{"prepared", "known", "expanded", "innate"} {
			byLevel := obj(m[kind])
			var levels []string
			for l := range byLevel {
				levels = append(levels, l)
			}
			sort.Slice(levels, func(i, j int) bool {
				a, _ := strconv.Atoi(strings.TrimSuffix(levels[i], "c"))
				b, _ := strconv.Atoi(strings.TrimSuffix(levels[j], "c"))
				if a != b {
					return a < b
				}
				return levels[i] < levels[j] // "s3" (a spell slot level) isn't a number
			})
			for _, l := range levels {
				var spells []string
				for _, sp := range list(byLevel[l]) {
					if s, ok := sp.(string); ok {
						spells = append(spells, "{@spell "+strings.SplitN(s, "#", 2)[0]+"}")
					}
				}
				if len(spells) > 0 {
					out = append(out, body.SpellGrant{Kind: kind, Level: l, Spells: spells})
				}
			}
		}
	}
	return out
}

// deref ports 5etools' dereferencing of feature entries: refClassFeature
// and refSubclassFeature are replaced by the named feature's own entries
// block; refFeat and refOptionalfeature become links (optional features
// are not built yet, so the build report counts those as such).
func (a *Classes) deref(ents []any, depth int) []any {
	out := make([]any, 0, len(ents))
	for _, v := range ents {
		m := obj(v)
		if m == nil {
			out = append(out, v)
			continue
		}
		switch str(m, "type") {
		case "refClassFeature", "refSubclassFeature":
			if f := a.feature(m); f != nil && depth < 4 {
				block := map[string]any{"type": "entries", "name": str(f, "name"),
					"entries": a.deref(list(f["entries"]), depth+1)}
				out = append(out, block)
				continue
			}
		case "refOptionalfeature":
			out = append(out, "{@optfeature "+str(m, "optionalfeature")+"}")
			continue
		case "refFeat":
			out = append(out, "{@feat "+str(m, "feat")+"}")
			continue
		}
		cp := make(map[string]any, len(m))
		for k, x := range m {
			if l, ok := x.([]any); ok && (k == "entries" || k == "items") {
				x = a.deref(l, depth)
			}
			cp[k] = x
		}
		out = append(out, cp)
	}
	return out
}

// feature finds the target of a refClassFeature or refSubclassFeature.
func (a *Classes) feature(m map[string]any) map[string]any {
	var ref model.Ref
	if uid := str(m, "classFeature"); uid != "" {
		p := uidParts(uid, 5)
		lvl, _ := strconv.Atoi(p[3])
		ref = model.ClassFeatureRef(p[0], p[1], p[2], lvl, p[4])
	} else if uid := str(m, "subclassFeature"); uid != "" {
		p := uidParts(uid, 7)
		lvl, _ := strconv.Atoi(p[5])
		ref = model.SubclassFeatureRef(p[0], p[1], p[2], p[3], p[4], lvl, p[6])
	} else {
		return nil
	}
	return a.features[ref.Key()]
}

func uidParts(uid string, n int) []string {
	p := strings.Split(uid, "|")
	for len(p) < n {
		p = append(p, "")
	}
	return p
}

// featureRefs parses a classFeatures list: uids
// ("Action Surge|Fighter||2") or {classFeature, gainSubclassFeature}.
func featureRefs(v []any) []body.FeatureRef {
	var out []body.FeatureRef
	for _, x := range v {
		uid, isStr := x.(string)
		m := obj(x)
		if !isStr {
			uid = str(m, "classFeature")
		}
		p := uidParts(uid, 5)
		lvl, _ := strconv.Atoi(p[3])
		out = append(out, body.FeatureRef{Name: p[0], Level: lvl,
			Ref: model.ClassFeatureRef(p[0], p[1], p[2], lvl, p[4]), GainSubclass: boolField(m, "gainSubclassFeature")})
	}
	return out
}

func convertClass(d map[string]any, classic bool) (*body.Class, error) {
	c := &body.Class{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		SubclassTitle: str(d, "subclassTitle"), Features: featureRefs(list(d["classFeatures"]))}
	for _, g := range list(d["classTableGroups"]) {
		c.Table = append(c.Table, tableGroup(obj(g)))
	}
	c.Options = optionProgressions(d, list(d["classTableGroups"]))
	side, err := classSidebar(d, classic)
	if err != nil {
		return nil, err
	}
	c.Sidebar = entries.FromValue(side)
	return c, nil
}

// tableGroup converts a classTableGroups / subclassTableGroups entry.
func tableGroup(gm map[string]any) body.ClassTableGroup {
	tg := body.ClassTableGroup{Title: str(gm, "title"), ColLabels: strs(gm, "colLabels")}
	rows, spell := list(gm["rows"]), false
	if rows == nil {
		rows, spell = list(gm["rowsSpellProgression"]), true
	}
	for _, r := range rows {
		var cells []any
		for _, cell := range list(r) {
			switch {
			case spell && text(cell) == "0":
				cells = append(cells, "—")
			case obj(cell) != nil:
				cells = append(cells, cell)
			default:
				cells = append(cells, text(cell))
			}
		}
		tg.Rows = append(tg.Rows, entries.FromValue(cells))
	}
	return tg
}

// classFilters sets the class's filter fields (T63) from the data.
func classFilters(d map[string]any, c *body.Class) {
	if hd := obj(d["hd"]); hd != nil {
		c.HitDie, _ = num(hd["faces"])
	}
	c.Caster = str(d, "casterProgression")
	for _, p := range list(d["primaryAbility"]) {
		c.Primary = append(c.Primary, sortedAbilities(obj(p))...)
	}
	c.Sidekick, c.Hero = boolField(d, "isSidekick"), boolField(d, "isHero")
}

// optionProgressions reads optionalfeatureProgression (T50). A progression
// is a list of 20 counts or a map from level to the count from that level
// on. tableGroups tell whether the class table already has a column for it:
// a label filtering optional features by one of its types.
func optionProgressions(d map[string]any, tableGroups []any) []body.OptionProgression {
	var labels []string
	for _, g := range tableGroups {
		for _, l := range toStrings(obj(g)["colLabels"]) {
			labels = append(labels, strings.ToLower(l))
		}
	}
	var out []body.OptionProgression
	for _, p := range list(d["optionalfeatureProgression"]) {
		m := obj(p)
		op := body.OptionProgression{Name: str(m, "name"), Types: toStrings(m["featureType"])}
		switch prog := m["progression"].(type) {
		case []any:
			for i, v := range prog {
				if n, ok := num(v); ok && i < 20 {
					op.Known[i] = n
				}
			}
		case map[string]any:
			for lvl := 1; lvl <= 20; lvl++ {
				if n, ok := num(prog[strconv.Itoa(lvl)]); ok {
					op.Known[lvl-1] = n
				} else if lvl > 1 {
					op.Known[lvl-1] = op.Known[lvl-2]
				}
			}
		}
		for _, l := range labels {
			for _, t := range op.Types {
				if strings.Contains(l, "|optionalfeatures|") && strings.Contains(l, "feature type="+strings.ToLower(t)) {
					op.InTable = true
				}
			}
		}
		out = append(out, op)
	}
	return out
}
