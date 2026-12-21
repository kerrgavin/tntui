package entries

// Node is one element of an entries tree. The concrete types below are the
// complete set; code that walks a tree switches on them and treats anything
// else (there should be nothing else) like Unknown.
type Node interface{ isNode() }

// Nodes is a list of nodes. It is a named type so it can carry the JSON
// encoding (see json.go) that tags each node with its type.
type Nodes []Node

// Text is a run of prose that may contain inline {@tag ...} markup. Tags are
// parsed at render time by package markup.
type Text string

// EntriesStyle distinguishes the flavours of named containers.
type EntriesStyle uint8

// Entries styles.
const (
	StylePlain        EntriesStyle = iota // "entries", or an untyped {name, entries}
	StyleSection                          // "section": a top-level chapter-like heading
	StyleInline                           // "inline" / "inlineBlock": children run together
	StyleOptions                          // "options": a set of choices
	StyleVariantInner                     // "variantInner"
	StyleVariantSub                       // "variantSub"
)

// Entries is a container with an optional name, e.g. a named trait paragraph
// ("Nimble Escape. ...") or a sub-section.
type Entries struct {
	Style    EntriesStyle `json:"style,omitempty"`
	Name     string       `json:"name,omitempty"`
	Count    int          `json:"count,omitempty"` // StyleOptions: how many to choose, 0 if unspecified
	Children Nodes        `json:"children,omitempty"`
}

// InsetStyle distinguishes boxed sidebars.
type InsetStyle uint8

// Inset styles.
const (
	InsetPlain     InsetStyle = iota // "inset": a sidebar
	InsetReadAloud                   // "insetReadaloud": boxed text read to players
	InsetVariant                     // "variant": a variant-rule sidebar
)

// Inset is a boxed sidebar.
type Inset struct {
	Style    InsetStyle `json:"style,omitempty"`
	Name     string     `json:"name,omitempty"`
	Children Nodes      `json:"children,omitempty"`
}

// Quote is a quotation with optional attribution.
type Quote struct {
	Children Nodes  `json:"children,omitempty"`
	By       string `json:"by,omitempty"`
	From     string `json:"from,omitempty"`
}

// List is a bulleted (or styled) list. Items are usually Text or ListItem.
type List struct {
	Name    string `json:"name,omitempty"`
	Style   string `json:"style,omitempty"`   // 5etools list style, e.g. "list-hang-notitle"; "" for bullets
	Columns int    `json:"columns,omitempty"` // suggested column count, 0 if unspecified
	Items   Nodes  `json:"items,omitempty"`
}

// ListItem is a named list entry ("item" or "itemSub").
type ListItem struct {
	Name     string `json:"name,omitempty"`
	Sub      bool   `json:"sub,omitempty"` // itemSub: a nested, indented item
	Children Nodes  `json:"children,omitempty"`
}

// Table is a table. Each row is a list of cells; a cell is any Node, most
// often Text, RollCell, Dice or Bonus.
type Table struct {
	Caption   string   `json:"caption,omitempty"`
	ColLabels []string `json:"colLabels,omitempty"`
	ColStyles []string `json:"colStyles,omitempty"` // 5etools column classes, e.g. "col-2 text-center"
	Rows      []Nodes  `json:"rows,omitempty"`
	Footnotes Nodes    `json:"footnotes,omitempty"`
}

// RollCell is a table cell keyed by a die roll, e.g. "1" or "2–5".
type RollCell struct {
	Min   int   `json:"min,omitempty"` // equal to Max for an exact roll
	Max   int   `json:"max,omitempty"`
	Pad   bool  `json:"pad,omitempty"`
	Entry Nodes `json:"entry,omitempty"`
}

// DiceTerm is one term of a dice expression: Number d Faces + Modifier.
type DiceTerm struct {
	Number   int `json:"n,omitempty"`
	Faces    int `json:"f,omitempty"`
	Modifier int `json:"m,omitempty"`
}

// Dice is a dice expression in a table cell, e.g. 1d6.
type Dice struct {
	Terms []DiceTerm `json:"terms,omitempty"`
}

