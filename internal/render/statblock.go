package render

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/textutil"
)

// StatBlockOptions configures a monster stat block.
type StatBlockOptions struct {
	// Edition picks the layout: EditionOne gives the 2024 layout (AC and
	// initiative on one line, saves in the ability table, combined
	// immunities, gear); anything else the 2014 layout.
	Edition model.Edition
	// LegendaryGroup, when loaded, adds lair actions and regional effects.
	LegendaryGroup *body.LegendaryGroup
}

// StatBlock renders a monster.
func (r *Renderer) StatBlock(m *body.Monster, opt StatBlockOptions, width int) Doc {
	return Finish(r.StatBlockLines(m, opt, width), r.theme())
}

// StatBlockLines lays out a monster as lines. Wording follows 5etools'
// renderer (render.js Renderer.monster, parser.js) for the chosen style.
func (r *Renderer) StatBlockLines(m *body.Monster, opt StatBlockOptions, width int) []Line {
	if width < 1 || m == nil {
		return nil
	}
	sb := statBlock{r: r, m: m, one: opt.Edition == model.EditionOne, w: width}
	sb.header()
	sb.rule()
	sb.core()
	sb.rule()
	sb.abilities()
	sb.rule()
	sb.details()
	sb.sections(opt.LegendaryGroup)
	if t := treasureText(m); t != "" {
		sb.rule()
		sb.field("Treasure", t)
	}
	return sb.out
}

type statBlock struct {
	r   *Renderer
	m   *body.Monster
	one bool // 2024 layout
	w   int
	out []Line
}

func (s *statBlock) add(lines ...Line) { s.out = append(s.out, lines...) }

func (s *statBlock) rule() { s.add(TextLine(strings.Repeat("─", s.w), Border)) }

// field adds "Label value" with a hanging indent. value is 5etools markup.
func (s *statBlock) field(label, value string) {
	if value == "" {
		return
	}
	segs := []Seg{{Text: label, Style: Accent}, {Text: " "}}
	segs = append(segs, s.r.Inline(value, 0)...)
	s.add(hang(segs, s.w, 2)...)
}

// damageField is field for a list of damage types, each in its colour.
func (s *statBlock) damageField(label, value string) {
	if value == "" {
		return
	}
	segs := []Seg{{Text: label, Style: Accent}, {Text: " "}}
	segs = append(segs, markDamageWords(s.r.Inline(value, 0))...)
	s.add(hang(segs, s.w, 2)...)
}

// hang wraps segs with continuation lines indented by ind.
func hang(segs []Seg, width, ind int) []Line {
	lines := Wrap(segs, max(width-ind, 1))
	return prefixed(lines, Line{}, TextLine(strings.Repeat(" ", ind), 0))
}

func (s *statBlock) header() {
	s.add(Wrap(s.r.Inline(s.m.Name, Accent|Bold), s.w)...)
	s.add(Wrap(s.r.Inline(typeLine(s.m), Italic), s.w)...)
}

func (s *statBlock) core() {
	m := s.m
	ac := acText(m.AC)
	if ac == "" {
		ac = "—"
	}
	hpLabel := "Hit Points"
	if s.one {
		hpLabel = "HP"
	}
	if m.HP.IsTemporary {
		hpLabel = "Temporary Hit Points"
	}
	if s.one {
		// "AC 15    Initiative +2 (12)" on one line when it fits.
		var acLine, initLine Line
		acLine.AddText("AC ", Accent)
		for _, sg := range s.r.Inline(ac, 0) {
			acLine.Add(sg)
		}
		initLine.AddText("Initiative ", Accent)
		for _, sg := range s.r.Inline(initiativeText(m), 0) {
			initLine.Add(sg)
		}
		if acLine.Width+4+initLine.Width <= s.w {
			acLine.Pad(acLine.Width + 4)
			acLine.Append(initLine)
			s.add(acLine)
		} else {
			s.field("AC", ac)
			s.field("Initiative", initiativeText(m))
		}
	} else {
		s.field("Armor Class", ac)
	}
	s.field(hpLabel, hpText(m.HP))
	s.field("Speed", speedText(m, s.one))
}

