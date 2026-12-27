// Command tntui is the DM lookup terminal app.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	rdebug "runtime/debug"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"tntui/internal/catalog"
	"tntui/internal/character"
	"tntui/internal/contexts"
	"tntui/internal/settings"
	"tntui/internal/tui"
	"tntui/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("tntui", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print the version and exit")
	packs := flags.String("packs", defaultPacks(), "directory of data packs (default: $TNTUI_PACKS, else ./packs, the installed packs or ./srd-packs)")
	charDir, _ := character.DefaultDir()
	chars := flags.String("characters", charDir, "directory of character files (default: $TNTUI_CHARACTERS, else characters in tntui's data folder)")
	debug := flags.Bool("debug", false, "show load times and warnings in the status bar")
	noColor := flags.Bool("no-color", false, "no colours, only bold and italic (as with $NO_COLOR)")
	resetSettings := flags.Bool("reset-settings", false, "forget the remembered edition and sources (start from defaults)")
	noScripts := flags.Bool("no-scripts", false, "don't run the Lua in packs, the books' included: sheets then leave out what features do")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	character.NoScripts = *noScripts
	if *showVersion {
		fmt.Fprintln(stdout, "tntui", version.Version)
		return 0
	}

	// The edition and sources remembered from last time (T44).
	settingsPath, pathErr := settings.Path()
	if *resetSettings && pathErr == nil {
		if err := os.Remove(settingsPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(stderr, "tntui: -reset-settings:", err)
			return 1
		}
	}

	// The usual mistake (no packs built yet) is caught before the screen
	// is taken over; it costs one directory listing.
	if m, _ := filepath.Glob(filepath.Join(*packs, "*.pack")); len(m) == 0 {
		fmt.Fprintf(stderr, "tntui: no data packs in %s.\n\nThe source comes with packs of the SRD, in srd-packs/: run tntui from its folder, or\ninstall them with make install. Point at other packs with -packs DIR (or $TNTUI_PACKS).\n", *packs)
		return 1
	}

	// Load while the terminal is being set up (see boot). The collector
	// is off until the first frame is out: loading allocates a ~30 MB
	// heap from nothing, and collecting along the way cost ~10 ms (T41).
	gcPercent := rdebug.SetGCPercent(-1)
	start := time.Now()
	ready := make(chan loaded, 1)
	go func() {
		cat, err := catalog.Load(*packs)
		if err == nil && cat.Len() == 0 {
			err = errors.New("the packs in " + *packs + " hold no entities")
		}
		if err != nil {
			rdebug.SetGCPercent(gcPercent)
			ready <- loaded{err: err}
			return
		}
		var notes []string
		notes = append(notes, cat.Skipped...) // e.g. a pack from a newer tntui (T61)
		if pathErr == nil {
			s, err := settings.Load(settingsPath)
			if err != nil {
				notes = append(notes, fmt.Sprintf("settings ignored (%s): %v", settingsPath, err))
			}
			settings.Apply(cat, s) // before the search index is built
		}
		loadTime := time.Since(start)
		newEnv := func(cat *catalog.Catalog) *contexts.Env {
			env := contexts.NewEnv(cat)
			env.CharacterDir = *chars
			return env
		}
		env := newEnv(cat)
		indexTime := time.Since(start) - loadTime
		app := tui.New(contexts.Registry(env))
		if pathErr == nil {
			app.SaveFilters = func() error { return settings.Save(settingsPath, settings.FromCatalog(app.Catalog())) }
		}
		// Packs added, removed or changed while running (or since the
		// catalog cache was written) are reloaded in place (T67).
		app.Reload = func(old *catalog.Catalog, changed []string) (*tui.Registry, error) {
			cat, err := old.Reload(changed)
			if err != nil {
				return nil, err
			}
			return contexts.Registry(newEnv(cat)), nil
		}
		app.Watch = 2 * time.Second
		if *debug {
			app.Debug = true
			msg := fmt.Sprintf("%d entities from %d packs: load %s, index %s", cat.Len(), len(cat.Packs), ms(loadTime), ms(indexTime))
			if n := len(cat.Warnings); n > 0 {
				msg += fmt.Sprintf(", %d warnings", n)
			}
			if n := len(cat.Orphans()); n > 0 {
				msg += fmt.Sprintf(", %d orphans", n)
			}
			notes = append(notes, msg)
		}
		if len(notes) > 0 {
			app.Startup = tui.Status(strings.Join(notes, " · "))
		}
		app.Started = start
		ready <- loaded{app: app}
		// The collector stays off until the first frame is out.
		time.Sleep(100 * time.Millisecond)
		rdebug.SetGCPercent(gcPercent)
	}()
	b := &boot{ready: ready}
	opts := []tea.ProgramOption{tea.WithFPS(120)}
	if *noColor {
		// $NO_COLOR is honoured by Bubble Tea's own profile detection.
		opts = append(opts, tea.WithColorProfile(colorprofile.Ascii))
	}
	prog := tea.NewProgram(b, opts...)
	_, err := prog.Run()
	if b.app != nil {
		defer b.app.Catalog().Close()
	}
	switch {
	case b.err != nil:
		fmt.Fprintln(stderr, "tntui:", b.err)
		return 1
	case err != nil:
		fmt.Fprintln(stderr, "tntui:", err)
		return 1
	}
	return 0
}

// defaultPacks is $TNTUI_PACKS, else the first of these that holds packs:
// ./packs, the packs `make install` puts in $XDG_DATA_HOME/tntui/packs, and
// ./srd-packs, which comes with the source.
func defaultPacks() string {
	if d := os.Getenv("TNTUI_PACKS"); d != "" {
		return d
	}
	dirs := []string{"packs"}
	data := os.Getenv("XDG_DATA_HOME")
	if home, err := os.UserHomeDir(); data == "" && err == nil {
		data = filepath.Join(home, ".local", "share")
	}
	if data != "" {
		dirs = append(dirs, filepath.Join(data, "tntui", "packs"))
	}
	for _, d := range append(dirs, "srd-packs") {
		if m, _ := filepath.Glob(filepath.Join(d, "*.pack")); len(m) > 0 {
			return d
		}
	}
	return "packs"
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }
