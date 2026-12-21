package adapters

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/testutil"
)

func TestItemHelpers(t *testing.T) {
	for _, tt := range []struct {
		in   float64
		want string
	}{{1500, "1,500"}, {3, "3"}, {0.5, "0.5"}, {0.032, "0.032"}, {0.0321, "0.032"}, {1234567, "1,234,567"}} {
		if got := localeNumber(tt.in); got != tt.want {
			t.Errorf("localeNumber(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, tt := range []struct{ in, want string }{
		{"wand", "wands"}, {"ruby", "rubies"}, {"glass", "glasses"}, {"day", "days"},
	} {
		if got := plural(tt.in); got != tt.want {
			t.Errorf("plural(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	it := italiciser("Wand of Wonder", false)
	got := it("This wand has 7 charges. While holding a wand of wonder, {@spell wand of wonder} and wand of wonders; swand of wonder.")
	want := "This wand has 7 charges. While holding a {@i wand of wonder}, {@spell wand of wonder} and {@i wand of wonders}; swand of wonder."
	if got != want {
		t.Errorf("italiciser:\n got %q\nwant %q", got, want)
	}
}

// TestItemPropertyNames checks markup.ItemPropertyNames against the data.
func TestItemPropertyNames(t *testing.T) {
	data := testutil.DataDir(t)
	base, err := builder.ReadJSON(filepath.Join(data, itemsBaseFile))
	if err != nil {
		t.Fatal(err)
	}
	a := &Items{}
	a.loadTables(base)
	for _, v := range list(base["itemProperty"]) {
		abv := str(obj(v), "abbreviation")
		p := a.prop(abv + "|" + str(obj(v), "source"))
		if got := markup.ItemPropertyNames[abv]; got != p.Name {
			t.Errorf("markup.ItemPropertyNames[%q] = %q, want %q", abv, got, p.Name)
		}
	}
}

// TestRealItems builds every item through the pipeline: all convert, have
// no unknown entry nodes or leftover {#itemEntry} references, survive a JSON
// round trip, and the spot checks hold.
func TestRealItems(t *testing.T) {
	data := testutil.DataDir(t)
	ad := &Items{}
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{ad}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
	if len(res.Text.Missing) > 0 {
		t.Errorf("%d item link targets don't resolve, first %v", len(res.Text.Missing), res.Text.Missing[0].Target)
	}
	items := map[model.Ref]any{}
	rows := map[model.Ref]pack.IndexRow{}
	unknown := 0
	for _, e := range res.Store.All() {
		row, bd, err := ad.Convert(e)
		if err != nil {
			t.Errorf("%s: %v", e.Ref(), err)
			continue
		}
		rows[e.Ref()] = row
		raw, _ := json.Marshal(bd)
		back := reflect.New(reflect.TypeOf(bd).Elem()).Interface()
		if err := json.Unmarshal(raw, back); err != nil || !reflect.DeepEqual(back, bd) {
			t.Errorf("%s: JSON round trip changes the body (%v)", e.Ref(), err)
		}
		if bytes.Contains(raw, []byte("{#itemEntry")) {
			t.Errorf("%s: unexpanded {#itemEntry}", e.Ref())
		}
		if it, ok := bd.(*body.Item); ok {
			for _, ns := range []entries.Nodes{it.Entries, it.AdditionalEntries} {
				entries.Walk(ns, func(n entries.Node) bool {
					if u, ok := n.(entries.Unknown); ok {
						unknown++
						t.Logf("%s: unknown node %s", e.Ref(), u.Type)
					}
					return true
				})
			}
		}
		items[e.Ref()] = bd
	}
	if unknown > 0 {
		t.Errorf("%d unknown entry nodes", unknown)
	}
	count := map[model.Kind]int{}
	for r := range items {
		count[r.Kind]++
	}
	if count[model.KindItem] < 2700 || count[model.KindBaseItem] < 200 || count[model.KindItemProperty] < 20 ||
		count[model.KindItemMastery] != 8 || count[model.KindMagicVariant] != 230 {
		t.Errorf("counts: %v", count)
	}

	item := func(kind model.Kind, name, src string) *body.Item {
		it, _ := items[model.Ref{Kind: kind, Name: name, Source: src}].(*body.Item)
		if it == nil {
			t.Fatalf("missing %s %s|%s", kind, name, src)
		}
		return it
	}
	ls := item(model.KindBaseItem, "Longsword", "XPHB")
	if ls.TypeLine != "Weapon" || ls.SubType != "Martial Weapon, Melee Weapon" || ls.Value != "15 GP" ||
		ls.Weight != "3 lb." || ls.Damage != "{@damage 1d8} Slashing" ||
		ls.Properties != "{@itemProperty V|XPHB|Versatile} ({@damage 1d10})" || ls.Mastery != "{@itemMastery Sap|XPHB}" ||
		len(ls.Entries) != 2 {
		t.Errorf("Longsword|XPHB: %s", asJSON(ls))
	}
	lsc := item(model.KindBaseItem, "Longsword", "PHB")
	if lsc.SubType != "Martial weapon, melee weapon" || lsc.Value != "15 gp" ||
		lsc.Properties != "{@itemProperty V|PHB|versatile} ({@damage 1d10})" || lsc.Damage != "{@damage 1d8} slashing" {
		t.Errorf("Longsword|PHB: %s", asJSON(lsc))
	}
	bag := item(model.KindItem, "Bag of Holding", "DMG")
	if bag.TypeLine != "Wondrous item, Uncommon" || bag.Tier != "Minor tier" || bag.Weight != "15 lb." ||
		!strings.Contains(asJSON(bag.Entries), "{@i bag of holding}") || len(bag.LootTables) != 2 {
		t.Errorf("Bag of Holding|DMG: %s", asJSON(bag))
	}
	plate := item(model.KindBaseItem, "Plate Armor", "XPHB")
	if plate.Damage != "AC 18" || !strings.Contains(asJSON(plate.Entries), "Strength score lower than 15") ||
		!strings.Contains(asJSON(plate.Entries), "{@variantrule Disadvantage|XPHB}") {
		t.Errorf("Plate Armor|XPHB: %s", asJSON(plate))
	}
	tattoo := item(model.KindItem, "Acid Absorbing Tattoo", "TCE")
	if j := asJSON(tattoo.Entries); !strings.Contains(j, "emphasize one color (green)") || strings.Contains(j, "{{") {
		t.Errorf("Acid Absorbing Tattoo|TCE: itemEntry not applied: %s", j)
	}
	grp := item(model.KindItem, "Absorbing Tattoo", "TCE") // itemsHidden: the table lists them
	if len(grp.Group) != 10 || strings.Contains(asJSON(grp.Entries), "Multiple variations of this item exist") {
		t.Errorf("Absorbing Tattoo|TCE group: %s", asJSON(grp))
	}
	ins := item(model.KindItem, "Musical Instrument", "XPHB")
	if len(ins.Group) == 0 || !strings.Contains(asJSON(ins.Entries), "Multiple variations of this item exist") {
		t.Errorf("Musical Instrument|XPHB group: %s", asJSON(ins))
	}
	vers, _ := items[model.Ref{Kind: model.KindItemProperty, Name: "Versatile", Source: "XPHB"}].(*body.ItemProperty)
	if vers == nil || vers.Abbrev != "V" || len(vers.Entries) == 0 {
		t.Errorf("Versatile|XPHB property: %s", asJSON(vers))
	}

	// Generic magic variants (T29).
	sameAs := func(kind model.Kind, name, a, b string) {
		t.Helper()
		e, ok := res.Store.Get(model.Ref{Kind: kind, Name: name, Source: a})
		if !ok {
			t.Fatalf("missing %s|%s", name, a)
		}
		for _, r := range e.SameAs {
			if r.Name == name && r.Source == b {
				return
			}
		}
		t.Errorf("%s|%s is not grouped with %s|%s: %v", name, a, name, b, e.SameAs)
	}
	for _, src := range []string{"DMG", "XDMG"} {
		ref := model.Ref{Kind: model.KindMagicVariant, Name: "+1 Weapon", Source: src}
		w := item(model.KindMagicVariant, "+1 Weapon", src)
		j := asJSON(w.Entries)
		if w.Rarity != "uncommon" || !strings.Contains(j, "You have a +1 bonus to attack and damage rolls") ||
			!strings.Contains(j, "Base items") || !strings.Contains(j, "{@item Longsword|") || len(rows[ref].Aliases) != 0 {
			t.Errorf("+1 Weapon|%s: %s aliases %v", src, j, rows[ref].Aliases)
		}
		// T45: the specific item, with the base weapon's stats, attached
		// to its generic variant and base item.
		lref := model.Ref{Kind: model.KindItem, Name: "+1 Longsword", Source: src}
		l := item(model.KindItem, "+1 Longsword", src)
		base := map[string]string{"DMG": "PHB", "XDMG": "XPHB"}[src]
		if l.Rarity != "uncommon" || !strings.Contains(l.Damage, "1d8") || !strings.Contains(strings.ToLower(l.TypeLine), "longsword") ||
			!strings.Contains(asJSON(l.Entries), "You have a +1 bonus") {
			t.Errorf("+1 Longsword|%s: %+v", src, l)
		}
		want := []model.Ref{ref, {Kind: model.KindBaseItem, Name: "Longsword", Source: base}}
		if got := rows[lref].Parents; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("+1 Longsword|%s parents %v", src, got)
		}
		if _, ok := rows[model.Ref{Kind: model.KindItem, Name: "+1 Net", Source: src}]; ok {
			t.Errorf("+1 Net|%s built (a net is not a weapon it applies to)", src)
		}
	}
	sameAs(model.KindItem, "+1 Longsword", "DMG", "XDMG")
	if j := asJSON(item(model.KindMagicVariant, "+1 Weapon", "XDMG").Entries); strings.Contains(j, "{@item Longsword|PHB}") {
		t.Errorf("+1 Weapon|XDMG applies to the 2014 Longsword: %s", j)
	}
	sameAs(model.KindMagicVariant, "+1 Weapon", "DMG", "XDMG")
	// Armor of Resistance is an item group whose members are the variants.
	res1 := item(model.KindItem, "Armor of Resistance", "DMG")
	if res1.TypeLine != "Generic variant, Rare (requires attunement)" || !strings.Contains(asJSON(res1.Entries), "resistance to one type of damage") ||
		!contains(res1.Group, "Armor of Acid Resistance") {
		t.Errorf("Armor of Resistance|DMG: %s", asJSON(res1))
	}
	acid := item(model.KindMagicVariant, "Armor of Acid Resistance", "DMG")
	if j := asJSON(acid.Entries); !strings.Contains(j, "resistance to acid damage") || !strings.Contains(j, "{@item Plate Armor|PHB}") {
		t.Errorf("Armor of Acid Resistance|DMG: %s", j)
	}
	for _, src := range []string{"DMG", "XDMG"} {
		ft := item(model.KindMagicVariant, "Flame Tongue", src)
		if !strings.Contains(asJSON(ft.Entries), "2d6") || ft.Attunement != "required" {
			t.Errorf("Flame Tongue|%s: %s", src, asJSON(ft))
		}
	}
	sameAs(model.KindMagicVariant, "Flame Tongue", "DMG", "XDMG")
	// DMG items reprinted as 2024 generic variants now link up.
	sameAs(model.KindItem, "Demon Armor", "DMG", "XDMG")
}

// TestItemOracle compares every item's card header fields with 5etools'
// own (tools/oracle/items.mjs), in both styles. Requires node and the data;
// skipped in -short mode.
func TestItemOracle(t *testing.T) {
	if testing.Short() {
		t.Skip("oracle comparison is slow")
	}
	data := testutil.DataDir(t)
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	ad := &Items{}
	b := &builder.Builder{DataDir: data, Adapters: []builder.Adapter{ad}}
	res, err := b.Build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Generic variants are keyed apart: a specific variant can share a
	// generic's name ("Stygian Spear|CoA").
	byRef := map[string]*builder.RawEntity{}
	for _, e := range res.Store.All() {
		switch e.Kind {
		case model.KindMagicVariant:
			byRef["mv|"+e.Name+"|"+e.Source] = e
		case model.KindItem, model.KindBaseItem:
			if _, dup := byRef[e.Name+"|"+e.Source]; !dup {
				byRef[e.Name+"|"+e.Source] = e
			}
		}
	}
	for _, style := range []string{"classic", "one"} {
		t.Run(style, func(t *testing.T) {
			cmd := exec.Command("node", "../tools/oracle/items.mjs", style)
			cmd.Dir = filepath.Join(data, "..")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("oracle: %v", err)
			}
			compared, mismatched, oracleFailed := 0, 0, 0
			sc := bufio.NewScanner(bytes.NewReader(out))
			sc.Buffer(nil, 1<<20)
			for sc.Scan() {
				var want map[string]string
				if err := json.Unmarshal(sc.Bytes(), &want); err != nil {
					t.Fatal(err)
				}
				if want["error"] != "" {
					// 5etools' renderer needs browser state for some card decks.
					oracleFailed++
					t.Logf("oracle failed on %s|%s: %s", want["name"], want["source"], want["error"])
					continue
				}
				key := want["name"] + "|" + want["source"]
				if want["category"] == "Generic Variant" {
					key = "mv|" + key
				}
				e := byRef[key]
				if e == nil {
					continue // a _copy (the oracle skips those too) or a duplicate
				}
				var it *body.Item
				if e.Kind == model.KindMagicVariant {
					it = ad.convertVariant(e.Data, style == "classic")
				} else {
					it = ad.convertItem(e.Data, e.Kind == model.KindBaseItem, style == "classic")
				}
				got := map[string]string{
					"typeLine": it.TypeLine, "subType": it.SubType, "tier": it.Tier, "value": it.Value,
					"weight": it.Weight, "damage": it.Damage, "properties": it.Properties, "mastery": it.Mastery,
				}
				compared++
				bad := false
				ref := want["name"] + "|" + want["source"]
				if knownEntryDiffs[ref] == "" && !bytes.Contains(must(json.Marshal(e.Data)), []byte("{#itemEntry")) { // the oracle doesn't dereference these
					gw, ww := entryWords(it), wordsRe.FindAllString(want["entries"], -1)
					if strings.Join(gw, " ") != strings.Join(ww, " ") {
						bad = true
						if mismatched < 40 {
							t.Errorf("%s|%s entries:\n got %s\nwant %s", want["name"], want["source"], firstDiff(gw, ww), firstDiff(ww, gw))
						}
					}
				}
				for k, g := range got {
					g = strings.Join(strings.Fields(markup.Plain(g)), " ")
					if k == "damage" {
						// 5etools separates vehicle lines with line breaks,
						// which the oracle drops.
						g = strings.ReplaceAll(g, "; ", "")
					}
					if g != want[k] {
						bad = true
						if mismatched < 40 {
							t.Errorf("%s|%s %s:\n got %q\nwant %q", want["name"], want["source"], k, g, want[k])
						}
					}
				}
				if bad {
					mismatched++
				}
			}
			t.Logf("%d items compared, %d mismatched", compared, mismatched)
			if oracleFailed > 3 {
				t.Errorf("the oracle failed on %d items", oracleFailed)
			}
			if compared < 6600 { // 3,500 of them specific variants (T45)
				t.Errorf("only %d items compared", compared)
			}
		})
	}
}

// knownEntryDiffs are items whose entries text differs from 5etools for a
// reason outside the adapter.
var knownEntryDiffs = map[string]string{
	"Chariot|PHB": "5etools prints the source and page (MOT p196) of an inserted entries block; the renderer doesn't",
}

var wordsRe = regexp.MustCompile(`[\pL\pN]+`)

// entryWords renders an item's entries and returns their words.
func entryWords(it *body.Item) []string {
	var b strings.Builder
	r := render.NewRenderer()
	for _, l := range r.Lines(append(append(entries.Nodes{}, it.Entries...), it.AdditionalEntries...), 1000) {
		for _, s := range l.Segs {
			b.WriteString(s.Text)
		}
		b.WriteByte(' ')
	}
	return wordsRe.FindAllString(b.String(), -1)
}

// firstDiff shows a's words around the first place a and b differ.
func firstDiff(a, b []string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	lo, hi := max(i-4, 0), min(i+8, len(a))
	return fmt.Sprintf("…%s… (word %d of %d)", strings.Join(a[lo:hi], " "), i, len(a))
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
