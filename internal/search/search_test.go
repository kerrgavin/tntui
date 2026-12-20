package search

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/testutil"
)

func TestMatchTiers(t *testing.T) {
	for _, tc := range []struct {
		q, name string
		tier    Tier
		pos     []int
	}{
		{"goblin", "goblin", TierExact, []int{0, 1, 2, 3, 4, 5}},
		{"gob", "goblin boss", TierPrefix, []int{0, 1, 2}},
		{"dragon", "adult red dragon", TierWord, []int{10, 11, 12, 13, 14, 15}},
		{"red dra", "adult red dragon", TierWord, []int{6, 7, 8, 9, 10, 11, 12}},
		{"ard", "adult red dragon", TierWord, []int{0, 6, 10}},
		{"gobwar", "goblin warrior", TierWord, []int{0, 1, 2, 7, 8, 9}},
		{"ti", "yuan-ti pureblood", TierWord, []int{5, 6}}, // a hyphen starts a word
		{"beholdr", "beholder", TierFuzzy, []int{0, 1, 2, 3, 4, 5, 7}},
		{"mnd flyr", "mind flayer", TierFuzzy, []int{0, 2, 3, 5, 6, 8, 10}},
		{"xyz", "goblin", tierNone, nil},
	} {
		m := matchName(fold(tc.q), fold(tc.name))
		if m.tier != tc.tier || (tc.pos != nil && !equalInts(m.pos, tc.pos)) {
			t.Errorf("%q in %q: tier %s pos %v, want %s %v", tc.q, tc.name, m.tier, m.pos, tc.tier, tc.pos)
		}
	}
	// Full initials beat a later word that merely starts with the query.
	a, b := matchName("ard", "adult red dragon"), matchName("ard", "fel ardra")
	if a.score <= b.score {
		t.Errorf("initials %d should outscore word prefix %d", a.score, b.score)
	}
	if fold("Érinyes’ Bane") != "erinyes' bane" {
		t.Errorf("fold = %q", fold("Érinyes’ Bane"))
	}
	if got := runePositions(fold("Érinyes"), []int{0, 1}); !equalInts(got, []int{0, 1}) {
		t.Errorf("rune positions = %v", got)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestParse(t *testing.T) {
	q, err := Parse("adult  red kind:monster,leg ed:2024 src:MM cr:>=5 type:!undead -size:t cr:1/4-2 lvl:3 cr:")
	if err != nil {
		t.Fatal(err)
	}
	if q.Text != "adult red" || len(q.Kinds) != 2 || q.Edition != model.EditionOne || q.Sources[0] != "mm" {
		t.Errorf("query = %+v", q)
	}
	want := []Predicate{
		{Key: "cr", Op: OpGE, Lo: 5},
		{Key: "type", Values: []string{"undead"}, Negate: true},
		{Key: "size", Values: []string{"t"}, Negate: true},
		{Key: "cr", Op: OpRange, Lo: 0.25, Hi: 2},
		{Key: "level", Values: []string{"3"}},
	}
	if len(q.Facets) != len(want) {
		t.Fatalf("facets = %+v", q.Facets)
	}
	for i, p := range want {
		got := q.Facets[i]
		if got.Key != p.Key || got.Op != p.Op || got.Lo != p.Lo || got.Hi != p.Hi || got.Negate != p.Negate || strings.Join(got.Values, ",") != strings.Join(p.Values, ",") {
			t.Errorf("facet %d = %+v, want %+v", i, got, p)
		}
	}
	q, err = Parse("gob kind:wombat ed:1999 cr:>x")
	if err == nil || !strings.Contains(err.Error(), "wombat") || !strings.Contains(err.Error(), "1999") || !strings.Contains(err.Error(), `"x"`) {
		t.Errorf("errors = %v", err)
	}
	if q.Text != "gob" {
		t.Errorf("text after bad filters = %q", q.Text)
	}
}

func TestPredicate(t *testing.T) {
	for _, tc := range []struct {
		filter string
		values []string
		want   bool
	}{
		{"cr:1/4", []string{"1/4"}, true},
		{"cr:1", []string{"1/4"}, false}, // numbers compare numerically, not by prefix
		{"cr:1", []string{"10"}, false},
		{"cr:0.25", []string{"1/4"}, true},
		{"cr:>5", []string{"17"}, true},
		{"cr:>5", []string{"5"}, false},
		{"cr:<=1/2", []string{"1/8"}, true},
		{"cr:1-4", []string{"4"}, true},
		{"cr:1-4", []string{"1/2"}, false},
		{"cr:>5", nil, false},
		{"type:mon", []string{"monstrosity"}, true},
		{"type:fey,fiend", []string{"fiend"}, true},
		{"type:!undead", []string{"undead"}, false},
		{"type:!undead", nil, true},
		{"-env:forest", []string{"hill", "forest"}, false},
		{"is:legendary", []string{"npc", "legendary"}, true},
	} {
		q, err := Parse(tc.filter)
		if err != nil || len(q.Facets) != 1 {
			t.Fatalf("%s: %v %+v", tc.filter, err, q)
		}
		if got := q.Facets[0].matches(tc.values); got != tc.want {
			t.Errorf("%s on %v = %v, want %v", tc.filter, tc.values, got, tc.want)
		}
	}
}

// TestSearchSynthetic covers ranking ties and per-version filtering on a
// small catalog, including a spell for the "fireb" case.
func TestSearchSynthetic(t *testing.T) {
	dir := t.TempDir()
	row := func(kind model.Kind, name, src string, ed model.Edition, facets ...pack.Facet) pack.IndexRow {
		return pack.IndexRow{Kind: kind, Name: name, Source: src, Edition: ed, Facets: facets}
	}
	cr := func(v string) pack.Facet { return pack.Facet{Key: "cr", Values: []string{v}} }
	write := func(id string, year int, rows ...pack.IndexRow) {
		var w pack.Writer
		w.SetManifest(pack.Manifest{ID: id, Sources: []model.SourceInfo{{ID: id, Kind: model.SourceRulebook, Published: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)}}})
		for _, r := range rows {
			w.AddEntity(r, struct{}{})
		}
		if err := w.WriteFile(filepath.Join(dir, id+".pack")); err != nil {
			t.Fatal(err)
		}
	}
	ogre := row(model.KindMonster, "Ogre", "AAA", model.EditionClassic, cr("2"))
	ogre.SameAs = []model.Ref{{Kind: model.KindMonster, Name: "Ogre Brute", Source: "BBB"}}
	write("AAA", 2014, ogre,
		row(model.KindSpell, "Fireball", "AAA", model.EditionClassic),
		row(model.KindSpell, "Fire Bolt", "AAA", model.EditionClassic),
		row(model.KindSpell, "Delayed Blast Fireball", "AAA", model.EditionClassic),
		row(model.KindMonster, "Ogre Zombie", "AAA", model.EditionClassic, cr("2")))
	write("BBB", 2025, row(model.KindMonster, "Ogre Brute", "BBB", model.EditionOne, cr("3")))
	c, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ix := New(c)
	run := func(input string) []string {
		t.Helper()
		q, err := Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range ix.Search(q) {
			out = append(out, c.Entity(r.Entity).Ref().String())
		}
		return out
	}
	check := func(input string, want ...string) {
		t.Helper()
		if got := run(input); strings.Join(got, "; ") != strings.Join(want, "; ") {
			t.Errorf("%q = %v, want %v", input, got, want)
		}
	}
	check("fireb", "Fireball|AAA", "Fire Bolt|AAA", "Delayed Blast Fireball|AAA")
	// The group shows Ogre Brute|BBB (newer) but "ogre" matches Ogre|AAA exactly.
	check("ogre", "Ogre Brute|BBB", "Ogre Zombie|AAA")
	// Filters pick the version to show.
	check("ogre ed:2014", "Ogre|AAA", "Ogre Zombie|AAA")
	check("ogre cr:3", "Ogre Brute|BBB")
	check("ogre cr:2", "Ogre|AAA", "Ogre Zombie|AAA")
	check("kind:spell", "Delayed Blast Fireball|AAA", "Fire Bolt|AAA", "Fireball|AAA")
	check("kind:!spell src:aaa", "Ogre|AAA", "Ogre Zombie|AAA")
	c.SetEnabledSources([]string{"AAA"})
	check("ogre", "Ogre|AAA", "Ogre Zombie|AAA")
	c.SetEnabledSources([]string{"BBB"})
	check("", "Ogre Brute|BBB")
}

func loadReal(tb testing.TB) (*catalog.Catalog, *Index) {
	tb.Helper()
	dir := filepath.Join(testutil.RepoRoot(tb), "packs")
	if d := os.Getenv("TNTUI_PACKS"); d != "" {
		dir = d
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.pack")); len(m) == 0 {
		tb.Skip("no built packs; run make packs")
	}
	c, err := catalog.Load(dir)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { c.Close() })
	return c, New(c)
}

