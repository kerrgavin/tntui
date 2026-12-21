package adapters

import (
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/testutil"
)

// T54 acceptance: the SRD packs build from the real data with 0 problems,
// their monster and spell counts match the flags, renamed entries keep the
// book's name for links, and the manifests carry the licence and the books
// they cover.
func TestSRDBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("full SRD build")
	}
	eds, _ := builder.ParseSRD("both")
	out := t.TempDir()
	b := &builder.Builder{DataDir: testutil.DataDir(t), Adapters: All(), BuilderVersion: "test", SRD: eds}
	res, err := b.Build(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	if res.Text.Resolved != res.Text.Links {
		t.Errorf("%d of %d links resolve", res.Text.Resolved, res.Text.Links)
	}
	want := map[string]map[model.Kind]int{
		"SRD51": {model.KindMonster: 323, model.KindSpell: 319, model.KindCondition: 15, model.KindClass: 12},
		"SRD52": {model.KindMonster: 336, model.KindSpell: 339, model.KindCondition: 15, model.KindClass: 12},
	}
	if len(res.Packs) != 2 {
		t.Fatalf("%d packs", len(res.Packs))
	}
	for _, p := range res.Packs {
		for k, n := range want[p.ID] {
			if p.Entities[k] != n {
				t.Errorf("%s: %d %s, want %d", p.ID, p.Entities[k], k, n)
			}
		}
		r, err := pack.Open(filepath.Join(out, p.ID+".pack"))
		if err != nil {
			t.Fatal(err)
		}
		m, _ := r.Manifest()
		rows, _ := r.Index()
		r.Close()
		if !strings.Contains(m.License, "Creative Commons Attribution 4.0") || len(m.SRDOf) == 0 {
			t.Errorf("%s manifest: license %q, srdOf %v", p.ID, m.License, m.SRDOf)
		}
		for _, row := range rows {
			if row.Kind == model.KindSpell && row.Name == "Arcane Hand" {
				if ref := row.Ref(); ref.Name != "Bigby's Hand" || row.Page != 0 || len(row.SameAs) == 0 {
					t.Errorf("%s Arcane Hand: ref %v, page %d, sameAs %v", p.ID, ref, row.Page, row.SameAs)
				}
			}
		}
	}
	if res.SRD == nil || res.SRD.Renamed < 60 || res.SRD.DroppedLinks == 0 {
		t.Errorf("summary %+v", res.SRD)
	}
}
