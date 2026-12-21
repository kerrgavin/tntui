package pack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

// testBody stands in for a real kind's body type.
type testBody struct {
	Name    string        `json:"name"`
	HP      int           `json:"hp"`
	Entries entries.Nodes `json:"entries"`
}

func testRow(i int) IndexRow {
	return IndexRow{
		Kind:    model.KindMonster,
		Name:    fmt.Sprintf("Goblin %d", i),
		Source:  "MM",
		Aliases: []string{fmt.Sprintf("gob%d", i)},
		Page:    166,
		Edition: model.EditionClassic,
		SameAs:  []model.Ref{{Kind: model.KindMonster, Name: "Goblin Warrior", Source: "XMM"}},
		Facets: []Facet{
			{Key: "type", Values: []string{"humanoid"}},
			{Key: "cr", Values: []string{"1/4"}},
			{Key: "env", Values: []string{"forest", "hill"}},
		},
	}
}

func testBodyFor(i int) testBody {
	return testBody{
		Name: fmt.Sprintf("Goblin %d", i),
		HP:   i,
		Entries: entries.Nodes{
			entries.Text("The goblin can take the {@action Disengage} action."),
			entries.Entries{Name: "Nimble Escape", Children: entries.Nodes{entries.Text("x")}},
		},
	}
}

