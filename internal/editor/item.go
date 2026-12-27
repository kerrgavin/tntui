package editor

import (
	"reflect"
	"strconv"
	"strings"

	"tntui/internal/body"
	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/schema"
	"tntui/internal/textutil"
)

// The item forms (T72). An item's card is display text the builder works
// out from 5etools data (the type line, value, weight, damage); here those
// fields are in the form, and follow what they're made from while they
// match it, as a monster's passive Perception does:
//
//   - the type line follows the types, rarity, attunement and base item;
//   - the subtype follows the weapon types or the base item;
//   - value and weight follow the numbers in cp and lb.
//
// An item can be made from a base item (its damage, properties, weight
// and types) and a generic variant (its rarity, attunement and text), as
// "+1 Longsword" is made from Longsword and "+1 Weapon".

var itemTypeOptions = func() []schema.Option {
	var out []schema.Option
	for _, t := range []string{"wondrous item", "potion", "ring", "rod", "scroll", "staff", "wand",
		"simple weapon", "martial weapon", "melee weapon", "ranged weapon", "ammunition", "firearm",
		"light armor", "medium armor", "heavy armor", "shield", "adventuring gear", "spellcasting focus",
		"artisan's tools", "tools", "instrument", "gaming set", "poison", "tattoo", "trade good",
		"food and drink", "mount", "vehicle (land)", "vehicle (water)", "vehicle (air)", "treasure", "generic variant"} {
		out = append(out, schema.Option{Value: t})
	}
	return out
}()

func itemSpec(k model.Kind) kindSpec {
	h := hint{
		order: []string{"name", "baseItem", "variant", "types", "rarity", "attunement", "typeLine", "subType", "tier",
			"damage", "damageType", "properties", "mastery", "valueCp", "value", "weightLb", "weight",
			"entries", "additionalEntries", "sentient", "cursed", "group", "lootTables", "aliases"},
		hidden: map[string]bool{"source": true, "page": true},
		show: map[string]bool{"typeLine": true, "subType": true, "tier": true, "value": true, "weight": true,
			"damage": true, "properties": true, "mastery": true},
		enums: map[string][]schema.Option{"types": itemTypeOptions},
		refs: map[string]refHint{"baseItem": {kind: model.KindBaseItem},
			"variant": {kind: model.KindMagicVariant}},
	}
	spec := kindSpec{context: "items", label: "item", hint: h,
		preview: func(e *Editor, b any, _ model.Edition, w int) render.Doc { return e.r.ItemCard(b.(*body.Item), w) },
		note:    itemNote,
		follow:  func(c editCtx, before, after any) { followItem(c, before.(*body.Item), after.(*body.Item)) },
	}
	blank := func(name, source string, ed model.Edition, it *body.Item) any {
		it.Name, it.Source = name, source
		if len(it.Entries) == 0 {
			it.Entries = entries.Nodes{entries.Text(itemPlaceholder)}
		}
		c := editCtx{edition: ed}
		it.TypeLine, it.SubType = itemTypeLine(c, it), itemSubType(c, it)
		it.Value, it.Weight = valueText(it.ValueCP, ed), weightText(it.WeightLb)
		return it
	}
	switch k {
	case model.KindItem:
		spec.blank = func(name, source string, ed model.Edition) any {
			return blank(name, source, ed, &body.Item{Types: []string{"wondrous item"}, Rarity: "uncommon"})
		}
	case model.KindBaseItem:
		spec.label, spec.word = "base item", "baseitem"
		h.hidden = map[string]bool{"source": true, "page": true, "baseItem": true, "variant": true}
		spec.hint = h
		spec.blank = func(name, source string, ed model.Edition) any {
			cp := 100.0
			return blank(name, source, ed, &body.Item{Types: []string{"adventuring gear"}, Rarity: "none",
				ValueCP: &cp, WeightLb: 1, Entries: entries.Nodes{entries.Text("What the item is for.")}})
		}
	case model.KindMagicVariant:
		spec.label, spec.word = "magic variant", "variant"
		h.hidden = map[string]bool{"source": true, "page": true, "variant": true}
		spec.hint = h
		spec.blank = func(name, source string, ed model.Edition) any {
			return blank(name, source, ed, &body.Item{Types: []string{"generic variant"}, Rarity: "uncommon",
				Entries: entries.Nodes{entries.Text("What the variant adds to the item it's applied to.")}})
		}
	}
	return spec
}

const itemPlaceholder = "What the item does."

