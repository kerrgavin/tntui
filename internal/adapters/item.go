package adapters

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/builder"
	"tntui/internal/entries"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/textutil"
)

// Items loads items.json (item, itemGroup), items-base.json (baseitem,
// itemProperty, itemMastery, and the itemType, itemEntry and
// itemTypeAdditionalEntries lookup tables) and magicvariants.json (generic
// magic variants such as "+1 Weapon"; see magicvariant.go).
//
// Item properties and masteries become entities: {@itemProperty} and
// {@itemMastery} link to them. Item types and item entries are only
// lookup tables. Their names and text are baked into item bodies (see
// body.Item).
type Items struct {
	types      map[string]map[string]*itemType // lower source → lower abbreviation
	props      map[string]map[string]*itemProp // lower source → lower abbreviation
	masteries  map[string]map[string]map[string]any
	itemEntry  map[string]map[string][]any // lower source → lower name → entriesTemplate
	typeExtras map[string][]any            // "abv|source" (lower) → additional entries
	baseItems  []map[string]any            // for the base items a magic variant applies to
	linkedLoot map[string]any              // magicvariants.json linkedLootTables: source → name → tables
}

type itemType struct {
	Name    string
	Entries []any
}

type itemProp struct {
	Name, Source, Abbrev, Template string
	Entries                        []any
}

// Name implements builder.Adapter.
func (*Items) Name() string { return "items" }

const (
	itemsFile         = "items.json"
	itemsBaseFile     = "items-base.json"
	magicVariantsFile = "magicvariants.json"
)

// Files implements builder.Adapter.
func (a *Items) Files(string) ([]string, error) {
	return []string{itemsFile, itemsBaseFile, magicVariantsFile}, nil
}

// Read implements builder.Adapter. The item types, properties and
// base items of every document make one table.
func (a *Items) Read(docs []builder.Document) ([]builder.RawEntity, error) {
	all := mergeDocs(docs)
	a.loadTables(all)
	a.linkedLoot = obj(all["linkedLootTables"])
	a.baseItems = nil
	for _, v := range list(all["baseitem"]) {
		a.baseItems = append(a.baseItems, obj(v))
	}

	out := builder.ExtractAll(docs, "item", model.KindItem)
	out = append(out, builder.ExtractAll(docs, "magicvariant", model.KindMagicVariant)...)
	for _, g := range builder.ExtractAll(docs, "itemGroup", model.KindItem) {
		g.Data["_isItemGroup"] = true
		out = append(out, g)
	}
	out = append(out, builder.ExtractAll(docs, "baseitem", model.KindBaseItem)...)
	out = append(out, builder.ExtractAll(docs, "itemMastery", model.KindItemMastery)...)
	for _, doc := range docs {
		for _, v := range list(doc.Root["itemProperty"]) {
			d := obj(v)
			p := a.prop(str(d, "abbreviation") + "|" + str(d, "source"))
			if p == nil {
				continue
			}
			// Property identity is its name; reprints name it by abbreviation.
			cp := make(map[string]any, len(d)+1)
			for k, v := range d {
				cp[k] = v
			}
			cp["name"] = p.Name
			var reprints []any
			for _, r := range strs(d, "reprintedAs") {
				if rp := a.prop(r); rp != nil {
					reprints = append(reprints, rp.Name+"|"+rp.Source)
				}
			}
			if reprints != nil {
				cp["reprintedAs"] = reprints
			}
			out = append(out, builder.RawEntity{Kind: model.KindItemProperty, Name: p.Name, Source: p.Source, File: doc.File, Data: cp})
		}
	}
	return out, nil
}

// mergeDocs is the documents as one: their lists joined, in order, and
// otherwise the first document's value for each key.
func mergeDocs(docs []builder.Document) map[string]any {
	out := map[string]any{}
	for _, d := range docs {
		for k, v := range d.Root {
			if l, ok := v.([]any); ok {
				prev, _ := out[k].([]any)
				out[k] = append(prev, l...)
			} else if _, ok := out[k]; !ok {
				out[k] = v
			}
		}
	}
	return out
}

