package editor

import (
	"slices"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/schema"
)

// The forms of the smaller kinds (T72): feats, conditions, rules,
// backgrounds, species, optional features, monster templates and item
// properties. Most are a name, a line or two under it and the text; the
// filter fields (a feat's category, a species' sizes) follow as the
// schema describes them.

var plainHidden = map[string]bool{"source": true, "page": true}

func text(s string) entries.Nodes { return entries.Nodes{entries.Text(s)} }

// conditionSpec is the form of a condition, disease or status: kind
// ("Disease") is the line the card shows under the name.
func conditionSpec(label, kind string) kindSpec {
	return kindSpec{context: "conditions", label: label,
		hint: hint{order: []string{"name", "type", "entries"}, hidden: plainHidden},
		blank: func(name, source string, _ model.Edition) any {
			return &body.Condition{Name: name, Source: source, Entries: text("What it does.")}
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.ConditionCard(b.(*body.Condition), kind, w)
		},
	}
}

// ruleSpec is the form of a variant rule, action, sense or skill.
func ruleSpec(k model.Kind, label, kind string) kindSpec {
	hidden := map[string]bool{"source": true, "page": true}
	for f, only := range map[string]model.Kind{"ruleType": model.KindVariantRule, "timeUnits": model.KindAction,
		"fromVariant": model.KindAction, "ability": model.KindSkill} {
		hidden[f] = only != k
	}
	spec := kindSpec{context: "rules", label: label,
		hint: hint{order: []string{"name", "subtitle", "ability", "ruleType", "timeUnits", "entries", "seeAlso"}, hidden: hidden},
		blank: func(name, source string, _ model.Edition) any {
			ru := &body.Rule{Name: name, Source: source, Entries: text("How it works.")}
			switch k {
			case model.KindAction:
				ru.Subtitle, ru.TimeUnits = "Action", []string{"action"}
			case model.KindSkill:
				ru.Ability = "dex"
			case model.KindVariantRule:
				ru.RuleType = "O"
			}
			return ru
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.RuleCard(b.(*body.Rule), kind, w)
		},
	}
	if k == model.KindSkill { // the subtitle shows the ability
		spec.follow = func(c editCtx, before, after any) {
			was, now := before.(*body.Rule), after.(*body.Rule)
			if now.Subtitle == "" || now.Subtitle == skillSubtitle(was.Ability) {
				now.Subtitle = skillSubtitle(now.Ability)
			}
		}
	}
	return spec
}

func skillSubtitle(ability string) string {
	for _, o := range abilityOptions {
		if o.Value == ability {
			return "Ability: " + o.Label
		}
	}
	return ""
}

// featHeader is a feat's category and prerequisite line: "General Feat
// (Prerequisite: Level 4+)" in 2024 books, "Prerequisite: Str 13+" in 2014
// ones.
func featHeader(c editCtx, ft *body.Feat) string {
	if c.edition == model.EditionClassic {
		if ft.PrereqSummary == "" {
			return ""
		}
		return "Prerequisite: " + ft.PrereqSummary
	}
	var h string
	if ft.Category != "" {
		h = schema.FeatCategoryName(ft.Category) + " Feat"
	}
	if ft.PrereqSummary != "" {
		h = strings.TrimSpace(h + " (Prerequisite: " + ft.PrereqSummary + ")")
	}
	return h
}

// optionType is an optional feature's type note: "Eldritch Invocation".
func optionType(of *body.OptionalFeature) string {
	var names []string
	for _, t := range of.FeatureTypes {
		names = append(names, schema.OptFeatureTypeName(t))
	}
	return strings.Join(names, ", ")
}

func optionTypeOptions() []schema.Option {
	var out []schema.Option
	for _, code := range []string{"EI", "MM", "MV:B", "AI", "ED", "AS", "PB", "RN", "FS:F", "FS:P", "FS:R", "FS:B", "AF", "TT", "RP", "OTH"} {
		out = append(out, schema.Option{Value: code, Label: schema.OptFeatureTypeName(code)})
	}
	return out
}

// derivedNote is the note of a field that follows others.
func derivedNote(cur, want string) string {
	if cur != want && want != "" {
		return "derived: " + want + "; x follows it"
	}
	return ""
}

