package adapters

import (
	"fmt"
	"slices"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// MonsterTemplates builds the 2014 Monster Manual's templates (T60) from
// its text: sections of the book, or, for the Dracolich, of a sample
// creature's lore. 5etools' template.json holds machine-applicable _mods,
// not readable text, so it isn't used.
type MonsterTemplates struct{}

var (
	mmBook  = screenFile{"book/book-mm.json", "bookData", "MM"}
	mmFluff = screenFile{"bestiary/fluff-bestiary-mm.json", "monsterFluff", "MM"}
)

type monsterTemplate struct {
	part     screenPart
	page     int // when the text has none (lore)
	examples []model.Ref
	related  []model.Ref
}

func mon(name, source string) model.Ref {
	return model.Ref{Kind: model.KindMonster, Name: name, Source: source}
}

var monsterTemplates = []monsterTemplate{
	{part: sec(mmBook, "Shadow Dragon Template"),
		examples: []model.Ref{mon("Young Red Shadow Dragon", "MM")},
		related:  []model.Ref{mon("Shadow Dragon", "XMM"), mon("Juvenile Shadow Dragon", "XMM")}},
	{part: sec(mmFluff, "Adult Blue Dracolich", "Dracolich Template"), page: 83,
		examples: []model.Ref{mon("Adult Blue Dracolich", "MM")},
		related:  []model.Ref{mon("Dracolich", "XMM")}},
	{part: sec(mmBook, "Half-Dragon Template"),
		examples: []model.Ref{mon("Half-Red Dragon Veteran", "MM")},
		related:  []model.Ref{mon("Half-Dragon", "XMM")}},
	{part: sec(mmBook, "Quaggoth", "Spore Servant Template"),
		examples: []model.Ref{mon("Quaggoth Spore Servant", "MM")},
		related:  []model.Ref{mon("Myconid Spore Servant", "XMM")}},
}

// Name implements builder.Adapter.
func (MonsterTemplates) Name() string { return "monster templates" }

// Files implements builder.Adapter.
func (MonsterTemplates) Files(string) ([]string, error) {
	var files []string
	for _, t := range monsterTemplates {
		if !slices.Contains(files, t.part.from.file) {
			files = append(files, t.part.from.file)
		}
	}
	return files, nil
}

// Read implements builder.Adapter. Templates come from the books' files;
// without them there are none.
func (MonsterTemplates) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	roots := map[string]map[string]any{}
	for _, d := range docs {
		roots[d.File] = d.Root
	}
	var out []builder.RawEntity
	for _, t := range monsterTemplates {
		f := t.part.from
		m, ok := roots[f.file]
		if !ok {
			continue
		}
		root := m[f.root]
		part, err := findScreenPart(root, t.part)
		if err != nil {
			return nil, fmt.Errorf("monster template: %w", err)
		}
		name := t.part.path[len(t.part.path)-1]
		node := obj(list(part["entries"])[len(list(part["entries"]))-1]) // after any hoisted tables
		page, ok := num(part["page"])
		if !ok || page == 0 {
			page = t.page
		}
		out = append(out, builder.RawEntity{Kind: model.KindMonsterTemplate, Name: name, Source: f.source, File: f.file,
			Data: map[string]any{"name": name, "source": f.source, "page": page,
				"entries": node["entries"], "_examples": t.examples, "_related": t.related}})
	}
	return out, nil
}

// Convert implements builder.Adapter.
func (MonsterTemplates) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindMonsterTemplate {
		return pack.IndexRow{}, nil, fmt.Errorf("monster templates adapter: unexpected kind %s", e.Kind)
	}
	d := e.Data
	page, _ := d["page"].(int)
	t := &body.MonsterTemplate{Name: str(d, "name"), Source: str(d, "source"), Page: page,
		Entries: entries.FromValue(d["entries"])}
	t.Examples, _ = d["_examples"].([]model.Ref)
	t.Related, _ = d["_related"].([]model.Ref)
	var row pack.IndexRow
	if !strings.HasSuffix(t.Name, " Template") {
		return pack.IndexRow{}, nil, fmt.Errorf("monster template %q: name should end in Template", t.Name)
	}
	return row, t, nil
}