func buildEntityPack(t testing.TB, n int) []byte {
	t.Helper()
	var w Writer
	if err := w.SetManifest(testManifest()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if err := w.AddEntity(testRow(i), testBodyFor(i)); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := w.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func openBytes(t testing.TB, data []byte) *Reader {
	t.Helper()
	r, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestEntityRoundTrip(t *testing.T) {
	const n = 100 // spans several blocks
	r := openBytes(t, buildEntityPack(t, n))
	rows, err := r.Index()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != n {
		t.Fatalf("got %d rows, want %d", len(rows), n)
	}
	for i, row := range rows {
		want := testRow(i)
		want.ID = uint32(i)
		want.Facets = []Facet{want.Facets[1], want.Facets[2], want.Facets[0]} // sorted by key
		got := row
		got.body = bodyLoc{}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("row %d mismatch\n got %#v\nwant %#v", i, got, want)
		}
		var body testBody
		if err := r.Body(row, &body); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(body, testBodyFor(i)) {
			t.Fatalf("body %d mismatch: %#v", i, body)
		}
	}
	if got := rows[0].Facet("env"); !reflect.DeepEqual(got, []string{"forest", "hill"}) {
		t.Errorf(`Facet("env") = %v`, got)
	}
	if rows[0].Facet("missing") != nil {
		t.Error("missing facet should be nil")
	}
	if ref := rows[3].Ref(); ref != (model.Ref{Kind: model.KindMonster, Name: "Goblin 3", Source: "MM"}) {
		t.Errorf("Ref() = %#v", ref)
	}
}

func TestRefName(t *testing.T) {
	ref := model.ClassFeatureRef("Action Surge", "Fighter", "XPHB", 2, "XPHB")
	row := IndexRow{Kind: ref.Kind, Name: "Action Surge", RefName: ref.Name, Source: ref.Source}
	if row.Ref() != ref {
		t.Errorf("Ref() = %#v, want %#v", row.Ref(), ref)
	}
}

func TestManifestOnlyPackHasNoIndex(t *testing.T) {
	r := openBytes(t, buildPack(t))
	rows, err := r.Index()
	if err != nil || rows != nil {
		t.Errorf("Index() = %v, %v; want nil, nil", rows, err)
	}
}

func TestDeterministicEntities(t *testing.T) {
	if !bytes.Equal(buildEntityPack(t, 70), buildEntityPack(t, 70)) {
		t.Error("identical input produced different packs")
	}
}

func TestCorruptBlockIsDetected(t *testing.T) {
	data := buildEntityPack(t, 10)
	data[len(data)-3] ^= 0xff // inside the last (only) body block
	r := openBytes(t, data)
	rows, err := r.Index()
	if err != nil {
		t.Fatal(err)
	}
	var body testBody
	if err := r.Body(rows[0], &body); !errors.Is(err, ErrCorrupt) {
		t.Errorf("Body() error = %v, want ErrCorrupt", err)
	}
}

func TestDecodeIndexRejectsGarbage(t *testing.T) {
	for _, in := range [][]byte{{5}, {1, 1, 200}, {0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}} {
		if _, err := decodeIndex(in); !errors.Is(err, ErrCorrupt) {
			t.Errorf("decodeIndex(%v) error = %v, want ErrCorrupt", in, err)
		}
	}
}

func BenchmarkIndexLoad1000(b *testing.B) {
	data := buildEntityPack(b, 1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, _ := NewReader(bytes.NewReader(data), int64(len(data)))
		if _, err := r.Index(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBodyCold(b *testing.B) {
	data := buildEntityPack(b, 1000)
	r := openBytes(b, data)
	rows, _ := r.Index()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := openBytes(b, data) // fresh reader: empty block cache
		var body testBody
		if err := r.Body(rows[i%len(rows)], &body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBodyWarm(b *testing.B) {
	r := openBytes(b, buildEntityPack(b, 1000))
	rows, _ := r.Index()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var body testBody
		if err := r.Body(rows[0], &body); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBodyLargestRealTree measures decoding the largest entries tree in
// the class data, a worst case for a single body.
func BenchmarkBodyLargestRealTree(b *testing.B) {
	var largest entries.Nodes
	var largestLen int
	for _, f := range testutil.MVPFiles(b) {
		var visit func(v any)
		visit = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				if e, ok := v["entries"]; ok {
					nodes := entries.FromValue(e)
					if raw, _ := json.Marshal(nodes); len(raw) > largestLen {
						largest, largestLen = nodes, len(raw)
					}
				}
				for k, c := range v {
					if k != "_copy" && k != "_versions" {
						visit(c)
					}
				}
			case []any:
				for _, c := range v {
					visit(c)
				}
			}
		}
		visit(testutil.ReadJSON(b, f))
	}
	var w Writer
	_ = w.SetManifest(testManifest())
	_ = w.AddEntity(testRow(0), testBody{Entries: largest})
	var buf bytes.Buffer
	_, _ = w.WriteTo(&buf)
	r := openBytes(b, buf.Bytes())
	rows, _ := r.Index()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := openBytes(b, buf.Bytes())
		var body testBody
		if err := r.Body(rows[0], &body); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(largestLen), "json-bytes")
}

// TestOpenPrefetch reads a pack larger than the prefetch buffer through
// Open, so the index comes from the prefetched prefix and later body blocks
// from the file.
func TestOpenPrefetch(t *testing.T) {
	defer func(n int64) { prefetchSize = n }(prefetchSize)
	prefetchSize = 4 << 10
	data := buildEntityPack(t, 3000)
	if int64(len(data)) <= 2*prefetchSize {
		t.Fatalf("pack is %d bytes; want well over %d", len(data), prefetchSize)
	}
	path := filepath.Join(t.TempDir(), "big.pack")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	rows, err := r.Index()
	if err != nil || len(rows) != 3000 {
		t.Fatalf("index: %d rows, %v", len(rows), err)
	}
	for _, i := range []int{0, 1500, 2999} {
		var b testBody
		if err := r.Body(rows[i], &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(b, testBodyFor(i)) {
			t.Errorf("body %d mismatch", i)
		}
	}
}

func TestPrefetchReader(t *testing.T) {
	src := bytes.NewReader([]byte("0123456789"))
	p := newPrefetchReader(src, 10)
	b := make([]byte, 4)
	if n, err := p.ReadAt(b, 6); n != 4 || err != nil || string(b) != "6789" {
		t.Errorf("ReadAt(6) = %d %v %q", n, err, b)
	}
	if n, err := p.ReadAt(b, 8); n != 2 || err != io.EOF {
		t.Errorf("ReadAt past end = %d %v, want 2 EOF", n, err)
	}
}