var otherKinds = map[model.Kind]kindSpec{
	model.KindFeat: {context: "feats", label: "feat",
		hint: hint{order: []string{"name", "category", "prereqSummary", "header", "repeatable", "entries",
			"prereqLevels", "requires", "abilities", "repeats"}, hidden: plainHidden},
		blank: func(name, source string, ed model.Edition) any {
			ft := &body.Feat{Name: name, Source: source, Category: "G",
				Entries: entries.Nodes{entries.Text("You gain the following benefits."),
					entries.Entries{Name: "Benefit", Children: text("What it gives.")}}}
			if ed == model.EditionClassic {
				ft.Category = ""
			}
			ft.Header = featHeader(editCtx{edition: ed}, ft)
			return ft
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc { return e.r.FeatCard(b.(*body.Feat), w) },
		note: func(c editCtx, b any, path string) string {
			if path == "header" {
				ft := b.(*body.Feat)
				return derivedNote(ft.Header, featHeader(c, ft))
			}
			return ""
		},
		follow: func(c editCtx, before, after any) {
			was, now := before.(*body.Feat), after.(*body.Feat)
			if now.Header == "" || now.Header == featHeader(c, was) {
				now.Header = featHeader(c, now)
			}
		},
	},
	model.KindCondition:   conditionSpec("condition", "Condition"),
	model.KindDisease:     conditionSpec("disease", "Disease"),
	model.KindStatus:      conditionSpec("status", "Status"),
	model.KindVariantRule: ruleSpec(model.KindVariantRule, "rule", "Rule"),
	model.KindAction:      ruleSpec(model.KindAction, "action", "Action"),
	model.KindSense:       ruleSpec(model.KindSense, "sense", "Sense"),
	model.KindSkill:       ruleSpec(model.KindSkill, "skill", "Skill"),
	model.KindBackground: {context: "backgrounds", label: "background",
		hint: hint{order: []string{"name", "prerequisite", "entries", "startingEquipment", "abilities", "skills", "tools", "feats", "aliases"},
			hidden: plainHidden, enums: map[string][]schema.Option{"skills": skillOptions()}},
		blank: func(name, source string, ed model.Edition) any {
			item := func(label, value string) entries.Node {
				return entries.ListItem{Name: label, Children: text(value)}
			}
			summary := entries.List{Style: "list-hang-notitle", Items: entries.Nodes{
				item("Skill Proficiencies:", "Insight, Religion"),
				item("Equipment:", "A set of common clothes and 10 GP")}}
			if ed != model.EditionClassic {
				summary.Items = append(entries.Nodes{item("Ability Scores:", "Intelligence, Wisdom, Charisma"),
					item("Feat:", "Alert")}, summary.Items...)
			}
			return &body.Background{Name: name, Source: source, Skills: []string{"insight", "religion"},
				Entries: entries.Nodes{summary, entries.Entries{Name: "Story", Children: text("Who you were before.")}}}
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.BackgroundCard(b.(*body.Background), w)
		},
	},
	model.KindSpecies: {context: "species", label: "species",
		hint: hint{order: []string{"name", "attributes", "sizes", "walk", "speedModes", "darkvision", "creatureTypes",
			"resist", "resistChoices", "abilities", "entries", "heightWeight", "lineage", "base", "subrace", "aliases"},
			hidden: plainHidden},
		blank: func(name, source string, _ model.Edition) any {
			attr := func(label, value string) entries.Node {
				return entries.ListItem{Name: label, Children: text(value)}
			}
			return &body.Species{Name: name, Source: source, Sizes: []string{"M"}, Walk: 30,
				Attributes: entries.Nodes{attr("Creature Type:", "Humanoid"), attr("Size:", "Medium"), attr("Speed:", "30 feet")},
				Entries:    entries.Nodes{entries.Entries{Name: "Trait", Children: text("What it gives.")}}}
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.SpeciesCard(b.(*body.Species), w)
		},
	},
	model.KindOptionalFeature: {context: "options", label: "optional feature", word: "option",
		hint: hint{order: []string{"name", "featureTypes", "type", "prerequisite", "prereqSummary", "level", "prereqClasses",
			"cost", "consumes", "entries", "aliases"}, hidden: plainHidden,
			show:  map[string]bool{"type": true},
			enums: map[string][]schema.Option{"featureTypes": optionTypeOptions()}},
		blank: func(name, source string, _ model.Edition) any {
			of := &body.OptionalFeature{Name: name, Source: source, FeatureTypes: []string{"EI"},
				PrereqClasses: []string{"warlock"}, Entries: text("What it does.")}
			of.Type = optionType(of)
			return of
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.OptionalFeatureCard(b.(*body.OptionalFeature), w)
		},
		note: func(_ editCtx, b any, path string) string {
			if path == "type" {
				of := b.(*body.OptionalFeature)
				return derivedNote(of.Type, optionType(of))
			}
			return ""
		},
		follow: func(_ editCtx, before, after any) {
			was, now := before.(*body.OptionalFeature), after.(*body.OptionalFeature)
			if now.Type == "" || now.Type == optionType(was) {
				now.Type = optionType(now)
			}
		},
	},
	model.KindMonsterTemplate: {context: "monsters", label: "monster template", word: "template",
		hint: hint{order: []string{"name", "entries", "examples", "related"}, hidden: plainHidden,
			refs: map[string]refHint{"examples": {kind: model.KindMonster}, "related": {kind: model.KindMonster}}},
		blank: func(name, source string, _ model.Edition) any {
			return &body.MonsterTemplate{Name: name, Source: source,
				Entries: entries.Nodes{entries.Text("A creature with this template keeps its statistics, except as follows."),
					entries.Entries{Name: "Change", Children: text("What changes.")}}}
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			t := b.(*body.MonsterTemplate)
			return e.r.MonsterTemplateCard(t, e.refLinks(t.Examples), e.refLinks(t.Related), w)
		},
	},
	model.KindItemProperty: {context: "items", label: "item property", word: "property",
		hint: hint{order: []string{"name", "abbrev", "entries"}, hidden: plainHidden},
		blank: func(name, source string, _ model.Edition) any {
			return &body.ItemProperty{Name: name, Source: source, Abbrev: "X", Entries: text("What the property does.")}
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.PropertyCard(b.(*body.ItemProperty), w)
		},
	},
	model.KindItemMastery: {context: "items", label: "weapon mastery", word: "mastery",
		hint: hint{order: []string{"name", "entries"}, hidden: plainHidden},
		blank: func(name, source string, _ model.Edition) any {
			return &body.ItemMastery{Name: name, Source: source, Entries: text("If you hit a creature with this weapon, …")}
		},
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc {
			return e.r.MasteryCard(b.(*body.ItemMastery), w)
		},
	},
}

// refLinks are the template card's links to monsters.
func (ed *Editor) refLinks(refs []model.Ref) []render.VersionLink {
	var out []render.VersionLink
	for _, r := range refs {
		r.Kind = model.KindMonster
		out = append(out, render.VersionLink{Ref: r, Name: r.Name, Badge: ed.cat.SourceBadge(r.Source)})
	}
	return out
}

func init() {
	for k, s := range otherKinds {
		kinds[k] = s
	}
	for _, k := range []model.Kind{model.KindItem, model.KindBaseItem, model.KindMagicVariant} {
		kinds[k] = itemSpec(k)
	}
	kinds[model.KindSubclass] = subclassSpec
	kinds[model.KindClass] = classSpec
	kinds[model.KindLegendaryGroup] = lairSpec
	// Tags (T74) come straight after the name: they're how you find it.
	for k, s := range kinds {
		if i := slices.Index(s.hint.order, "name"); i >= 0 && !slices.Contains(s.hint.order, "tags") {
			s.hint.order = slices.Insert(slices.Clone(s.hint.order), i+1, "tags")
			kinds[k] = s
		}
	}
}

// tagOptions are the tags in use in the loaded packs, for the tags
// picker; new ones are typed.
func (ed *Editor) tagOptions() []schema.Option {
	seen := map[string]bool{}
	var out []schema.Option
	for i := range ed.cat.Entities {
		for _, t := range ed.cat.Entities[i].Row.Facet("tags") {
			if !seen[t] {
				seen[t] = true
				out = append(out, schema.Option{Value: t})
			}
		}
	}
	slices.SortFunc(out, func(a, b schema.Option) int { return strings.Compare(a.Value, b.Value) })
	return out
}
