package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/store"
)

// runRename renames an entity in an unlocked pack, keeping its ref name,
// and rewrites links to it in the folder's unlocked homebrew packs (T68).
func runRename(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack rename", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "packs", "directory holding packs named by id, and whose homebrew packs get their links updated")
	noLinks := fs.Bool("no-links", false, "don't rewrite links (links by the old name keep working anyway)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack rename [--dir DIR] [--no-links] <pack> <kind> <name> <new name>\n\n"+
			"Renames an entity. It keeps its old name as its ref name, so links and version groups that\n"+
			"point at it keep working, and both names find it. Links to it in the unlocked homebrew\n"+
			"packs in DIR are then changed to the new name, unless --no-links.\n\nFlags:")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 4 {
		fs.Usage()
		return fmt.Errorf("need a pack, a kind, a name and a new name")
	}
	path, oldName, newName := packPath(*dir, pos[0]), pos[2], pos[3]
	kind, ok := model.ParseKind(pos[1])
	if !ok {
		return fmt.Errorf("unknown kind %q", pos[1])
	}
	p, err := store.Open(path)
	if err != nil {
		return err
	}
	var found []store.Entity
	for _, e := range p.Entities() {
		if e.Row.Kind == kind && (strings.EqualFold(e.Row.Name, oldName) || strings.EqualFold(e.Row.Ref().Name, oldName)) {
			found = append(found, e)
		}
	}
	switch len(found) {
	case 0:
		return fmt.Errorf("no %s named %q in %s", kind, oldName, path)
	case 1:
	default:
		return fmt.Errorf("%d %ss named %q in %s", len(found), kind, oldName, path)
	}
	ref, shown := found[0].Row.Ref(), found[0].Row.Name
	names := []string{ref.Name}
	if !strings.EqualFold(shown, ref.Name) {
		names = append(names, shown)
	}
	if err := p.Rename(ref, newName); err != nil {
		return err
	}
	n := 0
	if !*noLinks {
		if n, err = p.RewriteLinks(ref, names, newName); err != nil {
			return err
		}
	}
	if err := p.Save(store.Options{}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Renamed %s %q to %q in %s (its ref name stays %q)\n", kind, shown, newName, filepath.Base(path), ref.Name)
	if *noLinks {
		return nil
	}

	changed := map[string]int{}
	if n > 0 {
		changed[filepath.Base(path)] = n
	}
	others, _ := filepath.Glob(filepath.Join(*dir, "*.pack"))
	for _, o := range others {
		if same, _ := filepath.Abs(o); same == mustAbs(path) || !editableHomebrew(o) {
			continue
		}
		q, err := store.Open(o)
		if err != nil {
			fmt.Fprintf(stderr, "tntui-pack rename: %s: %v\n", o, err)
			continue
		}
		m, err := q.RewriteLinks(ref, names, newName)
		if err == nil && m > 0 {
			err = q.Save(store.Options{})
		}
		if err != nil {
			fmt.Fprintf(stderr, "tntui-pack rename: %s: links not updated: %v\n", o, err)
			continue
		}
		if m > 0 {
			changed[filepath.Base(o)] = m
		}
	}
	total, files := 0, make([]string, 0, len(changed))
	for f, m := range changed {
		total += m
		files = append(files, fmt.Sprintf("%s %d", f, m))
	}
	sort.Strings(files)
	if total == 0 {
		fmt.Fprintln(stdout, "No links to update.")
	} else {
		fmt.Fprintf(stdout, "Updated %d links in %d packs: %s\n", total, len(changed), strings.Join(files, ", "))
	}
	return nil
}

func mustAbs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

// editableHomebrew reports whether a pack is homebrew and unlocked, from
// its manifest alone.
func editableHomebrew(path string) bool {
	r, err := pack.Open(path)
	if err != nil {
		return false
	}
	defer r.Close()
	m, err := r.Manifest()
	return err == nil && m.Homebrew() && !m.IsLocked()
}