// casing is the edition's casing of card text: "Wondrous item, rare" in
// 2014 books, "Wondrous Item, Rare" in 2024 ones.
func (c editCtx) casing(s string) string {
	if c.edition == model.EditionClassic {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return textutil.TitleCase(s)
}

// item loads the entry of kind k named "Name|Source"; nil if there's none.
func (c editCtx) item(k model.Kind, key string) *body.Item {
	name, src, _ := strings.Cut(key, "|")
	if c.ed == nil || name == "" {
		return nil
	}
	id, ok := c.ed.cat.Resolve(model.Ref{Kind: k, Name: name, Source: src})
	if !ok {
		return nil
	}
	var it body.Item
	if c.ed.cat.Body(id, &it) != nil {
		return nil
	}
	return &it
}

func isWeaponType(t string) bool { return strings.HasSuffix(t, " weapon") }

var hiddenRarity = map[string]bool{"": true, "none": true, "unknown": true, "unknown (magic)": true, "varies": true}

// itemTypeLine is the line under the name: "Weapon ({@item
// Longsword|XPHB}), Rare (Requires Attunement)".
func itemTypeLine(c editCtx, it *body.Item) string {
	var parts []string
	if base := c.item(model.KindBaseItem, it.BaseItem); base != nil {
		name, src, _ := strings.Cut(it.BaseItem, "|")
		parts = append(parts, base.TypeLine+" ({@item "+name+"|"+src+"})")
	} else {
		weapon := false
		for _, t := range it.Types {
			if isWeaponType(t) {
				if !weapon {
					parts = append(parts, c.casing("weapon"))
				}
				weapon = true
				continue
			}
			parts = append(parts, c.casing(t))
		}
	}
	if !hiddenRarity[it.Rarity] {
		parts = append(parts, c.casing(it.Rarity))
	}
	line := strings.Join(parts, ", ")
	if att := attunementText(c, it.Attunement); att != "" {
		line = strings.TrimSpace(line + " " + att)
	}
	return line
}

func attunementText(c editCtx, a string) string {
	classic := c.edition == model.EditionClassic
	switch a = strings.TrimSpace(a); a {
	case "":
		return ""
	case "required":
		if classic {
			return "(requires attunement)"
		}
		return "(Requires Attunement)"
	case "optional":
		if classic {
			return "(attunement optional)"
		}
		return "(Attunement Optional)"
	}
	if classic {
		return "(requires attunement " + a + ")"
	}
	return "(Requires Attunement " + textutil.TitleCase(a) + ")"
}

// itemSubType is "Martial Weapon, Melee Weapon": the base item's, or the
// weapon types.
func itemSubType(c editCtx, it *body.Item) string {
	if base := c.item(model.KindBaseItem, it.BaseItem); base != nil {
		return base.SubType
	}
	var ws []string
	for _, t := range it.Types {
		if isWeaponType(t) {
			ws = append(ws, t)
		}
	}
	return c.casing(strings.Join(ws, ", "))
}

// valueText is a value in cp as printed: "1,500 GP" (2024), "15 gp" (2014).
func valueText(cp *float64, ed model.Edition) string {
	if cp == nil || *cp <= 0 {
		return ""
	}
	n, unit := *cp, "cp"
	switch {
	case n >= 100 && isWhole(n/100):
		n, unit = n/100, "gp"
	case n >= 10 && isWhole(n/10):
		n, unit = n/10, "sp"
	}
	if ed != model.EditionClassic {
		unit = strings.ToUpper(unit)
	}
	return thousands(n) + " " + unit
}

func isWhole(f float64) bool { return f == float64(int64(f)) }

func thousands(f float64) string {
	if !isWhole(f) {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	s := strconv.FormatInt(int64(f), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// weightText is a weight in lb. as printed: "3 lb.", "½ lb.".
func weightText(lb float64) string {
	if lb <= 0 {
		return ""
	}
	whole, frac := int64(lb), lb-float64(int64(lb))
	fracs := map[float64]string{0.25: "¼", 0.5: "½", 0.75: "¾"}
	var s string
	switch v, ok := fracs[frac]; {
	case frac == 0:
		s = strconv.FormatInt(whole, 10)
	case ok && whole == 0:
		s = v
	case ok:
		s = strconv.FormatInt(whole, 10) + v
	default:
		s = strconv.FormatFloat(lb, 'f', -1, 64)
	}
	return s + " lb."
}

// baseFields are what an item takes from its base item.
var baseFields = []string{"Damage", "DamageType", "Properties", "Mastery", "Weight", "WeightLb", "Types"}

// variantFields are what an item takes from its generic variant.
var variantFields = []string{"Effects", "Rarity", "Attunement", "Tier", "Sentient", "Cursed"}

// ownEntries are a generic variant's own text, without the list of base
// items the builder adds.
func ownEntries(v *body.Item) entries.Nodes {
	var out entries.Nodes
	for _, n := range v.Entries {
		if e, ok := n.(entries.Entries); ok && e.Name == "Base items" {
			continue
		}
		out = append(out, n)
	}
	return out
}

// mergedEntries is the text of an item made from a variant and a base
// item: the variant's (or a placeholder), then the base item's.
func mergedEntries(variant, base *body.Item) entries.Nodes {
	var out entries.Nodes
	if variant != nil {
		out = append(out, ownEntries(variant)...)
	}
	if len(out) == 0 {
		out = entries.Nodes{entries.Text(itemPlaceholder)}
	}
	if base != nil {
		out = append(out, base.Entries...)
	}
	return out
}

// specificName is what a variant applied to a base item is called, from
// the variant's list of base items: "+1 Longsword".
func specificName(variant *body.Item, baseKey string) string {
	baseName, _, _ := strings.Cut(baseKey, "|")
	for _, n := range variant.Entries {
		e, ok := n.(entries.Entries)
		if !ok || e.Name != "Base items" {
			continue
		}
		var found string
		entries.Walk(e.Children, func(n entries.Node) bool {
			s, ok := n.(entries.Text)
			if !ok || found != "" {
				return found == ""
			}
			var links []markup.Link
			for _, seg := range markup.Parse(string(s)) {
				if t, ok := seg.(markup.Tag); ok {
					if l, ok := t.Link(); ok {
						links = append(links, l)
					}
				}
			}
			if len(links) == 2 && strings.EqualFold(links[0].Ref.Name, baseName) {
				found = links[1].Ref.Name
			}
			return true
		})
		return found
	}
	return ""
}

// untouched reports whether a field still holds what the app put there:
// nothing, what it was given from before, or the blank item's value.
func untouched(cur reflect.Value, was ...reflect.Value) bool {
	if cur.IsZero() {
		return true
	}
	for _, w := range was {
		if w.IsValid() && reflect.DeepEqual(cur.Interface(), w.Interface()) {
			return true
		}
	}
	return false
}

// field is an item field by Go name, or an invalid Value for a nil item.
func field(it *body.Item, name string) reflect.Value {
	if it == nil {
		return reflect.Value{}
	}
	return reflect.ValueOf(it).Elem().FieldByName(name)
}

// followItem updates what a change affects; see the top of the file.
func followItem(c editCtx, before, after *body.Item) {
	blank := &body.Item{Types: []string{"wondrous item"}, Rarity: "uncommon"}
	oldBase, newBase := c.item(model.KindBaseItem, before.BaseItem), c.item(model.KindBaseItem, after.BaseItem)
	oldVar, newVar := c.item(model.KindMagicVariant, before.Variant), c.item(model.KindMagicVariant, after.Variant)
	take := func(names []string, was, now *body.Item) {
		for _, n := range names {
			cur := field(after, n)
			if !untouched(cur, field(was, n), field(blank, n)) {
				continue
			}
			if v := field(now, n); v.IsValid() {
				cur.Set(v)
			} else {
				cur.Set(reflect.Zero(cur.Type()))
			}
		}
	}
	baseChanged, varChanged := after.BaseItem != before.BaseItem, after.Variant != before.Variant
	if baseChanged {
		take(baseFields, oldBase, newBase)
	}
	if varChanged {
		take(variantFields, oldVar, newVar)
	}
	if baseChanged || varChanged {
		placeholder := entries.Nodes{entries.Text(itemPlaceholder)}
		if untouched(reflect.ValueOf(after.Entries), reflect.ValueOf(mergedEntries(oldVar, oldBase)), reflect.ValueOf(placeholder)) {
			after.Entries = mergedEntries(newVar, newBase)
		}
		if after.Name == before.Name && newVar != nil && newBase != nil {
			old := ""
			if oldVar != nil {
				old = specificName(oldVar, before.BaseItem)
			}
			if name := specificName(newVar, after.BaseItem); name != "" && (strings.HasPrefix(after.Name, "New ") || after.Name == old) {
				after.Name = name
			}
		}
	}
	// The display text follows while it matches what it's made from.
	follow := func(cur *string, was, now string) {
		if *cur == "" || *cur == was {
			*cur = now
		}
	}
	follow(&after.TypeLine, itemTypeLine(c, before), itemTypeLine(c, after))
	follow(&after.SubType, itemSubType(c, before), itemSubType(c, after))
	follow(&after.Value, valueText(before.ValueCP, c.edition), valueText(after.ValueCP, c.edition))
	follow(&after.Weight, weightText(before.WeightLb), weightText(after.WeightLb))
}

// itemNote is the dim text after a row.
func itemNote(c editCtx, b any, path string) string {
	it := b.(*body.Item)
	derived := func(cur, want string) string {
		if cur != want && want != "" {
			return "derived: " + want + "; x follows it"
		}
		return ""
	}
	switch path {
	case "typeLine":
		return derived(it.TypeLine, itemTypeLine(c, it))
	case "subType":
		return derived(it.SubType, itemSubType(c, it))
	case "value":
		return derived(it.Value, valueText(it.ValueCP, c.edition))
	case "weight":
		return derived(it.Weight, weightText(it.WeightLb))
	case "baseItem":
		return "its damage, properties, weight and types"
	case "variant":
		if it.BaseItem == "" {
			return "its rarity and text; with a base item, its name"
		}
		return "its rarity and text"
	}
	return ""
}