func (s *statBlock) details() {
	m := s.m
	if !s.one {
		var saves []string
		for _, sv := range m.Saves {
			saves = append(saves, textutil.TitleCase(sv.Name)+" {@savingThrow "+sv.Name+" "+sv.Value+"}")
		}
		s.field("Saving Throws", strings.Join(saves, ", "))
	}
	s.field("Skills", skillsText(m, s.one))
	if s.one {
		s.damageField("Vulnerabilities", immRes(m.Vulnerable, true, false, false))
		s.damageField("Resistances", immRes(m.Resist, true, false, false))
		var imm []string
		for _, part := range []string{immRes(m.Immune, true, false, false), immRes(m.ConditionImmune, true, true, false)} {
			if part != "" {
				imm = append(imm, part)
			}
		}
		s.damageField("Immunities", strings.Join(imm, "; "))
		s.field("Gear", gearText(m.Gear))
	} else {
		s.damageField("Damage Vulnerabilities", immRes(m.Vulnerable, false, false, false))
		s.damageField("Damage Resistances", immRes(m.Resist, false, false, false))
		s.damageField("Damage Immunities", immRes(m.Immune, false, false, false))
		s.field("Condition Immunities", immRes(m.ConditionImmune, false, true, false))
	}
	s.field("Senses", sensesText(m, s.one))
	langs := strings.Join(m.Languages, ", ")
	if langs == "" {
		langs = "—"
	} else if s.one {
		langs = upperFirst(langs)
	}
	s.field("Languages", langs)
	if s.one {
		s.field("CR", crTextOne(m))
	} else {
		s.field("Challenge", crTextClassic(m))
		if pb := pbText(m); pb != "" {
			s.field("Proficiency Bonus", pb)
		}
	}
}

// --- abilities -------------------------------------------------------------

var abilityAbbr = [6]string{"str", "dex", "con", "int", "wis", "cha"}

func abilityMod(score int) int {
	d := score - 10
	if d < 0 {
		return (d - 1) / 2
	}
	return d / 2
}

func (s *statBlock) abilities() {
	m := s.m
	var special []string
	specialBy := map[string][]string{}
	for i, a := range m.Abilities {
		if a.Special != "" {
			if len(specialBy[a.Special]) == 0 {
				special = append(special, a.Special)
			}
			specialBy[a.Special] = append(specialBy[a.Special], abilityAbbr[i])
		}
	}
	if len(special) < 6 {
		if s.one {
			s.abilityTableOne()
		} else {
			s.abilityTableClassic()
		}
	}
	for _, sp := range special {
		var names []string
		for _, a := range specialBy[sp] {
			if s.one {
				names = append(names, upperFirst(a)+".")
			} else {
				names = append(names, strings.ToUpper(a))
			}
		}
		s.field(strings.Join(names, ", "), sp)
	}
}

// abilityTableClassic: one centred column per ability, "8 (-1)".
func (s *statBlock) abilityTableClassic() {
	const colW = 8
	cols := 6
	if s.w < cols*colW+5 {
		cols = 3
	}
	for start := 0; start < 6; start += cols {
		var head, vals Line
		for i := start; i < start+cols; i++ {
			if i > start {
				head.Pad(head.Width + 1)
				vals.Pad(vals.Width + 1)
			}
			a := s.m.Abilities[i]
			val := "—"
			if a.Special == "" {
				val = strconv.Itoa(a.Score) + " (" + signedInt(abilityMod(a.Score)) + ")"
			}
			c0 := head.Width
			head.Pad(c0 + (colW-3)/2)
			head.AddText(strings.ToUpper(abilityAbbr[i]), Accent)
			head.Pad(c0 + colW)
			v0 := vals.Width
			vals.Pad(v0 + (colW-textWidth(val)+1)/2)
			vals.AddText(val, Dice)
			vals.Pad(v0 + colW)
		}
		s.add(head, vals)
	}
}

// abilityTableOne is the 2024 table: score, modifier and save per ability,
// physical abilities on the first row and mental on the second when wide
// enough.
func (s *statBlock) abilityTableOne() {
	saves := map[string]string{}
	for _, sv := range s.m.Saves {
		saves[sv.Name] = sv.Value
	}
	const groupW = 18 // "Str  15   +2   +5" plus padding
	perRow := 3
	if s.w < 3*groupW+2*3 {
		perRow = 1
		if s.w >= 2*groupW+3 {
			perRow = 2
		}
	}
	group := func(i int) Line {
		a := s.m.Abilities[i]
		var l Line
		l.AddText(upperFirst(abilityAbbr[i]), Accent)
		score, mod, save := "—", "—", "—"
		if a.Special == "" {
			score = strconv.Itoa(a.Score)
			mod = signedInt(abilityMod(a.Score))
			save = mod
			if v, ok := saves[abilityAbbr[i]]; ok {
				save = v
			}
		}
		l.Pad(3 + 1 + 3 - textWidth(score))
		l.AddText(score, 0)
		l.Pad(l.Width + 5 - textWidth(mod))
		l.AddText(mod, Dice)
		l.Pad(l.Width + 5 - textWidth(save))
		l.AddText(save, Dice)
		l.Pad(groupW)
		return l
	}
	var head Line
	for g := 0; g < perRow; g++ {
		if g > 0 {
			head.Pad(head.Width + 3)
		}
		head.Pad(head.Width + 8)
		head.AddText("mod", Note)
		head.AddText(" ", 0)
		head.AddText("save", Note)
		head.Pad(head.Width + groupW - 16)
	}
	s.add(head)
	for start := 0; start < 6; start += perRow {
		var l Line
		for i := start; i < start+perRow && i < 6; i++ {
			if i > start {
				l.Pad(l.Width + 3)
			}
			l.Append(group(i))
		}
		s.add(l)
	}
}

