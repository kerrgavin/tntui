package editor

import (
	"regexp"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/schema"
)

// The monster form (T71): laid out like a stat block, with the numbers a
// stat block derives from others kept up to date.

var abilityKeys = []string{"str", "dex", "con", "int", "wis", "cha"}

var abilityOptions = []schema.Option{{Value: "str", Label: "Strength"}, {Value: "dex", Label: "Dexterity"},
	{Value: "con", Label: "Constitution"}, {Value: "int", Label: "Intelligence"}, {Value: "wis", Label: "Wisdom"},
	{Value: "cha", Label: "Charisma"}}

// skillAbility is each skill's ability.
var skillAbility = map[string]string{
	"acrobatics": "dex", "animal handling": "wis", "arcana": "int", "athletics": "str", "deception": "cha",
	"history": "int", "insight": "wis", "intimidation": "cha", "investigation": "int", "medicine": "wis",
	"nature": "int", "perception": "wis", "performance": "cha", "persuasion": "cha", "religion": "int",
	"sleight of hand": "dex", "stealth": "dex", "survival": "wis",
}

func skillOptions() []schema.Option {
	var out []schema.Option
	for _, o := range []string{"acrobatics", "animal handling", "arcana", "athletics", "deception", "history",
		"insight", "intimidation", "investigation", "medicine", "nature", "perception", "performance",
		"persuasion", "religion", "sleight of hand", "stealth", "survival"} {
		out = append(out, schema.Option{Value: o})
	}
	return out
}

// spellRefs are a spellcasting list's spells: links picked from the loaded
// spells (T79).
var spellRefs = refHint{kind: model.KindSpell, tag: "spell"}

var monsterSpec = kindSpec{
	context: "monsters",
	label:   "monster",
	hint: hint{
		order: []string{"name", "size", "type", "align", "ac", "hp", "speed", "init", "abilities", "saves", "skills",
			"senses", "passive", "resist", "immune", "vuln", "condImmune", "langs", "cr", "gear",
			"traits", "spellcasting", "actions", "bonus", "reactions", "legendary", "legActions", "legActionsLair",
			"mythic", "legendaryGroup", "variants"},
		hidden: map[string]bool{"source": true, "page": true,
			"type.sidekick": true, "type.sidekickTags": true, "type.sidekickHidden": true},
		labels: map[string][]string{"abilities": {"Strength", "Dexterity", "Constitution", "Intelligence", "Wisdom", "Charisma"}},
		only:   map[string]string{"abilities": "score"},
		enums:  map[string][]schema.Option{"saves.name": abilityOptions, "skills.name": skillOptions()},
		json:   map[string]bool{"skillsOneOf": true},
		named: map[string]string{"traits": "Trait", "actions": "Action", "bonus": "Bonus action",
			"reactions": "Reaction", "legendary": "Legendary action", "mythic": "Mythic action"},
		refs: map[string]refHint{
			"spellcasting.will": spellRefs, "spellcasting.ritual": spellRefs,
			"spellcasting.uses.spells": spellRefs, "spellcasting.levels.spells": spellRefs,
			"legendaryGroup": {kind: model.KindLegendaryGroup}, // T83
		},
	},
	blank: func(name, source string, ed model.Edition) any {
		m := &body.Monster{Name: name, Source: source, Size: []string{"M"},
			Type:      body.CreatureType{Type: "humanoid"},
			Alignment: []body.Alignment{{Codes: []string{"N"}}},
			AC:        []body.ArmorClass{{AC: 12}},
			HP:        body.HitPoints{Average: 9, Formula: "2d8"},
			Speed:     []body.Speed{{Mode: "walk", Number: 30}},
			Passive:   "10",
			Languages: []string{"Common"},
			CR:        &body.ChallengeRating{CR: "1/2"},
		}
		for i := range m.Abilities {
			m.Abilities[i].Score = 10
		}
		attack := "{@atk mw} {@hit 2} to hit, reach 5 ft., one target. {@h}3 ({@damage 1d6}) bludgeoning damage."
		if ed == model.EditionOne {
			attack = "{@atkr m} +2, reach 5 ft. {@h}3 ({@damage 1d6}) Bludgeoning damage."
		}
		m.Actions = entries.Nodes{entries.Entries{Name: "Slam", Children: entries.Nodes{entries.Text(attack)}}}
		return m
	},
	preview: func(ed *Editor, b any, edition model.Edition, w int) render.Doc {
		m := b.(*body.Monster)
		opt := render.StatBlockOptions{Edition: edition}
		if m.LegendaryGroup != nil {
			ref := *m.LegendaryGroup
			ref.Kind = model.KindLegendaryGroup
			if gid, ok := ed.cat.Resolve(ref); ok {
				var lg body.LegendaryGroup
				if ed.cat.Body(gid, &lg) == nil {
					opt.LegendaryGroup = &lg
				}
			}
		}
		return ed.r.StatBlock(m, opt, w)
	},
	note: func(c editCtx, b any, path string) string {
		if path == "legendaryGroup" {
			return lairNote(c.ed, b.(*body.Monster))
		}
		return monsterNote(b, path)
	},
	follow: func(_ editCtx, before, after any) { followMonster(before.(*body.Monster), after.(*body.Monster)) },
}

