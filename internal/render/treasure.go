package render

import (
	"slices"
	"strings"

	"tntui/internal/body"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/textutil"
)

// Treasure links (T96): a 2024 monster's treasure themes, and the tables
// that fit an encounter.

// lootSource is the book whose treasure tables follow rules ed.
func lootSource(ed model.Edition) string {
	if ed == model.EditionClassic {
		return "DMG"
	}
	return "XDMG"
}

// themeLink links a theme's tables: the Common one, which the rarer ones
// follow in :loot's list.
func themeLink(theme string) string {
	t := textutil.TitleCase(theme)
	return "{@lootTable " + t + " - Common|XDMG|" + t + "}"
}

// challengeLink links the individual treasure or hoard table (kind
// "Individual Treasure" or "Treasure Hoard") for cr in rules ed, showing
// display.
func challengeLink(kind string, cr float64, ed model.Edition, display string) string {
	return "{@lootTable " + kind + ": Challenge " + body.ChallengeBand(cr) + "|" + lootSource(ed) + "|" + display + "}"
}

// treasureText is a 2024 monster's Treasure line, as 5etools has it:
// themes link their tables, "Individual" the table for the monster's
// challenge, and "Any" every theme.
func treasureText(m *body.Monster) string {
	cr, rated := 0.0, false
	if m.CR != nil {
		cr, rated = model.CRNumber(m.CR.CR)
	}
	type part struct{ name, text string }
	var parts []part
	for _, t := range m.Treasure {
		t = strings.ToLower(t)
		name := textutil.TitleCase(t)
		text := name
		switch {
		case slices.Contains(body.TreasureThemes, t):
			text = themeLink(t)
		case t == "individual" && rated:
			text = challengeLink("Individual Treasure", cr, model.EditionOne, name)
		case t == "any":
			var all []string
			for _, th := range body.TreasureThemes {
				all = append(all, themeLink(th))
			}
			text = name + " (" + strings.Join(all, ", ") + ")"
		}
		parts = append(parts, part{name, text})
	}
	slices.SortStableFunc(parts, func(a, b part) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	var out []string
	for _, p := range parts {
		out = append(out, p.text)
	}
	return strings.Join(out, ", ")
}

// encounterTreasure is the tables that fit an encounter: individual
// treasure and the hoard for its highest challenge, in its rules, and the
// themes its creatures list. "" without a rated creature.
func encounterTreasure(creatures []encounter.Creature, ed model.Edition) string {
	top, rated := 0.0, false
	var themes []string
	for _, c := range creatures {
		if cr, ok := model.CRNumber(c.CR); ok {
			top, rated = max(top, cr), true
		}
		for _, t := range c.Treasure {
			t = strings.ToLower(t)
			if slices.Contains(body.TreasureThemes, t) && !slices.Contains(themes, t) {
				themes = append(themes, t)
			}
		}
	}
	if !rated {
		return ""
	}
	band := body.ChallengeBand(top)
	s := challengeLink("Individual Treasure", top, ed, "Individual "+band) + " · " + challengeLink("Treasure Hoard", top, ed, "Hoard "+band)
	slices.Sort(themes)
	for i, t := range themes {
		if i == 0 {
			s += " · themes "
		} else {
			s += ", "
		}
		s += themeLink(t)
	}
	return s
}
