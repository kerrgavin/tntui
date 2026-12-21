// Oracle: prints, for every feat and optional feature (and for the
// prerequisites of backgrounds), what 5etools computes: the category and
// prerequisite line and the list-mode prerequisite as entry strings (tags
// kept), the repeatable line, and the feat's entries with ability score
// increases merged in, as one JSON object per line. Used to check the Go
// feat adapter and prerequisite port.
//
//   cd 5etools-src && node ../tools/oracle/feats.mjs <classic|one>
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

// Keep tags: 5etools renders the "choose.entry" ability text to HTML.
const r = Renderer.get();
const render = r.render.bind(r);
r.render = (x, ...rest) => typeof x === "string" ? x : render(x, ...rest);

const pre = Renderer.utils.prerequisite;
const out = (kind, it, extra) => {
	try {
		console.log(JSON.stringify({
			kind, name: it.name, source: it.source,
			prereq: pre.getEntry(it.prerequisite, {styleHint: style}),
			prereqList: pre.getEntry(it.prerequisite, {isListMode: true, styleHint: style}),
			...extra?.(),
		}));
	} catch (e) {
		console.log(JSON.stringify({kind, name: it.name, source: it.source, error: String(e)}));
	}
};

const feats = await DataUtil.loadJSON("data/feats.json");
for (const f of feats.feat) {
	if (f._copy) continue;
	out("feat", f, () => ({
		header: Renderer.feat.getJoinedCategoryPrerequisites(f.category, pre.getEntry(f.prerequisite, {styleHint: style})),
		repeatable: f.repeatableHidden ? "" : (Renderer.utils.getRepeatableEntry(f) ?? ""),
		entries: Renderer.feat.getFeatRendereableEntriesMeta(f).entryMain.entries,
	}));
}
// Optional features: every one, with its cost and type lines (T49).
const opts = await DataUtil.loadJSON("data/optionalfeatures.json");
for (const it of opts.optionalfeature) {
	if (it._copy) continue;
	out("optionalfeature", it, () => ({
		cost: Renderer.optionalfeature.getCostEntry(it) ?? "",
		type: Renderer.optionalfeature.getTypeText(it),
	}));
}
for (const [file, prop] of [["backgrounds.json", "background"], ["bastions.json", "facility"]]) {
	const d = await DataUtil.loadJSON(`data/${file}`);
	for (const it of d[prop] || []) if (it.prerequisite && !it._copy) out(prop, it);
}
ut.unpatchLoadJson();
