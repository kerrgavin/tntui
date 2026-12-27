package character

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"tntui/internal/catalog"
	"tntui/internal/model"
)

// The format's name, and the newest version this tntui reads and writes.
// Raise the version only when an older tntui would misread a file; it
// keeps top-level keys it doesn't know (Character.Extra).
const (
	FormatName    = "tntui-character"
	FormatVersion = 1
)

// Errors that say why a file can't be opened.
var (
	ErrNotCharacter = errors.New("not a tntui character file")
	ErrNewer        = errors.New("made with a newer tntui")
)

const fileComment = `# A tntui character. Everything down to "sources" is the header: what the
# character is and the books it uses. Edit it here or in the app.
`

// New returns an empty level 1 character.
func New(name, rules string) *Character {
	c := &Character{Format: FormatName, Version: FormatVersion, Name: name, Rules: rules}
	for i := range c.Abilities {
		c.Abilities[i] = 10
	}
	return c
}

// Parse reads a character file. Values out of range are brought into it,
// so whatever loads can be worked with.
func Parse(data []byte) (*Character, error) {
	// The header first: a newer format may not fit this one's fields.
	var head struct {
		Format  string `yaml:"format"`
		Version int    `yaml:"version"`
	}
	if err := yaml.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotCharacter, err)
	}
	if head.Format != FormatName {
		return nil, ErrNotCharacter
	}
	if head.Version > FormatVersion {
		return nil, fmt.Errorf("%w (format %d; this one reads up to %d)", ErrNewer, head.Version, FormatVersion)
	}
	c := New("", "")
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, err
	}
	c.normalize()
	return c, nil
}

// normalize brings hand-edited values into range.
func (c *Character) normalize() {
	c.Format, c.Version = FormatName, FormatVersion
	if c.Name = strings.TrimSpace(c.Name); c.Name == "" {
		c.Name = "Unnamed"
	}
	if c.Rules != "2014" {
		c.Rules = "2024"
	}
	left := 20
	for i := range c.Classes {
		cl := &c.Classes[i]
		cl.Level = clamp(cl.Level, min(1, left), left)
		left -= cl.Level
		cl.HitDie = clamp(cl.HitDie, 0, 20)
		if len(cl.HP) > cl.Level {
			cl.HP = cl.HP[:cl.Level]
		}
		for j := range cl.HP {
			cl.HP[j] = clamp(cl.HP[j], 0, 20)
		}
	}
	c.Classes = slices.DeleteFunc(c.Classes, func(cl Class) bool { return cl.Level < 1 })
	for i := range c.Abilities {
		c.Abilities[i] = clamp(c.Abilities[i], 1, 30)
		c.Origin[i] = clamp(c.Origin[i], -10, 10)
		c.Increases[i] = clamp(c.Increases[i], -10, 20)
	}
	for i := range c.Equipment {
		c.Equipment[i].Count = clamp(c.Equipment[i].Count, 0, 1_000_000)
	}
	for i := range c.Companions {
		x := &c.Companions[i]
		x.Level, x.HP = clamp(x.Level, 0, 9), clamp(x.HP, 0, 9999)
		x.Damage, x.TempHP = clamp(x.Damage, 0, 9999), clamp(x.TempHP, 0, 9999)
	}
	p := &c.Play
	p.Damage, p.TempHP = clamp(p.Damage, 0, 10_000), clamp(p.TempHP, 0, 10_000)
	p.PactSlots, p.Exhaustion = clamp(p.PactSlots, 0, 20), clamp(p.Exhaustion, 0, 6)
	p.tidyRemembered()
	p.DeathSuccess, p.DeathFailure = clamp(p.DeathSuccess, 0, 3), clamp(p.DeathFailure, 0, 3)
	c.Level = c.TotalLevel()
}

func clamp(n, lo, hi int) int { return max(min(n, hi), lo) }

