package schema

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tntui/internal/testutil"
)

// The spec's generated sections match the code (T61). Run with -update to
// rewrite them.
func TestSpecCurrent(t *testing.T) {
	path := filepath.Join(testutil.RepoRoot(t), "docs", "content-schema.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	for name, body := range SpecSections() {
		re := regexp.MustCompile(`(?s)<!-- generated:` + name + ` -->\n.*?<!-- end generated:` + name + ` -->`)
		if !re.MatchString(doc) {
			t.Errorf("the spec has no generated:%s section", name)
			continue
		}
		doc = re.ReplaceAllLiteralString(doc, "<!-- generated:"+name+" -->\n"+strings.TrimSuffix(body, "\n")+"\n<!-- end generated:"+name+" -->")
	}
	if doc == string(raw) {
		return
	}
	if *update {
		if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Error("docs/content-schema.md is out of date: run go test ./internal/schema -update")
}
