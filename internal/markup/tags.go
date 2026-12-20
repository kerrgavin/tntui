package markup

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/model"
)

// Class is the broad category of a tag.
type Class uint8

// Tag classes.
const (
	ClassUnknown  Class = iota // not recognised: rendered as its first argument
	ClassStyle                 // formatting around content: b, i, note, color, ...
	ClassLink                  // a reference to another entity or page
	ClassMechanic              // dice, attack and save notation: damage, hit, dc, atk, ...
)

func (c Class) String() string {
	switch c {
	case ClassStyle:
		return "style"
	case ClassLink:
		return "link"
	case ClassMechanic:
		return "mechanic"
	default:
		return "unknown"
	}
}

var styleTags = set("b", "bold", "i", "italic", "u", "underline", "s", "strike", "s2", "strikeDouble",
	"u2", "underlineDouble", "sup", "sub", "kbd", "code", "note", "tip", "color", "highlight",
	"footnote", "style", "font", "help", "unit")

var mechanicTags = set("dice", "autodice", "damage", "hit", "d20", "initiative", "chance", "coinflip",
	"recharge", "ability", "savingThrow", "skillCheck", "scaledice", "scaledamage", "dc",
	"dcYourSpellSave", "hitYourSpellAttack", "atk", "atkr", "h", "m", "hom", "actSave",
	"actSaveSuccess", "actSaveFail", "actSaveFailBy", "actSaveSuccessOrFail", "actTrigger", "actResponse")

// linkKinds maps link tags to the entity kind they reference.
var linkKinds = map[string]model.Kind{
	"creature": model.KindMonster, "legroup": model.KindLegendaryGroup,
	"spell": model.KindSpell, "item": model.KindItem, "feat": model.KindFeat,
	"condition": model.KindCondition, "disease": model.KindDisease, "status": model.KindStatus,
	"variantrule": model.KindVariantRule, "action": model.KindAction,
	"sense": model.KindSense, "skill": model.KindSkill,
	"class": model.KindClass, "subclass": model.KindSubclass,
	"classFeature": model.KindClassFeature, "subclassFeature": model.KindSubclassFeature,
	"itemProperty": model.KindItemProperty, "itemMastery": model.KindItemMastery,
	"optfeature": model.KindOptionalFeature, "race": model.KindSpecies,
	"background": model.KindBackground,
	// Ours, not 5etools' (T86).
	"encounter": model.KindEncounter, "encounterTable": model.KindEncounterTable,
	"lootTable": model.KindLootTable, // T93
}

// ItemPropertyNames maps item property abbreviations ({@itemProperty V|XPHB})
// to the property names the tool uses as entity names. It mirrors itemProperty
// in items-base.json; the item adapter's tests check it covers every
// property there.
var ItemPropertyNames = map[string]string{
	"2H": "Two-Handed", "A": "Ammunition", "AF": "Ammunition", "BF": "Burst Fire",
	"Evo": "Evolving Item", "F": "Finesse", "H": "Heavy", "L": "Light", "LD": "Loading",
	"R": "Reach", "RLD": "Reload", "S": "special", "T": "Thrown", "V": "Versatile",
	"Vst": "Vestige of Divergence",
}

// otherLinkTags link to content the tool does not model (yet). They render
// as text but cannot be followed.
var otherLinkTags = set("deity", "card", "deck", "hazard",
	"trap", "object", "vehicle", "vehupgrade", "language", "table",
	"quickref", "book", "adventure", "filter", "5etools", "link", "reward", "boon", "cult",
	"psionic", "charoption", "recipe", "facility", "cite", "area", "homebrew")

