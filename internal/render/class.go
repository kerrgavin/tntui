package render

import (
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// LevelFeature is one feature named in a class table row. Subclass
// features (from the selected subclass) are highlighted.
type LevelFeature struct {
	Name     string
	Subclass bool
}

// ClassTable lays out a class's level table: a header, an "Overview" row,
// then levels 1 to 20 with the proficiency bonus, the features gained (by
// level, index 1–20 of feats) and the class's own columns, followed by the
// selected subclass's columns (sub may be nil). Spell slot groups collapse
// into one "Slots" column ("4 3 2"). When the table is too wide, its own
// columns are dropped from the right so the features keep at least 14
// cells. Row i of the result (0 = header) is level i-1's row; row 1 is the
// overview.
func (r *Renderer) ClassTable(cls *body.Class, sub *body.Subclass, feats [21][]LevelFeature, width int) Doc {
	if cls == nil || width < 1 {
		return Doc{}
	}
	type column struct {
		title string
		cells [20]string
		sub   bool
	}
	var cols []column
	addGroups := func(groups []body.ClassTableGroup, isSub bool) {
		for _, g := range groups {
			if strings.Contains(strings.ToLower(g.Title), "spell slots") && len(g.ColLabels) > 2 {
				c := column{title: "Slots", sub: isSub}
				for lvl, row := range g.Rows {
					if lvl >= 20 {
						break
					}
					var vals []string
					for _, cell := range row {
						if t := r.cellText(cell); t != "—" && t != "" {
							vals = append(vals, t)
						}
					}
					c.cells[lvl] = strings.Join(vals, " ")
				}
				cols = append(cols, c)
				continue
			}
			for i, label := range g.ColLabels {
				c := column{title: markup.Plain(label), sub: isSub}
				for lvl, row := range g.Rows {
					if lvl < 20 && i < len(row) {
						c.cells[lvl] = r.cellText(row[i])
					}
				}
				cols = append(cols, c)
			}
		}
	}
	// Option counts the table doesn't show already (T50): "Metamagic" for
	// the Sorcerer, "Maneuvers" for the Battle Master. A single choice
	// (Fighting Style, Pact Boon) needs no column.
	addOptions := func(ops []body.OptionProgression, isSub bool) {
		for _, op := range ops {
			if op.InTable || slices.Max(op.Known[:]) < 2 {
				continue
			}
			c := column{title: OptionColumnTitle(op.Name), sub: isSub}
			for lvl, n := range op.Known {
				c.cells[lvl] = "—"
				if n > 0 {
					c.cells[lvl] = strconv.Itoa(n)
				}
			}
			cols = append(cols, c)
		}
	}
	addGroups(cls.Table, false)
	addOptions(cls.Options, false)
	if sub != nil {
		addGroups(sub.Table, true)
		addOptions(sub.Options, true)
	}
	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = textWidth(c.title)
		for _, s := range c.cells {
			widths[i] = max(widths[i], textWidth(s))
		}
	}
	const lvlW, pbW, gap, minFeat = 3, 3, 1, 14
	used := func(n int) int {
		u := lvlW + gap + pbW + gap
		for _, w := range widths[:n] {
			u += gap + w
		}
		return u
	}
	n := len(cols)
	for n > 0 && width-used(n) < minFeat {
		n--
	}
	featW := max(width-used(n), 1)

	cell := func(l *Line, text string, w int, right bool, st Style) {
		text = truncate(text, w)
		pad := strings.Repeat(" ", w-textWidth(text))
		if right {
			l.Add(Seg{Text: pad})
			l.Add(Seg{Text: text, Style: st})
		} else {
			l.Add(Seg{Text: text, Style: st})
			l.Add(Seg{Text: pad})
		}
	}
	var lines []Line
	var head Line
	cell(&head, "Lvl", lvlW, true, Bold)
	head.AddText(" ", 0)
	cell(&head, "PB", pbW, true, Bold)
	head.AddText(" ", 0)
	cell(&head, "Features", featW, false, Bold)
	for i := 0; i < n; i++ {
		head.AddText(" ", 0)
		st := Bold
		if cols[i].sub {
			st |= Accent
		}
		cell(&head, cols[i].title, widths[i], true, st)
	}
	lines = append(lines, head)

	var ov Line
	cell(&ov, "", lvlW+gap+pbW+gap, false, 0)
	cell(&ov, "Overview", featW, false, Italic)
	lines = append(lines, ov)

	for lvl := 1; lvl <= 20; lvl++ {
		var l Line
		cell(&l, strconv.Itoa(lvl), lvlW, true, 0)
		l.AddText(" ", 0)
		cell(&l, "+"+strconv.Itoa(2+(lvl-1)/4), pbW, true, Dim)
		l.AddText(" ", 0)
		var segs []Seg
		for i, f := range feats[lvl] {
			if i > 0 {
				segs = append(segs, Seg{Text: ", "})
			}
			st := Style(0)
			if f.Subclass {
				st = Accent
			}
			segs = append(segs, Seg{Text: f.Name, Style: st})
		}
		if len(segs) == 0 {
			segs = []Seg{{Text: "—", Style: Dim}}
		}
		for _, s := range truncateSegs(segs, featW) {
			l.Add(s)
		}
		l.Pad(lvlW + gap + pbW + gap + featW)
		for i := 0; i < n; i++ {
			l.AddText(" ", 0)
			cell(&l, cols[i].cells[lvl-1], widths[i], true, 0)
		}
		lines = append(lines, l)
	}
	return Finish(lines, r.theme())
}

