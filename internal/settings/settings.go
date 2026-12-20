// Package settings keeps the user's filter choices between runs (T44):
// the edition shown, the sources turned off, and whether the user's own
// versions of entries come first (T73). The file is plain text,
//
//	# tntui settings
//	edition = 2024
//	disabled = CoS, ToA
//	versions = mine
//
// It stores the disabled sources rather than the enabled ones, so a pack
// added later starts out on.
package settings

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tntui/internal/catalog"
	"tntui/internal/model"
)

// Settings are the remembered choices.
type Settings struct {
	Edition  model.Edition // EditionUnknown: both
	Disabled []string      // top-level source ids, as the catalog spells them
	// BookFirst turns off "prefer my versions": "versions = book". The
	// zero value, and a file without the key, prefer them.
	BookFirst bool
}

// Path is the settings file: $XDG_CONFIG_HOME/tntui/settings, by default
// ~/.config/tntui/settings.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tntui", "settings"), nil
}

var editionNames = map[model.Edition]string{
	model.EditionUnknown: "both",
	model.EditionOne:     "2024",
	model.EditionClassic: "2014",
}

// Load reads the settings at path. A missing file gives the defaults and
// no error; an unreadable or malformed one gives the defaults and an
// error saying why.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	return Parse(data)
}

// Parse reads the file format. Unknown keys are ignored, so an older
// version of tntui can read a newer file.
func Parse(data []byte) (Settings, error) {
	var s Settings
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return Settings{}, fmt.Errorf("line %d: want key = value: %q", n, line)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "edition":
			e, ok := parseEdition(v)
			if !ok {
				return Settings{}, fmt.Errorf("line %d: edition %q: want both, 2024 or 2014", n, v)
			}
			s.Edition = e
		case "versions":
			switch strings.ToLower(v) {
			case "mine":
				s.BookFirst = false
			case "book":
				s.BookFirst = true
			default:
				return Settings{}, fmt.Errorf("line %d: versions %q: want mine or book", n, v)
			}
		case "disabled":
			for _, id := range strings.Split(v, ",") {
				if id = strings.TrimSpace(id); id != "" {
					s.Disabled = append(s.Disabled, id)
				}
			}
		}
	}
	return s, sc.Err()
}

func parseEdition(v string) (model.Edition, bool) {
	for e, name := range editionNames {
		if strings.EqualFold(v, name) {
			return e, true
		}
	}
	return 0, false
}

// Format writes the file format.
func (s Settings) Format() []byte {
	var b bytes.Buffer
	b.WriteString("# tntui settings: the e key and :sources change these.\n")
	fmt.Fprintf(&b, "edition = %s\n", editionNames[s.Edition])
	fmt.Fprintf(&b, "disabled = %s\n", strings.Join(s.Disabled, ", "))
	versions := "mine"
	if s.BookFirst {
		versions = "book"
	}
	fmt.Fprintf(&b, "versions = %s\n", versions)
	return b.Bytes()
}

// Save writes the settings atomically, creating the directory.
func Save(path string, s Settings) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(s.Format())
	if err := errors.Join(werr, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// Apply sets the catalog's edition and enabled sources. Source ids the
// catalog doesn't know (their pack is gone) are ignored.
func Apply(cat *catalog.Catalog, s Settings) {
	off := map[string]bool{}
	for _, id := range s.Disabled {
		off[strings.ToLower(id)] = true
	}
	var on []string // nil: all
	if len(off) > 0 {
		on = []string{}
		for _, src := range cat.TopSources() {
			if !off[strings.ToLower(src.ID)] {
				on = append(on, src.ID)
			}
		}
		if len(on) == len(cat.TopSources()) {
			on = nil // none of the disabled ids is loaded
		}
	}
	cat.SetPreferMine(!s.BookFirst)
	if on == nil && s.Edition == cat.Edition() && len(FromCatalog(cat).Disabled) == 0 {
		return // already so (a fresh catalog with default settings): skip the recompute
	}
	cat.SetFilter(on, s.Edition)
}

// FromCatalog returns the catalog's current choices.
func FromCatalog(cat *catalog.Catalog) Settings {
	s := Settings{Edition: cat.Edition(), BookFirst: !cat.PreferMine()}
	for _, src := range cat.TopSources() {
		if !cat.SourceEnabled(src.ID) {
			s.Disabled = append(s.Disabled, src.ID)
		}
	}
	slices.SortFunc(s.Disabled, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return s
}
