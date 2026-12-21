package textpack

import (
	"errors"
	"reflect"
	"strings"

	"tntui/internal/model"
	"tntui/internal/schema"
	"tntui/internal/store"
)

// Options adjust Apply.
type Options struct {
	// Resolve, if set, checks that links outside the file lead somewhere.
	// Links to the file's own entries always do.
	Resolve func(model.Ref) bool
}

// Apply puts a file's entries into pack p, replacing those with the same
// refs, checks them (schema.Validate) and saves p. An entry without a
// source gets the pack's first. With any problem, nothing is saved. It
// returns how many entries were put.
func Apply(p *store.Pack, f *File, o Options) (int, []Problem) {
	if p.Manifest.IsLocked() {
		return 0, []Problem{{File: f.Name, Line: 1, Msg: "pack " + p.Manifest.ID + " is locked (tntui-pack unlock " + p.Manifest.ID + " allows importing into it)"}}
	}
	if len(p.Manifest.Sources) == 0 {
		return 0, []Problem{{File: f.Name, Line: 1, Msg: "pack " + p.Manifest.ID + " has no source to put entries in"}}
	}
	editions := map[string]model.Edition{}
	for _, s := range p.Manifest.Sources {
		editions[strings.ToLower(s.ID)] = s.Edition
	}
	mine := map[string]bool{}
	for i := range f.Entries {
		e := &f.Entries[i]
		if e.Row.Source == "" {
			e.Row.Source = p.Manifest.Sources[0].ID
			if fv := reflect.ValueOf(e.Body).Elem().FieldByName("Source"); fv.IsValid() && fv.Kind() == reflect.String {
				fv.SetString(e.Row.Source)
			}
		}
		if !e.SetEdition {
			e.Row.Edition = editions[strings.ToLower(e.Row.Source)]
		}
		mine[e.Row.Ref().Key()] = true
	}
	resolve := func(r model.Ref) bool {
		for _, k := range model.LinkKinds(r.Kind) {
			r.Kind = k
			if mine[r.Key()] {
				return true
			}
		}
		return o.Resolve == nil || o.Resolve(r)
	}
	var ps []Problem
	for i := range f.Entries {
		e := &f.Entries[i]
		for _, pr := range schema.Validate(e.Row.Kind, e.Body, schema.Options{Resolve: resolve}) {
			ps = append(ps, Problem{File: f.Name, Line: e.Line(pr.Path), Entry: e.What(), Path: pr.Path, Msg: pr.Msg})
		}
		se := store.Entity{Row: e.Row, Body: e.Body}
		if e.Lore != nil {
			se.Lore = e.Lore
		}
		if err := p.Put(se); err != nil {
			ps = append(ps, Problem{File: f.Name, Line: e.line, Entry: e.What(), Msg: err.Error()})
		}
	}
	if len(ps) > 0 {
		return 0, ps
	}
	if err := p.Save(store.Options{Resolve: resolve}); err != nil {
		var verr *store.ValidationError
		if !errors.As(err, &verr) {
			return 0, []Problem{{File: f.Name, Line: 1, Msg: err.Error()}}
		}
		for ref, list := range verr.Problems {
			for _, pr := range list {
				ps = append(ps, Problem{File: f.Name, Line: lineOf(f, ref, pr.Path), Entry: ref.Kind.String() + " " + ref.Name, Path: pr.Path, Msg: pr.Msg})
			}
		}
		return 0, ps
	}
	return len(f.Entries), nil
}

func lineOf(f *File, r model.Ref, path string) int {
	for i := range f.Entries {
		if e := &f.Entries[i]; e.Row.Ref().Key() == r.Key() {
			return e.Line(path)
		}
	}
	return 1
}