// OptionColumnTitle shortens an option progression's name for a column:
// "Eldritch Invocations" → "Invocations".
func OptionColumnTitle(name string) string {
	switch name {
	case "Eldritch Invocations":
		return "Invocations"
	case "Elemental Disciplines":
		return "Disciplines"
	}
	return name
}

// CellText is a table cell's plain text, as the class table shows it.
func (r *Renderer) CellText(n entries.Node) string { return r.cellText(n) }

// cellText is a table cell's plain text.
func (r *Renderer) cellText(n entries.Node) string {
	var b strings.Builder
	for _, s := range r.inlineNode(n) {
		b.WriteString(s.Text)
	}
	return b.String()
}

// truncate cuts s to w cells, ending in "…" when cut.
func truncate(s string, w int) string {
	if textWidth(s) <= w {
		return s
	}
	if w <= 1 {
		return strings.Repeat("…", max(w, 0))
	}
	return cutWidth(s, w-1) + "…"
}

// cutWidth is the longest prefix of s at most w cells wide.
func cutWidth(s string, w int) string {
	n := 0
	for i, r := range s {
		rw := textWidth(string(r))
		if n+rw > w {
			return s[:i]
		}
		n += rw
	}
	return s
}

// truncateSegs cuts segments to w cells, ending in "…" when cut.
func truncateSegs(segs []Seg, w int) []Seg {
	total := 0
	for _, s := range segs {
		total += textWidth(s.Text)
	}
	if total <= w {
		return segs
	}
	var out []Seg
	left := w - 1
	for _, s := range segs {
		sw := textWidth(s.Text)
		if sw <= left {
			out = append(out, s)
			left -= sw
			continue
		}
		if left > 0 {
			s.Text = cutWidth(s.Text, left)
			out = append(out, s)
		}
		break
	}
	return append(out, Seg{Text: "…", Style: Dim})
}

// ClassOverview renders a class's overview: name, the sidebar blocks (hit
// points, proficiencies, equipment, multiclassing) and the subclass title.
func (r *Renderer) ClassOverview(cls *body.Class, width int) Doc {
	if cls == nil || width < 1 {
		return Doc{}
	}
	out := Wrap(r.Inline(cls.Name, Accent|Bold), width)
	if cls.SubclassTitle != "" {
		out = append(out, Wrap([]Seg{{Text: "Subclasses: " + cls.SubclassTitle, Style: Italic}}, width)...)
	}
	out = append(out, TextLine(strings.Repeat("─", width), Border))
	out = append(out, r.blocks(cls.Sidebar, 1, width, false)...)
	return Finish(out, r.theme())
}

