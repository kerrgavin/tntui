package store

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tntui/internal/pack"
	"tntui/internal/schema"
	"tntui/internal/testutil"
)

// T66 acceptance: every official pack, copied and unlocked, opens and
// saves with no changes to its entities: rows, bodies and lore.
func TestRealOpenSave(t *testing.T) {
	src := testutil.PacksDir(t)
	paths, _ := filepath.Glob(filepath.Join(src, "*.pack"))
	if len(paths) == 0 {
		t.Skip("no built packs; run make packs")
	}
	dir := t.TempDir()
	start := time.Now()
	n := 0
	for _, from := range paths {
		to := filepath.Join(dir, filepath.Base(from))
		copyTo(t, from, to)
		if err := pack.EditManifest(to, func(m *pack.Manifest) error { m.SetLocked(false); return nil }); err != nil {
			t.Fatal(err)
		}
		p, err := Open(to)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Save(Options{}); err != nil {
			t.Fatalf("%s: %v", to, err)
		}
		n += p.Len()
		compare(t, from, to)
	}
	t.Logf("%d packs, %d entities opened and saved in %v", len(paths), n, time.Since(start))
}

func copyTo(t *testing.T, from, to string) {
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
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
	for i := range rowsA {
		x, y := rowsA[i], rowsB[i]
		if !reflect.DeepEqual(exported(x), exported(y)) {
			t.Errorf("%s row %d:\n%+v\n%+v", filepath.Base(a), i, exported(x), exported(y))
			continue
		}
		bx, _ := ra.BodyRaw(x)
		by, _ := rb.BodyRaw(y)
		bx, by = current(t, ra, x, bx, by)
		if !bytes.Equal(bx, by) {
			t.Errorf("%s %v: body differs", filepath.Base(a), x.Ref())
		}
		if ra.HasLore(x) != rb.HasLore(y) {
			t.Errorf("%s %v: lore lost or gained", filepath.Base(a), x.Ref())
		} else if ra.HasLore(x) {
			lx, _ := ra.LoreRaw(x)
			ly, _ := rb.LoreRaw(y)
			if !bytes.Equal(lx, ly) {
				t.Errorf("%s %v: lore differs", filepath.Base(a), x.Ref())
			}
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
	return out
}
