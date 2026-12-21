package pack

import (
	"bytes"
	"encoding/binary"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tntui/internal/model"
)

func testManifest() Manifest {
	return Manifest{
		ID:   "TftYP",
		Name: "Tales from the Yawning Portal",
		Sources: []model.SourceInfo{
			{ID: "TftYP-AtG", Name: "Against the Giants", Abbrev: "TftYP-AtG", Published: time.Date(2017, 4, 4, 0, 0, 0, 0, time.UTC),
				Group: "supplement", Kind: model.SourceAdventure, Edition: model.EditionClassic, ParentID: "TftYP"},
			{ID: "TftYP-ToH", Name: "Tomb of Horrors", Kind: model.SourceAdventure, Edition: model.EditionClassic, ParentID: "TftYP"},
		},
		BuilderVersion: "test",
		DataVersion:    "2.42.0",
		License:        "personal use",
	}
}

func buildPack(t *testing.T, extra ...func(*Writer)) []byte {
	t.Helper()
	var w Writer
	if err := w.SetManifest(testManifest()); err != nil {
		t.Fatal(err)
	}
	for _, f := range extra {
		f(&w)
	}
	var buf bytes.Buffer
	if _, err := w.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestManifestRoundTrip(t *testing.T) {
	data := buildPack(t)
	r, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if want := testManifest(); !reflect.DeepEqual(got, want) {
		t.Errorf("manifest mismatch\n got %#v\nwant %#v", got, want)
	}
}

func TestFileRoundTripAndSections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.pack")
	var w Writer
	if err := w.SetManifest(testManifest()); err != nil {
		t.Fatal(err)
	}
	w.AddSection(SectionIndex, CodecRaw, []byte("index"))
	w.AddSection(99, CodecZstd, []byte("future section")) // unknown ids are carried, not interpreted
	w.AddSection(SectionIndex, CodecRaw, []byte("index v2"))
	if err := w.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got, codec, err := r.Section(SectionIndex)
	if err != nil || string(got) != "index v2" || codec != CodecRaw {
		t.Errorf("Section(index) = %q, %v, %v", got, codec, err)
	}
	if !r.HasSection(99) || r.HasSection(SectionBodies) {
		t.Error("unexpected section presence")
	}
	if _, _, err := r.Section(SectionBodies); !errors.Is(err, ErrNoSection) {
		t.Errorf("missing section error = %v", err)
	}
}

func TestDeterministicOutput(t *testing.T) {
	a := buildPack(t, func(w *Writer) {
		w.AddSection(SectionBodies, CodecRaw, []byte("b"))
		w.AddSection(SectionIndex, CodecRaw, []byte("i"))
	})
	b := buildPack(t, func(w *Writer) {
		w.AddSection(SectionIndex, CodecRaw, []byte("i"))
		w.AddSection(SectionBodies, CodecRaw, []byte("b"))
	})
	if !bytes.Equal(a, b) {
		t.Error("section insertion order changed the output")
	}
}

func TestOpenErrors(t *testing.T) {
	good := buildPack(t)

	badMagic := append([]byte(nil), good...)
	badMagic[0] = 'X'

	newer := append([]byte(nil), good...)
	binary.LittleEndian.PutUint16(newer[8:], FormatVersion+1)

	truncated := good[:len(good)-5]

	corrupted := append([]byte(nil), good...)
	corrupted[len(corrupted)-2] ^= 0xff

	tests := []struct {
		name    string
		data    []byte
		openErr error
		readErr error
	}{
		{"empty", nil, ErrNotPack, nil},
		{"short", []byte("DND"), ErrNotPack, nil},
		{"bad magic", badMagic, ErrNotPack, nil},
		{"newer version", newer, ErrUnsupportedVersion, nil},
		{"truncated", truncated, ErrCorrupt, nil},
		{"flipped byte", corrupted, nil, ErrCorrupt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewReader(bytes.NewReader(tt.data), int64(len(tt.data)))
			if tt.openErr != nil {
				if !errors.Is(err, tt.openErr) {
					t.Errorf("open error = %v, want %v", err, tt.openErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if _, err := r.Manifest(); !errors.Is(err, tt.readErr) {
				t.Errorf("read error = %v, want %v", err, tt.readErr)
			}
		})
	}
}
