package adapters

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// EncounterTables builds the books' random encounter tables (T87): those
// in encounters.json, each table its own entry, and the general ones only
// printed in the books' text. Tables that belong to one adventure are left
// out (PLAN D25).
type EncounterTables struct{}

const encountersFile = "encounters.json"

// bookTable is a table found in a book's text by its caption.
type bookTable struct {
	part screenPart
	name string // when the caption won't do
	envs []string
}

var (
	egwBook    = screenFile{"book/book-egw.json", "bookData", "EGW"}
	mppBook    = screenFile{"book/book-mpp.json", "bookData", "MPP"}
	mabjovBook = screenFile{"book/book-mabjov.json", "bookData", "MaBJoV"}
	erlwBook   = screenFile{"book/book-erlw.json", "bookData", "ERLW"}
)

// bookTables are the general encounter tables encounters.json lacks.
var bookTables = func() []bookTable {
	out := []bookTable{
		{tbl(egwBook, "Eiselcross Encounters: Levels 1–4"), "Eiselcross Encounters (Levels 1–4)", []string{"arctic"}},
		{tbl(egwBook, "Eiselcross Encounters: Levels 5–10"), "Eiselcross Encounters (Levels 5–10)", []string{"arctic"}},
		{tbl(egwBook, "Eiselcross Encounters: Levels 11–16"), "Eiselcross Encounters (Levels 11–16)", []string{"arctic"}},
		{tbl(egwBook, "Eiselcross Encounters: Levels 17–20"), "Eiselcross Encounters (Levels 17–20)", []string{"arctic"}},
		{tbl(mabjovBook, "Random Encounters in Athkatla"), "", []string{"urban"}},
		{tbl(mabjovBook, "Random Encounters in Baldur's Gate"), "", []string{"urban"}},
		{tbl(mabjovBook, "Random Encounters in Suldanessellar"), "", []string{"forest", "urban"}},
		{tbl(mabjovBook, "Random encounters in Ust Natha"), "Random Encounters in Ust Natha", []string{"underdark", "urban"}},
		{tbl(erlwBook, "Mournland Encounters"), "", nil},
		{tbl(erlwBook, "Lower Sharn Street Events"), "", []string{"urban"}},
		{tbl(erlwBook, "Upper Sharn Street Events"), "", []string{"urban"}},
		{tbl(erlwBook, "Skyway Street Events"), "Sharn Skyway Street Events", []string{"urban"}},
	}
	for _, t := range []string{"Aberrations", "Beasts", "Celestials", "Constructs", "Dragons", "Elementals", "Fey", "Fiends",
		"Giants", "Humanoids", "Monstrosities", "Oozes", "Plants", "Undead"} {
		out = append(out, bookTable{tbl(mppBook, "Outlands "+t), "Outlands Encounters: " + t, []string{"planar"}})
	}
	return out
}()

// tableEnvs gives encounters.json's tables their environments, by the
// group's name or the table's caption, in the words monsters use.
var tableEnvs = map[string][]string{
	"Arctic": {"arctic"}, "Coastal": {"coastal"}, "Desert": {"desert"}, "Forest": {"forest"}, "Grassland": {"grassland"},
	"Hill": {"hill"}, "Mountain": {"mountain"}, "Swamp": {"swamp"}, "Underdark": {"underdark"},
	"Underwater": {"underwater"}, "Urban": {"urban"},
	"Sylvan Forest": {"forest"}, "Undersea": {"underwater"}, "At Sea": {"coastal", "underwater"}, "Open Water": {"coastal", "underwater"},
	"Sigil": {"planar", "urban"}, "Planar Encounters": {"planar"}, "Astral Sea Encounters": {"planar"}, "Mortuary": {"planar"},
	"Elemental Air": {"planar"}, "Elemental Earth": {"planar"}, "Elemental Fire": {"planar"}, "Elemental Water": {"planar"},
	"Baldur's Gate Encounters": {"urban"}, "Calim Desert Encounters": {"desert"}, "Calimport Encounters": {"urban"},
	"Cormanthor Encounters": {"forest"}, "Sea of Moonshae Encounters": {"coastal", "underwater"}, "Ten-Towns Encounters": {"arctic"},
}

// Name implements builder.Adapter.
func (EncounterTables) Name() string { return "encounter tables" }

// Files implements builder.Adapter.
func (EncounterTables) Files(string) ([]string, error) {
	files := []string{encountersFile}
	for _, t := range bookTables {
		if !slices.Contains(files, t.part.from.file) {
			files = append(files, t.part.from.file)
		}
	}
	return files, nil
}

