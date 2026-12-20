package catalog

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bodypkg "tntui/internal/body"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/testutil"
)

type body struct {
	Name string `json:"name"`
}

func mon(name, src string, aliases ...string) pack.IndexRow {
	return pack.IndexRow{Kind: model.KindMonster, Name: name, Source: src, Aliases: aliases}
}

func writePack(t *testing.T, dir, file, id string, rows ...pack.IndexRow) string {
	t.Helper()
	var w pack.Writer
	if err := w.SetManifest(pack.Manifest{ID: id}); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if err := w.AddEntity(r, body{Name: r.Name + "@" + id}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, file)
	if err := w.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func ref(name, src string) model.Ref {
	return model.Ref{Kind: model.KindMonster, Name: name, Source: src}
}

func TestLoadMergeResolve(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "MM.pack", "MM", mon("Goblin", "MM", "Gob"), mon("Lich", "MM"))
	writePack(t, dir, "XMM.pack", "XMM", mon("Goblin Warrior", "XMM", "Goblin Grunt"), mon("Lich", "XMM"))
	// A different kind with the same name and source is a different ref.
	writePack(t, dir, "Z.pack", "Z", pack.IndexRow{Kind: model.KindLegendaryGroup, Name: "Lich", Source: "MM"})
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0o644)

	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if len(c.Packs) != 3 || c.Len() != 5 || len(c.Warnings) != 0 {
		t.Fatalf("packs %d entities %d warnings %v", len(c.Packs), c.Len(), c.Warnings)
	}
	for _, tc := range []struct {
		ref  model.Ref
		want string // body name, "" = not found
	}{
		{ref("Goblin", "MM"), "Goblin@MM"},
		{ref("goblin", "mm"), "Goblin@MM"},
		{ref("Lich", "XMM"), "Lich@XMM"},
		{ref("Gob", "MM"), "Goblin@MM"},                    // alias
		{ref("goblin grunt", "XMM"), "Goblin Warrior@XMM"}, // alias, any case
		{ref("Gob", "XMM"), ""},                            // aliases are per source
		{ref("Goblin", "XMM"), ""},
		{model.Ref{Kind: model.KindLegendaryGroup, Name: "Lich", Source: "MM"}, "Lich@Z"},
	} {
		id, ok := c.Resolve(tc.ref)
		if !ok {
			if tc.want != "" {
				t.Errorf("%v not resolved", tc.ref)
			}
			continue
		}
		if tc.want == "" {
			t.Errorf("%v resolved to %v", tc.ref, c.Entity(id).Ref())
			continue
		}
		var b body
		if err := c.Body(id, &b); err != nil {
			t.Fatal(err)
		}
		if b.Name != tc.want {
			t.Errorf("%v -> %q, want %q", tc.ref, b.Name, tc.want)
		}
		if c.Entity(id).Pack.Manifest.ID != strings.SplitN(tc.want, "@", 2)[1] {
			t.Errorf("%v: wrong pack %s", tc.ref, c.Entity(id).Pack.Manifest.ID)
		}
	}
	// IDs follow file-name order.
	if c.Entity(0).Ref() != ref("Goblin", "MM") || c.Entity(4).Row.Kind != model.KindLegendaryGroup {
		t.Errorf("unexpected order: %v ... %v", c.Entity(0).Ref(), c.Entity(4).Ref())
	}
}