// TagNames returns the tag names of a class, sorted. ClassLink includes
// the tags whose targets the tool doesn't model (they render as text).
func TagNames(c Class) []string {
	var out []string
	switch c {
	case ClassStyle:
		out = keys(styleTags)
	case ClassMechanic:
		out = keys(mechanicTags)
	case ClassLink:
		out = keys(otherLinkTags)
		for n := range linkKinds {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// LinkKind returns the entity kind a link tag references, if the tool
// models it.
func LinkKind(tag string) (model.Kind, bool) {
	k, ok := linkKinds[tag]
	return k, ok
}

// Refs returns the entries of kind k that s links to, in order, each once.
func Refs(s string, k model.Kind) []model.Ref { return RefsOf(s, k) }

// RefsOf returns the entries of the kinds that s links to, in order, each
// once.
func RefsOf(s string, kinds ...model.Kind) []model.Ref {
	var out []model.Ref
	seen := map[string]bool{}
	var walk func(string)
	walk = func(s string) {
		for _, seg := range Parse(s) {
			t, ok := seg.(Tag)
			if !ok {
				continue
			}
			if l, ok := t.Link(); ok && slices.Contains(kinds, l.Ref.Kind) {
				if key := l.Ref.Key(); !seen[key] {
					seen[key] = true
					out = append(out, l.Ref)
				}
				continue
			}
			walk(t.Text) // {@b {@creature …}}
		}
	}
	walk(s)
	return out
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Classify returns the class of a tag name.
func Classify(name string) Class {
	switch {
	case styleTags[name]:
		return ClassStyle
	case mechanicTags[name]:
		return ClassMechanic
	case otherLinkTags[name]:
		return ClassLink
	default:
		if _, ok := linkKinds[name]; ok {
			return ClassLink
		}
		return ClassUnknown
	}
}

// Class returns the tag's class.
func (t Tag) Class() Class { return Classify(t.Name) }

// Link describes the target of a link tag.
type Link struct {
	Tag     string
	Ref     model.Ref // Ref.Kind is KindUnknown for links the tool cannot follow
	Display string    // text to show
}

// Followable reports whether the link targets an entity kind the tool models.
func (l Link) Followable() bool { return l.Ref.Kind.Valid() }

// Link interprets a link tag. ok is false for non-link tags.
func (t Tag) Link() (l Link, ok bool) {
	if t.Class() != ClassLink {
		return Link{}, false
	}
	kind := linkKinds[t.Name] // KindUnknown for otherLinkTags
	a := t.Args()
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	l = Link{Tag: t.Name}
	switch t.Name {
	case "classFeature": // name|className|classSource|level|source|display
		lvl, _ := strconv.Atoi(arg(3))
		l.Ref = model.ClassFeatureRef(arg(0), arg(1), arg(2), lvl, arg(4))
		l.Display = first(arg(5), arg(0))
	case "subclassFeature": // name|className|classSource|subclassShortName|subclassSource|level|source|display
		lvl, _ := strconv.Atoi(arg(5))
		l.Ref = model.SubclassFeatureRef(arg(0), arg(1), arg(2), arg(3), arg(4), lvl, arg(6))
		l.Display = first(arg(7), arg(0))
	case "subclass": // shortName|className|classSource|source|display
		l.Ref = model.SubclassRef(arg(0), arg(1), arg(2), arg(3))
		l.Display = first(arg(4), arg(0))
	case "deity", "card": // name|pantheon-or-set|source|display
		l.Ref = model.Ref{Name: arg(0), Source: arg(2)}
		l.Display = first(arg(3), arg(0))
	case "quickref": // name|source|index|entry|display
		l.Ref = model.Ref{Name: arg(0), Source: arg(1)}
		l.Display = first(arg(4), arg(3), arg(0))
	case "itemProperty": // abbreviation|source|display
		name := arg(0)
		if n, ok := ItemPropertyNames[name]; ok {
			name = n
		}
		l.Ref = model.Ref{Kind: kind, Name: name, Source: first(arg(1), kind.DefaultSource())}
		l.Display = first(arg(2), name)
	case "filter", "link", "5etools", "book", "adventure": // display|target...
		l.Display = arg(0)
	case "area": // text|areaId|flags: "x" shows the text alone, else "area text" ("u": "Area")
		switch {
		case strings.Contains(arg(2), "x"):
			l.Display = arg(0)
		case strings.Contains(arg(2), "u"):
			l.Display = "Area " + arg(0)
		default:
			l.Display = "area " + arg(0)
		}
	default: // name|source|display|others...
		l.Ref = model.Ref{Kind: kind, Name: arg(0), Source: first(arg(1), kind.DefaultSource())}
		l.Display = first(arg(2), arg(0))
	}
	return l, true
}

// first returns the first non-empty string.
func first(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// abilityNames maps 5etools ability abbreviations to full names.
var abilityNames = map[string]string{
	"str": "Strength", "dex": "Dexterity", "con": "Constitution",
	"int": "Intelligence", "wis": "Wisdom", "cha": "Charisma",
}

func abilityName(abv string) string {
	if n, ok := abilityNames[strings.ToLower(strings.TrimSpace(abv))]; ok {
		return n
	}
	return abv
}
