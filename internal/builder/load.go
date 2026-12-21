package builder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"tntui/internal/model"
)

// RawEntity is one entity as found in the 5etools data, before conversion.
type RawEntity struct {
	Kind   model.Kind
	Name   string
	Source string
	File   string         // data file it came from, relative to the data dir
	Data   map[string]any // decoded JSON object (numbers as json.Number)

	// Filled in by later stages.
	CopiedFrom *model.Ref    // the _copy target, before resolution
	VersionOf  *model.Ref    // for an inline _versions variant, its parent
	Edition    model.Edition // T12
	SameAs     []model.Ref   // T12
	// UpdatedAs are newer printings under another name (a reprintedAs whose
	// name differs, e.g. Drow|MM → Priest Acolyte|XMM). They are not
	// versions; the card links to them.
	UpdatedAs []model.Ref
}

// Ref returns the entity's reference.
func (e *RawEntity) Ref() model.Ref {
	return model.Ref{Kind: e.Kind, Name: e.Name, Source: e.Source}
}

// ReadJSON reads and decodes a JSON object file, keeping numbers as
// json.Number so integers stay exact.
func ReadJSON(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// ReadJSONFiles reads files concurrently. Results are in input order so the
// rest of the pipeline stays deterministic. rel paths are relative to dir.
func ReadJSONFiles(dir string, rel []string) ([]map[string]any, error) {
	out := make([]map[string]any, len(rel))
	errs := make([]error, len(rel))
	var wg sync.WaitGroup
	for i, r := range rel {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i], errs[i] = ReadJSON(filepath.Join(dir, r))
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Document is a parsed 5etools JSON file: one of the official data's, or a
// homebrew or prerelease file (T76).
type Document struct {
	File string // relative to the data directory, or a homebrew file's path
	Root map[string]any
}

// ReadDocuments reads files, relative to dir, as documents.
func ReadDocuments(dir string, files []string) ([]Document, error) {
	roots, err := ReadJSONFiles(dir, files)
	if err != nil {
		return nil, err
	}
	docs := make([]Document, len(files))
	for i := range files {
		docs[i] = Document{File: files[i], Root: roots[i]}
	}
	return docs, nil
}

// LoadAdapter reads an adapter's official files from dataDir and returns
// its raw entities.
func LoadAdapter(a Adapter, dataDir string) ([]RawEntity, error) {
	files, err := a.Files(dataDir)
	if err != nil {
		return nil, err
	}
	docs, err := ReadDocuments(dataDir, files)
	if err != nil {
		return nil, err
	}
	return a.Read(docs)
}

// ExtractAll is Extract over every document, in order.
func ExtractAll(docs []Document, key string, kind model.Kind) []RawEntity {
	var out []RawEntity
	for _, d := range docs {
		out = append(out, Extract(d.Root, key, kind, d.File)...)
	}
	return out
}

// IndexFiles lists the files a 5etools index.json names, under dir
// (bestiary/index.json → "bestiary/bestiary-mm.json", …), sorted.
func IndexFiles(dataDir, dir string) ([]string, error) {
	index, err := ReadJSON(filepath.Join(dataDir, dir, "index.json"))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, v := range index {
		if f, ok := v.(string); ok {
			files = append(files, dir+"/"+f)
		}
	}
	sort.Strings(files)
	return files, nil
}

// Extract returns the entities in root[key] (e.g. root["monster"]) as raw
// entities of the given kind, identified by RefOf. Entries it cannot
// identify (no name) are skipped.
func Extract(root map[string]any, key string, kind model.Kind, file string) []RawEntity {
	arr, _ := root[key].([]any)
	out := make([]RawEntity, 0, len(arr))
	for _, v := range arr {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		ref, err := RefOf(kind, m)
		if err != nil {
			continue
		}
		out = append(out, RawEntity{Kind: kind, Name: ref.Name, Source: ref.Source, File: file, Data: m})
	}
	return out
}
