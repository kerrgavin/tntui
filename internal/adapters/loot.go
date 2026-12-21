package adapters

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/model"
	"tntui/internal/pack"
)

// LootTables builds the books' treasure tables (T94): loot.json's hoards,
// individual treasure, magic item tables, gems and art objects; the
// trinket tables printed in trinkets' cards; and Fizban's dragon art
// objects, only printed in its text. Tables that belong to one adventure
// are left out (PLAN D25, D28).
type LootTables struct{}

const lootFile = "loot.json"

var ftdBook = screenFile{"book/book-ftd.json", "bookData", "FTD"}

// dragonArt are Fizban's art objects by kind of dragon.
var dragonArt = []string{"Amethyst", "Black", "Blue", "Brass", "Bronze", "Copper", "Crystal", "Deep", "Dragon Turtle",
	"Emerald", "Faerie", "Gold", "Green", "Moonstone", "Red", "Sapphire", "Shadow", "Silver", "Topaz", "White"}

// themes are the 2024 DMG's treasure themes, which name its magic item
// tables: "Arcana - Rare".
var themes = []string{"Arcana", "Armaments", "Implements", "Relics"}

// Name implements builder.Adapter.
func (LootTables) Name() string { return "loot tables" }

// Files implements builder.Adapter.
func (LootTables) Files(string) ([]string, error) {
	return []string{lootFile, itemsFile, ftdBook.file}, nil
}

// Read implements builder.Adapter. The tables are made here; Convert
// passes them on.
func (LootTables) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	var out []builder.RawEntity
	add := func(t *body.LootTable, file string, reprints []string, aliases ...string) {
		data := map[string]any{"name": t.Name, "source": t.Source, "_body": t}
		if t.Page > 0 {
			data["page"] = float64(t.Page)
		}
		if len(reprints) > 0 {
			var r []any
			for _, s := range reprints {
				r = append(r, s)
			}
			data["reprintedAs"] = r
		}
		if len(aliases) > 0 {
			data[builder.LootAliases] = aliases
		}
		out = append(out, builder.RawEntity{Kind: model.KindLootTable, Name: t.Name, Source: t.Source, File: file, Data: data})
	}
	for _, d := range docs {
		switch d.File {
		case lootFile:
			if err := readLoot(d.Root, func(t *body.LootTable, reprints []string, aliases ...string) {
				add(t, lootFile, reprints, aliases...)
			}); err != nil {
				return nil, err
			}
		case itemsFile:
			for _, v := range list(d.Root["item"]) {
				it := obj(v)
				t, err := trinkets(it)
				if err != nil {
					return nil, fmt.Errorf("trinkets %s|%s: %w", str(it, "name"), str(it, "source"), err)
				}
				if t != nil {
					var reprints []string
					for _, r := range strs(it, "reprintedAs") {
						if name, src, ok := strings.Cut(r, "|"); ok && strings.HasSuffix(name, "Trinket") {
							reprints = append(reprints, name+"s|"+src)
						}
					}
					add(t, itemsFile, reprints)
				}
			}
		case ftdBook.file:
			for _, kind := range dragonArt {
				caption := kind + " Dragon Art Objects"
				if kind == "Dragon Turtle" {
					caption = "Dragon Turtle Art Objects"
				}
				part, err := findScreenPart(d.Root[ftdBook.root], tbl(ftdBook, caption))
				if err != nil {
					return nil, fmt.Errorf("loot table: %w", err)
				}
				src := obj(list(part["entries"])[0])
				t := &body.LootTable{Name: caption, Source: ftdBook.source, Page: intField(part, "page"), Group: "art objects"}
				if t.Dice, t.Rows, err = bookRows(src); err != nil {
					return nil, fmt.Errorf("loot table %q: %w", t.Name, err)
				}
				add(t, ftdBook.file, nil)
			}
		}
	}
	return out, nil
}

// Convert implements builder.Adapter.
func (LootTables) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	t, ok := e.Data["_body"].(*body.LootTable)
	if e.Kind != model.KindLootTable || !ok {
		return pack.IndexRow{}, nil, fmt.Errorf("loot tables adapter: unexpected %s", e.Kind)
	}
	if len(t.Rows) == 0 && len(t.Always) == 0 {
		return pack.IndexRow{}, nil, fmt.Errorf("loot table %q is empty", t.Name)
	}
	return pack.IndexRow{}, t, nil
}

