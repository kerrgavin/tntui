package adapters

import (
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/testutil"
)

// Every DM screen part is found exactly once in the data (T53); tables
// come before the prose they were in.
func TestScreenLoad(t *testing.T) {
	es, err := builder.LoadAdapter(Screen{}, testutil.DataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != len(screenSections) {
		t.Fatalf("%d sections, want %d", len(es), len(screenSections))
	}
	for i := range es {
		_, b, err := Screen{}.Convert(&es[i])
		if err != nil {
			t.Fatal(err)
		}
		ref := b.(*body.Reference)
		if ref.Order != i+1 || len(ref.Parts) != len(screenSections[i].parts) {
			t.Errorf("%s: order %d, %d parts", ref.Name, ref.Order, len(ref.Parts))
		}
		if ref.Name == "Typical DCs" {
			p := ref.Parts[0]
			if _, ok := p.Entries[0].(entries.Table); !ok || p.Source != "XDMG" || p.Page != 29 {
				t.Errorf("Typical DCs: first node %T, %s p%d", p.Entries[0], p.Source, p.Page)
			}
		}
	}
}
