package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tntui/internal/catalog"
	"tntui/internal/pack"
)

func runLock(args []string, stdout, stderr io.Writer) error {
	return setLock("lock", true, args, stdout, stderr)
}
func runUnlock(args []string, stdout, stderr io.Writer) error {
	return setLock("unlock", false, args, stdout, stderr)
}

// setLock sets packs' lock marks (T65). A locked pack can't be edited in
// the app; tntui-pack build still rebuilds the packs it made.
func setLock(name string, locked bool, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "packs", "directory holding packs named by id")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: tntui-pack %s [--dir DIR] <pack>...\n\n", name)
		if locked {
			fmt.Fprintln(fs.Output(), "Locks packs, so the app won't edit them in place.")
		} else {
			fmt.Fprintln(fs.Output(), "Unlocks packs, so the app can edit them in place.")
		}
		fmt.Fprintln(fs.Output(), "A pack is an id (looked up in --dir) or a .pack file.\n\nFlags:")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		fs.Usage()
		return fmt.Errorf("no pack given")
	}
	for _, arg := range pos {
		path := packPath(*dir, arg)
		var was bool
		err := pack.EditManifest(path, func(m *pack.Manifest) error {
			was = m.IsLocked()
			m.SetLocked(locked)
			return nil
		})
		if err != nil {
			return err
		}
		catalog.UpdateCache(path) // so the next load doesn't use the old manifest
		state := map[bool]string{true: "locked", false: "unlocked"}[locked]
		if was == locked {
			fmt.Fprintf(stdout, "%s: already %s\n", path, state)
		} else {
			fmt.Fprintf(stdout, "%s: %s\n", path, state)
		}
	}
	return nil
}

// packPath turns a pack argument into a file: a path to an existing file
// or one ending in .pack as given, otherwise dir/<id>.pack.
func packPath(dir, arg string) string {
	if strings.HasSuffix(arg, ".pack") {
		return arg
	}
	if st, err := os.Stat(arg); err == nil && !st.IsDir() {
		return arg
	}
	return filepath.Join(dir, arg+".pack")
}
