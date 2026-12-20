// Oracle: prints, for every class, the text of 5etools' class sidebar (its
// own js/render-class.js, with the DOM helpers stubbed) in the given style,
// one JSON object per line: {name, source, sections: [{title, text}]}. Used
// to check the Go class adapter's sidebar port.
//
//   cd 5etools-src && node ../tools/oracle/classes.mjs <classic|one>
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
globalThis.ExtensionUtil = {ACTIVE: false};
// DOM helpers: elements become their HTML.
const el = html => ({html, vee: {toggle () {}, txt () {}}, toString () { return html; }});
globalThis.veE = ({html, txt}) => el(html ?? txt ?? "");
globalThis.veT = (strs, ...vals) => el(strs.reduce((a, s, i) => a + s + (i < vals.length ? String(vals[i] ?? "") : ""), ""));
const {RenderClassesSidebar} = await import("../../5etools-src/js/render-class.js");
const impl = style === "classic" ? RenderClassesSidebar._RENDER_CLASSIC : RenderClassesSidebar._RENDER_ONE;
const comp = {_state: {}, _addHookBase: () => () => {}};

const text = s => String(s ?? "").replace(/<\/(p|div|li|td|th|tr|h\d|ul)>|<br>/g, " ")
	.replace(/<[^>]+>/g, "").replace(/&nbsp;/g, " ").replace(/&amp;/g, "&").replace(/&quot;/g, "\"")
	.replace(/&[a-z]+;/g, " ").replace(/\s+/g, " ").trim();

const index = await DataUtil.loadJSON("data/class/index.json");
for (const file of Object.values(index)) {
	const data = await DataUtil.loadJSON(`data/class/${file}`);
	for (const cls of data.class || []) {
		if (cls._copy) continue;
		try {
			const r = Renderer.get().setFirstSection(true);
			const parts = style === "classic"
				? [["Hit Points", impl._getElements_hp({comp, cls, renderer: r})],
					["Proficiencies", impl._getElements_proficiencies({comp, cls})],
					["Starting Equipment", impl._getElements_startingEquipment({comp, cls, renderer: r})]]
				: [["Core Traits", impl._getElements_coreTraits({comp, cls, renderer: r})]];
			parts.push(["Multiclassing", impl._getCommonElements_multiclassing({comp, cls, renderer: r})]);
			console.log(JSON.stringify({
				name: cls.name, source: cls.source,
				sections: parts.filter(([, e]) => e).map(([title, e]) => ({title, text: text(e.html).replace(new RegExp(`^${title}\\s*`), "")})),
			}));
		} catch (e) {
			console.log(JSON.stringify({name: cls.name, source: cls.source, error: String(e.stack)}));
		}
	}
}
ut.unpatchLoadJson();
