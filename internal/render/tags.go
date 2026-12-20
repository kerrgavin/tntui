package render

import (
	"tntui/internal/markup"
)

// styleTagStyles maps 5etools style tags to roles. Tags not listed (sup,
// sub, color, font, help, tip, unit, ...) show their text unstyled.
var styleTagStyles = map[string]Style{
	"b": Bold, "bold": Bold,
	"i": Italic, "italic": Italic,
	"u": Underline, "underline": Underline, "u2": Underline, "underlineDouble": Underline,
	"s": Strike, "strike": Strike, "s2": Strike, "strikeDouble": Strike,
	"code": Code, "kbd": Code,
	"note": Note, "footnote": Note,
	"highlight": Bold,
}

// mechStyles maps mechanic tags to roles: dice-like values are Dice; what
// a target rolls against or the creature rolls to hit is Check; attack and
// save labels ("Melee Attack Roll:", "Hit:") are Mech, as 5etools prints
// them in italics.
var mechStyles = map[string]Style{
	"dice": Dice, "autodice": Dice, "damage": Dice, "d20": Dice, "initiative": Dice,
	"chance": Dice, "scaledice": Dice, "scaledamage": Dice, "ability": Dice,
	// Dice as well, so they never break across lines; Check's colour wins.
	"hit": Dice | Check, "dc": Dice | Check, "recharge": Dice | Check, "savingThrow": Dice | Check, "skillCheck": Dice | Check,
	"atk": Mech, "atkr": Mech, "h": Mech, "m": Mech, "hom": Mech,
	"actSave": Mech, "actSaveSuccess": Mech, "actSaveFail": Mech, "actSaveFailBy": Mech,
	"actSaveSuccessOrFail": Mech, "actTrigger": Mech, "actResponse": Mech,
}

// Inline converts a string with {@tags} into segments, on top of a base
// style: style tags add their role, mechanics are styled display text,
// followable links carry their target (and the Link role), and unknown
// tags show their text.
func (r *Renderer) Inline(s string, base Style) []Seg {
	if s == "" {
		return nil
	}
	segs := appendInline(nil, s, base)
	if base&noSemantic != 0 {
		return segs
	}
	return markSemantics(segs)
}

func appendInline(out []Seg, s string, base Style) []Seg {
	for _, seg := range markup.Parse(s) {
		switch seg := seg.(type) {
		case markup.Text:
			out = append(out, Seg{Text: string(seg), Style: base})
		case markup.Tag:
			out = appendTag(out, seg, base)
		}
	}
	return out
}

func appendTag(out []Seg, t markup.Tag, base Style) []Seg {
	switch t.Class() {
	case markup.ClassStyle:
		return appendInline(out, t.Arg(0), base|styleTagStyles[t.Name])
	case markup.ClassMechanic:
		return append(out, Seg{Text: t.DisplayText(), Style: base | mechStyles[t.Name]})
	case markup.ClassLink:
		l, _ := t.Link()
		if !l.Followable() {
			return appendInline(out, l.Display, base)
		}
		ref := l.Ref
		start := len(out)
		// Links are shown in brackets, in the link's colour: "[Fireball]".
		// The brackets belong to the link (wrapping keeps them on its
		// words; the selection highlight covers them).
		st := base | Link | linkRole(ref.Kind)
		out = append(out, Seg{Text: "[", Style: st})
		out = appendInline(out, l.Display, st)
		out = append(out, Seg{Text: "]", Style: st})
		for i := start; i < len(out); i++ {
			out[i].Link = &ref
		}
		return out
	default:
		return appendInline(out, t.Arg(0), base)
	}
}
