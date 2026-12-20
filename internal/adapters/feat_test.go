package adapters

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

func TestPrereqParts(t *testing.T) {
	pre := func(s string) []any {
		var v []any
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber() // as the builder decodes
		if err := dec.Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		json        string
		classic     bool
		full, short string
	}{
		{`[{"level":4,"ability":[{"str":13}]}]`, false, "Prerequisites: Level 4+, Strength 13+", "Lvl 4, Str 13+"},
		{`[{"ability":[{"str":13}]}]`, true, "Prerequisite: Strength 13 or higher", "Str 13+"},
		{`[{"ability":[{"int":13},{"wis":13}]}]`, true, "Prerequisite: Intelligence or Wisdom 13 or higher", "Int/Wis 13+"},
		{`[{"race":[{"name":"elf"}]},{"race":[{"name":"half-elf"}]}]`, true, "Prerequisites: Elf or Half-Elf", "Elf/Half-Elf"},
		{`[{"level":4,"feat":["fighting initiate|xphb"]}]`, false, "Prerequisites: Level 4+, {@feat Fighting Initiate|xphb}", "Lvl 4, Fighting Initiate"},
		{`[]`, false, "", ""},
	}
	for _, tc := range tests {
		full, err := prereqText(pre(tc.json), tc.classic)
		if err != nil {
			t.Fatal(err)
		}
		short, _ := prereqShort(pre(tc.json), tc.classic)
		if full != tc.full || short != tc.short {
			t.Errorf("%s: got %q / %q, want %q / %q", tc.json, full, short, tc.full, tc.short)
		}
	}
	if got := commonSuffixWords([]string{"Elf Species", "Dwarf Species"}); got != " Species" {
		t.Errorf("commonSuffixWords = %q", got)
	}
	if got := conjunct([]string{"a", "b", "c"}, ", ", " or "); got != "a, b, or c" {
		t.Errorf("conjunct = %q", got)
	}
}

// TestFeatOracle compares every feat's header, prerequisites, repeatable
// line and merged entries, and the prerequisites of optional features,
// backgrounds and bastion facilities, with what 5etools computes
// (tools/oracle/feats.mjs), in both styles.
func TestFeatOracle(t *testing.T) {
	if testing.Short() {
		t.Skip("oracle comparison is slow")
	}
	data := testutil.DataDir(t)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	files := []string{"feats.json", "optionalfeatures.json", "backgrounds.json", "bastions.json"}
	roots, err := builder.ReadJSONFiles(data, files)
	if err != nil {
		t.Fatal(err)
	}
	byRef := map[string]map[string]any{}
	for i, prop := range []string{"feat", "optionalfeature", "background", "facility"} {
		for _, e := range builder.Extract(roots[i], prop, model.KindFeat, files[i]) {
			byRef[prop+"|"+e.Name+"|"+e.Source] = e.Data
		}
	}
	for _, style := range []string{"classic", "one"} {
		t.Run(style, func(t *testing.T) {
			classic := style == "classic"
			cmd := exec.Command("node", "../tools/oracle/feats.mjs", style)
			cmd.Dir = filepath.Join(data, "..")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("oracle: %v", err)
			}
			compared, mismatched := 0, 0
			sc := bufio.NewScanner(bytes.NewReader(out))
			sc.Buffer(nil, 1<<22)
			for sc.Scan() {
				var want struct {
					Kind, Name, Source, Error              string
					Prereq, PrereqList, Header, Repeatable string
					Cost, Type                             string
					Entries                                json.RawMessage
				}
				if err := json.Unmarshal(sc.Bytes(), &want); err != nil {
					t.Fatal(err)
				}
				ref := want.Kind + "|" + want.Name + "|" + want.Source
				if want.Error != "" {
					t.Errorf("oracle failed on %s: %s", ref, want.Error)
					continue
				}
				d := byRef[ref]
				if d == nil {
					continue // a _versions variant
				}
				compared++
				pres := list(d["prerequisite"])
				full, err := prereqText(pres, classic)
				if err != nil {
					t.Errorf("%s: %v", ref, err)
					continue
				}
				short, _ := prereqShort(pres, classic)
				if want.PrereqList == "\u2014" {
					want.PrereqList = ""
				}
				diff := func(what, got, w string) {
					if got != w {
						mismatched++
						if mismatched <= 30 {
							t.Errorf("%s %s:\n got %q\nwant %q", ref, what, got, w)
						}
					}
				}
				diff("prereq", full, want.Prereq)
				diff("prereq list", short, want.PrereqList)
				if want.Kind == "optionalfeature" {
					diff("cost", optCost(d), want.Cost)
					diff("type", optTypeText(d), want.Type)
					continue
				}
				if want.Kind != "feat" {
					continue
				}
				ft, err := convertFeat(d, classic)
				if err != nil {
					t.Fatal(err)
				}
				diff("header", ft.Header, want.Header)
				diff("repeatable", ft.Repeatable, want.Repeatable)
				var w any
				json.Unmarshal(want.Entries, &w)
				diff("entries", string(must(json.Marshal(featFullEntries(d)))), string(must(json.Marshal(w))))
			}
			t.Logf("%s: %d compared, %d mismatches", style, compared, mismatched)
			if compared < 450 {
				t.Errorf("only %d compared", compared)
			}
		})
	}
}

// TestRealFeats: every feat converts with no build problems, and 2014/2024
// pairs are grouped as versions.
func TestRealFeats(t *testing.T) {
	data := testutil.DataDir(t)
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{Feats{}}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	n := 0
	for _, e := range res.Store.All() {
		if _, _, err := (Feats{}).Convert(e); err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
		}
		n++
	}
	if n < 320 {
		t.Errorf("%d feats, want at least 320", n)
	}
	for _, name := range []string{"Alert", "Great Weapon Master", "Lucky"} {
		e, ok := res.Store.Get(model.Ref{Kind: model.KindFeat, Name: name, Source: "PHB"})
		if !ok || len(e.SameAs) == 0 || e.SameAs[0].Source != "XPHB" {
			t.Errorf("%s|PHB is not grouped with XPHB: %+v", name, e)
		}
	}
}