// loadTables builds the lookups the way Renderer.item._addType, _addProperty,
// _addMastery, _addEntry and _addAdditionalTypeEntries do. Types and
// properties without a source in a reference fall back to PHB.
func (a *Items) loadTables(base map[string]any) {
	a.types = map[string]map[string]*itemType{}
	a.props = map[string]map[string]*itemProp{}
	a.masteries = map[string]map[string]map[string]any{}
	a.itemEntry = map[string]map[string][]any{}
	a.typeExtras = map[string][]any{}
	put := func(m map[string]map[string]*itemType, src, abv string, t *itemType) {
		if m[src] == nil {
			m[src] = map[string]*itemType{}
		}
		m[src][abv] = t
	}
	// A type may _copy another by abbreviation (Vehicle (Air) copies
	// Vehicle (Water)'s entries).
	rawTypes := map[string]map[string]any{}
	for _, v := range list(base["itemType"]) {
		d := obj(v)
		rawTypes[strings.ToLower(str(d, "abbreviation")+"|"+lowerOr(str(d, "source"), "phb"))] = d
	}
	for _, v := range list(base["itemType"]) {
		d := obj(v)
		src, abv := lowerOr(str(d, "source"), "phb"), strings.ToLower(str(d, "abbreviation"))
		t := &itemType{Name: str(d, "name"), Entries: list(d["entries"])}
		for cp, n := obj(d["_copy"]), 0; cp != nil && n < 5; n++ {
			base := rawTypes[strings.ToLower(str(cp, "abbreviation")+"|"+lowerOr(str(cp, "source"), "phb"))]
			if t.Entries == nil {
				t.Entries = list(base["entries"])
			}
			cp = obj(base["_copy"])
		}
		if t.Name == "" && len(t.Entries) > 0 {
			t.Name = str(obj(t.Entries[0]), "name")
		}
		if old := a.types[src][abv]; old != nil {
			if old.Entries != nil {
				continue
			}
			if old.Name != "" {
				t.Name = old.Name
			}
		}
		put(a.types, src, abv, t)
		if _, ok := a.types["phb"][abv]; !ok {
			put(a.types, "phb", abv, t)
		}
	}
	for _, v := range list(base["itemProperty"]) {
		d := obj(v)
		src, abv := lowerOr(str(d, "source"), "phb"), strings.ToLower(str(d, "abbreviation"))
		if a.props[src][abv] != nil {
			continue
		}
		p := &itemProp{Name: str(d, "name"), Source: str(d, "source"), Abbrev: str(d, "abbreviation"),
			Template: str(d, "template"), Entries: list(d["entries"])}
		if p.Name == "" && len(p.Entries) > 0 {
			p.Name = str(obj(p.Entries[0]), "name")
		}
		if p.Name == "" {
			p.Name = "Unknown"
		}
		for _, s := range []string{src, "phb"} {
			if a.props[s] == nil {
				a.props[s] = map[string]*itemProp{}
			}
			if a.props[s][abv] == nil {
				a.props[s][abv] = p
			}
		}
	}
	for _, v := range list(base["itemMastery"]) {
		d := obj(v)
		src, name := strings.ToLower(str(d, "source")), strings.ToLower(str(d, "name"))
		if a.masteries[src] == nil {
			a.masteries[src] = map[string]map[string]any{}
		}
		if a.masteries[src][name] == nil {
			a.masteries[src][name] = d
		}
	}
	for _, v := range list(base["itemEntry"]) {
		d := obj(v)
		src, name := strings.ToLower(str(d, "source")), strings.ToLower(str(d, "name"))
		if a.itemEntry[src] == nil {
			a.itemEntry[src] = map[string][]any{}
		}
		if a.itemEntry[src][name] == nil {
			a.itemEntry[src][name] = list(d["entriesTemplate"])
		}
	}
	for _, v := range list(base["itemTypeAdditionalEntries"]) {
		d := obj(v)
		k := typeKey(str(d, "appliesTo"))
		if a.typeExtras[k] == nil {
			a.typeExtras[k] = list(d["entries"])
		}
	}
}

func lowerOr(s, def string) string {
	if s == "" {
		return def
	}
	return strings.ToLower(s)
}

// splitUID splits "abv|source", defaulting the source to PHB.
func splitUID(uid string) (abv, src string) {
	abv, src, _ = strings.Cut(uid, "|")
	return strings.ToLower(abv), lowerOr(src, "phb")
}

func typeKey(uid string) string {
	abv, src := splitUID(uid)
	return abv + "|" + src
}

func (a *Items) typ(uid string) *itemType {
	if uid == "" {
		return nil
	}
	abv, src := splitUID(uid)
	if t := a.types[src][abv]; t != nil {
		return t
	}
	return a.types["phb"][abv]
}

func (a *Items) prop(uid string) *itemProp {
	abv, src := splitUID(uid)
	if p := a.props[src][abv]; p != nil {
		return p
	}
	return a.props["phb"][abv]
}

func (a *Items) mastery(uid string) map[string]any {
	name, src, _ := strings.Cut(uid, "|")
	return a.masteries[lowerOr(src, "xphb")][strings.ToLower(name)]
}

// typeName is Renderer.item.getItemTypeName: the lower-case type name.
func (a *Items) typeName(uid string) string {
	if t := a.typ(uid); t != nil && t.Name != "" {
		return strings.ToLower(t.Name)
	}
	return uid
}

// Convert implements builder.Adapter.
func (a *Items) Convert(e *builder.RawEntity) (pack.IndexRow, any, error) {
	if _, raw := e.Data["_copy"]; raw {
		return pack.IndexRow{}, nil, fmt.Errorf("unresolved _copy")
	}
	d := e.Data
	switch e.Kind {
	case model.KindItemProperty:
		p := &body.ItemProperty{Name: e.Name, Source: e.Source, Page: intField(d, "page"),
			Abbrev: str(d, "abbreviation"), Entries: nodes(d, "entries")}
		return pack.IndexRow{}, p, nil
	case model.KindItemMastery:
		m := &body.ItemMastery{Name: e.Name, Source: e.Source, Page: intField(d, "page"), Entries: nodes(d, "entries")}
		return pack.IndexRow{}, m, nil
	case model.KindItem, model.KindBaseItem:
		it := a.convertItem(d, e.Kind == model.KindBaseItem, e.Edition != model.EditionOne)
		itemFilters(d, it)
		var row pack.IndexRow
		// A specific variant attaches to its generic variant and base item.
		if g := str(d, specGeneric); g != "" {
			for _, p := range []struct {
				kind model.Kind
				uid  string
			}{{model.KindMagicVariant, g}, {model.KindBaseItem, str(d, specBase)}} {
				name, src, _ := strings.Cut(p.uid, "|")
				row.Parents = append(row.Parents, model.Ref{Kind: p.kind, Name: name, Source: src})
			}
		}
		return row, it, nil
	case model.KindMagicVariant:
		it := a.convertVariant(d, e.Edition != model.EditionOne)
		itemFilters(d, it)
		return pack.IndexRow{}, it, nil
	}
	return pack.IndexRow{}, nil, fmt.Errorf("items adapter: unexpected kind %s", e.Kind)
}

