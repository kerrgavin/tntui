package character

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/effect/extract"
	"tntui/internal/model"
)

// speciesSpeaks reports whether the species says which languages it gives.
func (s *Sheet) speciesSpeaks() bool {
	return slices.ContainsFunc(s.effects, func(e active) bool { return e.group == "Species" && e.Grant != nil && len(e.Grant.Languages) > 0 })
}

// SpeciesSkills are the skills a species gives outright.
func SpeciesSkills(cat *catalog.Catalog, species string) []string {
	r, ok := ref(model.KindSpecies, species)
	if !ok {
		return nil
	}
	b, ok := Lookup[body.Species](cat, r)
	if !ok {
		return nil
	}
	var out []string
	for _, e := range extract.Effects(b) {
		if e.Grant != nil {
			out = append(out, e.Grant.Skills...)
		}
	}
	return out
}

// givenSpells adds the spells that feats, species and options give.
func (s *Sheet) givenSpells(cat *catalog.Catalog) {
	for _, e := range s.effects {
		if e.Grant == nil || !s.applies(e) {
			continue
		}
		for _, x := range e.Grant.Spells {
			r, ok := ref(model.KindSpell, x)
			if !ok {
				continue
			}
			id, ok := cat.Linked(r)
			if !ok {
				continue
			}
			if _, has := s.Granted(cat, id); !has {
				r = BookRef(cat, id)
				s.Grants = append(s.Grants, Grant{Ref: r, Level: SpellLevel(cat, RefTo(r)), From: e.from})
			}
		}
	}
}

// Grant is a spell a subclass, feat, species or option gives, which doesn't count against the number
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
type Todo struct {
	Step, Text string
	Short      string // for a list of them: "skills 0/2"
}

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
	origin.Want = bgFeats + s.moreFeats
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
	byFeature := func(k string) bool { return s.givenSkills[k] != "" }
	b := Budget{Want: s.classSkills + budget(s.MoreSkills)}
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