// --- sections --------------------------------------------------------------

func (s *statBlock) section(title string) {
	var l Line
	l.AddText(title, Accent|Bold)
	if fill := s.w - l.Width - 1; fill > 0 {
		l.AddText(" "+strings.Repeat("─", fill), Border)
	}
	s.add(Line{}, l)
}

// items renders named entries as compact paragraphs with hanging indents.
func (s *statBlock) items(nodes entries.Nodes) {
	for _, n := range nodes {
		lines := s.r.blocks(entries.Nodes{n}, 2, max(s.w-2, 1), true)
		s.add(prefixed(lines, Line{}, TextLine("  ", 0))...)
	}
}

func (s *statBlock) intro(nodes entries.Nodes) {
	if len(nodes) > 0 {
		s.add(s.r.blocks(nodes, 2, s.w, true)...)
	}
}

func (s *statBlock) sections(lg *body.LegendaryGroup) {
	m := s.m
	traits := sortTraits(append(append(entries.Nodes{}, m.Traits...), s.spellNodes("trait")...))
	if len(traits) > 0 {
		if s.one {
			s.section("Traits")
		} else {
			s.add(Line{})
		}
		s.items(traits)
	}
	for _, sec := range []struct {
		title, display string
		items, header  entries.Nodes
	}{
		{"Actions", "action", m.Actions, m.ActionHeader},
		{"Bonus Actions", "bonus", m.Bonus, m.BonusHeader},
		{"Reactions", "reaction", m.Reactions, m.ReactionHeader},
	} {
		items := weaveSpells(sec.items, s.spellNodes(sec.display))
		if len(items) == 0 {
			continue
		}
		s.section(sec.title)
		s.intro(sec.header)
		s.items(items)
	}
	if legendary := weaveSpells(m.Legendary, s.spellNodes("legendary")); len(legendary) > 0 {
		s.section("Legendary Actions")
		if len(m.LegendaryHeader) > 0 {
			s.intro(m.LegendaryHeader)
		} else {
			s.intro(entries.Nodes{entries.Text(legendaryIntro(m, s.one))})
		}
		s.items(legendary)
	}
	if mythic := weaveSpells(m.Mythic, s.spellNodes("mythic")); len(mythic) > 0 {
		s.section("Mythic Actions")
		s.intro(m.MythicHeader)
		s.items(mythic)
	}
	if lg != nil {
		if len(lg.LairActions) > 0 {
			s.section("Lair Actions")
			s.add(s.r.blocks(lg.LairActions, 2, s.w, true)...)
		}
		if len(lg.RegionalEffects) > 0 {
			s.section("Regional Effects")
			s.add(s.r.blocks(lg.RegionalEffects, 2, s.w, true)...)
		}
	}
	if len(m.Variants) > 0 {
		s.add(Line{})
		s.add(s.r.blocks(m.Variants, 2, s.w, false)...)
	}
	if m.SummonedBySpell != "" {
		s.add(Line{})
		s.field("Summoned By:", "{@spell "+m.SummonedBySpell+"}")
	}
}