func TestSearchReal(t *testing.T) {
	c, ix := loadReal(t)
	top := func(input string, n int) []string {
		q, err := Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for i, r := range ix.Search(q) {
			if i == n {
				break
			}
			out = append(out, c.Entity(r.Entity).Ref().String())
		}
		return out
	}
	if got := top("gob k:monster", 4); strings.Join(got, "; ") != "Goblin|MM; Goblin Boss|XMM; Goblin Hexer|XMM; Goblin Minion|XMM" {
		t.Errorf("gob = %v", got)
	}
	// Specific magic items are items of their own (T45).
	if got := top("+1 longsword k:item", 1); len(got) == 0 || got[0] != "+1 Longsword|XDMG" {
		t.Errorf("+1 longsword = %v", got)
	}
	// {@item +1 longsword} (source DMG by default) lands on it.
	if id, ok := c.Resolve(model.Ref{Kind: model.KindItem, Name: "+1 longsword", Source: "DMG"}); !ok ||
		c.Entity(id).Ref().String() != "+1 Longsword|DMG" {
		t.Errorf("{@item +1 longsword} resolves to %v, %v", id, ok)
	}
	if got := top("ard", 1); got[0] != "Adult Red Dragon|XMM" {
		t.Errorf("ard = %v", got)
	}
	if got := top("adult red", 1); got[0] != "Adult Red Dragon|XMM" {
		t.Errorf("adult red = %v", got)
	}
	if got := top("beholdr", 1); got[0] != "Beholder|XMM" {
		t.Errorf("beholdr = %v", got)
	}
	if got := top("gob ed:2014", 1); got[0] != "Goblin|MM" {
		t.Errorf("gob ed:2014 = %v", got)
	}
	for _, r := range top("type:fey cr:1/4 kind:monster", 100) {
		id, _ := c.Resolve(model.Ref{Kind: model.KindMonster, Name: strings.Split(r, "|")[0], Source: strings.Split(r, "|")[1]})
		row := c.Entity(id).Row
		if row.Facet("type")[0] != "fey" || row.Facet("cr")[0] != "1/4" {
			t.Errorf("%s fails the filter: %v", r, row.Facets)
		}
	}
	q, _ := Parse("")
	if n := len(ix.Search(q)); n != c.GroupCount() {
		t.Errorf("empty query lists %d groups, want all %d", n, c.GroupCount())
	}
}

var benchQueries = []string{"g", "go", "gob", "gobl", "goblin", "ard", "beholdr", "mnd flyr", "zzzq", "dragon cr:>10", "type:fey", ""}

func BenchmarkSearchReal(b *testing.B) {
	_, ix := loadReal(b)
	qs := make([]Query, len(benchQueries))
	for i, s := range benchQueries {
		qs[i], _ = Parse(s)
	}
	for i, q := range qs {
		name := benchQueries[i]
		if name == "" {
			name = "(empty)"
		}
		b.Run(strings.ReplaceAll(name, " ", "_"), func(b *testing.B) {
			for b.Loop() {
				ix.Search(q)
			}
		})
	}
}

// T74: #tag filters on the tags facet; tags may hold colons and dashes.
func TestParseTags(t *testing.T) {
	q, err := Parse("hag #curse -#playtest #!wip #setting:eberron-lite #")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"tags=curse", "tags!=playtest", "tags!=wip", "tags=setting:eberron-lite"}
	var got []string
	for _, p := range q.Facets {
		op := "="
		if p.Negate {
			op = "!="
		}
		got = append(got, p.Key+op+strings.Join(p.Values, ","))
	}
	if q.Text != "hag" || strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("text %q, facets %v", q.Text, got)
	}
}