// Read implements builder.Adapter. A homebrew file's "encounter" tables
// are read like encounters.json's; the books' need the books.
func (EncounterTables) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	var out []builder.RawEntity
	add := func(e builder.RawEntity, name string, page any, table map[string]any, envs []string) {
		e.Name = name
		e.Data = map[string]any{"name": name, "source": e.Source, "page": page, "_table": table, "_envs": envs}
		out = append(out, e)
	}
	roots := map[string]map[string]any{}
	for _, d := range docs {
		roots[d.File] = d.Root
	}
	for _, g := range builder.ExtractAll(docs, "encounter", model.KindEncounterTable) {
		for _, v := range list(g.Data["tables"]) {
			t := obj(v)
			page := t["page"]
			if page == nil {
				page = g.Data["page"]
			}
			envs := tableEnvs[str(t, "caption")]
			if envs == nil {
				envs = tableEnvs[g.Name]
			}
			add(g, tableName(g.Name, t), page, t, envs)
		}
	}
	for _, b := range bookTables {
		f := b.part.from
		root, ok := roots[f.file]
		if !ok {
			continue
		}
		part, err := findScreenPart(root[f.root], b.part)
		if err != nil {
			return nil, fmt.Errorf("encounter table: %w", err)
		}
		t, err := fromBook(obj(list(part["entries"])[0]))
		if err != nil {
			return nil, fmt.Errorf("encounter table %q: %w", b.part.table, err)
		}
		name := b.name
		if name == "" {
			name = b.part.table
		}
		add(builder.RawEntity{Kind: model.KindEncounterTable, Source: f.source, File: f.file}, name, part["page"], t, b.envs)
	}
	return out, nil
}

// tableName ports DataConverter's getConvertedEncounterTableName: "Forest
// Encounters (Levels 5–10)", "Sigil Hive Ward Encounters".
func tableName(group string, t map[string]any) string {
	name := str(t, "caption")
	if name == "" {
		var parts []string
		for _, p := range []string{str(t, "captionPrefix"), group, str(t, "captionSuffix")} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		if !strings.Contains(strings.ToLower(group), "encounter") {
			parts = append(parts, "Encounters")
		}
		name = strings.Join(parts, " ")
	}
	if lo, hi := intField(t, "minlvl"), intField(t, "maxlvl"); lo > 0 && hi > 0 {
		name += fmt.Sprintf(" (Levels %d–%d)", lo, hi)
	}
	return name
}

var (
	rollRE   = regexp.MustCompile(`^(\d+)(?:\s*[–—-]\s*(\d+))?$`)
	levelsRE = regexp.MustCompile(`Levels (\d+)–(\d+)`)
)

// fromBook turns a table of the book's text, a roll column and a result
// column, into encounters.json's form.
func fromBook(t map[string]any) (map[string]any, error) {
	labels := strs(t, "colLabels")
	if len(labels) != 2 {
		return nil, fmt.Errorf("%d columns", len(labels))
	}
	out := map[string]any{"diceExpression": labels[0]}
	if m := levelsRE.FindStringSubmatch(str(t, "caption")); m != nil {
		lo, _ := strconv.Atoi(m[1])
		hi, _ := strconv.Atoi(m[2])
		out["minlvl"], out["maxlvl"] = float64(lo), float64(hi)
	}
	var rows []any
	for i, r := range list(t["rows"]) {
		cells := list(r)
		if len(cells) != 2 {
			return nil, fmt.Errorf("row %d has %d cells", i+1, len(cells))
		}
		roll, _ := cells[0].(string)
		text, ok := cells[1].(string)
		m := rollRE.FindStringSubmatch(roll)
		if m == nil || !ok {
			return nil, fmt.Errorf("row %d: can't read %v", i+1, r)
		}
		lo, _ := strconv.Atoi(m[1])
		hi := lo
		if m[2] != "" {
			hi, _ = strconv.Atoi(m[2])
		}
		rows = append(rows, map[string]any{"min": float64(lo), "max": float64(hi), "result": text})
	}
	out["table"] = rows
	return out, nil
}

// Convert implements builder.Adapter.
func (EncounterTables) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindEncounterTable {
		return pack.IndexRow{}, nil, fmt.Errorf("encounter tables adapter: unexpected kind %s", e.Kind)
	}
	t := obj(e.Data["_table"])
	b := &body.EncounterTable{Name: str(e.Data, "name"), Source: e.Source, Page: intField(e.Data, "page"),
		LevelMin: intField(t, "minlvl"), LevelMax: intField(t, "maxlvl"),
		Dice: strings.TrimPrefix(str(t, "diceExpression"), "1d"), Footnotes: strs(t, "footnotes")}
	if b.Dice != str(t, "diceExpression") { // "1d10" → "d10", as most print it
		b.Dice = "d" + b.Dice
	}
	b.Environments, _ = e.Data["_envs"].([]string)
	for _, v := range list(t["table"]) {
		r := obj(v)
		row := body.EncounterRow{Min: hundred(r, "min"), Max: hundred(r, "max"), Text: str(r, "result"), Attitude: str(r, "resultAttitude")}
		if row.Max < row.Min { // no max: one number
			row.Max = row.Min
		}
		b.Rows = append(b.Rows, row)
	}
	if len(b.Rows) == 0 {
		return pack.IndexRow{}, nil, fmt.Errorf("encounter table %q has no rows", b.Name)
	}
	return pack.IndexRow{}, b, nil
}

// hundred reads a roll, where d100's 00 is written 0.
func hundred(r map[string]any, k string) int {
	if _, ok := r[k]; ok && intField(r, k) == 0 {
		return 100
	}
	return intField(r, k)
}
