package adapters

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/testutil"
)

// nodeWords renders entries and returns their words.
func nodeWords(ns entries.Nodes) []string {
	var b strings.Builder
	for _, l := range render.NewRenderer().Lines(ns, 1000) {
		for _, s := range l.Segs {
			b.WriteString(s.Text)
		}
		b.WriteByte(' ')
	}
	return wordsRe.FindAllString(b.String(), -1)
}

// TestRealClasses: every class and class feature converts with no
// problems; features land in their own source's pack; Action Surge in both
// editions; the 2014 and 2024 classes are grouped.
func TestRealClasses(t *testing.T) {
	data := testutil.DataDir(t)
	ad := &Classes{}
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{ad}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	counts := map[model.Kind]int{}
	bodies := map[string]any{}
	for _, e := range res.Store.All() {
		row, bd, err := ad.Convert(e)
		if err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
			continue
		}
		counts[e.Kind]++
		bodies[e.Ref().Key()] = bd
		if e.Kind == model.KindClassFeature && (len(row.Parents) != 1 || row.RefName != e.Name) {
			t.Errorf("%s: row %+v", e.Ref(), row)
		}
	}
	if counts[model.KindClass] < 40 || counts[model.KindClassFeature] < 650 {
		t.Errorf("counts %v", counts)
	}
	for _, tc := range []struct {
		ref  model.Ref
		want string
	}{
		{model.ClassFeatureRef("Action Surge", "Fighter", "PHB", 2, ""), "push yourself beyond your normal limits"},
		{model.ClassFeatureRef("Action Surge", "Fighter", "XPHB", 2, "XPHB"), "except the Magic action"},
		// refClassFeature entries are inlined: Ki contains Flurry of Blows.
		{model.ClassFeatureRef("Ki", "Monk", "PHB", 2, ""), "Flurry of Blows Immediately after you take the Attack action"},
		// TCE's optional feature for the 2014 Fighter is a TCE entity.
		{model.ClassFeatureRef("Martial Versatility", "Fighter", "PHB", 4, "TCE"), "Replace a fighting style you know"},
	} {
		f, _ := bodies[tc.ref.Key()].(*body.ClassFeature)
		if f == nil {
			t.Errorf("%v not built", tc.ref)
			continue
		}
		if got := strings.Join(nodeWords(f.Entries), " "); !strings.Contains(got, strings.Join(wordsRe.FindAllString(tc.want, -1), " ")) {
			t.Errorf("%v: %q lacks %q", tc.ref, got, tc.want)
		}
	}
	for _, name := range []string{"Fighter", "Wizard", "Warlock"} {
		e, ok := res.Store.Get(model.Ref{Kind: model.KindClass, Name: name, Source: "PHB"})
		if !ok || len(e.SameAs) == 0 || e.SameAs[0].Source != "XPHB" {
			t.Errorf("%s|PHB is not grouped with XPHB", name)
		}
	}
	fighter, _ := bodies[model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "XPHB"}.Key()].(*body.Class)
	if fighter == nil || len(fighter.Features) < 20 || fighter.Features[0].Ref.Key() != model.ClassFeatureRef("Fighting Style", "Fighter", "XPHB", 1, "").Key() {
		t.Fatalf("Fighter|XPHB features: %+v", fighter)
	}
	sub := 0
	for _, f := range fighter.Features {
		if f.GainSubclass {
			sub++
		}
		if bodies[f.Ref.Key()] == nil {
			t.Errorf("Fighter|XPHB feature %v not built", f.Ref)
		}
	}
	if sub < 4 || len(fighter.Table) != 1 || len(fighter.Table[0].Rows) != 20 {
		t.Errorf("Fighter|XPHB: %d subclass levels, table %+v", sub, fighter.Table)
	}
}

