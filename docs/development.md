# Development

```sh
make build              # bin/tntui and bin/tntui-pack
make test vet fmt-check
make bench              # interaction and startup benchmarks, then launch → first frame (needs Python 3)
```

The only requirement is Go 1.27 or newer. Many tests check the app against every book, so they need `packs/` or
`5etools-src/` (see [Packs](packs.md#building-packs-from-5etools-data)) and are skipped without them. `go test -v` says which.

## Layout

| Package | What it does |
| --- | --- |
| `cmd/tntui` | The app: flags, finding the packs, startup |
| `cmd/tntui-pack` | The pack tool |
| `internal/tui` | The shell every screen runs in: command bar, jumps, help, panes, pickers |
| `internal/contexts` | The screens: monsters, spells, classes, encounters, … |
| `internal/editor` | The homebrew forms |
| `internal/render` | Cards, drawn from bodies as styled lines |
| `internal/catalog` | The loaded packs: versions, links, editions and sources in use |
| `internal/search` | The search index and the `key:value` filters |
| `internal/encounter` | XP and difficulty, and finding monsters and items in table text |
| `internal/effect` | What a script can ask of a sheet, as data; reading it from an entry's text (`extract`), and writing that as Lua (`tolua`) |
| `internal/script` | The sandbox for Lua in packs: what scripts can reach, and their limits. `internal/character/script.go` has the hooks for the sheet and `happen.go` those for play: see [scripts.md](scripts.md). `internal/builder/scripts/` holds the handwritten ones |
| `internal/dice` | Reading and rolling dice |
| `internal/character` | Character files, the numbers on a sheet, and rests, damage and uses |
| `internal/model`, `body`, `entries`, `markup` | What an entry is: refs and kinds, a body per kind, card text, the `{@tag}` markup |
| `internal/schema`, `textpack` | The content schema: field descriptions, validation, migrations, the YAML form |
| `internal/pack`, `store` | The pack file format, and saving to it |
| `internal/builder`, `adapters` | Building packs from 5etools data, one adapter per kind |

[content-schema.md](content-schema.md) describes what packs hold, and [pack-format.md](pack-format.md) the file itself.

Code comments mention codes such as `T54` and `D19`. They refer to the author's planning notes, which aren't published;
the comment itself should say all you need.

## Speed

The app should answer at the speed of thought, so speed is part of "done":
- the first frame within 50 ms of launch;
- a keystroke handled and drawn within 16 ms, one frame;
- an entry opened within 10 ms.

`make bench` measures all three, against the full set of book packs (`PACKS=srd-packs` runs the launch part on the SRD
packs). `tntui -debug` shows the time each key took.

## Tests and book text

**No book text may be committed,** in test data or anywhere else. Rendering tests compare cards with the golden files in
`internal/render/testdata`; the entries they render are from the SRD, or made up (named `-homebrew`). After an intended
change, `go test ./internal/render -update` rewrites them.

The SRD packs are the one exception, and only for SRD text. 5etools marks what's in the SRD by entry, but a marked entry can
hold text from the book that the SRD leaves out. `internal/builder/srdtrim.go` removes it. Before committing rebuilt SRD
packs, compare them with the SRD documents from
[D&D Beyond](https://www.dndbeyond.com/srd), converted to text:

```sh
make srd-packs
bin/tntui-pack export --dir srd-packs --json SRD52 > srd52.json
pdftotext SRD_CC_v5.2.1.pdf srd52.txt
python3 tools/srdcheck.py srd52.json srd52.txt
```

It lists the sentences it can't find in the SRD, and with `--short` the table cells and names. Most are errata or 5etools' own phrasing; a paragraph of new text isn't.

**Trying new packs.** Tests that need the books use `packs/`, or the folder in `$TNTUI_TEST_PACKS`. Build into another folder
(`tntui-pack build --out DIR`) to test packs before replacing yours.

`tools/oracle` runs 5etools' own JavaScript (Node 18 or later, with its `js/` and `node/` folders in `5etools-src/`), to check that the Go builder resolves its data the same way.
