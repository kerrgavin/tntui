package contexts

import (
	"testing"

	"tntui/internal/model"
	"tntui/internal/tui"
)

func newSpecies(tb testing.TB) (*tui.App, *Species) {
	a, _ := newApp(tb, 120, 30)
	typeKeys(a, ":species", "enter")
	return a, a.Context().(*Species)
}

func TestSpeciesListAndCards(t *testing.T) {
	a, s := newSpecies(t)
	// The 2014 subraces are versions of the 2024 Elf (the data reprints
	// them as it), so a link to one shows that version.
	s.Focus(model.Ref{Kind: model.KindSpecies, Name: "Elf (High)", Source: "PHB"})
	screenHas(t, screen(a), "Elf (High) · Player's Handbook (2014)", "Ability Scores: Dexterity +2; Intelligence +1",
		"[Darkvision] 60 ft.", "Age. Although elves reach physical maturity")
	// List columns: size, speed, ASI (2014) or "—".
	typeKeys(a, "/half-orc", "enter")
	screenHas(t, screen(a), "│Half-Orc", "Str/Con")
	typeKeys(a, "esc", "/dragonborn", "enter")
	if id, ok := s.b.Current(); !ok || s.env.Catalog.Entity(id).Row.Ref() != (model.Ref{Kind: model.KindSpecies, Name: "Dragonborn", Source: "XPHB"}) {
		t.Errorf("dragonborn shows %v", s.env.Catalog.Entity(id).Row.Ref())
	}
	screenHas(t, screen(a), "│Dragonborn       M      —           PHB'24", "Creature Type: Humanoid", "Draconic Ancestry.", "▸PHB'24")
	// A base race lists its subraces.
	s.Focus(model.Ref{Kind: model.KindSpecies, Name: "Dwarf", Source: "PHB"})
	screenHas(t, screen(a), "This race has multiple subraces", "[Dwarf (Hill)]")
}

func TestSpeciesCommands(t *testing.T) {
	for _, cmd := range []string{":race", ":spc", ":spec"} {
		a, _ := newApp(t, 120, 30)
		typeKeys(a, cmd, "enter")
		if a.Context().Name() != "species" {
			t.Errorf("%s opens %q", cmd, a.Context().Name())
		}
	}
	a, _ := newApp(t, 120, 30)
	typeKeys(a, ":sp", "enter")
	if a.Context().Name() != "spells" {
		t.Errorf(":sp opens %q", a.Context().Name())
	}
}

func TestFollowRaceLink(t *testing.T) {
	a, _ := newApp(t, 120, 30)
	follow(a, model.Ref{Kind: model.KindSpecies, Name: "dwarf", Source: "PHB"}) // {@race dwarf}
	if a.Context().Name() != "species" {
		t.Fatalf("followed to %q", a.Context().Name())
	}
	screenHas(t, screen(a), "Dwarf · Player's Handbook (2014)", "This race has multiple subraces")
}

func TestSpeciesFacets(t *testing.T) {
	_, s := newSpecies(t)
	cat := s.env.Catalog
	for _, c := range []struct {
		query, key, want string
		min              int
	}{
		{"is:fly", "flag", "fly", 5},
		{"resist:fire", "resist", "fire", 5},
		{"ability:dex", "ability", "dex", 10},
		{"size:small", "size", "small", 10},
		{"type:fey", "type", "fey", 5},
		{"darkvision:120", "darkvision", "120", 5},
	} {
		res, _ := s.search(c.query)
		if len(res) < c.min {
			t.Errorf("%q: %d results, want at least %d", c.query, len(res), c.min)
		}
		for _, r := range res {
			// Filters apply per version: some version passes.
			ok := false
			for _, id := range cat.Group(cat.GroupOf(r.Entity)) {
				for _, v := range cat.Entity(id).Row.Facet(c.key) {
					ok = ok || v == c.want
				}
			}
			if !ok {
				t.Errorf("%q: %s has no %s:%s", c.query, cat.Entity(r.Entity).Row.Ref(), c.key, c.want)
				break
			}
		}
	}
	if res, _ := s.search("speed:>=35"); len(res) < 5 {
		t.Errorf("speed:>=35: %d results", len(res))
	}
}