// TestClassOracle compares every class's sidebar with 5etools' own
// (tools/oracle/classes.mjs), word for word, in both styles.
func TestClassOracle(t *testing.T) {
	if testing.Short() {
		t.Skip("oracle comparison is slow")
	}
	data := testutil.DataDir(t)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	// Through the builder, so _copy classes (WoW) are resolved as 5etools'
	// loader resolves them.
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{&Classes{}}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	byRef := map[string]map[string]any{}
	for _, e := range res.Store.All() {
		if e.Kind == model.KindClass {
			byRef[e.Name+"|"+e.Source] = e.Data
		}
	}
	for _, style := range []string{"classic", "one"} {
		t.Run(style, func(t *testing.T) {
			cmd := exec.Command("node", "../tools/oracle/classes.mjs", style)
			cmd.Dir = filepath.Join(data, "..")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("oracle: %v", err)
			}
			compared := 0
			sc := bufio.NewScanner(bytes.NewReader(out))
			sc.Buffer(nil, 1<<20)
			for sc.Scan() {
				var want struct {
					Name, Source, Error string
					Sections            []struct{ Title, Text string }
				}
				if err := json.Unmarshal(sc.Bytes(), &want); err != nil {
					t.Fatal(err)
				}
				ref := want.Name + "|" + want.Source
				if want.Error != "" {
					t.Errorf("oracle failed on %s: %s", ref, want.Error)
					continue
				}
				d := byRef[ref]
				if d == nil {
					continue
				}
				side, err := classSidebar(d, style == "classic")
				if err != nil {
					t.Fatal(err)
				}
				got := map[string]string{}
				for _, n := range entries.FromValue(side) {
					blk, _ := n.(entries.Entries)
					got[blk.Name] = strings.Join(nodeWords(blk.Children), " ")
				}
				compared++
				sections := 0
				for _, s := range want.Sections {
					if s.Text == "" {
						continue // 5etools draws an empty "Core Traits" for sidekicks; we omit it
					}
					sections++
					w := strings.Join(wordsRe.FindAllString(s.Text, -1), " ")
					if got[s.Title] != w {
						t.Errorf("%s %s:\n got %s\nwant %s", ref, s.Title, got[s.Title], w)
					}
				}
				if len(got) != sections {
					t.Errorf("%s: sections %d, want %d", ref, len(got), sections)
				}
			}
			if compared < 25 {
				t.Errorf("only %d compared", compared)
			}
		})
	}
}

// TestRealSubclasses: every subclass and subclass feature converts; Battle
// Master, Psi Warrior and an XPHB subclass have the right source and
// parent; _copy re-attachments (Battle Master|PHB on Fighter|XPHB) resolve;
// 2014 and 2024 versions group.
func TestRealSubclasses(t *testing.T) {
	data := testutil.DataDir(t)
	ad := &Classes{}
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{ad}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	rows := map[string]pack.IndexRow{}
	bodies := map[string]any{}
	counts := map[model.Kind]int{}
	for _, e := range res.Store.All() {
		row, bd, err := ad.Convert(e)
		if err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
			continue
		}
		counts[e.Kind]++
		rows[e.Ref().Key()], bodies[e.Ref().Key()] = row, bd
	}
	if counts[model.KindSubclass] < 360 || counts[model.KindSubclassFeature] < 1500 {
		t.Errorf("counts %v", counts)
	}
	for _, tc := range []struct {
		ref    model.Ref
		parent model.Ref
	}{
		{model.SubclassRef("Battle Master", "Fighter", "PHB", "PHB"), model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "PHB"}},
		{model.SubclassRef("Battle Master", "Fighter", "XPHB", "XPHB"), model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "XPHB"}},
		{model.SubclassRef("Psi Warrior", "Fighter", "PHB", "TCE"), model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "PHB"}},
		// The 2014 Battle Master re-attached to the 2024 Fighter (a _copy).
		{model.SubclassRef("Battle Master", "Fighter", "XPHB", "PHB"), model.Ref{Kind: model.KindClass, Name: "Fighter", Source: "XPHB"}},
	} {
		row, ok := rows[tc.ref.Key()]
		if !ok {
			t.Errorf("%v not built", tc.ref)
			continue
		}
		if row.Name != "Battle Master" && row.Name != "Psi Warrior" || len(row.Parents) != 1 || row.Parents[0].Key() != tc.parent.Key() {
			t.Errorf("%v: name %q parents %v", tc.ref, row.Name, row.Parents)
		}
		sc := bodies[tc.ref.Key()].(*body.Subclass)
		if len(sc.Features) == 0 {
			t.Errorf("%v has no features", tc.ref)
		}
		for _, f := range sc.Features {
			fr, ok := rows[f.Ref.Key()]
			if !ok {
				t.Errorf("%v: feature %v not built", tc.ref, f.Ref)
				continue
			}
			if p := fr.Parents[0]; p.Kind != model.KindSubclass {
				t.Errorf("%v: parent %v", f.Ref, p)
			}
		}
	}
	e, ok := res.Store.Get(model.SubclassRef("Battle Master", "Fighter", "PHB", "PHB"))
	if !ok || len(e.SameAs) == 0 {
		t.Errorf("Battle Master|PHB is not grouped: %+v", e)
	}
	// Subclass spells: the 2024 Life Domain's always-prepared spells.
	life := bodies[model.SubclassRef("Life", "Cleric", "XPHB", "XPHB").Key()].(*body.Subclass)
	if len(life.AdditionalSpells) == 0 || life.AdditionalSpells[0].Kind != "prepared" || life.AdditionalSpells[0].Level != "3" {
		t.Errorf("Life Domain spells: %+v", life.AdditionalSpells)
	}
}
