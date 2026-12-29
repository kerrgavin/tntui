# Packs

All of the app's content is in **packs**, one `.pack` file per book. The source comes with two, of the SRD; you can make your
own in the app, and build or import others.

A pack holds everything from one publication: monsters, spells, items, classes, feats and so on.
- **Self-contained.** Copies from other books are flattened in at build time.
- **Links resolve when the app loads.** A link into a book whose pack isn't loaded still shows as a
  link; following it says "not loaded".
- **Bundles.** Anthologies and boxed sets are one pack, e.g. `TftYP` holds all seven Tales from the
  Yawning Portal adventures. Each entity keeps its own source.

**Adding a book means adding its pack.** Copy `.pack` files into the
[packs folder](getting-started.md#which-packs-are-used) or build them (below). `tntui` picks up new packs at launch, and
ones added or changed while it runs.

Deleting a pack removes its book. To hide books without deleting them, use `:sources`.

## tntui-pack

`tntui-pack`, built along with the app, manages packs. It works on `./packs` unless told otherwise. For the installed packs, which is also where homebrew made in an
installed `tntui` is, add `--dir ~/.local/share/tntui/packs` (`--out` for `build` and `import-5etools`; `ls` takes the folder
itself).

| Command | What it does |
| --- | --- |
| `tntui-pack ls DIR` | List the packs in a folder, with their licences |
| `tntui-pack dump FILE` | Show a pack's manifest, index or entities as JSON |
| `tntui-pack new` | Create an empty pack (`:new pack` in the app does the same) |
| `tntui-pack export`, `import` | Write a pack as YAML or JSON, and read it back |
| `tntui-pack import-5etools` | Make packs from 5etools homebrew files |
| `tntui-pack build` | Build packs from the 5etools data |
| `tntui-pack rename` | Rename an entry, keeping the links to it |
| `tntui-pack lock`, `unlock` | Protect a pack from editing in the app, or allow it |
| `tntui-pack restore` | Put back one of the last three versions of a pack |

`tntui-pack <command> -h` shows each command's options.

## SRD packs

The two packs in `srd-packs/` hold the content of the System Reference Document: `SRD51` (SRD 5.1, 2014 rules) and
`SRD52` (SRD 5.2, 2024 rules). The SRD is licensed CC-BY-4.0, so unlike book packs these may be shared, with the
[attribution](../srd-packs/LICENSE.md) that `tntui-pack ls` and `:sources` show.
- **Names:** entries the SRD renames go by the SRD's name, e.g. Arcane Hand.
- **Links:** links to content outside the SRD are plain text.
- **Text:** it comes from the 5etools data, so its wording differs from the SRD's in places (errata, for one).
- **With book packs:** an SRD pack in the same folder joins in as another version of each entry (`⧉`, `v`/`V`), and the
  books stay the default.

## Building packs from 5etools data

`tntui-pack build` compiles packs from a copy of the data of the [5etools](https://github.com/5etools-mirror-3/5etools-src)
project, one per publication. **Book packs hold copyrighted text.** Only build books you own, keep the packs to yourself,
and don't commit them: `packs/` and `5etools-src/` are git-ignored for that reason.

```sh
make packs       # from 5etools-src/data into packs/
make install     # install them
```

- It expects the data in `5etools-src/data`; `make packs DATA=DIR` reads it from elsewhere.
- It works out what features do to a character sheet, and puts that in the packs as [scripts](scripts.md).
- It takes a few seconds, and writes `packs/build-report.md` (anything the builder couldn't handle, and links that don't
  resolve) and `packs/.catalog-cache`, which makes launch fast.
- Run `make packs install` again after updating the data. Homebrew packs are left alone.
- `make srd-packs` rebuilds the SRD packs from the same data.

## 5etools homebrew

`tntui-pack import-5etools brew.json` makes a pack from a 5etools homebrew or prerelease file, one for
each source in its `_meta.sources`. It reads the file with the same code as the books.
- **Packs:** `BogBrew.pack` and so on, in `packs/` (`--out`). They're homebrew, marked imported and
  locked.
  - The books' versions of the same things come before them.
  - `Ctrl-e` on their cards offers your own version or a copy, as for a book.
  - Importing the file again replaces its packs; a pack you made with the same id is left alone
    unless `--force`.
- **Copies of book entries** (`_copy`) are read against the 5etools data (`--data`, by default
  `5etools-src/data`). Without the data, they're reported and skipped, and the rest is imported.
- **Edition:** a source's rules edition is the one the file gives, or follows its release date.
  With neither, it's 2014 unless `--edition 2024`.
- **[Scripts](scripts.md)**, for what entries do to a character, are made as for the books.
- **Problems** in the file are listed, as for a book build. Each entry is also checked against the
  content schema.

## Export and import

Exporting to text and importing it back lets you type a book's entries in bulk, keep a readable backup, compare
versions or share a pack:
- **Export:** `tntui-pack export Brew > brew.yaml` writes a pack as YAML. Each entry is its fields as
  [content-schema.md](content-schema.md) describes them, with long text in the editor's
  text form (`**Name.** text`, `- items`, `::: table`). `--kind spell,monster` limits it, and `--json`
  writes JSON.
- **Import:** `tntui-pack import brew.yaml` puts the entries back, replacing ones with the same name.
  - It goes into the pack the file's `pack:` section names, which is made if it doesn't exist.
  - `--into Brew` puts a file with no `pack:` section, such as a few spells typed by hand, into
    that pack. Entries without a `source` get the pack's.
  - Everything is checked first, including links. Each problem is reported with its file, line and
    field (`spells.yaml:25: spell Spark Ward: level: want a whole number`), and with any problem
    nothing is imported.
  - Locked packs are refused.
  - If entries have [scripts](scripts.md), it says how many. Scripts can't reach your files or the network, and
    `tntui -no-scripts` runs without any.

```yaml
spell:
  - name: Zap
    level: 1
    school: V
    time: [{number: 1, unit: action}]
    range: {type: point, distance: feet, amount: 60}
    components: {v: true, s: true}
    duration: [{type: instant}]
    entries: |
      A bolt of light strikes a creature you can see. It takes {@damage 2d6} Radiant damage.
    tags: [playtest]
    # Keys starting with _ belong to the entry rather than its card: _sameAs (the same thing
    # in another book, [Name|Source]), _parents, _updatedAs, _edition, _refName and _lore.
```
