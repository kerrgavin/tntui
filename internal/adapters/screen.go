package adapters

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// Screen builds the DM screen's sections (T53) from the books: one
// reference entity per section, made of book sections, tables and glossary
// entries found by their heading path. The list was agreed with the user;
// 2024 books first, the 2014 DM Reference only where they have nothing.
type Screen struct{}

// screenFile is a data file the parts are taken from, and the source its
// text belongs to.
type screenFile struct {
	file   string // relative to the data dir
	root   string // keys to search under, dot-separated
	source string
}

var (
	xphbBook  = screenFile{"book/book-xphb.json", "bookData", "XPHB"}
	xdmgBook  = screenFile{"book/book-xdmg.json", "bookData", "XDMG"}
	glossary  = screenFile{"variantrules.json", "variantrule", "XPHB"}
	dmsScreen = screenFile{"generated/bookref-dmscreen.json", "data.bookref-dmscreen", "DMG"}
)

// screenPart finds one node: the last of path whose ancestors include the
// earlier names in order, or with table set, the table of that caption
// under it.
type screenPart struct {
	from  screenFile
	path  []string
	table string
}

type screenSection struct {
	name, group string
	parts       []screenPart
}

func sec(f screenFile, path ...string) screenPart { return screenPart{from: f, path: path} }
func tbl(f screenFile, caption string, path ...string) screenPart {
	return screenPart{from: f, path: path, table: caption}
}

// screenSections is the DM screen, in order.
var screenSections = []screenSection{
	{"Actions in Combat", "Combat", []screenPart{tbl(xphbBook, "Actions", "Chapter 1: Playing the Game")}},
	{"Cover", "Combat", []screenPart{sec(xphbBook, "Combat", "Cover")}},
	{"Improvising Damage", "Combat", []screenPart{sec(xdmgBook, "Resolving Outcomes", "Improvising Damage")}},
	{"Mobs and Areas", "Combat", []screenPart{sec(xdmgBook, "Chapter 3: DM's Toolbox", "Mobs")}},
	{"Creature Size", "Combat", []screenPart{sec(xphbBook, "Movement and Position", "Creature Size")}},
	{"Chases", "Combat", []screenPart{sec(xdmgBook, "Chases", "Chase Complications")}},
	{"Typical DCs", "Checks and Exploration", []screenPart{sec(xdmgBook, "Resolving Outcomes", "Difficulty Class")}},
	{"Travel", "Checks and Exploration", []screenPart{
		tbl(xphbBook, "Travel Pace", "Travel", "Travel Pace"),
		tbl(xdmgBook, "Travel Terrain"),
		sec(xdmgBook, "Travel", "Weather"),
	}},
	{"Light and Vision", "Checks and Exploration", []screenPart{
		sec(glossary, "Bright Light"), sec(glossary, "Dim Light"), sec(glossary, "Darkness"),
		sec(glossary, "Lightly Obscured"), sec(glossary, "Heavily Obscured"),
	}},
	{"Objects", "Checks and Exploration", []screenPart{sec(glossary, "Breaking Objects")}},
	{"Encounter XP Budget", "Prep and Rewards", []screenPart{sec(xdmgBook, "Combat Encounters", "Combat Encounter Difficulty")}},
	{"Magic Item Values", "Prep and Rewards", []screenPart{tbl(xdmgBook, "Magic Item Rarities and Values")}},
	{"Tracking", "2014 Only", []screenPart{sec(dmsScreen, "Exploration", "Tracking")}},
	{"Madness", "2014 Only", []screenPart{sec(dmsScreen, "Madness")}},
	{"Poisons", "2014 Only", []screenPart{sec(dmsScreen, "Poisons")}},
}

// Name implements builder.Adapter.
func (Screen) Name() string { return "screen" }

// Files implements builder.Adapter.
func (Screen) Files(string) ([]string, error) {
	var files []string
	for _, s := range screenSections {
		for _, p := range s.parts {
			if !slices.Contains(files, p.from.file) {
				files = append(files, p.from.file)
			}
		}
	}
	return files, nil
}

// Read implements builder.Adapter: it finds every part and stores them,
// already located, in the entity's data. A section is made from the
// books' files; without them (a homebrew file alone) there are none.
func (Screen) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	roots := map[string]map[string]any{}
	for _, d := range docs {
		roots[d.File] = d.Root
	}
	var out []builder.RawEntity
