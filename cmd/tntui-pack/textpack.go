package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tntui/internal/catalog"
	"tntui/internal/effect/extract"
	"tntui/internal/model"
	"tntui/internal/store"
	"tntui/internal/textpack"
)

// runExport writes a pack as YAML or JSON (T75).
func runExport(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "packs", "directory holding packs named by id")
	kinds := fs.String("kind", "", "only these kinds, comma-separated (monster,spell)")
	asJSON := fs.Bool("json", false, "write JSON, with entries as JSON too, rather than YAML")
	out := fs.String("o", "", "write to this file rather than standard output")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack export [flags] <pack>\n\n"+
			"Writes a pack's manifest and entries as YAML: each entry's body, with long text in its\n"+
			"text form, and its relations. tntui-pack import reads it back.\n\nFlags:")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return fmt.Errorf("need a pack")
	}
	var o textpack.ExportOptions
	o.JSON = *asJSON
	for _, k := range strings.Split(*kinds, ",") {
		if k = strings.TrimSpace(k); k == "" {
			continue
		}
		kind, ok := model.ParseKind(k)
		if !ok {
			return fmt.Errorf("--kind: unknown kind %q", k)
		}
		o.Kinds = append(o.Kinds, kind)
	}
	p, err := store.Open(packPath(*dir, pos[0]))
	if err != nil {
		return err
	}
	w := stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	return textpack.Export(w, p.Manifest, p.Entities(), o)
}

// runImport reads an export file into a pack (T75).
func runImport(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "packs", "directory holding packs named by id; links are checked against them")
	into := fs.String("into", "", "the pack to put the entries in (default: the file's pack:)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack import [flags] <file>\n\n"+
			"Puts the entries of a YAML or JSON file, as tntui-pack export writes them, into a pack,\n"+
			"replacing entries with the same names. The pack is --into, or the one the file's pack:\n"+
			"names, made from that manifest if it doesn't exist. Locked packs are refused. Entries are\n"+
			"checked first; with any problem, nothing is imported.\n\nFlags:")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return fmt.Errorf("need a file")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return err
	}
	f, ps := textpack.Read(pos[0], data)
	if len(ps) > 0 {
		return problems(stderr, ps)
	}
	var p *store.Pack
	switch {
	case *into != "":
		if p, err = store.Open(packPath(*dir, *into)); err != nil {
			return err
		}
	case f.Manifest == nil:
		return fmt.Errorf("%s has no pack: manifest; say which pack with --into", pos[0])
	default:
		path := filepath.Join(*dir, f.Manifest.ID+".pack")
		if _, err := os.Stat(path); err == nil {
			p, err = store.Open(path)
			if err != nil {
				return err
			}
		} else {
			m := *f.Manifest
			m.Locked = nil // made unlocked; tntui-pack lock locks it
			if p, err = store.Create(path, m); err != nil {
				return err
			}
		}
	}
	var o textpack.Options
	if cat, err := catalog.Load(*dir); err == nil {
		o.Resolve = func(r model.Ref) bool { _, ok := cat.Resolve(r); return ok }
	}
	n, ps := textpack.Apply(p, f, o)
	if len(ps) > 0 {
		return problems(stderr, ps)
	}
	fmt.Fprintf(stdout, "imported %d entries into %s\n", n, p.Path)
	scripts := 0
	for _, e := range f.Entries {
		if s := extract.ScriptField(e.Body); s != nil && strings.Contains(*s, "function") {
			scripts++
		}
	}
	if scripts > 0 {
		some := "1 of them has a script, which runs for characters that use it. It"
		if scripts > 1 {
			some = fmt.Sprintf("%d of them have scripts, which run for characters that use them. They", scripts)
		}
		fmt.Fprintf(stdout, "%s can't reach your files or the network;\ntntui -no-scripts turns all scripts off.\n", some)
	}
	return nil
}

func problems(stderr io.Writer, ps []textpack.Problem) error {
	for _, p := range ps {
		fmt.Fprintln(stderr, p.Error())
	}
	if len(ps) == 1 {
		return fmt.Errorf("1 problem; nothing imported")
	}
	return fmt.Errorf("%d problems; nothing imported", len(ps))
}
