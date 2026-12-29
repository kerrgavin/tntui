package character

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"tntui/internal/catalog"
)

// Ext is what character files end in.
const Ext = ".yaml"

// maxFile is the largest file read: far more than any character needs.
const maxFile = 4 << 20

// ErrChanged is returned by Save when the file was changed by something
// else since it was read. The entry then holds what's in the file.
var ErrChanged = errors.New("changed on disk since it was opened: showing that version")

// DefaultDir is $TNTUI_CHARACTERS, else characters in tntui's data folder
// ($XDG_DATA_HOME/tntui, by default ~/.local/share/tntui).
func DefaultDir() (string, error) {
	if d := os.Getenv("TNTUI_CHARACTERS"); d != "" {
		return d, nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "tntui", "characters"), nil
}

// Store is a folder of character files.
type Store struct {
	Dir     string
	Entries []*Entry // by name
	Err     error    // why the folder couldn't be read
}

// Entry is one file: a character, or why it can't be opened.
type Entry struct {
	Path  string
	C     *Character
	Err   error
	stamp stamp
}

type stamp struct {
	mod  time.Time
	size int64
}

func stampOf(path string) (stamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		return stamp{}, err
	}
	return stamp{st.ModTime(), st.Size()}, nil
}

// Title is the character's name, or the file's when it can't be opened.
func (e *Entry) Title() string {
	if e.C != nil {
		return e.C.Name
	}
	return filepath.Base(e.Path)
}

// read loads the file again.
func (e *Entry) read(st stamp) {
	e.stamp, e.C, e.Err = st, nil, nil
	if st.size > maxFile {
		e.Err = fmt.Errorf("%w: too large", ErrNotCharacter)
		return
	}
	data, err := os.ReadFile(e.Path)
	if err != nil {
		e.Err = err
		return
	}
	e.C, e.Err = Parse(data)
}

// Sync reads the files that were added or changed and drops those gone,
// reporting whether there were any. It's cheap when nothing changed.
// Entries keep their identity.
func (s *Store) Sync() bool {
	if s.Dir == "" {
		return false
	}
	files, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	s.Err = err
	changed := false
	seen := map[string]bool{}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Name()))
		if ext != Ext && ext != ".yml" || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		path := filepath.Join(s.Dir, f.Name())
		if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
			continue // a folder, or a pipe that would never end
		}
		st, err := stampOf(path)
		if err != nil {
			continue
		}
		seen[path] = true
		e := s.find(path)
		if e == nil {
			e = &Entry{Path: path}
			s.Entries = append(s.Entries, e)
		} else if e.stamp == st {
			continue
		}
		e.read(st)
		changed = true
	}
	if err == nil {
		n := len(s.Entries)
		s.Entries = slices.DeleteFunc(s.Entries, func(e *Entry) bool { return !seen[e.Path] })
		changed = changed || len(s.Entries) != n
	}
	if changed {
		s.sort()
	}
	return changed
}

func (s *Store) sort() {
	slices.SortStableFunc(s.Entries, func(a, b *Entry) int {
		if n := strings.Compare(strings.ToLower(a.Title()), strings.ToLower(b.Title())); n != 0 {
			return n
		}
		return strings.Compare(a.Path, b.Path)
	})
}

func (s *Store) find(path string) *Entry {
	for _, e := range s.Entries {
		if e.Path == path {
			return e
		}
	}
	return nil
}

// Create writes c to a new file named after it.
func (s *Store) Create(c *Character, cat *catalog.Catalog) (*Entry, error) {
	if s.Dir == "" {
		return nil, errors.New("no folder for characters")
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return nil, err
	}
	base := slug(c.Name)
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name += "-" + strconv.Itoa(n)
		}
		path := filepath.Join(s.Dir, name+Ext)
		if _, err := os.Lstat(path); err == nil {
			continue // another character of that name
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		e := &Entry{Path: path, C: c}
		if err := e.write(cat); err != nil {
			return nil, err
		}
		s.Entries = append(s.Entries, e)
		s.sort()
		return e, nil
	}
}

// slug is a name as a file name: "Tordek Ironfist" → "tordek-ironfist".
func slug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() > 60 {
			break
		}
	}
	if s := strings.Trim(b.String(), "-"); s != "" {
		return s
	}
	return "character"
}

// Save writes e's character back to its file, unless the file was changed
// meanwhile (ErrChanged).
func (s *Store) Save(e *Entry, cat *catalog.Catalog) error {
	if e.C == nil {
		return e.Err
	}
	if st, err := stampOf(e.Path); err == nil && st != e.stamp {
		e.read(st)
		s.sort()
		return ErrChanged
	}
	err := e.write(cat)
	s.sort()
	return err
}

// write replaces the file in one step, so a failure leaves the old one.
func (e *Entry) write(cat *catalog.Catalog) error {
	data, err := e.C.Encode(cat)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(e.Path), ".character-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Chmod(0o644), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), e.Path); err != nil {
		return err
	}
	e.stamp, err = stampOf(e.Path)
	return err
}

// Backup copies e's file to <file>.bak, before changes that take choices
// apart (the builder, a new level).
func (s *Store) Backup(e *Entry) error {
	data, err := os.ReadFile(e.Path)
	if err != nil {
		return err
	}
	return os.WriteFile(e.Path+".bak", data, 0o644)
}

// Delete takes e out of the list. Its file is renamed to <file>.deleted
// rather than removed, so it can be put back by hand.
func (s *Store) Delete(e *Entry) error {
	to := e.Path + ".deleted"
	for n := 2; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
			break
		}
		to = e.Path + ".deleted-" + strconv.Itoa(n)
	}
	if err := os.Rename(e.Path, to); err != nil {
		return err
	}
	s.Entries = slices.DeleteFunc(s.Entries, func(x *Entry) bool { return x == e })
	return nil
}