sections:
	for i, s := range screenSections {
		var parts []any
		for _, p := range s.parts {
			root, ok := roots[p.from.file]
			if !ok {
				continue sections
			}
			var under any = root
			for _, k := range strings.Split(p.from.root, ".") {
				under = obj(under)[k]
			}
			part, err := findScreenPart(under, p)
			if err != nil {
				return nil, fmt.Errorf("screen section %q: %w", s.name, err)
			}
			parts = append(parts, part)
		}
		src := screenSections[i].parts[0].from.source
		out = append(out, builder.RawEntity{Kind: model.KindReference, Name: s.name, Source: src,
			File: s.parts[0].from.file, Data: map[string]any{
				"name": s.name, "source": src, "page": parts[0].(map[string]any)["page"],
				"_group": s.group, "_order": i + 1, "_parts": parts,
			}})
	}
	return out, nil
}

// findScreenPart walks root for p and returns {source, page, path,
// entries}. It's an error unless exactly one node matches.
func findScreenPart(root any, p screenPart) (map[string]any, error) {
	type hit struct {
		node  map[string]any
		path  []string
		page  any
		match bool
	}
	var hits []hit
	// matched counts how many of p.path's names the ancestors have matched.
	var walk func(v any, path []string, page any, matched int)
	walk = func(v any, path []string, page any, matched int) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				walk(x, path, page, matched)
			}
		case map[string]any:
			if pg, ok := v["page"]; ok {
				page = pg
			}
			name, _ := v["name"].(string)
			if p.from == glossary && matched == 0 && str(v, "source") != glossary.source {
				return
			}
			m := matched
			if m < len(p.path) && name == p.path[m] {
				m++
			}
			if p.table == "" && m == len(p.path) && matched == len(p.path)-1 && name == p.path[len(p.path)-1] {
				hits = append(hits, hit{node: v, path: path, page: page})
				return
			}
			if p.table != "" && m == len(p.path) && v["type"] == "table" && v["caption"] == p.table {
				hits = append(hits, hit{node: v, path: path, page: page})
				return
			}
			if name != "" {
				path = append(path[:len(path):len(path)], name)
			}
			for _, k := range sortedKeys(v) {
				switch v[k].(type) {
				case []any, map[string]any:
					walk(v[k], path, page, m)
				}
			}
		}
	}
	walk(root, nil, nil, 0)
	what := strings.Join(p.path, " › ")
	if p.table != "" {
		what += " table " + strconv.Quote(p.table)
	}
	if len(hits) != 1 {
		return nil, fmt.Errorf("%s in %s: %d matches", what, p.from.file, len(hits))
	}
	h := hits[0]
	node := h.node
	if _, typed := node["type"]; !typed { // a glossary entry
		node = map[string]any{"type": "entries", "name": node["name"], "entries": node["entries"]}
	}
	path := make([]any, 0, len(h.path))
	for _, s := range h.path {
		path = append(path, s)
	}
	if p.from == glossary {
		path = []any{"Rules Glossary"}
	}
	// Dense tables first (T53): a section's tables go above its prose,
	// which follows without them.
	ents := []any{node}
	if node["type"] != "table" {
		ents = append(takeTables(node), node)
	}
	return map[string]any{"source": p.from.source, "page": h.page, "path": path, "entries": ents}, nil
}

// takeTables removes the tables from under node, at any depth, and returns
// them in document order.
func takeTables(node map[string]any) []any {
	var tables []any
	var walk func(m map[string]any)
	walk = func(m map[string]any) {
		for _, k := range []string{"entries", "items"} {
			arr, ok := m[k].([]any)
			if !ok {
				continue
			}
			kept := arr[:0:0]
			for _, x := range arr {
				if xm, ok := x.(map[string]any); ok {
					if xm["type"] == "table" {
						tables = append(tables, xm)
						continue
					}
					walk(xm)
				}
				kept = append(kept, x)
			}
			m[k] = kept
		}
	}
	walk(node)
	return tables
}

// Convert implements builder.Adapter.
func (Screen) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if e.Kind != model.KindReference {
		return pack.IndexRow{}, nil, fmt.Errorf("screen adapter: unexpected kind %s", e.Kind)
	}
	d := e.Data
	order, _ := d["_order"].(int)
	ref := &body.Reference{Name: str(d, "name"), Group: str(d, "_group"), Order: order}
	for _, p := range list(d["_parts"]) {
		pm := obj(p)
		page, _ := num(pm["page"])
		var path []string
		for _, s := range list(pm["path"]) {
			if s, ok := s.(string); ok {
				path = append(path, s)
			}
		}
		ref.Parts = append(ref.Parts, body.ReferencePart{Source: str(pm, "source"), Page: page, Path: path,
			Entries: entries.FromValue(pm["entries"])})
	}
	return pack.IndexRow{}, ref, nil
}