// spellNodes returns the spellcasting blocks shown in a section. A
// legendary or mythic block whose spell list is hidden shows as a plain
// item, as 5etools does.
func (s *statBlock) spellNodes(display string) entries.Nodes {
	var out entries.Nodes
	for _, sc := range s.m.Spellcasting {
		d := sc.DisplayAs
		if d == "" {
			d = "trait"
		}
		if d != display {
			continue
		}
		if (d == "legendary" || d == "mythic") && len(sc.Header) > 0 && contains(sc.Hidden, d) {
			out = append(out, entries.ListItem{Name: sc.Name, Children: sc.Header})
			continue
		}
		out = append(out, sc)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func nodeName(n entries.Node) string {
	switch n := n.(type) {
	case entries.Entries:
		return n.Name
	case entries.ListItem:
		return n.Name
	case entries.Spellcasting:
		return n.Name
	}
	return ""
}

var traitOrder = []string{"temporary statblock", "special equipment", "shapechanger"}

// sortTraits follows SortUtil.monTraitSort: a few traits first, "(... Only)"
// traits last, the rest alphabetically.
func sortTraits(nodes entries.Nodes) entries.Nodes {
	clean := func(n entries.Node) string { return strings.ToLower(strings.TrimSpace(markup.Plain(nodeName(n)))) }
	rank := func(name string) int {
		for i, o := range traitOrder {
			if o == name {
				return i
			}
		}
		return -1
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if nodeName(a) == "" && nodeName(b) == "" {
			return false
		}
		oa, ob := strings.HasSuffix(nodeName(a), " Only)"), strings.HasSuffix(nodeName(b), " Only)")
		if oa != ob {
			return ob
		}
		ca, cb := clean(a), clean(b)
		ra, rb := rank(ca), rank(cb)
		switch {
		case ra >= 0 && rb >= 0:
			return ra < rb
		case ra >= 0:
			return true
		case rb >= 0:
			return false
		}
		return ca < cb
	})
	return nodes
}

var attackRE = regexp.MustCompile(`\{@atkr? `)

// weaveSpells inserts spellcasting blocks among actions the way 5etools
// does: after the attacks, alphabetically among the other actions.
func weaveSpells(actions, spells entries.Nodes) entries.Nodes {
	if len(spells) == 0 {
		return actions
	}
	if len(actions) == 0 {
		return spells
	}
	last := -1
	for i, a := range actions {
		if e, ok := a.(entries.Entries); ok && len(e.Children) > 0 {
			if t, ok := e.Children[0].(entries.Text); ok && attackRE.MatchString(string(t)) {
				last = i
			}
		}
	}
	var attacks, other entries.Nodes
	if last >= 0 {
		attacks = append(attacks, actions[:last]...)
		other = append(other, actions[last:]...)
	} else {
		other = append(other, actions...)
	}
	for _, sp := range spells {
		name := strings.ToLower(nodeName(sp))
		at := len(other)
		if name != "" {
			for i, a := range other {
				if n := nodeName(a); n != "" && strings.ToLower(n) >= name {
					at = i
					break
				}
			}
		}
		other = append(other[:at], append(entries.Nodes{sp}, other[at:]...)...)
	}
	return append(attacks, other...)
}

func legendaryIntro(m *body.Monster, one bool) string {
	n := m.LegendaryActions
	if n == 0 {
		n = 3
	}
	lair := m.LegendaryActionsLair
	if lair == 0 {
		lair = n
	}
	poss := "its"
	if m.IsNamed {
		poss = "their"
	}
	title, short := m.ShortNameTitle, m.ShortName
	if !one {
		txt := title + " can take " + strconv.Itoa(n) + " legendary action" + plural(n)
		if lair != n {
			txt += " (or " + strconv.Itoa(lair) + " when in " + poss + " lair)"
		}
		return txt + ", choosing from the options below. Only one legendary action can be used at a time and only at the end of another creature's turn. " +
			title + " regains spent legendary actions at the start of " + poss + " turn."
	}
	uses := strconv.Itoa(n)
	if lair != n {
		uses += " (" + strconv.Itoa(lair) + " in Lair)"
	}
	return "{@note Legendary Action Uses: " + uses + ". Immediately after another creature's turn, " + short +
		" can expend a use to take one of the following actions. " + title + " regains all expended uses at the start of each of " + poss + " turns.}"
}

// --- text helpers (ports of parser.js / render.js) ------------------------

var sizeOrder = map[string]int{"F": 0, "D": 1, "T": 2, "S": 3, "M": 4, "L": 5, "H": 6, "G": 7, "C": 8}
var sizeFull = map[string]string{"F": "Fine", "D": "Diminutive", "T": "Tiny", "S": "Small", "M": "Medium", "L": "Large", "H": "Huge", "G": "Gargantuan", "C": "Colossal", "V": "Varies"}

var typePlural = map[string]string{
	"aberration": "aberrations", "beast": "beasts", "celestial": "celestials", "construct": "constructs",
	"dragon": "dragons", "elemental": "elementals", "fey": "fey", "fiend": "fiends", "giant": "giants",
	"humanoid": "humanoids", "monstrosity": "monstrosities", "ooze": "oozes", "plant": "plants", "undead": "undead",
}

// joinConjunct mirrors Array.prototype.joinConjunct(", ", " or "): "a or b",
// "a, b, or c".
func joinConjunct(items []string, last string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + last + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + "," + last + items[len(items)-1]
}

func joinOr(items []string) string {
	if len(items) == 2 {
		return items[0] + " or " + items[1]
	}
	return joinConjunct(items, " or ")
}

// typeLine is getTypeAlignmentPart: "Small Humanoid (Goblinoid), Neutral Evil".
func typeLine(m *body.Monster) string {
	t := m.Type
	types := t.Choose
	if len(types) == 0 && t.Type != "" {
		types = []string{t.Type}
	}
	var typeText string
	if t.SwarmSize != "" {
		var pl []string
		for _, ty := range types {
			p := typePlural[ty]
			if p == "" {
				p = ty
			}
			pl = append(pl, textutil.TitleCase(p))
		}
		typeText = "swarm of " + sizeFull[t.SwarmSize] + " " + joinOr(pl)
	} else {
		var tc []string
		for _, ty := range types {
			tc = append(tc, textutil.TitleCase(ty))
		}
		typeText = joinOr(tc)
	}
	if tags := tagText(t.Tags); tags != "" {
		typeText += " (" + tags + ")"
	}
	if t.Note != "" {
		typeText = strings.TrimSpace(typeText + " " + t.Note)
	}
	sizes := append([]string(nil), m.Size...)
	sort.SliceStable(sizes, func(i, j int) bool { return sizeOrder[sizes[i]] < sizeOrder[sizes[j]] })
	var sizeNames []string
	for _, sz := range sizes {
		sizeNames = append(sizeNames, sizeFull[sz])
	}
	align := alignmentText(m.Alignment)
	if align != "" {
		align = m.AlignmentPrefix + textutil.TitleCase(align)
	}
	var tail []string
	for _, p := range []string{typeText, align} {
		if p != "" {
			tail = append(tail, p)
		}
	}
	joiner := ", "
	if strings.Contains(typeText, ",") {
		joiner = "; "
	}
	var parts []string
	if t.SidekickType != "" && !t.SidekickHidden {
		sk := t.SidekickType
		if tags := tagText(t.SidekickTags); tags != "" {
			sk += " (" + tags + ")"
		}
		parts = append(parts, sk+";")
	}
	for _, p := range []string{joinOr(sizeNames), m.SizeNote, strings.Join(tail, joiner)} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " ")
}

