package adapters

import (
	"fmt"
	"sort"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Monsters loads bestiary files (monsters) and legendarygroups.json (lair
// actions and regional effects).
type Monsters struct{}

// Name implements builder.Adapter.
func (Monsters) Name() string { return "monsters" }

// Load implements builder.Adapter. Bestiary files are listed in
// bestiary/index.json.
// Files implements builder.Adapter.
func (Monsters) Files(dataDir string) ([]string, error) {
	files, err := builder.IndexFiles(dataDir, "bestiary")
	if err != nil {
		return nil, err
	}
	return append(files, "bestiary/legendarygroups.json"), nil
}

// Read implements builder.Adapter.
func (Monsters) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	out := builder.ExtractAll(docs, "monster", model.KindMonster)
	return append(out, builder.ExtractAll(docs, "legendaryGroup", model.KindLegendaryGroup)...), nil
}

// Convert implements builder.Adapter.
func (Monsters) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	switch e.Kind {
	case model.KindMonster:
		m := convertMonster(e.Data)
		m.Aliases, m.Environments = strs(e.Data, "alias"), strs(e.Data, "environment")
		return monsterRow(e), m, nil
	case model.KindLegendaryGroup:
		d := e.Data
		g := &body.LegendaryGroup{
			Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
			LairActions: nodes(d, "lairActions"), RegionalEffects: nodes(d, "regionalEffects"),
			MythicEncounter: nodes(d, "mythicEncounter"),
		}
		return pack.IndexRow{}, g, nil
	}
	return pack.IndexRow{}, nil, fmt.Errorf("monsters adapter: unexpected kind %s", e.Kind)
}

// monsterRow is the row's relations; schema.Index derives the rest from
// the body (T63).
func monsterRow(e *builder.RawEntity) pack.IndexRow {
	var row pack.IndexRow
	if e.VersionOf != nil {
		row.Parents = []model.Ref{*e.VersionOf}
	}
	return row
}

func convertMonster(d map[string]any) *body.Monster {
	m := &body.Monster{
		Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		ShortName: builder.ShortName(d, false), ShortNameTitle: builder.ShortName(d, true),
		Size: strs(d, "size"), SizeNote: str(d, "sizeNote"),
		Type:            creatureType(d),
		Alignment:       alignment(list(d["alignment"])),
		AlignmentPrefix: str(d, "alignmentPrefix"),
		HP:              body.HitPoints{Average: intField(obj(d["hp"]), "average"), Formula: str(obj(d["hp"]), "formula"), Special: str(obj(d["hp"]), "special"), IsTemporary: boolField(obj(d["hp"]), "isTemporary")},
		Initiative:      initiative(d["initiative"]),
		Senses:          strs(d, "senses"),
		Passive:         text(d["passive"]),
		Resist:          damageMods(d["resist"], "resist"),
		Immune:          damageMods(d["immune"], "immune"),
		Vulnerable:      damageMods(d["vulnerable"], "vulnerable"),
		ConditionImmune: damageMods(d["conditionImmune"], "conditionImmune"),
		Languages:       strs(d, "languages"),
		CR:              challengeRating(d["cr"]),
		PBNote:          str(d, "pbNote"),
		Gear:            gear(list(d["gear"])),
		Treasure:        strs(d, "treasure"),

		Traits: nodes(d, "trait"), Actions: nodes(d, "action"), Bonus: nodes(d, "bonus"),
		Reactions: nodes(d, "reaction"), Legendary: nodes(d, "legendary"), Mythic: nodes(d, "mythic"),
		ActionHeader: nodes(d, "actionHeader"), BonusHeader: nodes(d, "bonusHeader"),
		ReactionHeader: nodes(d, "reactionHeader"), LegendaryHeader: nodes(d, "legendaryHeader"),
		MythicHeader:         nodes(d, "mythicHeader"),
		LegendaryActions:     intField(d, "legendaryActions"),
		LegendaryActionsLair: intField(d, "legendaryActionsLair"),
		LegendaryGroup:       ref(model.KindLegendaryGroup, d["legendaryGroup"]),
		Variants:             nodes(d, "variant"),

		IsNPC: boolField(d, "isNpc"), IsNamed: boolField(d, "isNamedCreature"), IsFamiliar: boolField(d, "familiar"),
		SummonedBySpell:      str(d, "summonedBySpell"),
		SummonedBySpellLevel: intField(d, "summonedBySpellLevel"),
		SummonedByClass:      str(d, "summonedByClass"),
	}
	for _, a := range list(d["ac"]) {
		m.AC = append(m.AC, armorClass(a))
	}
	m.Speed, m.SpeedNote = speeds(obj(d["speed"]))
	for i, ab := range abilityOrder {
		switch v := d[ab].(type) {
		case map[string]any:
			m.Abilities[i] = body.AbilityScore{Special: str(v, "special")}
		default:
			m.Abilities[i].Score, _ = num(v)
		}
	}
	saves := obj(d["save"])
	for _, ab := range abilityOrder {
		if v := text(saves[ab]); v != "" {
			m.Saves = append(m.Saves, body.Bonus{Name: ab, Value: v})
		}
	}
	skills := obj(d["skill"])
	m.Skills = bonuses(skills, "other", "special")
	m.SkillSpecial = str(skills, "special")
	for _, o := range list(skills["other"]) {
		if g := bonuses(obj(obj(o)["oneOf"])); len(g) > 0 {
			m.SkillsOneOf = append(m.SkillsOneOf, g)
		}
	}
	for _, sc := range list(d["spellcasting"]) {
		if sm := obj(sc); sm != nil {
			m.Spellcasting = append(m.Spellcasting, entries.SpellcastingFromMap(sm))
		}
	}
	for _, t := range list(d["_copy_templates"]) {
		if r := ref(model.KindUnknown, t); r != nil {
			m.Templates = append(m.Templates, r.Name+"|"+r.Source)
		}
	}
	return m
}

