// Oracle: prints a monster stat block or a spell as plain text from
// 5etools' own compact renderer, to check the Go layouts against it.
//
//   cd 5etools-src && node ../tools/oracle/statblock.mjs <classic|one> <file> <name>
//
// The file's "monster" or "spell" array is searched for the name.
import "../../5etools-src/js/parser.js";
import "../../5etools-src/js/utils.js";
import "../../5etools-src/js/render.js";
import "../../5etools-src/js/render-dice.js";
import "../../5etools-src/js/utils-dataloader.js";
import "../../5etools-src/js/hist.js";
import * as ut from "../../5etools-src/node/util.js";

const [style, file, name] = process.argv.slice(2);
ut.patchLoadJson();
globalThis.VetoolsConfig = {get: (group, key) => key === "style" ? style : undefined, set () {}};
globalThis.ScaleCreature = {isCrInScaleRange: () => false};
// Browser-only helpers (homebrew, prerelease) answer "nothing" to any call.
const nothing = new Proxy({}, {get: () => () => null});
globalThis.PrereleaseUtil = nothing;
globalThis.BrewUtil2 = nothing;
RegExp.escape ||= s => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); // Node 20 lacks it
globalThis.UiUtil = {intToBonus: (n, {isPretty} = {}) => `${n >= 0 ? "+" : isPretty ? "\u2212" : "-"}${Math.abs(n)}`};
globalThis.ScaleSpellSummonedCreature = {}; globalThis.ScaleClassSummonedCreature = {};
const data = await DataUtil.loadJSON(file);
let html;
if (data.spell) {
	const sp = data.spell.find(s => s.name === name);
	if (!sp) { console.error("not found"); process.exit(1); }
	html = Renderer.spell.getCompactRenderedString(sp, {isEmbeddedEntity: true});
} else {
	const mon = data.monster.find(m => m.name === name);
	if (!mon) { console.error("not found"); process.exit(1); }
	const legGroups = (await DataUtil.loadJSON("data/bestiary/legendarygroups.json")).legendaryGroup;
	DataUtil.monster.getLegendaryGroup = m => m.legendaryGroup ? legGroups.find(g => g.name === m.legendaryGroup.name && g.source === m.legendaryGroup.source) : null;
	html = Renderer.monster.getCompactRenderedString(mon, {isEmbeddedEntity: true});
}
// HTML → text: rows and paragraphs become lines.
const text = html
	.replace(/<(\/tr|\/p|br|\/h3|\/div|\/li)[^>]*>/g, "\n")
	.replace(/<\/t[dh]>/g, "  ")
	.replace(/<[^>]+>/g, "")
	.replace(/&nbsp;/g, " ").replace(/&amp;/g, "&").replace(/&quot;/g, "\"").replace(/&#39;/g, "'").replace(/&lt;/g, "<").replace(/&gt;/g, ">")
	.split("\n").map(l => l.replace(/\s+/g, " ").trim()).filter(Boolean).join("\n");
ut.unpatchLoadJson();
console.log(text);
