package adapters

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/testutil"
)

// buildSpecies builds the species alone and returns the store, rows and
// bodies by ref.
func buildSpecies(t *testing.T) (*builder.Result, map[model.Ref]pack.IndexRow, map[model.Ref]*body.Species) {
	t.Helper()
	data := testutil.DataDir(t)
	ad := &Species{}
	// Feats too: some subraces are reprinted as EFA's dragonmark feats.
	res, err := (&builder.Builder{DataDir: data, Adapters: []builder.Adapter{ad, Feats{}}}).Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Errorf("[%s] %s: %s", p.Stage, p.Ref, p.Msg)
	}
	rows := map[model.Ref]pack.IndexRow{}
	bodies := map[model.Ref]*body.Species{}
	for _, e := range res.Store.All() {
		if e.Kind != model.KindSpecies {
			continue
		}
		row, b, err := ad.Convert(e)
		if err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
			continue
		}
		row.Kind = e.Kind
		schema.Index(&row, b) // as the builder does (T63)
		rows[e.Ref()] = row
		bodies[e.Ref()] = b.(*body.Species)
	}
	return res, rows, bodies
}

func TestRealSpecies(t *testing.T) {
	res, rows, bodies := buildSpecies(t)
	ref := func(name, src string) model.Ref { return model.Ref{Kind: model.KindSpecies, Name: name, Source: src} }
	get := func(name, src string) *body.Species {
		t.Helper()
		b := bodies[ref(name, src)]
		if b == nil {
			t.Fatalf("no species %s|%s", name, src)
		}
		return b
	}
	sameAs := func(name, a, b string) {
		t.Helper()
		e, _ := res.Store.Get(ref(name, a))
		for _, r := range e.SameAs {
			if r.Name == name && r.Source == b {
				return
			}
		}
		t.Errorf("%s|%s is not grouped with %s|%s: %v", name, a, name, b, e.SameAs)
	}

	// Elf (High) PHB: the elf's traits merged with the subrace's.
	high := get("Elf (High)", "PHB")
	j := asJSON(high)
	for _, want := range []string{"Dexterity +2; Intelligence +1", "Keen Senses", "Fey Ancestry", "Cantrip", "Extra Language"} {
		if !strings.Contains(j, want) {
			t.Errorf("Elf (High)|PHB lacks %q: %s", want, j)
		}
	}
	if high.Darkvision != 60 || len(high.HeightWeight) == 0 {
		t.Errorf("Elf (High)|PHB darkvision %d, height/weight %d nodes", high.Darkvision, len(high.HeightWeight))
	}
	if p := rows[ref("Elf (High)", "PHB")].Parents; len(p) != 1 || p[0] != ref("Elf", "PHB") {
		t.Errorf("Elf (High)|PHB parents %v", p)
	}
	// The base race lists its subraces, then its own traits.
	if j := asJSON(get("Elf", "PHB")); !strings.Contains(j, "This race has multiple subraces") ||
		!strings.Contains(j, "{@race Elf (High)|PHB}") || !strings.Contains(j, "Traits") {
		t.Errorf("Elf|PHB: %s", j)
	}
	// A nameless subrace takes the race's name; the race becomes "(Base)".
	if _, ok := bodies[ref("Dragonborn (Base)", "PHB")]; !ok {
		t.Error("no Dragonborn (Base)|PHB")
	}
	if j := asJSON(get("Dragonborn", "PHB")); !strings.Contains(j, "Breath Weapon") || strings.Contains(j, "multiple subraces") {
		t.Errorf("Dragonborn|PHB: %s", j)
	}
	sameAs("Dragonborn", "PHB", "XPHB")
	// 2024 species: no subraces, every attribute shown, creature type too.
	if j := asJSON(get("Dragonborn", "XPHB").Attributes); !strings.Contains(j, "Creature Type:") || strings.Contains(j, "Ability Scores") {
		t.Errorf("Dragonborn|XPHB attributes: %s", j)
	}
	// _versions become their own species with the parent recorded.
	for _, v := range []string{"Aasimar; Necrotic Shroud", "Aasimar; Radiant Consumption", "Aasimar; Radiant Soul"} {
		r := ref(strings.Replace(v, "; ", " (", 1)+")", "MPMM")
		if _, ok := bodies[r]; !ok {
			r = ref(v, "MPMM")
		}
		if p := rows[r].Parents; len(p) == 0 || p[len(p)-1] != ref("Aasimar", "MPMM") {
			t.Errorf("%s|MPMM parents %v", v, p)
		}
	}
	// Tiefling (Asmodeus) is a subrace with variants of its own.
	if _, ok := bodies[ref("Tiefling (Asmodeus)", "MTF")]; !ok {
		t.Error("no Tiefling (Asmodeus)|MTF")
	}
	if j := asJSON(get("Tiefling (Variant; Infernal Legacy)", "SCAG")); !strings.Contains(j, "Infernal Legacy") {
		t.Errorf("Tiefling (Variant; Infernal Legacy)|SCAG: %s", j)
	}
	// Facets.
	facets := map[string][]string{}
	for _, f := range rows[ref("Elf (High)", "PHB")].Facets {
		facets[f.Key] = f.Values
	}
	if strings.Join(facets["size"], ",") != "medium" || strings.Join(facets["speed"], ",") != "30" ||
		strings.Join(facets["darkvision"], ",") != "60" || strings.Join(facets["ability"], ",") != "dex,int" ||
		strings.Join(facets["type"], ",") != "humanoid" || !contains(facets["flag"], "subrace") {
		t.Errorf("Elf (High)|PHB facets %v", facets)
	}
}

