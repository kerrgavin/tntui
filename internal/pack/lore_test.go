package pack

import (
	"bytes"
	"fmt"
	"testing"
)

// Lore round-trips for every third entity across several blocks; the rest,
// and a pack without lore, have none (T51).
func TestLoreRoundTrip(t *testing.T) {
	const n = 200
	var w Writer
	if err := w.SetManifest(testManifest()); err != nil {
		t.Fatal(err)
	}
	type lore struct{ Text string }
	for i := 0; i < n; i++ {
		var l any
		if i%3 == 0 {
			l = lore{fmt.Sprintf("lore of %d", i)}
		}
		if err := w.AddEntityWithLore(testRow(i), testBodyFor(i), l); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := w.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	r := openBytes(t, buf.Bytes())
	rows, err := r.Index()
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		var got lore
		ok, err := r.Lore(row, &got)
		if err != nil {
			t.Fatal(err)
		}
		if want := i%3 == 0; ok != want || r.HasLore(row) != want {
			t.Fatalf("row %d: has lore %v", i, ok)
		}
		if ok && got.Text != fmt.Sprintf("lore of %d", i) {
			t.Errorf("row %d: lore %q", i, got.Text)
		}
		// Bodies are unaffected.
		var b testBody
		if err := r.Body(row, &b); err != nil || b.Name != testBodyFor(i).Name {
			t.Errorf("row %d body: %v %+v", i, err, b)
		}
	}

	plain := openBytes(t, buildEntityPack(t, 10))
	rows, _ = plain.Index()
	if raw, err := plain.LoreRaw(rows[0]); raw != nil || err != nil || plain.HasLore(rows[0]) {
		t.Errorf("pack without lore: %q %v", raw, err)
	}
}
