package render

import (
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
)

// Style is a set of style roles applied to a piece of text. Roles combine:
// a link inside bold text is Bold|Link.
type Style uint64

// Style roles.
const (
	Bold Style = 1 << iota
	Italic
	Underline
	Strike
	Dim
	Code
	Link    // a followable reference
	Dice    // dice expressions and to-hit bonuses
	Mech    // mechanic labels: "Melee Attack Roll:", "Hit:"
	Name    // an inline entry title: "Multiattack."
	Heading // a section heading (level in Heading1..3)
	Heading2
	Heading3
	Border    // box drawing and rules
	TableHead // table column labels
	Roll      // a table's roll-range cell
	Caption   // a table or list caption
	Note      // asides: placeholders for unshown content, attributions
	Accent    // stat block labels ("Armor Class")

	// Semantic roles (T43): what a span means at the table, one colour
	// each. They come after the roles above, so their colour wins: fire
	// dice are fire-coloured, a spell link is spell-coloured.
	Check        // attack bonuses, DCs, saving throws and checks, recharge
	Action       // action economy: bonus action, reaction, legendary, 3/Day
	LinkSpell    // a link to a spell
	LinkCreature // a link to a creature
	LinkItem     // a link to an item, item property or mastery
	Condition    // a condition or status
	DmgAcid      // damage types, in alphabetical order
	DmgBludgeoning
	DmgCold
	DmgFire
	DmgForce
	DmgLightning
	DmgNecrotic
	DmgPiercing
	DmgPoison
	DmgPsychic
	DmgRadiant
	DmgSlashing
	DmgThunder
	Bar       // a solid bar across the pane, between one stat block and the next
	numStyles = iota
)

var styleNames = [numStyles]string{"b", "i", "u", "s", "dim", "code", "link", "dice", "mech", "name", "h1", "h2", "h3", "border", "th", "roll", "cap", "note", "accent",
	"check", "action", "spell", "creature", "item", "condition",
	"acid", "bludgeoning", "cold", "fire", "force", "lightning", "necrotic", "piercing", "poison", "psychic", "radiant", "slashing", "thunder", "bar"}

// damageTypes lists the damage type words, in the order of their roles.
var damageTypes = [...]string{"acid", "bludgeoning", "cold", "fire", "force", "lightning", "necrotic", "piercing", "poison", "psychic", "radiant", "slashing", "thunder"}

// damageRole returns the role of a damage type word (any case), or 0.
func damageRole(word string) Style {
	for i, d := range damageTypes {
		if strings.EqualFold(word, d) {
			return DmgAcid << i
		}
	}
	return 0
}

// Theme holds every colour and text attribute the renderer uses. Change
// the lipgloss styles to restyle the app; a Style's roles are layered in
// declaration order, so later roles' colours win.
type Theme struct {
	Roles [numStyles]lipgloss.Style
	// Markers renders styles as readable tags ("<b,link>Goblin</>") instead
	// of ANSI escapes. Used by golden tests.
	Markers bool

	mu    sync.Mutex
	cache map[Style]styleCache
}

// styleCache is a combined style and the escape sequence that starts it.
type styleCache struct {
	ls     lipgloss.Style
	prefix string // "" when the style sets nothing visible
}

// DefaultTheme uses the terminal's 16 ANSI colours, so it follows the
// user's light or dark terminal palette. Body text keeps the terminal's
// own colour; each span gets at most one attribute besides its colour.
func DefaultTheme() *Theme {
	s := lipgloss.NewStyle
	c := func(n string) lipgloss.Style { return s().Foreground(lipgloss.Color(n)) }
	t := &Theme{}
	r := &t.Roles
	r[bit(Bold)] = s().Bold(true)
	r[bit(Italic)] = s().Italic(true)
	r[bit(Underline)] = s().Underline(true)
	r[bit(Strike)] = s().Strikethrough(true)
	r[bit(Dim)] = s().Faint(true)
	r[bit(Code)] = s().Foreground(lipgloss.Color("6"))
	r[bit(Link)] = s().Foreground(lipgloss.Color("4"))
	r[bit(Dice)] = s().Foreground(lipgloss.Color("3"))
	r[bit(Mech)] = s().Italic(true)
	r[bit(Name)] = s().Bold(true)
	r[bit(Heading)] = s().Bold(true).Underline(true).Foreground(lipgloss.Color("1"))
	r[bit(Heading2)] = s().Bold(true).Foreground(lipgloss.Color("1"))
	r[bit(Heading3)] = s().Bold(true)
	r[bit(Border)] = s().Foreground(lipgloss.Color("8"))
	r[bit(TableHead)] = s().Bold(true)
	r[bit(Roll)] = s().Foreground(lipgloss.Color("3"))
	r[bit(Caption)] = s().Bold(true)
	r[bit(Note)] = s().Faint(true).Italic(true)
	r[bit(Accent)] = s().Bold(true).Foreground(lipgloss.Color("1"))

	r[bit(Check)] = c("3").Bold(true)
	r[bit(Action)] = c("6")
	r[bit(LinkSpell)] = c("5")
	r[bit(LinkCreature)] = c("2")
	r[bit(LinkItem)] = c("3")
	r[bit(Condition)] = c("9").Bold(true)
	// Physical damage (bludgeoning, piercing, slashing) is the most common
	// and stays in the body colour, so the elements stand out.
	r[bit(DmgAcid)] = c("2")
	r[bit(DmgCold)] = c("14")
	r[bit(DmgFire)] = c("1")
	r[bit(DmgForce)] = c("12")
	r[bit(DmgLightning)] = c("4")
	r[bit(DmgNecrotic)] = c("5")
	r[bit(DmgPoison)] = c("10")
	r[bit(DmgPsychic)] = c("13")
	r[bit(DmgRadiant)] = c("11")
	r[bit(DmgThunder)] = c("6")
	// Reversed rather than a background colour, so it's still a bar without
	// colours ($NO_COLOR).
	r[bit(Bar)] = c("1").Bold(true).Reverse(true)
	return t
}

