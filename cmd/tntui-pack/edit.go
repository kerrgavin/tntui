package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tntui/internal/builder/sources"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
)

// runNew creates an empty pack (T66), for scripting and tests; the app's
// editor does the same.
func runNew(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack new", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "packs", "directory to create the pack in")
	name := fs.String("name", "", "the publication's full name (required)")
	abbrev := fs.String("abbrev", "", "short label for badges (default: the id)")
	edition := fs.String("edition", "", "rules edition: 2014 or 2024 (required)")
	kind := fs.String("kind", "rulebook", "rulebook, adventure or playtest")
	published := fs.String("published", "", "publication date, YYYY-MM-DD")
	official := fs.Bool("official", false, "an official book entered by hand, rather than homebrew")
	data := fs.String("data", "5etools-src/data", "5etools data, if present, to refuse ids of published sources")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack new <id> --name NAME --edition 2014|2024 [flags]\n\n"+
			"Creates an empty, unlocked pack <dir>/<id>.pack holding one source with that id.\n"+
			"It is homebrew unless --official. The id must not clash with a pack or source.\n\nFlags:")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || *name == "" || *edition == "" {
		fs.Usage()
		return fmt.Errorf("need an id, --name and --edition")
	}
	id := pos[0]
	src := model.SourceInfo{ID: id, Name: *name, Abbrev: *abbrev}
	if src.Abbrev == "" {
		src.Abbrev = id
	}
	switch strings.ToLower(*edition) {
	case "2014", "classic":
		src.Edition = model.EditionClassic
	case "2024", "one":
		src.Edition = model.EditionOne
	default:
		return fmt.Errorf("--edition: %q is not 2014 or 2024", *edition)
	}
	if err := src.Kind.UnmarshalText([]byte(*kind)); err != nil || src.Kind == model.SourceUnknown {
		return fmt.Errorf("--kind: %q is not rulebook, adventure or playtest", *kind)
	}
	if *published != "" {
		if src.Published, err = time.Parse(time.DateOnly, *published); err != nil {
			return fmt.Errorf("--published: %v", err)
		}
	}

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		return err
	}
	cat, err := catalog.Load(*dir)
	if err != nil {
		return err
	}
	defer cat.Close()
	var known func(string) bool
	if srcs, err := sources.Load(*data); err == nil {
		known = func(id string) bool { _, ok := srcs.Lookup(id); return ok }
	}
	if err := cat.CheckNewPackID(id, known); err != nil {
		return err
	}

	m := pack.Manifest{ID: id, Name: *name, Sources: []model.SourceInfo{src}, Origin: pack.OriginHomebrew}
	if *official {
		m.Origin = pack.OriginOfficial
	}
	path := filepath.Join(*dir, id+".pack")
	p, err := store.Create(path, m)
	if err != nil {
		return err
	}
	if err := p.Save(store.Options{}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Created %s (%s, unlocked)\n", path, m.OriginLabel())
	return nil
}

// runRestore puts back a pack's backup (T66).
func runRestore(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "packs", "directory holding packs named by id")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: tntui-pack restore [--dir DIR] <pack> [n]\n\n"+
			"Replaces a pack with its backup n (1, the newest, by default; saves keep %d).\n"+
			"The current version becomes backup 1, so restoring 1 again undoes it. With no backups\n"+
			"to restore, lists none. A pack is an id (looked up in --dir) or a .pack file.\n\nFlags:\n", store.Keep)
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || len(pos) > 2 {
		fs.Usage()
		return fmt.Errorf("need a pack and at most one backup number")
	}
	path := packPath(*dir, pos[0])
	n := 1
	if len(pos) == 2 {
		if n, err = strconv.Atoi(pos[1]); err != nil {
			return fmt.Errorf("backup number %q: %v", pos[1], err)
		}
	}
	bs := store.Backups(path)
	if len(bs) == 0 {
		return fmt.Errorf("%s has no backups", path)
	}
	found := false
	for _, b := range bs {
		found = found || b.N == n
	}
	if !found {
		var list []string
		for _, b := range bs {
			list = append(list, fmt.Sprintf("%d (%s)", b.N, b.ModTime.Format("2006-01-02 15:04")))
		}
		return fmt.Errorf("%s has no backup %d; it has %s", path, n, strings.Join(list, ", "))
	}
	if err := store.Restore(path, n); err != nil {
		if errors.Is(err, store.ErrLocked) {
			return fmt.Errorf("%w; unlock it first", err)
		}
		return err
	}
	fmt.Fprintf(stdout, "Restored %s from backup %d; the version it replaced is backup 1\n", path, n)
	return nil
}