var abilityOrder = []string{"str", "dex", "con", "int", "wis", "cha"}

// bonuses returns m's text values as name-sorted bonuses, skipping keys in
// skip.
func bonuses(m map[string]any, skip ...string) []body.Bonus {
	var out []body.Bonus
	for k, v := range m {
		if !contains(skip, k) && text(v) != "" {
			out = append(out, body.Bonus{Name: k, Value: text(v)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func creatureType(d map[string]any) body.CreatureType {
	t := body.CreatureType{Note: str(d, "typeNote")}
	switch v := d["type"].(type) {
	case string:
		t.Type = v
		return t
	case map[string]any:
		if s, ok := v["type"].(string); ok {
			t.Type = s
		} else {
			t.Choose = strs(obj(v["type"]), "choose")
		}
		t.Tags = typeTags(v["tags"])
		t.SwarmSize = str(v, "swarmSize")
		t.SidekickType = str(v, "sidekickType")
		t.SidekickTags = typeTags(v["sidekickTags"])
		t.SidekickHidden = boolField(v, "sidekickHidden")
	}
	return t
}

func typeTags(v any) []body.TypeTag {
	var out []body.TypeTag
	for _, t := range list(v) {
		switch x := t.(type) {
		case string:
			out = append(out, body.TypeTag{Tag: x})
		case map[string]any:
			out = append(out, body.TypeTag{Tag: str(x, "tag"), Prefix: str(x, "prefix"), PrefixHidden: boolField(x, "prefixHidden")})
		}
	}
	return out
}

// alignment reads ["L", "E"] (one alignment) or a list of option objects.
func alignment(l []any) []body.Alignment {
	var codes []string
	var out []body.Alignment
	for _, a := range l {
		switch x := a.(type) {
		case string:
			codes = append(codes, x)
		case map[string]any:
			out = append(out, body.Alignment{Codes: strs(x, "alignment"), Chance: intField(x, "chance"), Note: str(x, "note"), Special: str(x, "special")})
		}
	}
	if len(codes) > 0 {
		out = append([]body.Alignment{{Codes: codes}}, out...)
	}
	return out
}

func armorClass(v any) body.ArmorClass {
	switch x := v.(type) {
	case map[string]any:
		return body.ArmorClass{AC: intField(x, "ac"), From: strs(x, "from"), Condition: str(x, "condition"), Braces: boolField(x, "braces"), Special: str(x, "special")}
	default:
		n, _ := num(x)
		return body.ArmorClass{AC: n}
	}
}

var speedModes = []string{"walk", "burrow", "climb", "fly", "swim"}

// speeds reads a speed object into print order. A number or
// {number, condition} gives one mode; "alternate" lists other forms'
// speeds; "choose" lets the DM pick from several modes.
func speeds(s map[string]any) ([]body.Speed, string) {
	var out []body.Speed
	one := func(mode string, v any, alt bool) {
		sp := body.Speed{Mode: mode, Alternate: alt}
		switch x := v.(type) {
		case map[string]any:
			sp.Number = intField(x, "number")
			sp.Condition = str(x, "condition")
		case bool:
			if !x {
				return
			}
			sp.Condition = "equal to your walking speed"
		default:
			sp.Number, _ = num(x)
		}
		sp.Hover = mode == "fly" && boolField(s, "canHover")
		out = append(out, sp)
	}
	for _, mode := range speedModes {
		if v, ok := s[mode]; ok {
			one(mode, v, false)
		}
	}
	alt := obj(s["alternate"])
	for _, mode := range speedModes {
		for _, v := range list(alt[mode]) {
			one(mode, v, true)
		}
	}
	note := ""
	if c := obj(s["choose"]); c != nil {
		out = append(out, body.Speed{Mode: "choose", Number: intField(c, "amount"), Choose: strs(c, "from")})
		note = str(c, "note")
	}
	return out, note
}

func initiative(v any) *body.Initiative {
	switch x := v.(type) {
	case nil:
		return nil
	case map[string]any:
		return &body.Initiative{Proficiency: intField(x, "proficiency"), AdvantageMode: str(x, "advantageMode")}
	default:
		n, ok := num(x)
		if !ok {
			return nil
		}
		return &body.Initiative{Value: &n}
	}
}

// damageMods reads a resistance-style list. key is the property that holds
// a nested list ("resist", "immune", ...).
func damageMods(v any, key string) []body.DamageMod {
	var out []body.DamageMod
	for _, it := range list(v) {
		switch x := it.(type) {
		case string:
			out = append(out, body.DamageMod{Type: x})
		case map[string]any:
			out = append(out, body.DamageMod{
				Special: str(x, "special"), PreNote: str(x, "preNote"), Note: str(x, "note"),
				Cond: boolField(x, "cond"), List: damageMods(x[key], key),
			})
		}
	}
	return out
}

func challengeRating(v any) *body.ChallengeRating {
	switch x := v.(type) {
	case string:
		return &body.ChallengeRating{CR: x}
	case map[string]any:
		return &body.ChallengeRating{CR: str(x, "cr"), Lair: str(x, "lair"), Coven: str(x, "coven"), XP: intField(x, "xp"), XPLair: intField(x, "xpLair")}
	}
	return nil
}

func gear(l []any) []body.Gear {
	var out []body.Gear
	for _, g := range l {
		switch x := g.(type) {
		case string:
			out = append(out, body.Gear{Item: x})
		case map[string]any:
			out = append(out, body.Gear{Item: str(x, "item"), Quantity: intField(x, "quantity"), DisplayName: str(x, "displayName")})
		}
	}
	return out
}