// readLoot makes loot.json's tables.
func readLoot(root map[string]any, add func(t *body.LootTable, reprints []string, aliases ...string)) error {
	challenge := func(kind string, v map[string]any) *body.LootTable {
		t := &body.LootTable{Source: str(v, "source"), Page: intField(v, "page"), Group: kind, CRMin: intField(v, "crMin"), CRMax: intField(v, "crMax")}
		if t.CRMax == 0 {
			t.CRMax = 30
		}
		name := "Individual Treasure"
		if kind == "hoard" {
			name = "Treasure Hoard"
		}
		t.Name = name + ": Challenge " + t.Challenge()
		return t
	}
	aliases := func(t *body.LootTable) []string {
		// The books' links use an em dash: "Challenge 0—4".
		return []string{strings.ReplaceAll(t.Name, "–", "—") + "|" + t.Source}
	}
	for _, v := range list(root["individual"]) {
		v := obj(v)
		t := challenge("individual", v)
		rows := list(v["table"])
		if len(rows) == 1 { // 2024: one amount, no roll
			t.Always = []string{coins(obj(obj(rows[0])["coins"]), t.Source)}
		} else {
			t.Dice = "d100"
			for _, r := range rows {
				r := obj(r)
				t.Rows = append(t.Rows, lootRow(r, coins(obj(r["coins"]), t.Source)))
			}
		}
		add(t, nil, aliases(t)...)
	}
	for _, v := range list(root["hoard"]) {
		v := obj(v)
		t := challenge("hoard", v)
		t.Always = []string{coins(obj(v["coins"]), t.Source)}
		rows := list(v["table"])
		if len(rows) == 1 { // 2024: a number of magic items, no roll
			for _, m := range list(obj(rows[0])["magicItems"]) {
				t.Always = append(t.Always, "{@dice "+str(obj(m), "amount")+"} magic items: choose rarities for the characters' level, and roll on the tables for the monster's treasure theme ("+themeLinks("Common")+")")
			}
		} else {
			t.Dice = "d100"
			for _, r := range rows {
				r := obj(r)
				t.Rows = append(t.Rows, lootRow(r, hoardRow(r)))
			}
		}
		add(t, nil, aliases(t)...)
	}
	for _, kind := range []string{"gems", "artObjects"} {
		for _, v := range list(root[kind]) {
			v := obj(v)
			t := &body.LootTable{Name: str(v, "name"), Source: str(v, "source"), Page: intField(v, "page"), Group: "gems"}
			if kind == "artObjects" {
				t.Group = "art objects"
			}
			for i, s := range strs(v, "table") {
				t.Rows = append(t.Rows, body.LootRow{Min: i + 1, Max: i + 1, Text: s})
			}
			t.Dice = "d" + strconv.Itoa(len(t.Rows))
			add(t, strs(v, "reprintedAs"))
		}
	}
	for _, v := range list(root["magicItems"]) {
		v := obj(v)
		if strings.HasPrefix(str(v, "type"), "byLevel") {
			continue // 5etools' own, worked out from a table of counts: the book has no such table
		}
		t := &body.LootTable{Name: str(v, "name"), Source: str(v, "source"), Page: intField(v, "page"), Group: "magic items", Dice: "d100"}
		for _, r := range list(v["table"]) {
			r := obj(r)
			text, err := magicItem(r)
			if err != nil {
				return fmt.Errorf("loot table %q: %w", t.Name, err)
			}
			t.Rows = append(t.Rows, lootRow(r, text))
		}
		var as []string
		if theme, rarity, ok := strings.Cut(t.Name, " - "); ok && rarity == "Common" && slices.Contains(themes, theme) {
			as = append(as, "Random Magic Items - "+theme+"|XDMG") // the book's links to a theme's tables
		}
		add(t, nil, as...)
	}
	mundane := &body.LootTable{Name: "Dragon Hoard Mundane Items", Source: "FTD", Page: 72, Group: "other", Dice: "d100"}
	for _, r := range list(root["dragonMundaneItems"]) {
		mundane.Rows = append(mundane.Rows, lootRow(obj(r), str(obj(r), "item")))
	}
	if len(mundane.Rows) > 0 {
		add(mundane, nil)
	}
	for _, v := range list(root["dragon"]) {
		dragonHoard(obj(v), mundane, add)
	}
	return nil
}

