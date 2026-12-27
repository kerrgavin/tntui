package character

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// SpeciesGives is what a species' traits give besides their effects, read
// from their text.
type SpeciesGives struct {
	Skills       []string // outright
	SkillChoices int
	Feats        int
	Languages    string // "Common and Dwarvish"
	Weapons      string
	Armor        string
}

var (
	skillChoiceRe = regexp.MustCompile(`(?i)proficiency in (one|two|three|\d+) skills?(?: proficienc(?:y|ies))? of your choice`)
	skillGiveRe   = regexp.MustCompile(`(?i)proficiency (?:in|with) the ([^.]*?) skills?\b`)
	featRe        = regexp.MustCompile(`(?i)you gain (?:an|one) [^.]*?\bfeat\b`)
	languageRe    = regexp.MustCompile(`(?i)you can speak, read, and write ([^.]+)\.`)
	proficientRe  = regexp.MustCompile(`(?i)you have proficiency with (?:the )?([^.]+)\.`)
)

// ReadSpecies reads what a species gives.
func ReadSpecies(sp *body.Species) SpeciesGives {
	var g SpeciesGives
	for _, t := range traits(sp.Entries) {
		var b strings.Builder
		for _, n := range t.Children {
			b.WriteString(nodeText(n) + " ")
		}
		text := b.String()
		if m := skillChoiceRe.FindStringSubmatch(text); m != nil {
			n := numberWords[strings.ToLower(m[1])]
			if n == 0 {
				n, _ = strconv.Atoi(m[1])
			}
			g.SkillChoices += n
		} else if m := skillGiveRe.FindStringSubmatch(text); m != nil {
			var named []string
			for _, k := range Skills {
				if strings.Contains(m[1], k.Name) {
					named = append(named, k.Name)
				}
			}
			if len(named) > 1 && strings.Contains(m[1], " or ") {
				g.SkillChoices++
			} else {
				g.Skills = append(g.Skills, named...)
			}
		}
		if featRe.MatchString(text) {
			g.Feats++
		}
		name := strings.ToLower(t.Name)
		if m := languageRe.FindStringSubmatch(text); m != nil && strings.Contains(name, "language") {
			if g.Languages != "" {
				g.Languages += "; "
			}
			g.Languages += m[1]
		}
		if m := proficientRe.FindStringSubmatch(text); m != nil {
			switch {
			case strings.Contains(name, "weapon") || strings.Contains(name, "combat training"):
				g.Weapons = m[1]
			case strings.Contains(name, "armor"):
				g.Armor = m[1]
			}
		}
	}
	return g
}

// SpeciesOf reads what the character's species gives; nothing when it isn't
// loaded.
func (c *Character) SpeciesOf(cat *catalog.Catalog) SpeciesGives {
	if r, ok := ref(model.KindSpecies, c.Species); ok {
		if sp, ok := Lookup[body.Species](cat, r); ok {
			return ReadSpecies(sp)
		}
	}
	return SpeciesGives{}
}

// Grant is a spell a subclass gives, which doesn't count against the number
// the class chooses.
type Grant struct {
	Ref   model.Ref
	Level int
	From  string
}

var spellTagRe = regexp.MustCompile(`^\{@spell ([^|}#]+)(?:\|([^|}#]*))?`)

// grants are the spells a subclass gives by now. Where it offers several
// lists to choose from, as the Circle of the Land does, choose is true for
// those: the player picks them.
func (l loadedClass) grants(cat *catalog.Catalog) (out []Grant, choose bool) {
	if l.sub == nil {
		return nil, false
	}
	key := func(g body.SpellGrant) string { return g.Kind + g.Level }
	times := map[string]int{}
	for _, g := range l.sub.AdditionalSpells {
		times[key(g)]++
	}
	for _, g := range l.sub.AdditionalSpells {
		lv, err := strconv.Atoi(g.Level)
		if err != nil || lv > l.Level || g.Kind != "prepared" && g.Kind != "known" {
			continue
		}
		if times[key(g)] > 1 {
			choose = true
			continue
		}
		for _, t := range g.Spells {
			m := spellTagRe.FindStringSubmatch(t)
			if m == nil {
				continue
			}
			src := m[2]
			if src == "" {
				src = "PHB"
			}
			id, ok := cat.Linked(model.Ref{Kind: model.KindSpell, Name: m[1], Source: src})
			if !ok {
				continue
			}
			r := BookRef(cat, id)
			out = append(out, Grant{Ref: r, Level: SpellLevel(cat, RefTo(r)), From: l.sub.Name})
		}
	}
	return out, choose
}

