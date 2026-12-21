package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/model"
)

// Lore (T51): 5etools keeps each entity's lore ("fluff": ecology, history,
// culture) and pictures in fluff-*.json files, apart from the rules. The
// builder resolves them here and stores each entity's lore in its pack's
// lore section, so a card never decompresses lore it doesn't show.

// fluffProps names the fluff collection that holds each kind's lore, as
// Renderer.<kind>.pGetFluff does.
var fluffProps = map[model.Kind]string{
	model.KindMonster:         "monsterFluff",
	model.KindItem:            "itemFluff",
	model.KindBaseItem:        "itemFluff",
	model.KindMagicVariant:    "itemFluff",
	model.KindSpecies:         "raceFluff",
	model.KindBackground:      "backgroundFluff",
	model.KindSpell:           "spellFluff",
	model.KindFeat:            "featFluff",
	model.KindClass:           "classFluff",
	model.KindSubclass:        "subclassFluff",
	model.KindCondition:       "conditionFluff",
	model.KindDisease:         "diseaseFluff",
	model.KindStatus:          "statusFluff",
	model.KindOptionalFeature: "optionalfeatureFluff",
}

// Fluff holds every fluff entry, _copy resolved, by collection and key.
type Fluff struct {
	byProp map[string]map[string]map[string]any
}

// fluffKey identifies a fluff entry or the entity it belongs to: name and
// source, and for subclasses the short name and class.
func fluffKey(prop string, d map[string]any) string {
	s := func(k string) string { return strings.ToLower(stringOf(d[k])) }
	if prop == "subclassFluff" {
		return s("shortName") + "|" + s("className") + "|" + s("classSource") + "|" + s("source")
	}
	return s("name") + "|" + s("source")
}

// LoadFluff reads every fluff-*.json under dataDir and resolves their
// _copy references (with _mod, as for entities).
func LoadFluff(dataDir string, extra ...Document) (*Fluff, []Problem, error) {
	var files []string
	err := filepath.WalkDir(cmpOr(dataDir, "."), func(path string, d os.DirEntry, err error) error {
		if dataDir == "" {
			return filepath.SkipAll // a homebrew file alone (T76)
		}
		if err != nil {
			return err
		}
		name := d.Name()
		if !d.IsDir() && strings.HasPrefix(name, "fluff-") && strings.HasSuffix(name, ".json") && name != "fluff-index.json" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	f := &Fluff{byProp: map[string]map[string]map[string]any{}}
	var problems []Problem
	var roots []map[string]any
	for _, path := range files {
		root, err := ReadJSON(path)
		if err != nil {
			return nil, nil, err
		}
		roots = append(roots, root)
	}
	for _, d := range extra {
		roots = append(roots, d.Root)
	}
	for _, root := range roots {
		for _, prop := range sortedKeys(root) {
			if !strings.HasSuffix(prop, "Fluff") {
				continue
			}
			m := f.byProp[prop]
			if m == nil {
				m = map[string]map[string]any{}
				f.byProp[prop] = m
			}
			for _, v := range asArray(root[prop]) {
				if d, ok := v.(map[string]any); ok {
					m[fluffKey(prop, d)] = d
				}
			}
		}
	}
	for _, prop := range sortedKeys(f.byProp) {
		m := f.byProp[prop]
		resolving := map[string]bool{}
		var resolve func(key string) error
		resolve = func(key string) error {
			d := m[key]
			c, ok := d["_copy"].(map[string]any)
			if !ok {
				return nil
			}
			if resolving[key] {
				return fmt.Errorf("_copy cycle")
			}
			resolving[key] = true
			baseKey := fluffKey(prop, c)
			base, ok := m[baseKey]
			if !ok {
				return fmt.Errorf("_copy of missing %s %s", prop, baseKey)
			}
			if err := resolve(baseKey); err != nil {
				return err
			}
			if errs := ApplyCopy(model.KindUnknown, base, d); len(errs) > 0 {
				return errs[0]
			}
			delete(d, "_copy")
			return nil
		}
		for _, key := range sortedKeys(m) {
			if err := resolve(key); err != nil {
				d := m[key]
				problems = append(problems, Problem{Stage: "lore", Msg: fmt.Sprintf("%s %s|%s: %v", prop, stringOf(d["name"]), stringOf(d["source"]), err)})
				delete(m[key], "_copy")
			}
		}
	}
	return f, problems, nil
}

// For returns e's lore, or nil. Like Renderer.utils.pGetFluff, an entity
// has lore when it is flagged (hasFluff, hasFluffImages) and its fluff
// collection has an entry of the same name and source. Failing that:
//   - a _versions variant uses its parent's;
//   - a specific magic item (T45) uses its generic variant's, as
//     Renderer.item.pGetFluff does;
//   - a merged subrace (T46) uses its base race's.
func (f *Fluff) For(e *RawEntity, s *Store) *body.Lore {
	if f == nil {
		return nil
	}
	prop := fluffProps[e.Kind]
	m := f.byProp[prop]
	if m == nil {
		return nil
	}
	// Generic magic variants keep their flags (and source) in "inherits".
	flagged := func(d map[string]any) bool {
		in, _ := d["inherits"].(map[string]any)
		return truthy(d["hasFluff"]) || truthy(d["hasFluffImages"]) || truthy(in["hasFluff"]) || truthy(in["hasFluffImages"])
	}
	find := func(x *RawEntity) map[string]any {
		if !flagged(x.Data) {
			return nil
		}
		if prop == "subclassFluff" {
			return m[fluffKey(prop, x.Data)]
		}
		return m[strings.ToLower(stringOf(x.Data["name"])+"|"+x.Source)]
	}
	fl := find(e)
	if fl == nil && e.VersionOf != nil {
		if p, ok := s.Get(*e.VersionOf); ok {
			fl = find(p)
		}
	}
	for _, parent := range []string{"_specGeneric", "_raceParent"} {
		if fl != nil {
			break
		}
		name, src, ok := strings.Cut(stringOf(e.Data[parent]), "|")
		if !ok {
			continue
		}
		// The generic variant's lore under the item's own source first,
		// as 5etools asks for it, then under the generic's.
		for _, source := range []string{e.Source, src} {
			if fl = m[strings.ToLower(name+"|"+source)]; fl != nil {
				break
			}
		}
	}
	if fl == nil {
		return nil
	}
	l := &body.Lore{Entries: entries.FromValue(asArray(fl["entries"]))}
	for _, img := range asArray(fl["images"]) {
		if img != nil {
			l.Images++
		}
	}
	if len(l.Entries) == 0 && l.Images == 0 {
		return nil
	}
	return l
}

func cmpOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