func tagText(tags []body.TypeTag) string {
	var out []string
	for _, t := range tags {
		if t.Prefix != "" && !t.PrefixHidden {
			out = append(out, textutil.TitleCase(t.Prefix+" "+t.Tag))
		} else {
			out = append(out, textutil.TitleCase(t.Tag))
		}
	}
	return strings.Join(out, ", ")
}

var alignFull = map[string]string{"L": "lawful", "N": "neutral", "NX": "neutral (law/chaos axis)", "NY": "neutral (good/evil axis)", "C": "chaotic", "G": "good", "E": "evil", "U": "unaligned", "A": "any alignment"}

func alignmentText(as []body.Alignment) string {
	if len(as) == 1 && as[0].Chance == 0 && as[0].Note == "" && as[0].Special == "" {
		return alignList(as[0].Codes)
	}
	var out []string
	for _, a := range as {
		switch {
		case a.Special != "":
			out = append(out, a.Special)
		case a.Chance != 0 || a.Note != "":
			s := alignList(a.Codes)
			if a.Chance != 0 {
				s += " (" + strconv.Itoa(a.Chance) + "%)"
			}
			if a.Note != "" {
				s += " (" + a.Note + ")"
			}
			out = append(out, s)
		default:
			out = append(out, alignList(a.Codes))
		}
	}
	return strings.Join(out, " or ")
}

// alignList is Parser.alignmentListToFull.
func alignList(codes []string) string {
	has := func(c string) bool { return contains(codes, c) }
	full := func(c string) string {
		if f, ok := alignFull[strings.ToUpper(c)]; ok {
			return f
		}
		return c
	}
	switch len(codes) {
	case 0:
		return ""
	case 1:
		return full(codes[0])
	case 2:
		return full(codes[0]) + " " + full(codes[1])
	case 3:
		if has("NX") && has("NY") && has("N") {
			return "any neutral alignment"
		}
	case 4:
		switch {
		case !has("L") && !has("NX"):
			return "any chaotic alignment"
		case !has("G") && !has("NY"):
			return "any evil alignment"
		case !has("C") && !has("NX"):
			return "any lawful alignment"
		case !has("E") && !has("NY"):
			return "any good alignment"
		}
	case 5:
		switch {
		case !has("G"):
			return "any non-good alignment"
		case !has("E"):
			return "any non-evil alignment"
		case !has("L"):
			return "any non-lawful alignment"
		case !has("C"):
			return "any non-chaotic alignment"
		}
	}
	var out []string
	for _, c := range codes {
		out = append(out, full(c))
	}
	return strings.Join(out, " ")
}

