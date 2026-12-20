package markup

import (
	"sort"
	"strings"
	"testing"

	"tntui/internal/testutil"
)

// TestSurveyMVPData checks that every tag used in the MVP data is
// classified, and that every followable link parses to a named ref. Run with
// -v to see per-tag counts.
func TestSurveyMVPData(t *testing.T) {
	counts := map[string]int{}
	var visitString func(s string)
	visitString = func(s string) {
		for _, seg := range Parse(s) {
			tag, ok := seg.(Tag)
			if !ok {
				continue
			}
			counts[tag.Name]++
			if l, ok := tag.Link(); ok && l.Followable() && l.Ref.Name == "" {
				t.Errorf("link with empty name: {@%s %s}", tag.Name, tag.Text)
			}
			visitString(tag.Text) // nested tags
		}
	}
	var visit func(v any)
	visit = func(v any) {
		switch v := v.(type) {
		case string:
			if strings.Contains(v, "{@") {
				visitString(v)
			}
		case map[string]any:
			for _, c := range v {
				visit(c)
			}
		case []any:
			for _, c := range v {
				visit(c)
			}
		}
	}
	for _, f := range testutil.MVPFiles(t) {
		visit(testutil.ReadJSON(t, f))
	}

	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return counts[names[i]] > counts[names[j]] })
	for _, n := range names {
		t.Logf("%-22s %-9s %7d", n, Classify(n), counts[n])
		if Classify(n) == ClassUnknown {
			t.Errorf("unclassified tag {@%s}: %d uses", n, counts[n])
		}
	}
}