// Bonus is a numeric bonus in a table cell, e.g. +2, or +10 ft. for speed.
type Bonus struct {
	Value int  `json:"value,omitempty"`
	Speed bool `json:"speed,omitempty"`
}

// RefEntry embeds another entity's content by reference, e.g. a class
// feature or optional feature. Tag is the 5etools tag name ("classFeature",
// "subclassFeature", "optionalfeature", "feat"); Target is the raw ref
// string in that tag's pipe format.
type RefEntry struct {
	Tag    string `json:"tag,omitempty"`
	Target string `json:"target,omitempty"`
	Name   string `json:"name,omitempty"` // optional display-name override
}

// Image is a picture. Terminals render it as a placeholder.
type Image struct {
	Href   string `json:"href,omitempty"` // internal path or external URL
	Title  string `json:"title,omitempty"`
	Credit string `json:"credit,omitempty"`
}

// Statblock embeds another entity's stat block by reference.
type Statblock struct {
	Tag    string `json:"tag,omitempty"` // e.g. "creature", "item"
	Name   string `json:"name,omitempty"`
	Source string `json:"source,omitempty"`
}

// Rule is a horizontal rule ({"type": "hr"}).
type Rule struct{}

// AbilityFormula is a computed line such as "Spell save DC = 8 + your
// proficiency bonus + your Wisdom modifier".
type AbilityFormula struct {
	Name       string   `json:"name,omitempty"`
	Attributes []string `json:"attributes,omitempty"` // ability abbreviations, e.g. ["wis"]
	Attack     bool     `json:"attack,omitempty"`     // abilityAttackMod rather than abilityDc
}

// Link is a hyperlink.
type Link struct {
	Text string `json:"text,omitempty"`
	Href string `json:"href,omitempty"`
}

// SpellUses is a group of spells usable a number of times, e.g. "3/day each".
type SpellUses struct {
	Freq   string   `json:"freq"` // daily, rest, restLong, recharge, legendary, charges, weekly, ...
	Key    string   `json:"key"`  // 5etools key: "1", "1e" (each), "3e", ...
	Spells []string `json:"spells,omitempty"`
}

// SpellLevel is a group of spells at one spell level, with slots.
type SpellLevel struct {
	Level  int      `json:"level"`
	Slots  int      `json:"slots,omitempty"`
	Lower  int      `json:"lower,omitempty"` // lowest level for "1st–5th level" style groups; 0 if unused
	Spells []string `json:"spells,omitempty"`
}

// Spellcasting is a spellcasting trait or action, used both inside entries
// and in monster stat blocks. Spell strings contain {@spell} tags.
type Spellcasting struct {
	Name      string       `json:"name,omitempty"`
	Header    Nodes        `json:"header,omitempty"`
	Footer    Nodes        `json:"footer,omitempty"`
	Ability   string       `json:"ability,omitempty"`   // "int", "wis", "cha", ...
	DisplayAs string       `json:"displayAs,omitempty"` // where a stat block shows it: "", "action", "bonus", "reaction", "legendary"
	Hidden    []string     `json:"hidden,omitempty"`
	Will      []string     `json:"will,omitempty"`
	Ritual    []string     `json:"ritual,omitempty"`
	Uses      []SpellUses  `json:"uses,omitempty"`   // sorted by Freq then Key, for deterministic output
	Levels    []SpellLevel `json:"levels,omitempty"` // sorted by Level
}

// Unknown preserves a node type the decoder does not model.
type Unknown struct {
	Type string `json:"type,omitempty"`
	Raw  string `json:"raw,omitempty"` // the node re-encoded as JSON
}

func (Text) isNode()           {}
func (Entries) isNode()        {}
func (Inset) isNode()          {}
func (Quote) isNode()          {}
func (List) isNode()           {}
func (ListItem) isNode()       {}
func (Table) isNode()          {}
func (RollCell) isNode()       {}
func (Dice) isNode()           {}
func (Bonus) isNode()          {}
func (RefEntry) isNode()       {}
func (Image) isNode()          {}
func (Statblock) isNode()      {}
func (AbilityFormula) isNode() {}
func (Link) isNode()           {}
func (Spellcasting) isNode()   {}
func (Unknown) isNode()        {}
func (Rule) isNode()           {}