// acText is Parser.acToFull.
func acText(acs []body.ArmorClass) string {
	var b strings.Builder
	inBraces := false
	for i, cur := range acs {
		nxtBraces := i+1 < len(acs) && acs[i+1].Braces
		switch {
		case cur.Special != "":
			inBraces = false
			b.WriteString(cur.Special)
		default:
			if !inBraces && cur.Braces {
				b.WriteString("(")
				inBraces = true
			}
			b.WriteString(strconv.Itoa(cur.AC))
			if len(cur.From) > 0 {
				if cur.Braces || !inBraces {
					b.WriteString(" (")
				} else {
					b.WriteString("; ")
				}
				inBraces = true
				b.WriteString(strings.Join(cur.From, ", "))
				if cur.Braces {
					b.WriteString(")")
				} else if !nxtBraces {
					b.WriteString(")")
					inBraces = false
				}
			}
			if cur.Condition != "" {
				b.WriteString(" " + cur.Condition)
			}
			if inBraces && !nxtBraces {
				b.WriteString(")")
				inBraces = false
			}
		}
		if i+1 < len(acs) {
			if nxtBraces {
				if inBraces {
					b.WriteString("; ")
				} else {
					b.WriteString(" (")
				}
				inBraces = true
			} else {
				b.WriteString(", ")
			}
		}
	}
	if inBraces {
		b.WriteString(")")
	}
	return strings.TrimSpace(b.String())
}

var d1RE = regexp.MustCompile(`^\d+d1$`)

func hpText(hp body.HitPoints) string {
	switch {
	case hp.Special != "":
		return hp.Special
	case hp.Formula == "" && hp.Average == 0:
		return "—"
	case hp.Formula == "" || d1RE.MatchString(hp.Formula):
		return strconv.Itoa(hp.Average)
	}
	return strconv.Itoa(hp.Average) + " ({@dice " + hp.Formula + "})"
}

// speedText is Parser.getSpeedString: walk first (0 ft. if absent), each
// mode followed by its alternate forms; mode names are title case in 2024.
func speedText(m *body.Monster, one bool) string {
	var parts []string
	hasWalk := false
	for _, sp := range m.Speed {
		if sp.Mode == "walk" && !sp.Alternate {
			hasWalk = true
		}
	}
	one1 := func(sp body.Speed) string {
		name := ""
		if sp.Mode != "walk" {
			name = sp.Mode + " "
			if one {
				name = textutil.TitleCase(sp.Mode) + " "
			}
		}
		if sp.Number == 0 && strings.HasPrefix(sp.Condition, "equal to") {
			return name + sp.Condition
		}
		s := name + strconv.Itoa(sp.Number) + " ft."
		if sp.Condition != "" {
			s += " " + sp.Condition
		}
		return s
	}
	var choose *body.Speed
	for _, mode := range []string{"walk", "burrow", "climb", "fly", "swim"} {
		if mode == "walk" && !hasWalk && len(m.Speed) > 0 {
			parts = append(parts, "0 ft.")
		}
		for _, alt := range []bool{false, true} {
			for _, sp := range m.Speed {
				if sp.Mode == mode && sp.Alternate == alt {
					parts = append(parts, one1(sp))
				}
			}
		}
	}
	for i := range m.Speed {
		if m.Speed[i].Mode == "choose" {
			choose = &m.Speed[i]
		}
	}
	if len(parts) == 0 && choose == nil {
		return "—"
	}
	joiner := ", "
	if choose != nil {
		joiner = "; "
		from := append([]string(nil), choose.Choose...)
		sort.Strings(from)
		var names []string
		for _, f := range from {
			if one {
				f = textutil.TitleCase(f)
			}
			names = append(names, f)
		}
		c := joinOr(names) + " " + strconv.Itoa(choose.Number) + " ft."
		if m.SpeedNote != "" {
			c += " " + m.SpeedNote
		}
		parts = append(parts, c)
	}
	return strings.Join(parts, joiner)
}

// InitiativeBonus is what a creature adds to initiative; ok is false if it
// has none.
func InitiativeBonus(m *body.Monster) (int, bool) {
	dex := m.Abilities[1]
	in := m.Initiative
	switch {
	case in != nil && in.Value != nil:
		return *in.Value, true
	case dex.Special != "":
		return 0, false
	case in == nil:
		return abilityMod(dex.Score), true
	}
	b := abilityMod(dex.Score)
	if in.Proficiency > 0 && m.CR != nil {
		if pb, ok := model.CRToPB(m.CR.CR); ok {
			b += in.Proficiency * pb
		}
	}
	return b, true
}