// lairNote says what a monster's legendary group holds, and how to edit
// it (T83).
func lairNote(ed *Editor, m *body.Monster) string {
	if m.LegendaryGroup == nil {
		return "(ctrl+e makes one)"
	}
	ref := *m.LegendaryGroup
	ref.Kind = model.KindLegendaryGroup
	id, ok := ed.cat.Resolve(ref)
	var lg body.LegendaryGroup
	if !ok || ed.cat.Body(id, &lg) != nil {
		return "(not loaded)"
	}
	var has []string
	for _, s := range []struct {
		name  string
		nodes entries.Nodes
	}{{"lair actions", lg.LairActions}, {"regional effects", lg.RegionalEffects}, {"mythic encounter", lg.MythicEncounter}} {
		if len(s.nodes) > 0 {
			has = append(has, s.name)
		}
	}
	verb := "edits it"
	if !ed.editable(id) {
		verb = "makes a new one from it"
	}
	if len(has) == 0 {
		return "(empty · ctrl+e " + verb + ")"
	}
	return "(" + strings.Join(has, ", ") + " · ctrl+e " + verb + ")"
}

func abilityMod(score int) int {
	d := score - 10
	if d < 0 {
		return (d - 1) / 2
	}
	return d / 2
}

func signed(n int) string {
	if n >= 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func mod(m *body.Monster, ability string) int {
	for i, k := range abilityKeys {
		if k == ability {
			return abilityMod(m.Abilities[i].Score)
		}
	}
	return 0
}

// pb is the proficiency bonus from the CR; 2 if it has none.
func pb(m *body.Monster) int {
	if m.CR != nil {
		if n, ok := model.CRToPB(m.CR.CR); ok {
			return n
		}
	}
	return 2
}

var diceRe = regexp.MustCompile(`^\s*(\d+)\s*d\s*(\d+)\s*(?:([+-])\s*(\d+))?\s*$`)

// averageHP is the average of a formula such as "10d10 + 30".
func averageHP(formula string) (int, bool) {
	m := diceRe.FindStringSubmatch(formula)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	sides, _ := strconv.Atoi(m[2])
	avg := n * (sides + 1) / 2
	if m[4] != "" {
		k, _ := strconv.Atoi(m[4])
		if m[3] == "-" {
			k = -k
		}
		avg += k
	}
	return max(avg, 1), true
}

// bonusFor is a save's or skill's bonus at a level of proficiency: 1, or
// 2 for expertise.
func bonusFor(m *body.Monster, ability string, prof int) string {
	return signed(mod(m, ability) + prof*pb(m))
}

// profLevel tells what a bonus is: 1 proficient, 2 expertise, 0 neither
// (an override, kept as typed).
func profLevel(m *body.Monster, ability, value string) int {
	v := strings.TrimSpace(value)
	for _, p := range []int{1, 2} {
		if v == bonusFor(m, ability, p) {
			return p
		}
	}
	return 0
}

func passive(m *body.Monster) string {
	n := 10 + mod(m, "wis")
	for _, s := range m.Skills {
		if s.Name == "perception" {
			if v, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(s.Value), "+")); err == nil {
				n = 10 + v
			}
		}
	}
	return strconv.Itoa(n)
}