// Encode writes the file, with the header brought up to date. cat names the
// books; without it, those already in the header keep their names.
func (c *Character) Encode(cat *catalog.Catalog) ([]byte, error) {
	c.normalize()
	c.Summary, c.Sources = c.Describe(), c.sources(cat)
	var b bytes.Buffer
	b.WriteString(fileComment)
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(c), enc.Close()); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Describe is the character in a few words: "Dwarf Fighter 5", or
// "Elf Fighter 3 / Wizard 2".
func (c *Character) Describe() string {
	var cls []string
	for _, cl := range c.Classes {
		cls = append(cls, fmt.Sprintf("%s %d", RefName(cl.Class), cl.Level))
	}
	return strings.TrimSpace(RefName(c.Species) + " " + strings.Join(cls, " / "))
}

// sources lists the books the character's entries come from.
func (c *Character) sources(cat *catalog.Catalog) []Source {
	var out []Source
	for _, r := range c.Refs() {
		if slices.ContainsFunc(out, func(s Source) bool { return strings.EqualFold(s.ID, r.Source) }) {
			continue
		}
		s := Source{ID: r.Source}
		if i := slices.IndexFunc(c.Sources, func(s Source) bool { return strings.EqualFold(s.ID, r.Source) }); i >= 0 {
			s = c.Sources[i]
		}
		if cat != nil {
			if info, ok := cat.Source(r.Source); ok {
				s = Source{ID: info.ID, Name: info.Name, Homebrew: info.Homebrew()}
			}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Source) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Report is how much of a character the loaded packs can show.
type Report struct {
	Missing []Source    // books none of whose entries it uses could be found
	Refs    []model.Ref // every entry that couldn't be found
}

// Full reports whether everything was found.
func (r Report) Full() bool { return len(r.Refs) == 0 }

// Check looks up everything the character refers to. An SRD pack stands in
// for the books it covers, so what counts is the entries, not the books.
func (c *Character) Check(cat *catalog.Catalog) Report {
	var rep Report
	found := map[string]bool{}
	for _, r := range c.Refs() {
		if _, ok := cat.Resolve(r); ok {
			found[strings.ToLower(r.Source)] = true
		} else {
			rep.Refs = append(rep.Refs, r)
		}
	}
	for _, r := range rep.Refs {
		id := strings.ToLower(r.Source)
		if found[id] {
			continue
		}
		found[id] = true // once
		s := Source{ID: r.Source}
		if i := slices.IndexFunc(c.Sources, func(s Source) bool { return strings.EqualFold(s.ID, r.Source) }); i >= 0 {
			s = c.Sources[i]
		}
		rep.Missing = append(rep.Missing, s)
	}
	return rep
}

// BookRef is the reference to keep in a file for an entity: its own, or for
// an SRD pack's copy the book's, which every tntui finds whether it has the
// book or the SRD.
func BookRef(cat *catalog.Catalog, id catalog.EntityID) model.Ref {
	e := cat.Entity(id)
	if len(e.Row.SameAs) > 0 && slices.Contains(e.Pack.Manifest.SRDOf, e.Row.SameAs[0].Source) {
		return e.Row.SameAs[0]
	}
	return e.Ref()
}

// Scores are six ability scores or increases, written {str: 15, dex: 14, …}
// without the zeros.
type Scores [6]int

// IsZero makes omitempty leave out scores that are all 0.
func (s Scores) IsZero() bool { return s == Scores{} }

// Total is their sum.
func (s Scores) Total() int {
	n := 0
	for _, v := range s {
		n += v
	}
	return n
}

// MarshalYAML implements yaml.Marshaler.
func (s Scores) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	for i, v := range s {
		if v != 0 {
			var val yaml.Node
			if err := val.Encode(v); err != nil {
				return nil, err
			}
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: Abilities[i]}, &val)
		}
	}
	return n, nil
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (s *Scores) UnmarshalYAML(n *yaml.Node) error {
	var m map[string]int
	if err := n.Decode(&m); err != nil {
		return err
	}
	for k, v := range m {
		i := slices.Index(Abilities[:], strings.ToLower(k))
		if i < 0 {
			return fmt.Errorf("line %d: %q isn't an ability: want str, dex, con, int, wis or cha", n.Line, k)
		}
		s[i] = v
	}
	return nil
}
