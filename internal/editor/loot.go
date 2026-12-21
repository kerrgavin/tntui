package editor

import (
	"strconv"

	"tntui/internal/body"
	"tntui/internal/encounter"
	"tntui/internal/model"
	"tntui/internal/render"
)

// The loot table form (T97): the encounter table's (table.go), linking
// items and other loot tables, with what comes every time above the rows.

var lootSpec = kindSpec{
	context: "loot",
	label:   "loot table",
	word:    "loot",
	hint: hint{
		order:  []string{"name", "group", "crMin", "crMax", "levelMin", "levelMax", "always", "dice", "rows", "footnotes", "tags"},
		hidden: map[string]bool{"source": true, "page": true, "unlinked": true},
	},
	blank: func(name, source string, _ model.Edition) any {
		return &body.LootTable{Name: name, Source: source, Group: "other", Dice: "d100"}
	},
	preview: func(ed *Editor, b any, edition model.Edition, w int) render.Doc {
		t := b.(*body.LootTable)
		doc, starts := ed.r.LootTableCard(t, edition, encounter.ItemsIn(ed.cat, t), w)
		ed.s.rowStarts = starts
		return doc
	},
	note: func(c editCtx, b any, path string) string {
		if t, ok := c.ed.s.t.(*entityTarget); ok && path == "rows" && t.relinked > 0 {
			return "(" + strconv.Itoa(t.relinked) + " more items linked, now they're in your packs)"
		}
		return lootNote(b.(*body.LootTable), path)
	},
}

func lootNote(t *body.LootTable, path string) string {
	switch path {
	case "crMin":
		if t.CRMin == 0 && t.CRMax == 0 {
			return "(any challenge)"
		}
	case "crMax":
		switch {
		case t.CRMax >= 30:
			return "(and up)"
		case t.CRMax < t.CRMin:
			return "(only challenge " + strconv.Itoa(t.CRMin) + ")"
		}
	case "always":
		if len(t.Always) == 0 {
			return "(a hoard's coins, say)"
		}
	default:
		b, _ := rolledLoot(t)
		b.LevelMin, b.LevelMax = t.LevelMin, t.LevelMax
		return tableNote(b, path)
	}
	return ""
}

// rolledLoot is x's dice and rows as an encounter table's, and what puts
// changes to them back.
func rolledLoot(x *body.LootTable) (b *body.EncounterTable, put func()) {
	b = &body.EncounterTable{Dice: x.Dice, Unlinked: x.Unlinked}
	for _, r := range x.Rows {
		b.Rows = append(b.Rows, body.EncounterRow{Min: r.Min, Max: r.Max, Text: r.Text})
	}
	return b, func() {
		x.Dice, x.Unlinked, x.Rows = b.Dice, b.Unlinked, nil
		for _, r := range b.Rows {
			x.Rows = append(x.Rows, body.LootRow{Min: r.Min, Max: r.Max, Text: r.Text})
		}
	}
}

// alwaysForm edits what comes with every roll, linking as rows do.
func (t *entityTarget) alwaysForm(x *body.LootTable) *blockForm {
	var held []string
	f := linesForm(&x.Always,
		func(s string) string { return t.names.Unlink(s, x.Unlinked) },
		func(s string) string {
			linked, h := t.names.ReadText(s)
			held = append(held, h...)
			return linked
		})
	read := f.read
	f.read = func(text string) []lineError {
		held = nil
		errs := read(text)
		b, _ := rolledLoot(x)
		x.Unlinked = t.keepWords(held, b)
		return errs
	}
	return f
}

// alwaysTexts are what comes with every roll, as rows.
func alwaysTexts(x *body.LootTable) []body.EncounterRow {
	var out []body.EncounterRow
	for _, a := range x.Always {
		out = append(out, body.EncounterRow{Text: a})
	}
	return out
}

// lootTexts are all x's texts that link items, as rows.
func lootTexts(x *body.LootTable) []body.EncounterRow {
	b, _ := rolledLoot(x)
	return append(b.Rows, alwaysTexts(x)...)
}