// itemConv holds one conversion's state.
type itemConv struct {
	a       *Items
	d       map[string]any
	classic bool
	group   bool
	typeAbv string // abbreviation of type (or bardingType), upper case as in the data
}

func (a *Items) convertItem(d map[string]any, isBase, classic bool) *body.Item {
	if d[specInject] != nil {
		d = specificEntries(d, classic)
	}
	c := &itemConv{a: a, d: d, classic: classic, group: boolField(d, "_isItemGroup")}
	t := str(d, "bardingType")
	if t == "" {
		t = str(d, "type")
	}
	c.typeAbv, _, _ = strings.Cut(t, "|")
	it := &body.Item{Name: str(d, "name"), Source: str(d, "source"), Page: intField(d, "page"),
		Rarity: str(d, "rarity"), LootTables: strs(d, "lootTables")}
	sort.Slice(it.LootTables, func(i, j int) bool {
		return strings.ToLower(it.LootTables[i]) < strings.ToLower(it.LootTables[j])
	})

	typeText, subText, types := c.typeParts()
	it.Types = types
	it.TypeLine, it.SubType, it.Tier = c.typeLine(typeText, subText)
	it.Attunement = attunementKind(d["reqAttune"])
	it.Value, it.ValueCP = c.value()
	it.Weight, it.WeightLb = weightText(d), floatField(d, "weight")
	it.Damage = c.damage()
	it.Properties = c.properties()
	it.Mastery = c.masteryText()
	for _, g := range list(d["items"]) {
		switch g := g.(type) {
		case string:
			it.Group = append(it.Group, g)
		case map[string]any:
			it.Group = append(it.Group, str(g, "name")+"|"+str(g, "source"))
		}
	}

	ents, extra := c.fullEntries(it.Group)
	mundane := isBase || it.Rarity == "none" || it.Rarity == "unknown"
	if !mundane {
		italic := italiciser(it.Name, boolField(d, "sentient"))
		ents, extra = walkStrings(ents, italic), walkStrings(extra, italic)
	}
	it.Entries, it.AdditionalEntries = entries.FromValue(ents), entries.FromValue(extra)
	return it
}

// casing applies the edition's casing: uppercaseFirst (classic) or
// toTitleCase (one).
func (c *itemConv) casing(s string) string {
	if c.classic {
		return upperFirstStr(s)
	}
	return textutil.TitleCase(s)
}

