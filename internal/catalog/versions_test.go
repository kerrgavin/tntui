package catalog

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tntui/internal/model"
	"tntui/internal/pack"
)

func src(id string, kind model.SourceKind, year int, parent string) model.SourceInfo {
	return model.SourceInfo{ID: id, Kind: kind, Published: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), ParentID: parent}
}

func writeSourcePack(t *testing.T, dir string, s model.SourceInfo, rows ...pack.IndexRow) {
	t.Helper()
	var w pack.Writer
	if err := w.SetManifest(pack.Manifest{ID: s.ID, Sources: []model.SourceInfo{s}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if err := w.AddEntity(r, body{Name: r.Name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.WriteFile(filepath.Join(dir, s.ID+".pack")); err != nil {
		t.Fatal(err)
	}
}

func linked(name, source string, to ...model.Ref) pack.IndexRow {
	r := mon(name, source)
	r.SameAs = to
	return r
}

func TestVersionGroups(t *testing.T) {
	dir := t.TempDir()
	writeSourcePack(t, dir, src("MM", model.SourceRulebook, 2014, ""),
		linked("Goblin", "MM", ref("Goblin Warrior", "XMM")), mon("Orc", "MM"),
		linked("Ghost", "MM", ref("Ghost", "NOTLOADED")))
	writeSourcePack(t, dir, src("XMM", model.SourceRulebook, 2025, ""), mon("Goblin Warrior", "XMM"))
	// A newer adventure copy links to the 2025 book: still not the default.
	writeSourcePack(t, dir, src("ADV", model.SourceAdventure, 2026, ""),
		linked("Goblin Warrior", "ADV", ref("Goblin Warrior", "XMM")), mon("Hag", "ADV"))
	writeSourcePack(t, dir, src("ADV2", model.SourceAdventure, 2027, "BOX"),
		linked("Hag", "ADV2", ref("Hag", "ADV")))
	writeSourcePack(t, dir, src("UA", model.SourcePlaytest, 2028, ""), linked("Orc", "UA", ref("Orc", "MM")))

	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	id := func(name, source string) EntityID {
		t.Helper()
		e, ok := c.Resolve(ref(name, source))
		if !ok {
			t.Fatalf("%s|%s not found", name, source)
		}
		return e
	}
	names := func(g GroupID) []string {
		var out []string
		for _, e := range c.Group(g) {
			out = append(out, c.Entity(e).Ref().String())
		}
		return out
	}
	def := func(name, source string) string {
		t.Helper()
		e, ok := c.Default(c.GroupOf(id(name, source)))
		if !ok {
			return "hidden"
		}
		return c.Entity(e).Ref().String()
	}

	goblin := c.GroupOf(id("Goblin", "MM"))
	if c.GroupOf(id("Goblin Warrior", "XMM")) != goblin || c.GroupOf(id("Goblin Warrior", "ADV")) != goblin {
		t.Fatal("goblins not grouped")
	}
	if got := names(goblin); len(got) != 3 || got[0] != "Goblin Warrior|XMM" || got[1] != "Goblin|MM" || got[2] != "Goblin Warrior|ADV" {
		t.Errorf("display order = %v (rulebooks newest first, then adventures)", got)
	}
	if len(c.Group(c.GroupOf(id("Ghost", "MM")))) != 1 {
		t.Error("unresolvable SameAs should be ignored")
	}
	if c.GroupCount() != 4 { // goblins, orcs, ghost, hags
		t.Errorf("%d groups, want 4", c.GroupCount())
	}

	for _, tc := range []struct {
		enabled          []string
		goblin, hag, orc string
	}{
		{nil, "Goblin Warrior|XMM", "Hag|ADV2", "Orc|MM"},
		{[]string{"mm", "adv", "adv2", "ua"}, "Goblin|MM", "Hag|ADV2", "Orc|MM"},
		{[]string{"ADV", "UA"}, "Goblin Warrior|ADV", "Hag|ADV", "Orc|UA"},
		{[]string{"BOX"}, "hidden", "Hag|ADV2", "hidden"}, // a parent enables its parts
		{[]string{}, "hidden", "hidden", "hidden"},
	} {
		c.SetEnabledSources(tc.enabled)
		if g, h, o := def("Goblin", "MM"), def("Hag", "ADV"), def("Orc", "MM"); g != tc.goblin || h != tc.hag || o != tc.orc {
			t.Errorf("enabled %v: defaults %s, %s, %s; want %s, %s, %s", tc.enabled, g, h, o, tc.goblin, tc.hag, tc.orc)
		}
	}
	if c.SourceEnabled("mm") || !c.SourceEnabled("unknown-source") {
		t.Error("SourceEnabled wrong")
	}
	if info, ok := c.Source("xmm"); !ok || info.Year() != 2025 {
		t.Errorf("Source(xmm) = %+v %v", info, ok)
	}
}

func TestRealVersionGroups(t *testing.T) {
	c, err := Load(realPacks(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	id := func(name, source string) EntityID {
		t.Helper()
		e, ok := c.Resolve(ref(name, source))
		if !ok {
			t.Fatalf("%s|%s not found", name, source)
		}
		return e
	}
	defaultOf := func(e EntityID) string {
		d, ok := c.Default(c.GroupOf(e))
		if !ok {
			return "hidden"
		}
		return c.Entity(d).Ref().String()
	}

	// A reprint under another name is its own entry that links forward (T57).
	goblin, warrior := id("Goblin", "MM"), id("Goblin Warrior", "XMM")
	if c.GroupOf(goblin) == c.GroupOf(warrior) {
		t.Error("Goblin|MM and Goblin Warrior|XMM grouped")
	}
	if u := c.UpdatedAs(goblin); len(u) != 1 || u[0] != warrior {
		t.Errorf("Goblin|MM updated as %v", u)
	}
	medusa := id("Medusa", "MOT")
	if got := defaultOf(medusa); got != "Medusa|XMM" {
		t.Errorf("medusa default = %s, want Medusa|XMM", got)
	}
	var classic []string
	for _, s := range c.Sources() {
		if s.Edition == model.EditionClassic {
			classic = append(classic, s.ID)
		}
	}
	c.SetEnabledSources(classic)
	if got := defaultOf(medusa); got != "Medusa|MM" {
		t.Errorf("medusa default with 2014 sources = %s, want Medusa|MM (core over MOT)", got)
	}
	if u := c.UpdatedAs(goblin); len(u) != 0 {
		t.Errorf("Goblin|MM links to disabled %v", u)
	}
	c.SetEnabledSources(nil)

	zariel := c.GroupOf(id("Zariel", "MTF"))
	if c.GroupOf(id("Zariel", "MPMM")) != zariel || c.GroupOf(id("Zariel", "CoA")) != zariel {
		t.Error("Zariels not grouped")
	}
	if got := defaultOf(id("Giant Spider", "WttHC")); got != "Giant Spider|XMM" {
		t.Errorf("WttHC Giant Spider default = %s, want Giant Spider|XMM", got)
	}
	if n := len(c.Group(c.GroupOf(id("Demogorgon", "HftT")))); n != 1 {
		t.Errorf("Demogorgon|HftT group has %d members, want 1", n)
	}
	if c.GroupOf(id("Demogorgon", "MTF")) != c.GroupOf(id("Demogorgon", "MPMM")) {
		t.Error("Demogorgon MTF/MPMM not grouped")
	}
	// Core books win over newer setting books of the same edition (D15):
	// World of Warcraft (2026) copies the 2024 PHB's elf and druid.
	for _, r := range []model.Ref{
		{Kind: model.KindSpecies, Name: "Elf", Source: "WoW"},
		{Kind: model.KindClass, Name: "Druid", Source: "WoW"},
		{Kind: model.KindItem, Name: "Prosthetic Limb", Source: "FRHoF"},
	} {
		e, ok := c.Resolve(r)
		if !ok {
			t.Fatalf("%v not found", r)
		}
		if got := defaultOf(e); strings.Contains(got, r.Source) {
			t.Errorf("%s default = %s, want the core book's", r.Name, got)
		}
	}
	// MM's drow keeps its stat block and links to both newer ones.
	drow := id("Drow", "MM")
	if got := defaultOf(drow); got != "Drow|MM" {
		t.Errorf("drow default = %s, want Drow|MM", got)
	}
	var newer []string
	for _, u := range c.UpdatedAs(drow) {
		newer = append(newer, c.Entity(u).Ref().String())
	}
	if strings.Join(newer, ", ") != "Priest Acolyte|XMM, Drow of Lolth|FRAiF" {
		t.Errorf("Drow|MM updated as %v", newer)
	}
	multi := 0
	for g := 0; g < c.GroupCount(); g++ {
		if len(c.Group(GroupID(g))) > 1 {
			multi++
		}
	}
	t.Logf("%d entities, %d groups, %d with several versions", c.Len(), c.GroupCount(), multi)
}

func BenchmarkSetEnabledSources(b *testing.B) {
	c, err := Load(realPacks(b))
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	var classic []string
	for _, s := range c.Sources() {
		if s.Edition == model.EditionClassic {
			classic = append(classic, s.ID)
		}
	}
	for b.Loop() {
		c.SetEnabledSources(classic)
		c.SetEnabledSources(nil)
	}
}

// The edition filter hides the other edition's entities and moves default
// versions (T40).
func TestRealEdition(t *testing.T) {
	c, err := Load(realPacks(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	gw, ok := c.Resolve(model.Ref{Kind: model.KindMonster, Name: "Medusa", Source: "XMM"})
	if !ok {
		t.Fatal("no Medusa")
	}
	g := c.GroupOf(gw)
	name := func() string {
		id, ok := c.Default(g)
		if !ok {
			return "(none)"
		}
		r := c.Entity(id).Row
		return r.Name + "|" + r.Source
	}
	// enabled counts the group's enabled members, checking their edition.
	enabled := func() int {
		n := 0
		for _, id := range c.Group(g) {
			if c.EntityEnabled(id) {
				n++
				if ed := c.Edition(); ed != model.EditionUnknown && c.Entity(id).Row.Edition != ed {
					t.Errorf("%s|%s enabled under %v", c.Entity(id).Row.Name, c.Entity(id).Row.Source, ed)
				}
			}
		}
		return n
	}
	if got := name(); got != "Medusa|XMM" || enabled() < 2 {
		t.Errorf("both: %s, %d enabled", got, enabled())
	}
	c.SetEdition(model.EditionClassic)
	if got := name(); got != "Medusa|MM" || enabled() < 1 {
		t.Errorf("2014: %s, %d enabled", got, enabled())
	}
	c.SetEdition(model.EditionOne)
	if got := name(); got != "Medusa|XMM" || enabled() < 1 {
		t.Errorf("2024: %s, %d enabled", got, enabled())
	}
	// Sources and edition combine.
	c.SetEnabledSources([]string{"MM"})
	if got := name(); got != "(none)" {
		t.Errorf("2024 with only MM: %s", got)
	}
	c.SetEnabledSources(nil)
	c.SetEdition(model.EditionUnknown)
	if got := name(); got != "Medusa|XMM" {
		t.Errorf("reset: %s", got)
	}
}

// buildEarlier runs on the first card's render, so it must stay cheap.
func BenchmarkBuildEarlier(b *testing.B) {
	c, err := Load(realPacks(b))
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	for b.Loop() {
		c.buildEarlier()
	}
}