func TestDuplicatesAndBadPacks(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "A.pack", "A", mon("Goblin", "MM", "Shared", "Lich"), mon("Bugbear", "MM", "Shared"))
	writePack(t, dir, "B.pack", "B", mon("Goblin", "MM"), mon("Lich", "MM"))
	writePack(t, dir, "C.pack", "A", mon("Orc", "MM")) // pack id reused
	future := writePack(t, dir, "D.pack", "D", mon("Kobold", "MM"))
	raw, _ := os.ReadFile(future)
	binary.LittleEndian.PutUint16(raw[8:], pack.FormatVersion+1)
	os.WriteFile(future, raw, 0o644)
	os.WriteFile(filepath.Join(dir, "E.pack"), []byte("not a pack at all"), 0o644)

	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	warnings := strings.Join(c.Warnings, "\n")
	for _, want := range []string{
		"duplicate monster Goblin|MM in A.pack and B.pack; using A.pack",
		`C.pack: skipped: pack id "A" is also used by A.pack`,
		"D.pack: skipped:", "unsupported",
		"E.pack: skipped: unreadable",
	} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings lack %q:\n%s", want, warnings)
		}
	}
	if len(c.Warnings) != 4 {
		t.Errorf("%d warnings, want 4", len(c.Warnings))
	}
	if len(c.Packs) != 2 {
		t.Errorf("loaded %d packs, want 2", len(c.Packs))
	}
	var b body
	id, _ := c.Resolve(ref("Goblin", "MM"))
	c.Body(id, &b)
	if b.Name != "Goblin@A" {
		t.Errorf("duplicate resolved to %q, want the first pack's", b.Name)
	}
	// A canonical ref beats another entity's alias.
	id, _ = c.Resolve(ref("Lich", "MM"))
	if c.Body(id, &b); b.Name != "Lich@B" {
		t.Errorf("Lich|MM -> %q, want the real Lich", b.Name)
	}
	if _, ok := c.Resolve(ref("Shared", "MM")); ok {
		t.Error("ambiguous alias resolved")
	}
	if _, ok := c.Resolve(ref("Kobold", "MM")); ok {
		t.Error("entity from a skipped pack resolved")
	}
}

func TestLoadMissingDir(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("missing directory should be an error")
	}
}

// realPacks returns the repo's built packs directory, skipping if absent.
func realPacks(tb testing.TB) string {
	tb.Helper()
	dir := filepath.Join(testutil.RepoRoot(tb), "packs")
	if d := os.Getenv("TNTUI_PACKS"); d != "" {
		dir = d
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.pack")); len(m) == 0 {
		tb.Skip("no built packs; run make packs")
	}
	return dir
}

func TestRealPacks(t *testing.T) {
	c, err := Load(realPacks(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, w := range c.Warnings {
		t.Error(w)
	}
	for _, r := range []model.Ref{ref("Goblin", "MM"), ref("Adult Red Dragon", "XMM"), {Kind: model.KindLegendaryGroup, Name: "Lich", Source: "MM"}} {
		id, ok := c.Resolve(r)
		if !ok {
			t.Errorf("%v not found", r)
			continue
		}
		if raw, err := c.BodyRaw(id); err != nil || len(raw) == 0 {
			t.Errorf("%v body: %v", r, err)
		}
	}
	t.Logf("%d packs, %d entities", len(c.Packs), c.Len())
}

func BenchmarkLoadRealPacks(b *testing.B) {
	dir := realPacks(b)
	for b.Loop() {
		c, err := Load(dir)
		if err != nil {
			b.Fatal(err)
		}
		c.Close()
	}
}

// Real packs carry lore for flagged entities (T51).
func TestRealLore(t *testing.T) {
	c, err := Load(realPacks(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, tc := range []struct {
		ref  model.Ref
		want string
	}{
		{ref("Goblin", "MM"), "Goblins are small, black-hearted"},
		{ref("Goblin Warrior", "XMM"), ""},
		{model.Ref{Kind: model.KindSpecies, Name: "Elf", Source: "PHB"}, ""},
	} {
		id, ok := c.Resolve(tc.ref)
		if !ok {
			t.Fatalf("%v not found", tc.ref)
		}
		var l bodypkg.Lore
		has, err := c.Lore(id, &l)
		if err != nil || !has || !c.HasLore(id) {
			t.Errorf("%v: lore %v %v", tc.ref, has, err)
			continue
		}
		b, _ := json.Marshal(l.Entries)
		if !strings.Contains(string(b), tc.want) || len(b) < 100 {
			t.Errorf("%v: lore %.200s", tc.ref, b)
		}
	}
	// A generic variant's lore may be pictures only (5etools keeps its
	// flags under "inherits").
	id, ok := c.Resolve(model.Ref{Kind: model.KindMagicVariant, Name: "Flame Tongue", Source: "XDMG"})
	var l bodypkg.Lore
	if has, _ := c.Lore(id, &l); !ok || !has || l.Images == 0 {
		t.Errorf("Flame Tongue|XDMG lore: %v %+v", has, l)
	}
	// Rules entries have none.
	id, ok = c.Resolve(model.Ref{Kind: model.KindVariantRule, Name: "Diagonals", Source: "DMG"})
	if !ok || c.HasLore(id) {
		t.Errorf("Diagonals: found %v, has lore %v", ok, c.HasLore(id))
	}
}
