package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tntui/internal/builder/sources"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// Homebrew and prerelease files (T76) use 5etools' schema, so they go
// through the same pipeline as the official data: Builder.Homebrew holds
// them, read alongside DataDir when it's set (so _copy of an official
// entry resolves) or on their own. Their _meta.sources become sources,
// and only those sources' packs are written: homebrew, marked imported
// (pack.CreatedByImport) and locked, like a book.

// ReadHomebrew reads a 5etools homebrew or prerelease file.
func ReadHomebrew(path string) (Document, error) {
	root, err := ReadJSON(path)
	if err != nil {
		return Document{}, err
	}
	return Document{File: path, Root: root}, nil
}

// homebrewSources adds the homebrew documents' _meta.sources to
// b.Sources. A source's edition is its own (or the file's) "edition",
// else its release date's, else HomebrewEdition, else 2014.
func (b *Builder) homebrewSources() ([]Problem, error) {
	b.homebrewIDs = map[string]bool{}
	var problems []Problem
	for _, d := range b.Homebrew {
		meta, _ := d.Root["_meta"].(map[string]any)
		list, _ := meta["sources"].([]any)
		if len(list) == 0 {
			return nil, fmt.Errorf("%s: no _meta.sources; is it a 5etools homebrew file?", d.File)
		}
		for _, v := range list {
			s, _ := v.(map[string]any)
			id := text(s["json"])
			if id == "" {
				return nil, fmt.Errorf("%s: a source in _meta.sources has no \"json\" id", d.File)
			}
			if _, taken := b.Sources.Lookup(id); taken && !b.homebrewIDs[strings.ToLower(id)] {
				return nil, fmt.Errorf("%s: source %s is a published source's id", d.File, id)
			}
			info := model.SourceInfo{ID: id, Name: cmpOr(text(s["full"]), id), Abbrev: cmpOr(text(s["abbreviation"]), id),
				Group: model.GroupHomebrew, Kind: model.SourceRulebook}
			released := text(s["dateReleased"])
			if t, err := time.Parse("2006-01-02", released); err == nil {
				info.Published = t
			} else {
				released = ""
			}
			ed, ok := model.ParseEdition(cmpOr(text(s["edition"]), text(meta["edition"])))
			switch {
			case ok:
			case released != "":
				ed = sources.EditionOf(released)
			case b.HomebrewEdition != model.EditionUnknown:
				ed = b.HomebrewEdition
			default:
				ed = model.EditionClassic
				problems = append(problems, Problem{Stage: "sources", Msg: "source " + id + " gives no edition or release date: taken as 2014 rules (--edition 2024 to change)"})
			}
			info.Edition = ed
			b.Sources.Add(info)
			b.homebrewIDs[strings.ToLower(id)] = true
		}
	}
	return problems, nil
}

func text(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// writeHomebrew writes the homebrew sources' packs, refusing to replace a
// pack it didn't import unless Force. Their bodies are checked against
// the content schema; problems are reported, not fatal, as for books.
func (b *Builder) writeHomebrew(outDir string, groups map[string][]converted, res *Result) ([]PackSummary, error) {
	files := map[string]bool{}
	for _, d := range b.Homebrew {
		files[d.File] = true
	}
	var ids []string
	for id, items := range groups {
		if b.homebrewIDs[strings.ToLower(id)] {
			ids = append(ids, id)
			continue
		}
		for _, it := range items {
			if it.raw != nil && files[it.raw.File] {
				res.Problems = append(res.Problems, Problem{Stage: "sources", Ref: it.row.Ref(),
					Msg: "source " + it.row.Source + " isn't in the file's _meta.sources; not imported"})
			}
		}
	}
	sort.Strings(ids)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	for _, id := range ids {
		path := filepath.Join(outDir, id+".pack")
		r, err := pack.Open(path)
		if err != nil {
			continue // not there (or unreadable, and replaced)
		}
		m, err := r.Manifest()
		r.Close()
		if err == nil && m.CreatedBy != pack.CreatedByImport {
			if !b.Force {
				return nil, fmt.Errorf("not overwriting %s (%s, not imported); move it or use --force", path, m.OriginLabel())
			}
			res.Overwritten = append(res.Overwritten, id+".pack")
		}
	}
	var out []PackSummary
	for _, id := range ids {
		for _, it := range groups[id] {
			for _, p := range schema.Validate(it.row.Kind, it.body, schema.Options{}) {
				res.Problems = append(res.Problems, Problem{Stage: "validate", Ref: it.row.Ref(), Msg: p.String()})
			}
		}
		m := pack.Manifest{ID: id, Name: id, BuilderVersion: b.BuilderVersion, SchemaVersion: schema.Version,
			Origin: pack.OriginHomebrew, CreatedBy: pack.CreatedByImport}
		sum, err := b.writePackAs(outDir, m, groups[id])
		if err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, nil
}
