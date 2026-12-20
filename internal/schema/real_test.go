package schema

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"tntui/internal/pack"
	"tntui/internal/testutil"
)

// realPacks returns the built book packs; tests skip without them.
func realPacks(tb testing.TB) []string {
	tb.Helper()
	ps, _ := filepath.Glob(filepath.Join(testutil.RepoRoot(tb), "packs", "*.pack"))
	if len(ps) == 0 {
		tb.Skip("no packs; run make packs")
	}
	return ps
}

// eachBody decodes every body in the packs into its kind's type.
func eachBody(tb testing.TB, fn func(row pack.IndexRow, b any)) {
	for _, p := range realPacks(tb) {
		r, err := pack.Open(p)
		if err != nil {
			tb.Fatal(err)
		}
		rows, _ := r.Index()
		for _, row := range rows {
			raw, err := r.BodyRaw(row)
			if err != nil {
				tb.Fatal(err)
			}
			b := NewBody(row.Kind)
			if err := json.Unmarshal(raw, b); err != nil {
				tb.Fatalf("%v: %v", row.Ref(), err)
			}
			fn(row, b)
		}
		r.Close()
	}
}

// knownExceptions are problems official data has, by pattern, with how
// many there are. There are none since T75 accepted the halved hit points
// and {{placeholders}} in dice.
var knownExceptions = []struct {
	re   *regexp.Regexp
	n    int
	note string
}{}

// T62 acceptance: every official body validates, apart from the known
// exceptions.
func TestRealValidate(t *testing.T) {
	counts := map[string]int{}
	examples := map[string]string{}
	known := make([]int, len(knownExceptions))
	n := 0
	num := regexp.MustCompile(`\[\d+\]`)
	eachBody(t, func(row pack.IndexRow, b any) {
		n++
	problems:
		for _, p := range Validate(row.Kind, b, Options{}) {
			for i, e := range knownExceptions {
				if e.re.MatchString(p.String()) {
					known[i]++
					continue problems
				}
			}
			key := row.Kind.String() + " " + num.ReplaceAllString(p.Path, "[]") + ": " + p.Msg
			if len(key) > 140 {
				key = key[:140]
			}
			counts[key]++
			if examples[key] == "" {
				examples[key] = row.Ref().String()
			}
		}
	})
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return counts[keys[i]] > counts[keys[j]] })
	for _, k := range keys {
		t.Errorf("%5d× %s (e.g. %s)", counts[k], k, examples[k])
	}
	for i, e := range knownExceptions {
		if known[i] != e.n {
			t.Errorf("%d× %s, want %d (%s)", known[i], e.re, e.n, e.note)
		}
	}
	t.Logf("%d bodies", n)
}
