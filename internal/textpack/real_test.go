package textpack

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/store"
	"tntui/internal/testutil"
)

// T75 acceptance: every official pack exported and imported into a new
// pack gives back the same rows, bodies and lore.
func TestRealRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	paths, _ := filepath.Glob(filepath.Join(testutil.PacksDir(t), "*.pack"))
	if len(paths) == 0 {
		t.Skip("no built packs; run make packs")
	}
	dir := t.TempDir()
	start := time.Now()
	var size, n int
	for _, from := range paths {
		p, err := store.Open(from)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := Export(&buf, p.Manifest, p.Entities(), ExportOptions{}); err != nil {
			t.Fatalf("%s: %v", filepath.Base(from), err)
		}
		size += buf.Len()
		f, ps := Read(filepath.Base(from)+".yaml", buf.Bytes())
		if len(ps) > 0 {
			t.Fatalf("%s: %d problems, first %v", filepath.Base(from), len(ps), ps[0])
		}
		m := *f.Manifest
		m.Locked = nil
		m.SetLocked(false)
		to := filepath.Join(dir, filepath.Base(from))
		q, err := store.Create(to, m)
		if err != nil {
			t.Fatal(err)
		}
		got, ps := Apply(q, f, Options{})
		if len(ps) > 0 {
			for _, p := range ps {
				t.Errorf("%v", p)
			}
			continue
		}
		n += got
		compare(t, from, to)
	}
	t.Logf("%d packs, %d entities, %d MB of YAML, in %v", len(paths), n, size>>20, time.Since(start))
}

// current is two bodies as this version writes them, if a's pack is from
// before it: such bodies are migrated when they're read.
func current(t *testing.T, r *pack.Reader, row pack.IndexRow, a, b []byte) ([]byte, []byte) {
	t.Helper()
	m, err := r.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	from := schema.Of(m)
	if from == schema.Version {
		return a, b
	}
	if a, err = schema.Migrate(from, row.Kind, a); err != nil {
		t.Fatal(err)
	}
	out := [][]byte{a, b}
	for i, raw := range out {
		body := schema.NewBody(row.Kind)
		if err := json.Unmarshal(raw, body); err != nil {
			t.Fatal(err)
		}
		if out[i], err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	return out[0], out[1]
}

// compare checks two packs hold the same entities.
func compare(t *testing.T, a, b string) {
	t.Helper()
	ra, err := pack.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	defer ra.Close()
	rb, err := pack.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	defer rb.Close()
	rowsA, _ := ra.Index()
	rowsB, _ := rb.Index()
	if len(rowsA) != len(rowsB) {
		t.Fatalf("%s: %d rows, then %d", filepath.Base(a), len(rowsA), len(rowsB))
	}
	bad := 0
	for i := range rowsA {
		x, y := rowsA[i], rowsB[i]
		if !reflect.DeepEqual(exported(x), exported(y)) {
			t.Errorf("%s row %d:\n%+v\n%+v", filepath.Base(a), i, exported(x), exported(y))
			bad++
		} else {
			bx, _ := ra.BodyRaw(x)
			by, _ := rb.BodyRaw(y)
			bx, by = current(t, ra, x, bx, by)
			if !bytes.Equal(bx, by) {
				t.Errorf("%s %v: body differs\n%s\n%s", filepath.Base(a), x.Ref(), bx, by)
				bad++
			}
			if ra.HasLore(x) != rb.HasLore(y) {
				t.Errorf("%s %v: lore lost or gained", filepath.Base(a), x.Ref())
				bad++
			} else if ra.HasLore(x) {
				lx, _ := ra.LoreRaw(x)
				ly, _ := rb.LoreRaw(y)
				if !bytes.Equal(lx, ly) {
					t.Errorf("%s %v: lore differs", filepath.Base(a), x.Ref())
					bad++
				}
			}
		}
		if bad > 5 {
			t.FailNow()
		}
	}
}

// exported is a row without its unexported body location.
func exported(r pack.IndexRow) pack.IndexRow {
	var out pack.IndexRow
	v, o := reflect.ValueOf(r), reflect.ValueOf(&out).Elem()
	for i := range v.NumField() {
		if v.Type().Field(i).IsExported() {
			o.Field(i).Set(v.Field(i))
		}
	}
	out.ID = 0
	return out
}