// dragonHoard makes one of Fizban's hoards by age, and the tables for
// what kind of gems, art objects and magic items it holds.
func dragonHoard(v map[string]any, mundane *body.LootTable, add func(t *body.LootTable, reprints []string, aliases ...string)) {
	age, src, page := str(v, "name"), str(v, "source"), intField(v, "page")
	hoard := &body.LootTable{Name: age + " Dragon Hoard", Source: src, Page: page, Group: "hoard",
		Always: []string{coins(obj(v["coins"]), src)}}
	if m := obj(v["dragonMundaneItems"]); m != nil {
		hoard.Always = append(hoard.Always, "{@dice "+str(m, "amount")+"} mundane items: roll on {@lootTable "+mundane.Name+"|"+src+"} for each")
	}
	part := func(key, what, group string, row func(r map[string]any) string) {
		for _, x := range append([]any{v[key]}, list(v[key])...) {
			x := obj(x)
			if x == nil || x["typeTable"] == nil {
				continue
			}
			t := &body.LootTable{Name: age + " Dragon Hoard " + what, Source: src, Page: page, Group: group, Dice: "d100"}
			for _, r := range list(x["typeTable"]) {
				t.Rows = append(t.Rows, lootRow(obj(r), row(obj(r))))
			}
			hoard.Always = append(hoard.Always, "{@dice "+str(x, "amount")+"} "+strings.ToLower(what)+": roll on {@lootTable "+t.Name+"|"+src+"} for each")
			add(t, nil)
		}
	}
	part("gems", "Gems", "gems", func(r map[string]any) string { return valueTable("gems", intField(r, "type"), "gp gem") })
	part("artObjects", "Art Objects", "art objects", func(r map[string]any) string {
		return valueTable("artObjects", intField(r, "type"), "gp art object")
	})
	part("magicItems", "Magic Items", "magic items", func(r map[string]any) string {
		alt := obj(r["typeAltChoose"])
		return upperFirst(str(alt, "rarity")+" "+str(alt, "tier")) + " item ({@lootTable Magic Item Table " + str(r, "type") + "|DMG})"
	})
	add(hoard, nil)
}

// lootRow is a row of loot.json: from–to, where d100's 00 is 0.
func lootRow(r map[string]any, text string) body.LootRow {
	row := body.LootRow{Min: hundred(r, "min"), Max: hundred(r, "max"), Text: text}
	if _, ok := r["max"]; !ok {
		row.Max = row.Min
	}
	return row
}

var coinOrder = []string{"cp", "sp", "ep", "gp", "pp"}

// coins writes loot.json's coins as the book does: "{@dice 6d6 × 100} cp,
// {@dice 3d6 × 100} sp". The 2024 books write "GP".
func coins(c map[string]any, source string) string {
	var parts []string
	for _, k := range coinOrder {
		if amount := str(c, k); amount != "" {
			unit := k
			if source == "XDMG" {
				unit = strings.ToUpper(k)
			}
			parts = append(parts, "{@dice "+times(amount)+"} "+unit)
		}
	}
	return strings.Join(parts, ", ")
}

// times writes "6d6*100" as "6d6 × 100", and "1000" as "1,000".
func times(amount string) string {
	dice, mult, ok := strings.Cut(amount, "*")
	if !ok {
		return amount
	}
	if n, err := strconv.Atoi(mult); err == nil {
		mult = thousands(n)
	}
	return dice + " × " + mult
}

func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// hoardRow writes a 2014 hoard row: "{@dice 2d6} 10 gp gems; roll
// {@dice 1d6} times on Magic Item Table A".
func hoardRow(r map[string]any) string {
	var parts []string
	if g := obj(r["gems"]); g != nil {
		parts = append(parts, "{@dice "+str(g, "amount")+"} "+valueTable("gems", intField(g, "type"), "gp gems"))
	}
	if a := obj(r["artObjects"]); a != nil {
		parts = append(parts, "{@dice "+str(a, "amount")+"} "+valueTable("artObjects", intField(a, "type"), "gp art objects"))
	}
	for _, m := range list(r["magicItems"]) {
		m := obj(m)
		parts = append(parts, "roll {@dice "+str(m, "amount")+"} times on {@lootTable Magic Item Table "+str(m, "type")+"|DMG}")
	}
	if len(parts) == 0 {
		return "—"
	}
	s := strings.Join(parts, "; ")
	if strings.HasPrefix(s, "roll") {
		s = "R" + s[1:]
	}
	return s
}

// valueTable links the 2014 DMG's gem or art object table for a value:
// "{@lootTable 10 gp Gemstones|DMG|10 gp gems}".
func valueTable(kind string, value int, words string) string {
	name := thousands(value) + " gp Gemstones"
	if kind == "artObjects" {
		name = thousands(value) + " gp Art Objects"
	}
	return "{@lootTable " + name + "|DMG|" + thousands(value) + " " + words + "}"
}