// MarkerTheme renders styles as readable tags, for tests.
func MarkerTheme() *Theme { return &Theme{Markers: true} }

func bit(s Style) int {
	for i := 0; i < numStyles; i++ {
		if s == 1<<i {
			return i
		}
	}
	panic("not a single style role")
}

// render applies a style to text.
func (t *Theme) render(st Style, text string) string {
	if st == 0 || text == "" {
		return text
	}
	if t.Markers {
		var names []string
		for i := 0; i < numStyles; i++ {
			if st&(1<<i) != 0 {
				names = append(names, styleNames[i])
			}
		}
		return "<" + strings.Join(names, ",") + ">" + text + "</>"
	}
	c := t.cached(st)
	if strings.IndexByte(text, '\t') >= 0 {
		return c.ls.Render(text) // lipgloss expands tabs
	}
	if c.prefix == "" {
		return text
	}
	// lipgloss renders underlined text one character at a time; one
	// sequence for the whole run looks the same and is far cheaper.
	return c.prefix + text + sgrReset
}

const sgrReset = "\x1b[m"

func (t *Theme) style(st Style) lipgloss.Style { return t.cached(st).ls }

func (t *Theme) cached(st Style) styleCache {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c, ok := t.cache[st]; ok {
		return c
	}
	ls := lipgloss.NewStyle()
	for i := 0; i < numStyles; i++ {
		if st&(1<<i) != 0 {
			ls = layer(ls, t.Roles[i])
		}
	}
	c := styleCache{ls: ls}
	if out := ls.Render("x"); out != "x" {
		c.prefix, _, _ = strings.Cut(out, "x")
	}
	if t.cache == nil {
		t.cache = map[Style]styleCache{}
	}
	t.cache[st] = c
	return c
}

// layer applies the attributes set on top to base.
func layer(base, top lipgloss.Style) lipgloss.Style {
	if top.GetBold() {
		base = base.Bold(true)
	}
	if top.GetItalic() {
		base = base.Italic(true)
	}
	if top.GetUnderline() {
		base = base.Underline(true)
	}
	if top.GetStrikethrough() {
		base = base.Strikethrough(true)
	}
	if top.GetFaint() {
		base = base.Faint(true)
	}
	if top.GetReverse() {
		base = base.Reverse(true)
	}
	if c := top.GetForeground(); c != nil && c != (lipgloss.NoColor{}) {
		base = base.Foreground(c)
	}
	if c := top.GetBackground(); c != nil && c != (lipgloss.NoColor{}) {
		base = base.Background(c)
	}
	return base
}

// Legend shows the semantic colours, each in its own style, as lines of
// at most about width cells, for the help overlay.
func (t *Theme) Legend(width int) []string {
	type entry struct {
		text string
		st   Style
	}
	groups := [][]entry{
		{{"dice", Dice}, {"+4 to hit, DC 15, Dexterity saving throw", Check}, {"bonus action, reaction, 3/Day", Action}},
		{{"spell", Link | LinkSpell}, {"creature", Link | LinkCreature}, {"item", Link | LinkItem}, {"condition", Link | Condition}, {"action", Link | Action}, {"other link", Link}},
	}
	var dmg []entry
	for i, d := range damageTypes {
		if st := DmgAcid << i; t.Markers || t.cached(st).prefix != "" {
			dmg = append(dmg, entry{d, st})
		}
	}
	groups = append(groups, dmg)
	var out []string
	for _, g := range groups {
		line, w := "", 0
		for _, e := range g {
			if e.st&Link != 0 {
				e.text = "[" + e.text + "]"
			}
			ew := textWidth(e.text)
			if w > 0 && w+2+ew > width {
				out = append(out, line)
				line, w = "", 0
			}
			if w > 0 {
				line += "  "
				w += 2
			}
			line += t.render(e.st, e.text)
			w += ew
		}
		out = append(out, line)
	}
	return out
}
