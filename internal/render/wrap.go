package render

import "strings"

// word is a run of non-space text, possibly spanning several styles
// ("Hit:" in italics followed by a dice bonus).
type word struct {
	segs  []Seg
	width int
	space *Seg // the space before the word, keeping its style (links span spaces)
	brk   bool // a hard line break precedes the word
}

// Wrap lays segments out as lines at most width cells wide, breaking at
// spaces (except inside Dice segments) and hard-breaking words longer than
// a line. Runs of spaces
// collapse to one; "\n" forces a break. A width below 1 counts as 1.
func Wrap(segs []Seg, width int) []Line {
	if width < 1 {
		width = 1
	}
	words := splitWords(segs)
	var lines []Line
	var cur Line
	push := func() {
		lines = append(lines, cur)
		cur = Line{}
	}
	for i := range words {
		w := &words[i]
		if w.brk && cur.Width > 0 {
			push()
		}
		switch {
		case cur.Width == 0:
		case cur.Width+1+w.width <= width:
			sp := Seg{Text: " "}
			if w.space != nil {
				sp.Style, sp.Link = w.space.Style, w.space.Link
			}
			cur.Add(sp)
		default:
			push()
		}
		if w.width <= width-cur.Width {
			for _, s := range w.segs {
				cur.Add(s)
			}
			continue
		}
		// Too long for any line: break it by characters.
		for _, s := range w.segs {
			for _, r := range s.Text {
				rw := textWidth(string(r))
				if cur.Width+rw > width && cur.Width > 0 {
					push()
				}
				cur.Add(Seg{Text: string(r), Style: s.Style, Link: s.Link})
			}
		}
	}
	if cur.Width > 0 || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

func splitWords(segs []Seg) []word {
	var words []word
	// Words' segments share one backing array; each word's slice is capped
	// so later appends cannot overwrite it.
	pieces := make([]Seg, 0, len(segs)+8)
	start := 0
	var cur word
	var space *Seg
	brk := false
	flush := func() {
		if len(pieces) > start {
			cur.segs = pieces[start:len(pieces):len(pieces)]
			cur.space, cur.brk = space, brk
			words = append(words, cur)
			space, brk = nil, false
		}
		start = len(pieces)
		cur = word{}
	}
	for _, s := range segs {
		text := s.Text
		for text != "" {
			i := strings.IndexAny(text, " \n\t")
			if s.Style&Dice != 0 {
				i = -1 // dice and bonuses ("1d6 + 2", "DC 21") never break
			}
			if i < 0 {
				i = len(text)
			}
			if i > 0 {
				piece := Seg{Text: text[:i], Style: s.Style, Link: s.Link}
				pieces = append(pieces, piece)
				cur.width += textWidth(piece.Text)
			}
			if i == len(text) {
				break
			}
			flush()
			if text[i] == '\n' {
				brk, space = true, nil
			} else if space == nil {
				sp := Seg{Text: " ", Style: s.Style, Link: s.Link}
				space = &sp
			}
			text = text[i+1:]
		}
	}
	flush()
	return words
}
