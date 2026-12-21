package builder

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"tntui/internal/model"
	"tntui/internal/testutil"
)

// TestOracle resolves every _copy of each kind and compares the result
// with 5etools' own resolution (tools/oracle/dump.mjs). Every copy must
// resolve without problems and match exactly. Requires node and the data;
// skipped in -short mode.
func TestOracle(t *testing.T) {
	if testing.Short() {
		t.Skip("oracle comparison is slow")
	}
	data := testutil.DataDir(t)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	glob := func(pattern string) []string {
		files, _ := filepath.Glob(filepath.Join(data, pattern))
		return files
	}
	one := func(name string) []string { return []string{filepath.Join(data, name)} }
	tests := []struct {
		prop     string
		kind     model.Kind
		files    []string
		required []string // ref keys that must be compared (and so match)
	}{
		{"monster", model.KindMonster, glob("bestiary/bestiary-*.json"), []string{
			"monster:archduke zariel of avernus|bgdia", // replaceArr on a cross-book copy
			"monster:shatterskull giant|psz",           // chain: Boulderfoot Giant → Stone Giant
			"monster:ogruhl|cm",                        // replaceTxt, chained
			"monster:arrigal|cos",                      // chained onto a templated base
		}},
		{"legendaryGroup", model.KindLegendaryGroup, one("bestiary/legendarygroups.json"), nil},
		{"item", model.KindItem, one("items.json"), nil},
		{"magicvariant", model.KindMagicVariant, one("magicvariants.json"), nil},
		{"class", model.KindClass, glob("class/class-*.json"), nil},
		{"subclass", model.KindSubclass, glob("class/class-*.json"), nil},
		{"subclassFeature", model.KindSubclassFeature, glob("class/class-*.json"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.prop, func(t *testing.T) {
			compared := oracleCompare(t, tt.prop, tt.kind, tt.files, false)
			for _, k := range tt.required {
				if !compared[k] {
					t.Errorf("%s was not compared", k)
				}
			}
		})
	}
}

// TestOracleVersions compares every inline _versions variant with the
// variants 5etools' list pages produce.
func TestOracleVersions(t *testing.T) {
	if testing.Short() {
		t.Skip("oracle comparison is slow")
	}
	data := testutil.DataDir(t)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	monsters, _ := filepath.Glob(filepath.Join(data, "bestiary", "bestiary-*.json"))
	tests := []struct {
		prop  string
		kind  model.Kind
		files []string
		want  int
	}{
		{"monster", model.KindMonster, monsters, 368},
		{"legendaryGroup", model.KindLegendaryGroup, []string{filepath.Join(data, "bestiary", "legendarygroups.json")}, 21},
		{"feat", model.KindFeat, []string{filepath.Join(data, "feats.json")}, 9},
	}
	for _, tt := range tests {
		t.Run(tt.prop, func(t *testing.T) {
			if got := len(oracleCompare(t, tt.prop, tt.kind, tt.files, true)); got != tt.want {
				t.Errorf("compared %d variants, want %d", got, tt.want)
			}
		})
	}
}

// oracleCompare loads, resolves and compares one kind: either every copy,
// or (versions) every inline _versions variant. It returns the keys it
// compared.
func oracleCompare(t *testing.T, prop string, kind model.Kind, files []string, versions bool) map[string]bool {
	t.Helper()
	sort.Strings(files)
	srcDir := filepath.Dir(testutil.DataDir(t))

	// Ours.
	store := &Store{byKey: map[string]*RawEntity{}}
	for _, f := range files {
		root, err := ReadJSON(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range Extract(root, prop, kind, f) {
			store.add(&e)
		}
	}
	templates, err := LoadTemplates(testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	problems := ResolveCopies(store, templates)
	problems = append(problems, ExpandVersions(store, templates)...)
	ours := map[string]bool{}
	for _, e := range store.All() {
		if (e.VersionOf != nil) == versions && (versions || e.CopiedFrom != nil) {
			ours[e.Ref().Key()] = true
		}
	}

	// Theirs.
	args := []string{filepath.Join("..", "tools", "oracle", "dump.mjs")}
	if versions {
		args = append(args, "--versions")
	}
	args = append(args, prop)
	for _, f := range files {
		rel, _ := filepath.Rel(srcDir, f)
		args = append(args, rel)
	}
	cmd := exec.Command("node", args...)
	cmd.Dir = srcDir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("oracle: %v", err)
	}
	var oracle []map[string]any
	if err := json.Unmarshal(out, &oracle); err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Errorf("problem: %s", p)
	}

	compared := map[string]bool{}
	mismatched := 0
	for _, theirs := range oracle {
		ref, err := RefOf(kind, theirs)
		if err != nil {
			t.Errorf("oracle entity without a ref: %v", err)
			continue
		}
		e, ok := store.Get(ref)
		if !ok {
			t.Errorf("%s: resolved by 5etools but not loaded by us", ref.Key())
			continue
		}
		if _, raw := e.Data["_copy"]; raw {
			t.Errorf("%s: unresolved", ref.Key())
			continue
		}
		compared[ref.Key()] = true
		delete(ours, ref.Key())
		got := normal(t, e.Data).(map[string]any)
		theirs = normal(t, theirs).(map[string]any)
		if !reflect.DeepEqual(got, theirs) {
			mismatched++
			if mismatched <= 10 {
				t.Errorf("%s differs in: %v", ref.Key(), diffKeys(got, theirs))
				if os.Getenv("ORACLE_DEBUG") != "" && mismatched == 1 {
					for _, k := range diffKeys(got, theirs) {
						t.Logf("  %s\n    ours:   %s\n    theirs: %s", k, mustJSON(got[k]), mustJSON(theirs[k]))
					}
				}
			}
		}
	}
	for k := range ours {
		t.Errorf("%s: produced by us but not by 5etools", k)
	}
	t.Logf("%d entities from 5etools: %d compared, %d mismatched", len(oracle), len(compared), mismatched)
	return compared
}

// diffKeys lists the top-level keys whose values differ.
func diffKeys(a, b map[string]any) []string {
	var out []string
	seen := map[string]bool{}
	for k := range a {
		seen[k] = true
	}
	for k := range b {
		seen[k] = true
	}
	for k := range seen {
		if !reflect.DeepEqual(a[k], b[k]) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
