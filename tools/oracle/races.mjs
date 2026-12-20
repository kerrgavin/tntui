// Oracle: prints, for every species 5etools' races page lists (races,
// subraces merged into their race, base races) and their versions, the
// attribute list (ability scores, creature type, size, speed) and the main
// entries as 5etools computes them, as one JSON object per line with tags
// stripped. Used to check the Go species adapter (T46).
//
//   cd 5etools-src && node ../tools/oracle/races.mjs <classic|one>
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
globalThis.ExcludeUtil = {isExcluded: () => false};
RegExp.escape ||= s => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
globalThis.UiUtil = {intToBonus: (n, {isPretty = false} = {}) => `${n >= 0 ? "+" : isPretty ? "−" : "-"}${Math.abs(n)}`};

const text = s => Renderer.stripTags(String(s ?? ""))
	.replace(/<[^>]+>/g, " ").replace(/&nbsp;/g, " ").replace(/&amp;/g, "&").replace(/&quot;/g, "\"").replace(/&[a-z]+;/g, " ")
	.replace(/‑/g, "-").replace(/\[[−+]\]/g, " ").replace(/\s+/g, " ").trim();
const render = ent => text(Renderer.get().setFirstSection(true).render(ent));

const {race: races} = await DataUtil.race.loadJSON({isAddBaseRaces: true});
const out = (r, versionOf) => {
	try {
		const meta = Renderer.race.getRaceRenderableEntriesMeta(r, {styleHint: style});
		console.log(JSON.stringify({
			name: r.name, source: r.source, versionOf: versionOf ?? "",
			attributes: (meta.entryAttributes?.items ?? []).map(it => render(it)),
			entries: render(meta.entryMain),
			heightWeight: r.heightAndWeight && !r._isBaseRace
				? render({entries: Renderer.race.getHeightAndWeightEntries(r, {isStatic: true})}) : "",
		}));
	} catch (e) {
		console.log(JSON.stringify({name: r.name, source: r.source, error: String(e)}));
	}
};
for (const r of races) {
	if (r._copy) continue;
	out(r);
	for (const v of DataUtil.proxy.getVersions("race", r)) out(v, `${r.name}|${r.source}`);
}
ut.unpatchLoadJson();
