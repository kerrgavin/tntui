// Oracle: prints entities as resolved by 5etools' own JavaScript, so the Go
// builder's _copy resolution can be compared against it.
//
// Run from the 5etools-src directory, as its scripts expect:
//   cd 5etools-src && node ../tools/oracle/dump.mjs <prop> <file>...
// Example:
//   node ../tools/oracle/dump.mjs monster data/bestiary/bestiary-bgdia.json
//
// Output: a JSON array of every entity that was produced by a _copy, with
// 5etools' bookkeeping fields removed. With --versions, the array instead
// holds every inline _versions variant, as the site's list pages expand
// them.
import "../../5etools-src/js/parser.js";
import "../../5etools-src/js/utils.js";
import "../../5etools-src/js/render.js";
import "../../5etools-src/js/utils-dataloader.js";
import "../../5etools-src/js/hist.js";
import * as ut from "../../5etools-src/node/util.js";

const args = process.argv.slice(2);
const versions = args[0] === "--versions";
if (versions) args.shift();
const [prop, ...files] = args;
if (!prop || !files.length) {
	console.error("usage: dump.mjs [--versions] <prop> <file>...");
	process.exit(2);
}

const out = [];
ut.patchLoadJson();

// Versions read templates from DataLoader's cache, which the site fills as
// pages load. Serve them from template.json (copies resolved) instead.
const templates = await DataUtil.loadJSON("data/bestiary/template.json");
const getAllFromCacheAll = DataLoader.getAllFromCacheAll.bind(DataLoader);
DataLoader.getAllFromCacheAll = (prop, opts) => prop.endsWith("Template") ? (templates[prop] || []) : getAllFromCacheAll(prop, opts);

for (const file of files) {
	const data = await DataUtil.loadJSON(file);
	for (const ent of data[prop] || []) {
		if (versions) {
			ent.__prop ||= prop;
			for (const ver of DataUtil.proxy.getVersions(prop, ent)) out.push(clean(ver));
		} else if (ent._isCopy) {
			out.push(clean(ent));
		}
	}
}
ut.unpatchLoadJson();

// clean drops 5etools' bookkeeping fields.
function clean (ent) {
	return Object.fromEntries(Object.entries(ent)
		.filter(([k]) => k !== "__prop" && k !== "_isCopy" && !k.startsWith("_versionBase_")));
}
process.stdout.write(JSON.stringify(out));