// Granted finds the grant of a spell, in any printing.
func (s *Sheet) Granted(cat *catalog.Catalog, id catalog.EntityID) (Grant, bool) {
	for _, g := range s.Grants {
		if got, ok := cat.Resolve(g.Ref); ok && cat.GroupOf(got) == cat.GroupOf(id) {
			return g, true
		}
	}
	return Grant{}, false
}

// Todo is a choice still to make, and the builder's step for it.
type Todo struct{ Step, Text string }

// facetOf is an entry's facet, by reference; nil when it isn't loaded.
func facetOf(cat *catalog.Catalog, k model.Kind, s, facet string) []string {
	if r, ok := ref(k, s); ok {
		if id, ok := cat.Resolve(r); ok {
			return cat.Entity(id).Row.Facet(facet)
		}
	}
	return nil
}

// Budget is how many of something the character has, of how many.
type Budget struct{ Have, Want int }

// Left is how many are still to choose.
func (b Budget) Left() int { return max(b.Want-b.Have, 0) }

// FeatBudgets counts the feats: fighting styles (2024, where they're
// feats), those from the character's origin, and those taken for an Ability
// Score Improvement, where +2 to abilities counts as one.
func (s *Sheet) FeatBudgets(cat *catalog.Catalog) (styles, origin, levels Budget) {
	c := s.C
	one := s.Edition == model.EditionOne
	for _, f := range s.Features {
		switch {
		case f.Level == 0:
		case f.Name == "Ability Score Improvement", f.Name == "Epic Boon":
			levels.Want++
		case one && (f.Name == "Fighting Style" || f.Name == "Additional Fighting Style"):
			styles.Want++
		}
	}
	bgFeats := 0
	if r, ok := ref(model.KindBackground, c.Background); ok {
		if b, ok := Lookup[body.Background](cat, r); ok {
			bgFeats = len(b.Feats)
		}
	}
	origin.Want = bgFeats + c.SpeciesOf(cat).Feats
	rest := 0
	for _, f := range c.Feats {
		category := strings.Join(facetOf(cat, model.KindFeat, f, "category"), " ")
		switch {
		case strings.HasPrefix(category, "fighting style"):
			styles.Have++
		case category == "origin" && origin.Have < origin.Want:
			origin.Have++
		case RefName(f) == "Ability Score Improvement": // counted by its increases
		default:
			rest++
		}
	}
	// A feat of no category (2014) is the origin's first.
	if !one {
		n := min(rest, origin.Want-origin.Have)
		origin.Have, rest = origin.Have+n, rest-n
	}
	levels.Have = rest + c.Increases.Total()/2
	return styles, origin, levels
}

// SkillBudget counts the skills from the class, background, species and
// features. Those a feature gives outright aren't counted.
func (s *Sheet) SkillBudget(cat *catalog.Catalog) Budget {
	c := s.C
	given := BackgroundSkills(cat, c.Background)
	sp := c.SpeciesOf(cat)
	for _, k := range sp.Skills {
		if !slices.Contains(given, k) {
			given = append(given, k)
		}
	}
	byFeature := func(k string) bool { return s.givenSkills[k] != "" }
	b := Budget{Want: s.classSkills + sp.SkillChoices + budget(s.MoreSkills)}
	for _, k := range given {
		if !byFeature(k) {
			b.Want++
		}
	}
	for _, k := range c.Skills {
		if !byFeature(k) {
			b.Have++
		}
	}
	return b
}

// ExpertiseBudget counts the skills with expertise.
func (s *Sheet) ExpertiseBudget() Budget {
	return Budget{Have: len(s.C.Expertise), Want: budget(s.MoreExpertise)}
}

// SpellBudget counts the spells chosen: those a subclass gives are left out.
// Arcana are the levels of the Mystic Arcanum spells still to choose.
func (s *Sheet) SpellBudget(cat *catalog.Catalog, ca Casting) (cantrips, spells Budget, arcana []int) {
	cantrips.Want = ca.Cantrips
	if ca.MaxSpell > 0 {
		spells.Want = ca.Prepared
	}
	arcana = slices.Clone(ca.Arcana)
	for _, sp := range s.C.Spells {
		if r, ok := ref(model.KindSpell, sp.Spell); ok {
			if id, ok := cat.Resolve(r); ok {
				if _, given := s.Granted(cat, id); given {
					continue
				}
			}
		}
		lv := SpellLevel(cat, sp.Spell)
		switch i := slices.Index(arcana, lv); {
		case lv == 0:
			cantrips.Have++
		case i >= 0:
			arcana = slices.Delete(arcana, i, i+1)
		case lv > 0 && !sp.Unprepared && !slices.Contains(ca.Arcana, lv):
			spells.Have++
		}
	}
	return cantrips, spells, arcana
}

// proficiencyText is a plain line without its links' marks.
func proficiencyText(s string) string { return strings.TrimSpace(markup.Plain(s)) }