// themeLinks links the 2024 DMG's tables of a rarity, one per theme:
// "Arcana, Armaments, Implements or Relics".
func themeLinks(rarity string) string {
	var links []string
	for _, th := range themes {
		links = append(links, "{@lootTable "+th+" - "+rarity+"|XDMG|"+th+"}")
	}
	return strings.Join(links[:3], ", ") + " or " + links[3]
}

// magicItem writes a magic item table's row.
func magicItem(r map[string]any) (string, error) {
	text := str(r, "item")
	choose := obj(r["choose"])
	var names []string
	for _, k := range []string{"fromGeneric", "fromGroup", "fromItems"} {
		names = append(names, strs(choose, k)...)
	}
	if len(names) > 0 && !strings.Contains(text, "{@") {
		links := make([]string, len(names))
		for i, n := range names {
			links[i] = "{@item " + n + "}"
		}
		list := strings.Join(links, ", ")
		if n := len(links); n > 1 {
			list = strings.Join(links[:n-1], ", ") + " or " + links[n-1]
		}
		if text == "" {
			text = list
		} else {
			text += ": " + list
		}
	}
	if sub := list(r["table"]); len(sub) > 0 {
		var parts []string
		last := 0
		for _, x := range sub {
			row := lootRow(obj(x), str(obj(x), "item"))
			roll := strconv.Itoa(row.Min)
			if row.Max != row.Min {
				roll += "–" + strconv.Itoa(row.Max)
			}
			parts = append(parts, roll+" "+row.Text)
			last = max(last, row.Max)
		}
		text += " (d" + strconv.Itoa(last) + ": " + strings.Join(parts, "; ") + ")"
	}
	if text == "" {
		return "", fmt.Errorf("row %v has no item", r)
	}
	return upperFirst(text), nil
}

// trinkets is the loot table printed in a trinket's card, or nil:
// "Trinket|PHB" gives "Trinkets|PHB".
func trinkets(it map[string]any) (*body.LootTable, error) {
	name := str(it, "name")
	if !strings.HasSuffix(name, "Trinket") {
		return nil, nil
	}
	var tables []map[string]any
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			if v["type"] == "table" {
				tables = append(tables, v)
				return
			}
			walk(v["entries"])
		}
	}
	walk(it["entries"])
	if len(tables) != 1 {
		return nil, nil
	}
	t := &body.LootTable{Name: name + "s", Source: str(it, "source"), Page: intField(it, "page"), Group: "trinkets"}
	if n, ok := trinketNames[t.Source]; ok && name == "Trinket" {
		t.Name = n
	}
	var err error
	if t.Dice, t.Rows, err = bookRows(tables[0]); err != nil {
		return nil, err
	}
	return t, nil
}

// trinketNames name the trinket tables that aren't the Player's
// Handbook's, though their items are all "Trinket", after their captions.
var trinketNames = map[string]string{"AI": "Acquisitions Incorporated Trinkets", "CoS": "Gothic Trinkets", "EET": "Elemental Evil Trinkets"}

var diceLabel = regexp.MustCompile(`^(?:\{@dice )?1?(d\d+)\}?$`)

// bookRows reads a table of a book's text: a roll column and a result.
func bookRows(t map[string]any) (string, []body.LootRow, error) {
	labels := strs(t, "colLabels")
	if len(labels) != 2 {
		return "", nil, fmt.Errorf("%d columns", len(labels))
	}
	m := diceLabel.FindStringSubmatch(labels[0])
	if m == nil {
		return "", nil, fmt.Errorf("dice %q", labels[0])
	}
	var rows []body.LootRow
	for i, r := range list(t["rows"]) {
		cells := list(r)
		roll, _ := cells[0].(string)
		text, ok := cells[len(cells)-1].(string)
		rm := rollRE.FindStringSubmatch(roll)
		if len(cells) != 2 || rm == nil || !ok {
			return "", nil, fmt.Errorf("row %d: can't read %v", i+1, r)
		}
		lo, _ := strconv.Atoi(rm[1])
		hi := lo
		if rm[2] != "" {
			hi, _ = strconv.Atoi(rm[2])
		}
		if lo == 0 {
			lo = 100
		}
		if hi == 0 {
			hi = 100
		}
		rows = append(rows, body.LootRow{Min: lo, Max: hi, Text: text})
	}
	return m[1], rows, nil
}

// upperFirst capitalises the first letter of s, outside a tag's name:
// "{@item +1 weapon}" stays as it is.
func upperFirst(s string) string {
	if s == "" || strings.HasPrefix(s, "{@") {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
