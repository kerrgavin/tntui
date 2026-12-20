package schema

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/shape.golden and the spec's generated sections")

const goldenPath = "testdata/shape.golden"

// TestShapeGolden pins the content schema (T61): every body, lore, the
// entries nodes and the manifest, as JSON fields and types. A change here
// is a schema change.
func TestShapeGolden(t *testing.T) {
	got := Golden()
	if *update {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/schema -update)", err)
	}
	if got == string(want) {
		return
	}
	if np := NewParts(string(want), got); len(np) > 0 {
		t.Errorf("the content schema gained %s. Older tntui builds can't read packs that use it: bump "+
			"schema.Version (no migration needed), document it in docs/content-schema.md, then run "+
			"go test ./internal/schema -update.", strings.Join(np, ", "))
		return
	}
	if br := Breaking(string(want), got); len(br) > 0 {
		t.Errorf("the content schema changed in a way older packs don't follow:\n  %s\n"+
			"Bump schema.Version, add a migration (migrate.go), update docs/content-schema.md, "+
			"then run go test ./internal/schema -update.", strings.Join(br, "\n  "))
		return
	}
	t.Errorf("the content schema gained fields (compatible with older packs). Document them in " +
		"docs/content-schema.md, then run go test ./internal/schema -update.")
}

func TestNewParts(t *testing.T) {
	old := "## body.X [monster]\nname string\n## node \"list\" (entries.List)\nitems entries\n"
	if np := NewParts(old, old+"## node \"video\" (entries.Video)\nhref string\n"); len(np) != 1 || np[0] != `node "video" (entries.Video)` {
		t.Errorf("NewParts = %q", np)
	}
	if np := NewParts(old, strings.Replace(old, "[monster]", "[monster spell]", 1)); len(np) != 1 || np[0] != "kind spell" {
		t.Errorf("a new kind: %q", np)
	}
}

func TestBreaking(t *testing.T) {
	old := "## body.X [monster]\nname string\npage int omitempty\nac []object\n## body.Y\nname string\n"
	for _, tc := range []struct {
		new  string
		want []string
	}{
		{old, nil},
		{old + "extra string omitempty\n", nil}, // added
		{strings.Replace(old, "page int omitempty", "page int", 1), nil},
		{strings.Replace(old, "page int", "page string", 1), []string{"body.X: page int"}},
		{strings.Replace(old, "## body.Y\nname string\n", "## body.Y\n", 1), []string{"body.Y: name string"}},
	} {
		got := Breaking(old, tc.new)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("Breaking(…, %q) = %q, want %q", tc.new, got, tc.want)
		}
	}
}

// Every kind a pack can hold has a body type, and every body type decodes.
func TestBodyTypes(t *testing.T) {
	for _, k := range Kinds() {
		if NewBody(k) == nil {
			t.Errorf("%s: no body", k)
		}
	}
	if len(Kinds()) < 24 {
		t.Errorf("only %d kinds have bodies", len(Kinds()))
	}
}