// initiativeText is getInitiativePart: "+2 (12)".
func initiativeText(m *body.Monster) string {
	b, ok := InitiativeBonus(m)
	if !ok {
		return "—"
	}
	passive := 10 + b
	if m.Initiative != nil {
		switch m.Initiative.AdvantageMode {
		case "adv":
			passive += 5
		case "dis":
			passive -= 5
		}
	}
	return "{@initiative " + strconv.Itoa(b) + "} (" + strconv.Itoa(passive) + ")"
}

// skillsText lists the skills, each a link to its entry of the same rules.
func skillsText(m *body.Monster, rules2024 bool) string {
	src := ""
	if rules2024 {
		src = "|XPHB"
	}
	one := func(bs []body.Bonus) []string {
		var out []string
		for _, b := range bs {
			out = append(out, "{@skill "+textutil.TitleCase(b.Name)+src+"} {@skillCheck "+strings.ReplaceAll(b.Name, " ", "_")+" "+b.Value+"}")
		}
		return out
	}
	parts := []string{}
	if base := strings.Join(one(m.Skills), ", "); base != "" {
		parts = append(parts, base)
	}
	for _, grp := range m.SkillsOneOf {
		parts = append(parts, "plus one of the following: "+joinOr(one(grp)))
	}
	if m.SkillSpecial != "" {
		parts = append(parts, m.SkillSpecial)
	}
	return strings.Join(parts, ", ")
}

// immRes is Parser._getFullImmRes_getRenderedArray. title selects 2024
// title case; cond wraps plain terms in {@condition} links.
func immRes(mods []body.DamageMod, title, cond, group bool) string {
	simple := func(d body.DamageMod) bool { return d.Type != "" || d.Special != "" || len(d.List) == 0 }
	var b strings.Builder
	for i, d := range mods {
		var cur string
		switch {
		case d.Special != "":
			cur = d.Special
		case d.Type != "":
			cur = d.Type
			if title {
				cur = textutil.TitleCase(cur)
			}
			if cond {
				cur = "{@condition " + cur + "}"
			}
		default:
			var stack []string
			if d.PreNote != "" {
				stack = append(stack, d.PreNote)
			}
			if len(d.List) > 0 {
				stack = append(stack, immRes(d.List, title, cond, true))
			}
			if d.Note != "" {
				stack = append(stack, d.Note)
			}
			cur = strings.Join(stack, " ")
		}
		b.WriteString(cur)
		if i == len(mods)-1 {
			break
		}
		switch {
		case !simple(d) || !simple(mods[i+1]):
			b.WriteString("; ")
		case !group || i != len(mods)-2 || len(mods) < 2:
			b.WriteString(", ")
		case len(mods) == 2:
			b.WriteString(" and ")
		default:
			b.WriteString(", and ")
		}
	}
	return b.String()
}

func sensesText(m *body.Monster, one bool) string {
	parts := append([]string(nil), m.Senses...)
	passive := m.Passive
	if passive == "" && m.Abilities[4].Special == "" && m.Abilities[4].Score > 0 {
		passive = strconv.Itoa(10 + abilityMod(m.Abilities[4].Score))
	}
	label := "passive Perception "
	if one {
		label = "Passive Perception "
	}
	if passive != "" {
		parts = append(parts, label+passive)
	}
	return strings.Join(parts, ", ")
}

func formatThousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + formatThousands(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func crXP(cr string, override int) (int, bool) {
	if override > 0 {
		return override, true
	}
	return model.CRToXP(cr)
}

// crTextClassic is _getChallengeRatingPart_classic: "21 (33,000 XP) or 22
// (41,000 XP) when encountered in lair".
func crTextClassic(m *body.Monster) string {
	if m.CR == nil {
		return "—"
	}
	mythic := len(m.Mythic) > 0
	basic := func(cr string, xpOverride int, isMythic bool) string {
		if cr == "" && xpOverride == 0 {
			return ""
		}
		var xps []string
		if xp, ok := crXP(cr, xpOverride); ok {
			xps = append(xps, formatThousands(xp)+" XP")
			if isMythic {
				xps = append(xps, formatThousands(2*xp)+" XP as a mythic encounter")
			}
		}
		pt := joinConjunct(xps, " or ")
		if len(xps) == 2 {
			pt = xps[0] + ", or " + xps[1]
		}
		switch {
		case cr == "":
			return "(" + pt + ")"
		case pt == "":
			return cr
		}
		return cr + " (" + pt + ")"
	}
	parts := []string{basic(m.CR.CR, m.CR.XP, mythic)}
	if m.CR.Lair != "" || m.CR.XPLair != 0 {
		parts = append(parts, basic(m.CR.Lair, m.CR.XPLair, false)+" when encountered in lair")
	}
	if m.CR.Coven != "" {
		parts = append(parts, basic(m.CR.Coven, 0, false)+" when part of a coven")
	}
	return joinOr(parts)
}

func pbText(m *body.Monster) string {
	if m.PBNote != "" {
		return m.PBNote
	}
	if m.CR == nil {
		return ""
	}
	pb, ok := model.CRToPB(m.CR.CR)
	if !ok {
		return ""
	}
	return signedInt(pb)
}

// crTextOne is _getChallengeRatingPart_one: "17 (XP 18,000, or 20,000 in
// lair; PB +6)".
func crTextOne(m *body.Monster) string {
	if m.CR == nil {
		return "None"
	}
	var xps []string
	if xp, ok := crXP(m.CR.CR, m.CR.XP); ok {
		xps = append(xps, formatThousands(xp))
		if len(m.Mythic) > 0 {
			xps = append(xps, formatThousands(2*xp)+" as a mythic encounter")
		}
	}
	if m.CR.Lair != "" || m.CR.XPLair != 0 {
		if xp, ok := crXP(m.CR.Lair, m.CR.XPLair); ok {
			xps = append(xps, formatThousands(xp)+" in lair")
		}
	}
	if m.CR.Coven != "" {
		if xp, ok := crXP(m.CR.Coven, 0); ok {
			xps = append(xps, formatThousands(xp)+" when part of a coven")
		}
	}
	var paren []string
	if len(xps) > 0 {
		pt := xps[0]
		if len(xps) > 1 {
			pt = strings.Join(xps[:len(xps)-1], ", ") + ", or " + xps[len(xps)-1]
		}
		paren = append(paren, "XP "+pt)
	}
	if pb := pbText(m); pb != "" {
		paren = append(paren, "PB "+pb)
	}
	cr := m.CR.CR
	if cr == "" {
		cr = "None"
	}
	if len(paren) == 0 {
		return cr
	}
	return cr + " (" + strings.Join(paren, "; ") + ")"
}

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
	"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty"}

func pluralize(s string) string {
	switch {
	case strings.HasSuffix(s, "y") && len(s) > 1 && !strings.ContainsAny(s[len(s)-2:len(s)-1], "aeiou"):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	}
	return s + "s"
}

// gearText is getGearPart: title-cased item links, "three Javelins".
func gearText(gear []body.Gear) string {
	var out []string
	for _, g := range gear {
		name, src, _ := strings.Cut(g.Item, "|")
		name = textutil.TitleCase(name)
		uid := name
		if src != "" {
			uid += "|" + src
		}
		qty := max(g.Quantity, 1)
		if qty == 1 {
			if g.DisplayName != "" {
				uid += "|" + g.DisplayName
			}
			out = append(out, "{@item "+uid+"}")
			continue
		}
		display := g.DisplayName
		if display == "" {
			display = pluralize(name)
		}
		if src == "" {
			uid += "|"
		}
		count := strconv.Itoa(qty)
		if qty < len(numberWords) {
			count = numberWords[qty]
		}
		out = append(out, count+" {@item "+uid+"|"+display+"}")
	}
	return strings.Join(out, ", ")
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// LegendaryGroupCard renders a legendary group on its own (T83): its lair
// actions and regional effects as a monster's card shows them, then its
// mythic encounter.
func (r *Renderer) LegendaryGroupCard(lg *body.LegendaryGroup, edition model.Edition, width int) Doc {
	if lg == nil || width < 1 {
		return Doc{}
	}
	s := statBlock{r: r, m: &body.Monster{}, one: edition == model.EditionOne, w: width}
	s.add(Wrap(r.Inline(lg.Name, Accent|Bold), width)...)
	s.add(Wrap([]Seg{{Text: "Lair and region", Style: Italic}}, width)...)
	for _, sec := range []struct {
		title string
		nodes entries.Nodes
	}{{"Lair Actions", lg.LairActions}, {"Regional Effects", lg.RegionalEffects}, {"Mythic Encounter", lg.MythicEncounter}} {
		if len(sec.nodes) > 0 {
			s.section(sec.title)
			s.add(r.blocks(sec.nodes, 2, width, true)...)
		}
	}
	return Finish(s.out, r.theme())
}