// FeatureText is one class or subclass feature to show.
type FeatureText struct {
	Name    string
	Level   int
	From    string // the subclass's name; "" for class features
	Entries entries.Nodes
}

// Features renders features one after another, separated by a rule, and
// returns the line each starts on. levelPrefix titles them "Level N: Name"
// as 5etools does for 2024 classes.
func (r *Renderer) Features(fs []FeatureText, levelPrefix bool, width int) (Doc, []int) {
	if width < 1 {
		return Doc{}, nil
	}
	var out []Line
	starts := make([]int, len(fs))
	for i, f := range fs {
		if i > 0 {
			out = append(out, Line{}, TextLine(strings.Repeat("─", width), Border), Line{})
		}
		starts[i] = len(out)
		out = append(out, r.featureLines(f, levelPrefix, width)...)
	}
	return Finish(out, r.theme()), starts
}

// featureLines lays out one feature: a title line with the subclass name
// right-aligned, then its entries.
func (r *Renderer) featureLines(f FeatureText, levelPrefix bool, width int) []Line {
	name, level, from, ents := f.Name, f.Level, f.From, f.Entries
	if from == name { // the subclass's opening feature
		from = ""
	}
	title := name
	if levelPrefix && level > 0 {
		title = "Level " + strconv.Itoa(level) + ": " + name
	}
	st := Accent | Bold
	tw, fw := textWidth(title), textWidth(from)
	var out []Line
	if from != "" && tw+2+fw <= width {
		var l Line
		l.AddText(title, st)
		l.AddText(strings.Repeat(" ", width-tw-fw), 0)
		l.AddText(from, Dim|Italic)
		out = append(out, l)
	} else {
		out = append(out, Wrap([]Seg{{Text: title, Style: st}}, width)...)
		if from != "" {
			out = append(out, Wrap([]Seg{{Text: from, Style: Dim | Italic}}, width)...)
		}
	}
	return append(out, r.blocks(ents, 2, width, false)...)
}

// OptionLink is one optional feature in a class level's choices (T50).
type OptionLink struct {
	Ref  model.Ref
	Name string
}

// OptionChoices lists the options a class can pick at a level: a heading
// ("Eldritch Invocations: 5 known, 2 new"), the options as links, and a
// hint for the key that opens them in :options.
func (r *Renderer) OptionChoices(name string, known, gained int, opts []OptionLink, width int) Doc {
	return Finish(r.optionChoiceLines(name, known, gained, opts, width), r.theme())
}

func (r *Renderer) optionChoiceLines(name string, known, gained int, opts []OptionLink, width int) []Line {
	if width < 1 {
		return nil
	}
	head := name + ": " + strconv.Itoa(known) + " known"
	if gained > 0 && gained != known {
		head += ", " + strconv.Itoa(gained) + " new"
	}
	out := append([]Line{{}}, Wrap([]Seg{{Text: head, Style: Bold}}, width)...)
	var segs []Seg
	for i, o := range opts {
		if i > 0 {
			segs = append(segs, Seg{Text: " · ", Style: Dim})
		}
		ref := o.Ref
		st := Link | linkRole(ref.Kind)
		segs = append(segs, Seg{Text: "[", Style: st, Link: &ref}, Seg{Text: o.Name, Style: st, Link: &ref},
			Seg{Text: "]", Style: st, Link: &ref})
	}
	if len(segs) == 0 {
		segs = []Seg{{Text: "none from the enabled sources", Style: Dim}}
	}
	out = append(out, Wrap(segs, width)...)
	return append(out, Wrap([]Seg{{Text: "o: browse these in :options", Style: Dim}}, width)...)
}
