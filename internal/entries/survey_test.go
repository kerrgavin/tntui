package entries

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tntui/internal/testutil"
)

// entryFields are the JSON keys whose values are entries trees.
var entryFields = map[string]bool{
	"entries": true, "entriesHigherLevel": true, "headerEntries": true, "footerEntries": true,
}

// TestSurveyMVPData decodes every entries tree in the MVP data and fails if
// any node decodes as Unknown. Run with -v to see per-type counts.
func TestSurveyMVPData(t *testing.T) {
	counts := map[string]int{}
	unknown := map[string]int{}
	for _, file := range testutil.MVPFiles(t) {
		var visit func(v any)
		visit = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				for k, child := range v {
					if k == "_copy" || k == "_versions" {
						continue // _mod payloads are not entries; resolved by the builder
					}
					if entryFields[k] {
						Walk(FromValue(child), func(n Node) bool {
							name := strings.TrimPrefix(reflect.TypeOf(n).String(), "entries.")
							counts[name]++
							if u, ok := n.(Unknown); ok {
								unknown[fmt.Sprintf("%s (%s)", u.Type, file)]++
							}
							return true
						})
						continue
					}
					visit(child)
				}
			case []any:
				for _, child := range v {
					visit(child)
				}
			}
		}
		visit(testutil.ReadJSON(t, file))
	}

	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return counts[names[i]] > counts[names[j]] })
	for _, n := range names {
		t.Logf("%-16s %7d", n, counts[n])
	}
	for u, c := range unknown {
		t.Errorf("unknown node type %s: %d occurrences", u, c)
	}
}