// followMonster updates what a change affects. A derived value follows
// its inputs while it matches them (or is empty); one typed by hand, or
// changed in this edit, stays.
func followMonster(before, after *body.Monster) {
	// Average hit points from the formula.
	if after.HP.Special == "" {
		old, oldOK := averageHP(before.HP.Formula)
		unchanged := after.HP.Average == before.HP.Average
		if now, ok := averageHP(after.HP.Formula); ok && (after.HP.Average == 0 || unchanged && oldOK && before.HP.Average == old) {
			after.HP.Average = now
		}
	}
	followBonuses(before, after, before.Saves, after.Saves, func(name string) string { return name })
	followBonuses(before, after, before.Skills, after.Skills, func(name string) string { return skillAbility[name] })
	// How the text refers to it: "the goblin".
	for _, title := range []bool{false, true} {
		now, was := &after.ShortName, before.ShortName
		if title {
			now, was = &after.ShortNameTitle, before.ShortNameTitle
		}
		if *now == "" || *now == was && was == body.DefaultShortName(before.Name, before.IsNamed, title) {
			*now = body.DefaultShortName(after.Name, after.IsNamed, title)
		}
	}
	// Passive Perception.
	if after.Passive == "" || after.Passive == before.Passive && before.Passive == passive(before) {
		after.Passive = passive(after)
	}
}

func followBonuses(before, after *body.Monster, was, now []body.Bonus, ability func(string) string) {
	old := map[string]string{}
	for _, b := range was {
		old[b.Name] = b.Value
	}
	for i := range now {
		b := &now[i]
		ab := ability(b.Name)
		if ab == "" {
			continue
		}
		prev, existed := old[b.Name]
		switch {
		case strings.TrimSpace(b.Value) == "":
			b.Value = bonusFor(after, ab, 1) // new: proficient
		case existed && prev == b.Value:
			if p := profLevel(before, ab, prev); p > 0 {
				b.Value = bonusFor(after, ab, p)
			}
		}
	}
}

// monsterNote is the dim text after a row: what a value comes to, or
// what it would be if derived.
func monsterNote(b any, path string) string {
	m := b.(*body.Monster)
	hp := hintPath(path)
	switch hp {
	case "abilities.score":
		i, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(path, "abilities["), "].score"))
		return "(" + signed(abilityMod(m.Abilities[i].Score)) + ")"
	case "cr.cr":
		if m.CR == nil {
			return ""
		}
		out := "PB " + signed(pb(m))
		if xp, ok := model.CRToXP(m.CR.CR); ok {
			out += " · " + strconv.Itoa(xp) + " XP"
		}
		return out
	case "hp.avg":
		if avg, ok := averageHP(m.HP.Formula); ok && avg != m.HP.Average {
			return "formula: " + strconv.Itoa(avg) + "; x follows it"
		}
	case "passive":
		if p := passive(m); p != m.Passive {
			return "derived: " + p + "; x follows it"
		}
	case "saves.value", "skills.value":
		list, ab := m.Saves, func(n string) string { return n }
		if hp == "skills.value" {
			list, ab = m.Skills, func(n string) string { return skillAbility[n] }
		}
		i := itemIndex(path)
		if i < 0 || i >= len(list) || ab(list[i].Name) == "" {
			return ""
		}
		a := ab(list[i].Name)
		switch profLevel(m, a, list[i].Value) {
		case 1:
			return "proficient; expertise " + bonusFor(m, a, 2)
		case 2:
			return "expertise; proficient " + bonusFor(m, a, 1)
		}
		return "as typed; proficient " + bonusFor(m, a, 1) + ", expertise " + bonusFor(m, a, 2)
	}
	return ""
}

// itemIndex is the first list index in a path: "saves[2].value" → 2.
func itemIndex(path string) int {
	_, rest, ok := strings.Cut(path, "[")
	if !ok {
		return -1
	}
	n, err := strconv.Atoi(rest[:strings.Index(rest, "]")])
	if err != nil {
		return -1
	}
	return n
}