func upperFirstStr(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// typeParts ports Renderer.item.getRenderableTypeEntriesMeta.
func (c *itemConv) typeParts() (entryType, entrySub string, textTypes []string) {
	d := c.d
	var ptsType, ptsSub []string
	typeAbv := c.abv(str(d, "type"))
	altAbv := c.abv(str(d, "typeAlt"))
	showingBase := false
	if boolField(d, "wondrous") {
		s := "wondrous item"
		if boolField(d, "tattoo") {
			s += " (tattoo)"
		}
		ptsType = append(ptsType, s)
		textTypes = append(textTypes, "wondrous item")
	}
	if boolField(d, "tattoo") {
		textTypes = append(textTypes, "tattoo")
	}
	if boolField(d, "staff") {
		ptsType = append(ptsType, "staff")
		textTypes = append(textTypes, "staff")
	}
	if boolField(d, "ammo") {
		ptsType = append(ptsType, "ammunition")
		textTypes = append(textTypes, "ammunition")
	}
	if age := str(d, "age"); age != "" {
		ptsSub = append(ptsSub, age)
		textTypes = append(textTypes, age)
	}
	if wc := str(d, "weaponCategory"); wc != "" {
		s := "weapon"
		if b := str(d, "baseItem"); b != "" {
			if !c.classic {
				b = textutil.TitleCase(b)
			}
			s += " ({@item " + b + "})"
		}
		ptsType = append(ptsType, s)
		ptsSub = append(ptsSub, wc+" weapon")
		textTypes = append(textTypes, wc+" weapon")
		showingBase = true
	}
	if boolField(d, "staff") && typeAbv != "M" && altAbv != "M" {
		ptsSub = append(ptsSub, "melee weapon")
		textTypes = append(textTypes, "melee weapon")
	}
	for _, t := range []struct{ uid, abv string }{{str(d, "type"), typeAbv}, {str(d, "typeAlt"), altAbv}} {
		if t.uid == "" {
			continue
		}
		full := c.a.typeName(t.uid)
		isSub := false
		for _, tt := range textTypes {
			if (strings.Contains(tt, "weapon") && strings.Contains(full, "weapon")) ||
				(strings.Contains(tt, "armor") && strings.Contains(full, "armor")) {
				isSub = true
			}
		}
		var s string
		switch {
		case !showingBase && str(d, "baseItem") != "":
			s = full + " ({@item " + str(d, "baseItem") + "})"
		case t.abv == "S":
			s = "armor ({@item shield|phb})"
		default:
			s = full
		}
		if isSub {
			ptsSub = append(ptsSub, s)
		} else {
			ptsType = append(ptsType, s)
		}
		textTypes = append(textTypes, full)
	}
	if boolField(d, "firearm") {
		ptsSub = append(ptsSub, "firearm")
		textTypes = append(textTypes, "firearm")
	}
	if boolField(d, "poison") {
		s := "poison"
		if pt := strs(d, "poisonTypes"); len(pt) > 0 {
			s += " (" + joinOrList(pt) + ")"
		}
		ptsType = append(ptsType, s)
		textTypes = append(textTypes, "poison")
	}
	return strings.Join(ptsType, ", "), strings.Join(ptsSub, ", "), textTypes
}

func (c *itemConv) abv(uid string) string {
	a, _, _ := strings.Cut(uid, "|")
	return a
}

// joinOrList is joinConjunct(", ", " or ").
func joinOrList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " or " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

var hiddenRarity = map[string]bool{"none": true, "unknown": true, "unknown (magic)": true, "varies": true}

// typeLine ports getTransformedTypeEntriesMeta and getAttunementHtmlMeta.
func (c *itemConv) typeLine(entryType, entrySub string) (line, sub, tier string) {
	d := c.d
	var parts []string
	if entryType != "other" && entryType != "" {
		parts = append(parts, c.casing(entryType))
	}
	if r := str(d, "rarity"); r != "" && !hiddenRarity[r] {
		parts = append(parts, c.casing(r))
	}
	line = strings.Join(parts, ", ")
	if att := c.attunementText(); att != "" {
		if line != "" {
			line += " "
		}
		line += att
	}
	if t := str(d, "tier"); t != "" {
		tier = c.casing(t + " tier")
	}
	return line, c.casing(entrySub), tier
}

func (c *itemConv) attunementText() string {
	cased := func(s string) string {
		if c.classic {
			return s
		}
		return textutil.TitleCase(s)
	}
	switch v := c.d["reqAttune"].(type) {
	case bool:
		if v {
			return cased("(requires attunement)")
		}
	case string:
		if v == "optional" {
			return cased("(attunement optional)")
		}
		if c.classic {
			return "(requires attunement " + v + ")"
		}
		return "(Requires Attunement " + textutil.TitleCase(v) + ")"
	}
	return ""
}

// attunementKind is the attunement filter value.
func attunementKind(v any) string {
	switch v := v.(type) {
	case bool:
		if v {
			return "required"
		}
	case string:
		if v == "optional" {
			return "optional"
		}
		return v
	}
	return ""
}

// value ports Parser.itemValueToFullMultiCurrency with the default
// currency table (cp, sp, gp).
func (c *itemConv) value() (string, *float64) {
	v, ok := c.d["value"]
	coin := func(s string) string {
		if c.classic {
			return s
		}
		return strings.ToUpper(s)
	}
	if ok {
		cp := numFloat(v)
		if cp == 0 {
			return "0 " + coin("gp"), &cp
		}
		gp := math.Floor(cp / 100)
		rest := math.Mod(cp, 100)
		sp := math.Floor(rest / 10)
		cpLeft := math.Mod(rest, 10)
		var parts []string
		for _, p := range []struct {
			n    float64
			coin string
		}{{gp, "gp"}, {sp, "sp"}, {cpLeft, "cp"}} {
			if p.n != 0 {
				parts = append(parts, localeNumber(p.n)+" "+coin(p.coin))
			}
		}
		return strings.Join(parts, ", "), &cp
	}
	if m, ok := c.d["valueMult"]; ok {
		return "base value ×" + text(m), nil
	}
	return "", nil
}

// weightText ports Parser.itemWeightToFull.
func weightText(d map[string]any) string {
	note := ""
	if n := str(d, "weightNote"); n != "" {
		note = " " + n
	}
	w := floatField(d, "weight")
	if w != 0 {
		if w == math.Round(w) {
			return jsNumber(w) + " lb." + note
		}
		ip := math.Floor(w)
		if g, ok := numberToVulgar(w-ip, false); ok {
			lead := ""
			if ip != 0 {
				lead = jsNumber(ip)
			}
			return lead + g + " lb." + note
		}
		if w < 1 {
			return localeNumber(w*16) + " oz." + note
		}
		return localeNumber(w) + " lb." + note
	}
	if m, ok := d["weightMult"]; ok {
		return "base weight ×" + text(m)
	}
	return ""
}

// jsNumber formats n as JavaScript's String(n) does for ordinary values.
func jsNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

var vulgarDigits = map[string]string{"125": "⅛", "2": "⅕", "25": "¼", "375": "⅜", "4": "⅖", "5": "½",
	"6": "⅗", "625": "⅝", "75": "¾", "8": "⅘", "875": "⅞"}

// numberToVulgar ports Parser.numberToVulgar: it works on the decimal
// digits, so 1.2 - 1 (0.19999999999999996) has no glyph. ok is false when
// there is no glyph and fallback (to numberToFractional) is off.
func numberToVulgar(n float64, fallback bool) (string, bool) {
	s := strings.TrimPrefix(jsNumber(n), "-")
	pre, frac, isFrac := strings.Cut(s, ".")
	if !isFrac {
		return jsNumber(n), true
	}
	if pre == "0" {
		pre = ""
	}
	if n < 0 {
		pre = "-" + pre
	}
	if g, ok := vulgarDigits[frac]; ok {
		return pre + g, true
	}
	f, _ := strconv.ParseFloat("0."+frac, 64)
	for _, v := range []struct {
		val float64
		g   string
	}{{1.0 / 3, "⅓"}, {2.0 / 3, "⅔"}, {1.0 / 6, "⅙"}, {5.0 / 6, "⅚"}} {
		if strconv.FormatFloat(f, 'f', 2, 64) == strconv.FormatFloat(v.val, 'f', 2, 64) {
			return pre + v.g, true
		}
	}
	if fallback {
		return numberToFractional(n), true
	}
	return "", false
}

// numberToFractional ports Parser.numberToFractional ("3/20", "3/2").
func numberToFractional(n float64) string {
	neg := n < 0
	n, _ = strconv.ParseFloat(strconv.FormatFloat(math.Abs(n), 'f', 6, 64), 64)
	if n == math.Round(n) { // also 0; 5etools gets there through a float GCD
		out := jsNumber(n)
		if neg && n != 0 {
			out = "-" + out
		}
		return out
	}
	den := math.Pow(10, float64(len(jsNumber(n))-2))
	num := n * den
	g := gcd(num, den)
	num, den = math.Floor(num/g), math.Floor(den/g)
	out := jsNumber(num)
	if den != 1 {
		out += "/" + jsNumber(den)
	}
	if neg {
		out = "-" + out
	}
	return out
}

func gcd(a, b float64) float64 {
	for b != 0 {
		a, b = b, math.Mod(a, b)
	}
	return a
}

// localeNumber formats n like toLocaleStringVe (Intl.NumberFormat):
// thousands separators and up to three decimals.
func localeNumber(n float64) string {
	s := strconv.FormatFloat(math.Round(n*1000)/1000, 'f', -1, 64)
	intPart, frac, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if neg {
		out = "-" + out
	}
	if frac != "" {
		out += "." + frac
	}
	return out
}

func numFloat(v any) float64 {
	switch n := v.(type) {
	case interface{ Float64() (float64, error) }:
		f, _ := n.Float64()
		return f
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

func floatField(m map[string]any, k string) float64 { return numFloat(m[k]) }

var damageTypeNames = map[string]string{
	"A": "acid", "B": "bludgeoning", "C": "cold", "F": "fire", "O": "force", "L": "lightning",
	"N": "necrotic", "P": "piercing", "I": "poison", "Y": "psychic", "R": "radiant", "S": "slashing",
	"T": "thunder",
}

// damage ports the damage half of getRenderedDamageAndProperties.
func (c *itemConv) damage() string {
	d := c.d
	var parts []string
	if ac, ok := num(d["ac"]); ok {
		dexMax, hasDexMax := num(d["dexterityMax"])
		if _, set := d["dexterityMax"]; !set && c.typeAbv == "MA" {
			dexMax, hasDexMax = 2, true
		}
		_, dexSet := d["dexterityMax"]
		addDex := dexSet || (c.typeAbv != "HA" && c.typeAbv != "S")
		s := "AC "
		if c.typeAbv == "S" {
			s += "+"
		}
		s += strconv.Itoa(ac)
		if addDex {
			s += " + Dex"
			if hasDexMax && dexMax != 0 {
				s += fmt.Sprintf(" (max %d)", dexMax)
			}
		}
		parts = append(parts, s)
	}
	if sp := text(d["acSpecial"]); sp != "" {
		if _, ok := d["ac"]; ok {
			parts = append(parts, sp)
		} else {
			parts = append(parts, "AC "+sp)
		}
	}
	if dmg := str(d, "dmg1"); dmg != "" {
		s := "{@damage " + strings.TrimSpace(dmg) + "}"
		if dt := damageTypeNames[str(d, "dmgType")]; dt != "" {
			if !c.classic {
				dt = textutil.TitleCase(dt)
			}
			s += " " + dt
		}
		parts = append(parts, s)
	}
	if sp := text(d["speed"]); sp != "" {
		parts = append(parts, "Speed: "+sp)
	}
	if cc := text(d["carryingCapacity"]); cc != "" && cc != "0" {
		parts = append(parts, "Carrying Capacity: "+cc+" lb.")
	}
	if veh := c.vehicle(); veh != "" {
		parts = append(parts, veh)
	}
	if bar := obj(d["barDimensions"]); bar != nil {
		var dims []string
		for _, k := range []struct{ key, word string }{{"l", "long"}, {"w", "wide"}, {"h", "thick"}} {
			if v := floatField(bar, k.key); v != 0 {
				dims = append(dims, inches(v)+" "+k.word)
			}
		}
		parts = append(parts, strings.Join(dims, " × "))
	}
	return strings.Join(parts, ", ")
}

// inches is Parser.getInchesToFull with isShort.
func inches(v float64) string {
	ft := math.Floor(v / 12)
	in := math.Mod(v, 12)
	var parts []string
	if ft != 0 {
		parts = append(parts, jsNumber(ft)+" ft.")
	}
	if in != 0 {
		s, _ := numberToVulgar(in, true)
		parts = append(parts, s+" in.")
	}
	return strings.Join(parts, " ")
}

// vehicle renders the vehicle stats lines, joined with "; " (5etools
// separates them with line breaks).
func (c *itemConv) vehicle() string {
	d := c.d
	var lines []string
	if v := floatField(d, "vehSpeed"); v != 0 {
		s, _ := numberToVulgar(v, true)
		lines = append(lines, "Speed: "+s+" mph")
	}
	var cap []string
	if v := floatField(d, "capCargo"); v != 0 {
		unit := "ton"
		if v > 1 {
			unit = "tons"
		}
		cap = append(cap, numberToFractional(v)+" "+unit+" cargo")
	}
	if v, ok := num(d["capPassenger"]); ok && v != 0 {
		unit := "passengers"
		if v == 1 {
			unit = "passenger"
		}
		cap = append(cap, fmt.Sprintf("%d %s", v, unit))
	}
	if cap != nil {
		lines = append(lines, "Carrying Capacity: "+strings.Join(cap, ", "))
	}
	if v := money(d, "travelCost"); v != "" {
		lines = append(lines, "Personal Travel Cost: "+v+" per mile per passenger")
	}
	if v := money(d, "shippingCost"); v != "" {
		lines = append(lines, "Shipping Cost: "+v+" per 100 pounds per mile")
	}
	var lower []string
	if v := text(d["crew"]); v != "" {
		lower = append(lower, "Crew "+v)
	}
	if lo, hi := text(d["crewMin"]), text(d["crewMax"]); lo != "" && hi != "" {
		lower = append(lower, "Crew "+lo+"-"+hi)
	}
	if v := text(d["vehAc"]); v != "" {
		lower = append(lower, "AC "+v)
	}
	if v := text(d["vehHp"]); v != "" {
		s := "HP " + v
		if t := text(d["vehDmgThresh"]); t != "" {
			s += ", Damage Threshold " + t
		}
		lower = append(lower, s)
	}
	if lower != nil {
		lines = append(lines, strings.Join(lower, ", "))
	}
	return strings.Join(lines, "; ")
}

// money ports Parser._moneyToFull (an amount in cp, shown in the largest
// coin that keeps it whole).
func money(d map[string]any, prop string) string {
	if _, ok := d[prop]; !ok {
		if m, ok := d[prop+"Mult"]; ok {
			return "base value ×" + text(m)
		}
		return ""
	}
	v := floatField(d, prop)
	coin, mult := "gp", 0.01
	switch {
	case v == 0:
	case v != math.Round(v) && v < 1:
		coin, mult = "cp", 1
	default:
		for _, c := range []struct {
			coin string
			mult float64
		}{{"gp", 0.01}, {"sp", 0.1}, {"cp", 1}} {
			if x := v * c.mult; x == math.Round(x) {
				coin, mult = c.coin, c.mult
				break
			}
		}
	}
	return localeNumber(v*mult) + " " + coin
}

var templateRe = regexp.MustCompile(`{{([^}]+)}}`)

// properties ports _getPropertiesText. Property names link to the
// property entities.
func (c *itemConv) properties() string {
	d := c.d
	type entry struct {
		uid, note string
		p         *itemProp
	}
	var props []entry
	for _, v := range list(d["property"]) {
		var e entry
		switch v := v.(type) {
		case string:
			e.uid = v
		case map[string]any:
			e.uid, e.note = str(v, "uid"), str(v, "note")
		}
		if e.p = c.a.prop(e.uid); e.p != nil {
			props = append(props, e)
		}
	}
	sort.SliceStable(props, func(i, j int) bool { return props[i].p.Name < props[j].p.Name }) // case-sensitive, as SortUtil.ascSort
	usedDmg2, usedRange := false, false
	var out []string
	for _, e := range props {
		link := func(display string) string {
			return "{@itemProperty " + e.p.Abbrev + "|" + e.p.Source + "|" + display + "}"
		}
		s := link(e.p.Name)
		if e.p.Template != "" {
			s = templateRe.ReplaceAllStringFunc(e.p.Template, func(m string) string {
				switch path := m[2 : len(m)-2]; path {
				case "prop_name":
					return link(e.p.Name)
				case "prop_name_lower":
					return link(strings.ToLower(e.p.Name))
				case "item.dmg1", "item.dmg2":
					if path == "item.dmg2" {
						usedDmg2 = true
					}
					if v := str(d, path[5:]); v != "" {
						return "{@damage " + strings.TrimSpace(v) + "}"
					}
					return ""
				case "item.ammoType":
					if v := str(d, "ammoType"); v != "" {
						return "{@item " + textutil.TitleCase(v) + "}"
					}
					return ""
				default:
					if path == "item.range" {
						usedRange = true
					}
					return templateValue(d, path, c.classic)
				}
			})
		}
		if e.note != "" {
			s += " (" + e.note + ")"
		}
		out = append(out, s)
	}
	if !usedDmg2 && str(d, "dmg2") != "" {
		out = append([]string{"alt. {@damage " + strings.TrimSpace(str(d, "dmg2")) + "}"}, out...)
	}
	if !usedRange && text(d["range"]) != "" {
		out = append(out, "range "+text(d["range"])+" ft.")
	}
	return strings.Join(out, ", ")
}

// templateValue resolves a {{...}} template path against the item
// (Renderer.utils.applyTemplate): "item.detail1", "getFullImmRes item.resist".
func templateValue(d map[string]any, path string, classic bool) string {
	args := strings.Fields(path)
	fn := ""
	if len(args) == 2 {
		fn, args = args[0], args[1:]
	}
	if len(args) != 1 {
		return "{@i bad template " + path + "}"
	}
	root, rest, _ := strings.Cut(args[0], ".")
	if root != "item" || rest == "" {
		return "{@i unknown template root: \"" + root + "\"}"
	}
	var v any = d
	for _, k := range strings.Split(rest, ".") {
		v = obj(v)[k]
	}
	switch fn {
	case "":
	case "getFullImmRes":
		names := toStrings(v)
		if !classic {
			for i := range names {
				names[i] = textutil.TitleCase(names[i])
			}
		}
		return joinAndList(names)
	default:
		return "{@i unknown template function " + fn + "}"
	}
	switch v := v.(type) {
	case nil:
		return "undefined"
	case []any:
		return strings.Join(toStrings(v), ",")
	}
	return text(v)
}

func toStrings(v any) []string {
	var out []string
	for _, x := range list(v) {
		if s := text(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func joinAndList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
}

// masteryText ports getRenderedMastery, without the "Mastery: " prefix.
func (c *itemConv) masteryText() string {
	var out []string
	for _, v := range list(c.d["mastery"]) {
		switch v := v.(type) {
		case string:
			out = append(out, "{@itemMastery "+v+"}")
		case map[string]any:
			out = append(out, "{@itemMastery "+str(v, "uid")+"} ("+str(v, "note")+")")
		}
	}
	return strings.Join(out, ", ")
}

var itemEntryRe = regexp.MustCompile(`^{#itemEntry ([^}]+)}$`)

// fullEntries ports enhanceItem's _fullEntries and _fullAdditionalEntries,
// after expanding {#itemEntry} references (DataLoaderDereferencerItemEntries).
func (c *itemConv) fullEntries(group []string) (ents, extra []any) {
	d := c.d
	ents = c.expandItemEntries(list(d["entries"]))
	extra = c.expandItemEntries(list(d["additionalEntries"]))
	if t := c.a.typ(str(d, "type")); t != nil && t.Entries != nil {
		ents = append(ents, t.Entries...)
	}
	for _, v := range list(d["property"]) {
		uid := text(v)
		if m := obj(v); m != nil {
			uid = str(m, "uid")
		}
		if p := c.a.prop(uid); p != nil && p.Entries != nil {
			ents = append(ents, p.Entries...)
		}
	}
	// enhanceItem goes by the item's type here, not its barding type.
	typeAbv, _, _ := strings.Cut(str(d, "type"), "|")
	switch typeAbv {
	case "LA", "MA", "HA":
		if boolField(d, "stealth") {
			if c.classic {
				ents = append(ents, "The wearer has disadvantage on Dexterity ({@skill Stealth}) checks.")
			} else {
				ents = append(ents, "The wearer has {@variantrule Disadvantage|XPHB} on Dexterity ({@skill Stealth|XPHB}) checks.")
			}
		}
		if s := text(d["strength"]); typeAbv == "HA" && s != "" {
			ents = append(ents, "If the wearer has a Strength score lower than "+s+", their speed is reduced by 10 feet.")
		}
	case "SCF":
		if s := c.focusText(); s != "" {
			ents = append(ents, s)
		}
	}
	for _, v := range list(d["mastery"]) {
		uid := text(v)
		if m := obj(v); m != nil {
			uid = str(m, "uid")
		}
		m := c.a.mastery(uid)
		if m == nil || m["entries"] == nil {
			continue
		}
		ents = append(ents, map[string]any{"type": "entries", "name": "Mastery: " + str(m, "name"),
			"source": str(m, "source"), "page": m["page"], "entries": m["entries"]})
	}
	if c.group && len(group) > 0 && !boolField(d, "itemsHidden") {
		items := make([]any, len(group))
		for i, g := range group {
			items[i] = "{@item " + g + "}"
		}
		ents = append(ents, "Multiple variations of this item exist, as listed below:",
			map[string]any{"type": "list", "items": items})
	}
	switch str(d, "type") {
	case "T", "AT", "INS", "GS":
		extra = append(extra, map[string]any{"type": "hr"},
			"{@note See the {@variantrule Tool Proficiencies|XGE} entry for more information.}")
	}
	if x := c.a.typeExtras[typeKey(str(d, "type"))]; str(d, "type") != "" && x != nil {
		extra = append(extra, map[string]any{"type": "entries", "entries": x})
	}
	return ents, extra
}

func (c *itemConv) expandItemEntries(in []any) []any {
	var out []any
	for _, v := range in {
		s, ok := v.(string)
		m := itemEntryRe.FindStringSubmatch(strings.TrimSpace(s))
		if !ok || m == nil {
			out = append(out, v)
			continue
		}
		name, src, _ := strings.Cut(m[1], "|")
		tpl := c.a.itemEntry[lowerOr(src, "dmg")][strings.ToLower(name)]
		if tpl == nil {
			out = append(out, v) // left for the build report
			continue
		}
		applied := walkStrings(deepCopy(tpl).([]any), func(s string) string {
			return templateRe.ReplaceAllStringFunc(s, func(m string) string {
				return templateValue(c.d, m[2:len(m)-2], c.classic)
			})
		})
		out = append(out, applied...)
	}
	return out
}

// focusText ports enhanceItem's spellcasting focus lines.
func (c *itemConv) focusText() string {
	d := c.d
	scf := str(d, "scfType")
	if c.group && scf == "arcane" && str(d, "source") == "ERLW" {
		return "" // Eberron's dragonshard focus groups explain themselves
	}
	if !c.classic {
		switch scf {
		case "arcane":
			return "An Arcane Focus takes a specific form and is bejeweled or carved to channel arcane magic. A {@class Sorcerer|XPHB}, {@class Warlock|XPHB}, or {@class Wizard|XPHB} can use such an item as a {@variantrule Spellcasting Focus|XPHB}."
		case "druid":
			return "A Druidic Focus takes a specific form and is carved, tied with ribbon, or painted to channel primal magic. A {@class Druid|XPHB} or {@class Ranger|XPHB} can use such an object as a {@variantrule Spellcasting Focus|XPHB}."
		case "holy":
			return "A Holy Symbol takes a specific form and is bejeweled or painted to channel divine magic. A {@class Cleric|XPHB} or {@class Paladin|XPHB} can use a Holy Symbol as a {@variantrule Spellcasting Focus|XPHB}."
		}
		return ""
	}
	if c.group {
		switch {
		case scf == "arcane":
			return "An arcane focus is a special item—an orb, a crystal, a rod, a specially constructed staff, a wand-like length of wood, or some similar item—designed to channel the power of arcane spells. A {@class sorcerer}, {@class warlock}, or {@class wizard} can use such an item as a spellcasting focus."
		case scf == "druid":
			return "A druidic focus might be a sprig of mistletoe or holly, a wand or scepter made of yew or another special wood, a staff drawn whole out of a living tree, or a totem object incorporating feathers, fur, bones, and teeth from sacred animals. A {@class druid} can use such an object as a spellcasting focus."
		case scf == "holy":
			return "A holy symbol is a representation of a god or pantheon. It might be an amulet depicting a symbol representing a deity, the same symbol carefully engraved or inlaid as an emblem on a shield, or a tiny box holding a fragment of a sacred relic. A cleric or paladin can use a holy symbol as a spellcasting focus. To use the symbol in this way, the caster must hold it in hand, wear it visibly, or bear it on a shield."
		}
		return ""
	}
	switch scf {
	case "arcane":
		return "An arcane focus is a special item designed to channel the power of arcane spells. A {@class sorcerer}, {@class warlock}, or {@class wizard} can use such an item as a spellcasting focus."
	case "druid":
		return "A {@class druid} can use this object as a spellcasting focus."
	case "holy":
		return "A holy symbol is a representation of a god or pantheon. A {@class cleric} or {@class paladin} can use a holy symbol as a spellcasting focus. To use the symbol in this way, the caster must hold it in hand, wear it visibly, or bear it on a shield."
	}
	return ""
}

// walkStrings applies f to every string in an entries tree, except under
// keys that hold no text (the same idea as 5etools' walker key blocklist).
func walkStrings(v []any, f func(string) string) []any {
	for i := range v {
		v[i] = walkValue(v[i], f)
	}
	return v
}

var walkSkipKeys = map[string]bool{"type": true, "source": true, "page": true, "style": true,
	"href": true, "id": true, "data": true, "colStyles": true, "attributes": true}

func walkValue(v any, f func(string) string) any {
	switch t := v.(type) {
	case string:
		return f(t)
	case []any:
		return walkStrings(t, f)
	case map[string]any:
		for k, x := range t {
			if !walkSkipKeys[k] {
				t[k] = walkValue(x, f)
			}
		}
		return t
	}
	return v
}

func deepCopy(v any) any {
	switch t := v.(type) {
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = deepCopy(x)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = deepCopy(x)
		}
		return out
	}
	return v
}

// italiciser ports _getRenderedEntries_handlerConvertNamesToItalics: the
// item's name (or its plural, or the name without a parenthetical) in
// plain text becomes {@i …}. Sentient items match case-sensitively. Unlike
// 5etools, a match must also start at a word boundary.
func italiciser(name string, sentient bool) func(string) string {
	norm := func(s string) string {
		if sentient {
			return s
		}
		return strings.ToLower(s)
	}
	base := norm(name)
	targets := []string{base, plural(base)}
	if i := strings.Index(base, " ("); i > 0 {
		targets = append(targets, base[:i])
	}
	return func(s string) string {
		var b strings.Builder
		depth := 0
		i := 0
		for i < len(s) {
			switch {
			case strings.HasPrefix(s[i:], "{@"):
				depth++
			case s[i] == '}' && depth > 0:
				depth--
			}
			if depth == 0 && (i == 0 || !isWordByte(s[i-1])) {
				matched := false
				for _, t := range targets {
					end := i + len(t)
					if end <= len(s) && norm(s[i:end]) == t && (end == len(s) || !isWordByte(s[end])) {
						b.WriteString("{@i " + s[i:end] + "}")
						i = end
						matched = true
						break
					}
				}
				if matched {
					continue
				}
			}
			b.WriteByte(s[i])
			i++
		}
		return b.String()
	}
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// plural is a small StrUtil.toPlural.
func plural(s string) string {
	switch {
	case s == "":
		return s
	case strings.HasSuffix(s, "y") && len(s) > 1 && !strings.ContainsRune("aeiou", rune(s[len(s)-2])):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "z"),
		strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	}
	return s + "s"
}

// itemFilters sets the body's search and filter fields (T63) from the
// data.
func itemFilters(d map[string]any, it *body.Item) {
	it.Aliases = strs(d, "alias")
	it.Sentient, it.Cursed = boolField(d, "sentient"), boolField(d, "curse")
	it.DamageType = damageTypeNames[str(d, "dmgType")]
}