// TestSpeciesOracle compares every species' attributes and entries with
// 5etools' own merge and rendering (tools/oracle/races.mjs), in both
// styles. Requires node and the data; skipped in -short mode.
func TestSpeciesOracle(t *testing.T) {
	if testing.Short() {
		t.Skip("oracle comparison is slow")
	}
	data := testutil.DataDir(t)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	res, _, _ := buildSpecies(t)
	byRef := map[string]*builder.RawEntity{}
	for _, e := range res.Store.All() {
		if e.Kind == model.KindSpecies {
			byRef[e.Name+"|"+e.Source] = e
		}
	}
	ad := &Species{}
	words := func(n entries.Nodes) string {
		var b strings.Builder
		for _, l := range render.NewRenderer().Lines(n, 1000) {
			for _, s := range l.Segs {
				b.WriteString(s.Text)
			}
			b.WriteByte(' ')
		}
		return strings.Join(wordsRe.FindAllString(b.String(), -1), " ")
	}
	for _, style := range []string{"classic", "one"} {
		t.Run(style, func(t *testing.T) {
			cmd := exec.Command("node", "../tools/oracle/races.mjs", style)
			cmd.Dir = filepath.Join(data, "..")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("oracle: %v", err)
			}
			compared, mismatched := 0, 0
			sc := bufio.NewScanner(bytes.NewReader(out))
			sc.Buffer(nil, 1<<22)
			for sc.Scan() {
				var want struct {
					Name, Source, Error, Entries, HeightWeight string
					Attributes                                 []string
				}
				if err := json.Unmarshal(sc.Bytes(), &want); err != nil {
					t.Fatal(err)
				}
				ref := want.Name + "|" + want.Source
				if want.Error != "" {
					t.Errorf("oracle failed on %s: %s", ref, want.Error)
					continue
				}
				e := byRef[ref]
				if e == nil {
					t.Errorf("%s: not built", ref)
					mismatched++
					continue
				}
				// Convert in the style asked for, whatever the edition.
				cp := *e
				cp.Edition = model.EditionClassic
				if style == "one" {
					cp.Edition = model.EditionOne
				}
				_, b, err := ad.Convert(&cp)
				if err != nil {
					t.Fatal(err)
				}
				sp := b.(*body.Species)
				compared++
				bad := false
				check := func(field, got, want string) {
					if got != want {
						bad = true
						if mismatched < 30 {
							gw, ww := strings.Fields(got), strings.Fields(want)
							t.Errorf("%s %s:\n got %s\nwant %s", ref, field, firstDiff(gw, ww), firstDiff(ww, gw))
						}
					}
				}
				check("attributes", words(sp.Attributes), strings.Join(wordsRe.FindAllString(strings.Join(want.Attributes, " "), -1), " "))
				// These two sentences are our own words rather than 5etools'.
				ours := strings.NewReplacer("You know Common and one more language which you and your DM choose together", "LANGUAGES")
				theirs := regexp.MustCompile(`You can speak read and write Common and one other language that .*? for your character`)
				table := func(s string) string { return s[max(strings.LastIndex(s, "Random Height and Weight"), 0):] }
				check("entries", theirs.ReplaceAllString(ours.Replace(words(sp.Entries)), "LANGUAGES"), theirs.ReplaceAllString(strings.Join(wordsRe.FindAllString(want.Entries, -1), " "), "LANGUAGES"))
				check("heightWeight", table(words(sp.HeightWeight)), table(strings.Join(wordsRe.FindAllString(want.HeightWeight, -1), " ")))
				if bad {
					mismatched++
				}
			}
			t.Logf("%d species compared, %d mismatched", compared, mismatched)
			if compared < 390 {
				t.Errorf("only %d species compared", compared)
			}
		})
	}
}
