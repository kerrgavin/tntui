// Oracle: prints, for every item, base item, item group, generic magic
// variant and specific variant, the card
// header fields as 5etools computes them (type/rarity/attunement line,
// subtype, tier, value, weight, damage, properties, mastery) and the text of
// its entries (merged with type, property and mastery entries), as one JSON
// object per line with tags stripped. Used to check the Go item adapter.
//
//   cd 5etools-src && node ../tools/oracle/items.mjs <classic|one>
import "../../5etools-src/js/parser.js";
import "../../5etools-src/js/utils.js";
import "../../5etools-src/js/render.js";
import "../../5etools-src/js/render-dice.js";
import "../../5etools-src/js/utils-dataloader.js";
import "../../5etools-src/js/hist.js";
import * as ut from "../../5etools-src/node/util.js";

const [style] = process.argv.slice(2);
ut.patchLoadJson();
globalThis.VetoolsConfig = {get: (group, key) => key === "style" ? style : undefined, set () {}};
const nothing = new Proxy({}, {get: () => () => null});
globalThis.PrereleaseUtil = nothing;
globalThis.BrewUtil2 = nothing;
globalThis.BrewUtilShared = nothing;
RegExp.escape ||= s => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
globalThis.UiUtil = {intToBonus: (n) => `${n >= 0 ? "+" : "-"}${Math.abs(n)}`};

const base = await DataUtil.loadJSON("data/items-base.json");
Renderer.item._addBasePropertiesAndTypes(base);
const items = await DataUtil.loadJSON("data/items.json");
items.itemGroup.forEach(it => it._isItemGroup = true);
const mv = await DataUtil.loadJSON("data/magicvariants.json");
// Generic variants and the specific items expanded from them (T45).
const variants = await Renderer.item.pGetGenericAndSpecificVariants(mv.magicvariant, {baseItems: base.baseitem});
const all = [...items.item, ...items.itemGroup, ...base.baseitem, ...variants];

const text = s => Renderer.stripTags(String(s ?? ""))
	.replace(/<[^>]+>/g, "").replace(/&nbsp;/g, " ").replace(/&amp;/g, "&").replace(/&quot;/g, "\"").replace(/&[a-z]+;/g, " ")
	.replace(/‑/g, "-").replace(/\s+/g, " ").trim();
for (const it of all) {
	if (it._copy) continue;
	try {
		Renderer.item.enhanceItem(it, {styleHint: style});
		const meta = Renderer.item.getTransformedTypeEntriesMeta({item: it, styleHint: style});
		const [damage, properties] = Renderer.item.getRenderedDamageAndProperties(it);
		console.log(JSON.stringify({
			name: it.name, source: it.source, category: it._category ?? "",
			typeLine: text(meta.entryTypeRarity), subType: text(meta.entrySubtype), tier: text(meta.entryTier),
			value: text(Parser.itemValueToFullMultiCurrency(it, {styleHint: style})), weight: text(Parser.itemWeightToFull(it)),
			damage: text(damage), properties: text(properties),
			mastery: text(Renderer.item.getRenderedMastery(it, {isSkipPrefix: true})),
			entries: text(Renderer.item.getRenderedEntries(it, {isCompact: true}).replace(/<\/(p|div|li|td|th|tr|caption|h\d|table|ul|ol)>|<br>/g, " ")),
		}));
	} catch (e) {
		console.log(JSON.stringify({name: it.name, source: it.source, error: String(e)}));
	}
}
ut.unpatchLoadJson();
