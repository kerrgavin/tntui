# Pack file format

This document covers the file layout. What the content means (bodies, entries, markup) is in
[`content-schema.md`](content-schema.md).

A **pack** holds the content of one publication: one book, one adventure, or one anthology
with several sub-sources. The app loads every pack in `packs/`. Adding a book means adding its pack.

Implementation: `internal/pack`. Current format version: **2** (it added `updatedAs` to index rows).

## Layout

All integers are little-endian.

```
offset  size  field
     0     8  magic            "DNDPACK\0"
     8     2  format version   uint16 (currently 2)
    10     2  section count N  uint16 (≤ 64)
    12     4  reserved         0
    16  32×N  section table    (below), sorted by section id
     …     …  section data     concatenated, in table order
```

**Section table entry (32 bytes):**

```
offset  size  field
     0     4  id       uint32  (see Sections)
     4     4  codec    uint32  0 = raw, 1 = zstd
     8     8  offset   uint64  absolute file offset of the section data
    16     8  length   uint64  length in bytes, as stored (after the codec)
    24     4  crc32    uint32  IEEE CRC-32 of the stored bytes
    28     4  reserved 0
```

## Sections

| id | Name | Codec | Content |
|---|---|---|---|
| 1 | Manifest | raw | JSON object; see below |
| 2 | Index | zstd | always-loaded index rows (binary; see below) |
| 3 | Bodies | raw | individually zstd-compressed blocks of JSON entity bodies, decoded lazily |
| 4 | Lore | raw | optional: entities' lore ("fluff"), laid out like bodies, decoded lazily |

**Readers ignore section ids they don't know.** New optional sections can be added without a format
version bump. Bump `FormatVersion` only when an existing section changes in a way old readers would
misread. Readers reject any version other than their own with a clear error, and the app skips such packs.

**Checksums:** the CRC of a section is checked when the whole section is read (manifest, index). The body
section is read in pieces, so each body block has its own CRC instead.

## Manifest (section 1)

```json
{
  "id": "TftYP",
  "name": "Tales from the Yawning Portal",
  "sources": [
    {"ID": "TftYP-AtG", "Name": "Against the Giants", "Abbrev": "TftYP-AtG",
     "Published": "2017-04-04T00:00:00Z", "Group": "supplement",
     "Kind": "adventure", "Edition": "classic", "ParentID": "TftYP"}
  ],
  "builderVersion": "3ddb210",
  "dataVersion": "2.42.0",
  "schemaVersion": 1,
  "license": "…",
  "srdOf": ["DMG", "MM", "PHB"],
  "origin": "official",
  "locked": true,
  "createdBy": "build"
}
```

- `sources`: every source whose entities the pack holds. Anthologies list their parts.
- `Kind`: `rulebook` | `adventure` | `playtest` | `unknown`.
- `Edition`: `classic` (2014) | `one` (2024) | `unknown`.
- `dataVersion`: the 5etools release the pack was built from (`5etools-src/package.json`).
- `schemaVersion`: the content schema the pack's bodies, lore and markup follow. Missing means 1.
  The format version covers the file layout, and this covers the content. See
  [`content-schema.md`](content-schema.md).
- `license`: SRD packs carry the CC-BY attribution, shown by `tntui-pack ls` and `:sources`.
- `origin`, `locked`, `createdBy`: who made the pack, and its protection. Packs
  without them count as official, locked and built.
  - `origin`: `official` | `homebrew`. A homebrew pack's sources are shown as a Homebrew group in
    `:sources`, whatever their `Group` says, and badged with their `Abbrev`.
  - `locked`: the app won't edit the pack in place. `tntui-pack lock|unlock` set it.
  - `createdBy`: `build` (tntui-pack build) | `app` (made in tntui, or with `tntui-pack new`, or by
    `tntui-pack import`) | `import` (`tntui-pack import-5etools`: someone's 5etools homebrew; it's
    homebrew but not the user's own). `tntui-pack build`
    only overwrites or removes packs it built. One with the id of a pack being built stops the build
    unless `--force`. Unreadable `.pack` files are left alone too.
- `srdOf`: SRD packs only. The books their entities come from. An SRD entity keeps its book entity's
  ref name under the SRD source (`SRD51`, `SRD52`). The catalog resolves a ref to one of these books
  through the SRD pack when the book's own entry isn't loaded, and the entity's `sameAs` names the
  book entity, so with both loaded they are versions of one row.

## Index (section 2)

The index is read for every pack at startup, so it uses a compact binary encoding rather than JSON.
After zstd decompression:

```
uvarint rowCount
row: kind u8 | name | source | refName | aliases | page uvarint | edition u8 |
     sameAs refs | parents refs | updatedAs refs | facets | block uvarint | offset uvarint | length uvarint
```

- `updatedAs` (format version 2) lists newer printings under another name, e.g. Drow|MM → Priest
  Acolyte|XMM. They are links for the card, not versions.

- A **string** is a uvarint length followed by UTF-8 bytes. A **list** is a uvarint count followed by its items.
- A **ref** is kind u8 + name + source.
- A **kind** is its number in `model.Kind`. Kinds are append-only: a new kind goes at the end, so existing
  numbers keep their meaning, and adding one needs no format version bump (`species` was added this way).
  An older app would read such rows with a kind number it doesn't know; packs are meant to be rebuilt
  with the app that reads them.
- A **facet** is key + a list of values. A row's facets are sorted by key.
- `refName` is empty unless the entity's ref uses a composite name (class features, subclass features, subclasses; see `model.ClassFeatureRef`), or the entity was renamed: an SRD entry or one renamed in the app keeps its earlier name here, and its display name resolves as an alias.
- A row's id is its position in the index.

**Facets** are untyped `key → []string` pairs, e.g. `cr: ["1/4"]` and `env: ["forest", "hill"]`. This keeps the format
the same for every kind. Search parses numeric facets such as CR and level when it filters.

## Bodies (section 3)

```
u32 tableLen
table: uvarint blockCount, then per block: uvarint compLen | uvarint rawLen | u32 crc32(compressed)
block data: blocks back to back
```

Each block holds up to **32 entities**. Their JSON bodies are concatenated and zstd-compressed together. An index
row's `block/offset/length` gives the location of its body inside the decompressed block. Readers cache
the 8 most recently used blocks.

**Body encoding: JSON.** Each kind has its own body struct. Entries trees use `entries.Nodes`, which encodes
Text as a plain string and other nodes as objects tagged with `"t"` (see `internal/entries/json.go`).

Why JSON rather than msgpack or gob:
- Only **one body is decoded at a time** (when you open an entity), so decode speed only has to beat the
  10 ms "open" target, and JSON beats it easily (numbers below).
- gob writes type descriptors into each stream, so it doesn't suit decoding single entities at random.
- msgpack would be faster, but it adds a dependency and a second tagged-union implementation for no visible gain.
- JSON makes `tntui-pack dump` output readable for free.

If a future body type is ever too slow, the codec can change per section without touching the index.

## Lore (section 4, optional)

Added without a version bump: older readers skip it, and a pack with no lore leaves it out.

```
u32 locLen
locs: uvarint count, then per entity with lore, in row-id order:
      uvarint rowIdDelta | uvarint block | uvarint offset | uvarint length
then the same layout as the bodies section (u32 tableLen, table, blocks)
```

Lore is kept apart from bodies so opening a card never decompresses lore it doesn't show, and the index
is unchanged, so startup isn't affected. The location table is read the first time lore is asked for.
Each lore value is a JSON `body.Lore`: `{"entries": [...], "images": n}`. Pictures aren't stored, only
counted, so the UI can say how many it leaves out.

**Matching** follows 5etools' `Renderer.utils.pGetFluff`. An entity flagged `hasFluff`/`hasFluffImages`
(for generic magic variants, under `inherits`) takes the fluff entry with its name and source from
`fluff-*.json`. Subclass fluff is keyed by short name, class, class source and source. Fallbacks:
- a `_versions` variant uses its parent's lore;
- a specific magic item uses its generic variant's lore, as `Renderer.item.pGetFluff` does;
- a merged subrace uses its base race's lore.

Fluff `_copy` (with `_mod`) resolves with the same code as entity `_copy`.

**Size** (2026-12 data): lore lifts all packs from 5.32 MB to 7.40 MB. 7,820 entities have lore; coverage
by kind is in the build report.

**Lookup tables are entities or baked in, never a separate section.** `items-base.json`
holds lookup tables that item cards depend on:
- **Item properties and masteries** (`itemProperty`, `itemMastery`) are things a reader looks up and other text
  links to (`{@itemProperty V|XPHB}`, `{@itemMastery Sap|XPHB}`), so they are small entity kinds:
  `itemproperty` (named by the property name, with its abbreviation as an alias) and `itemmastery`.
- **Item types, item entries and type additional entries** (`itemType`, `itemEntry`,
  `itemTypeAdditionalEntries`) are never linked or looked up on their own. The item adapter applies them
  at build time, the way 5etools' `Renderer.item.enhanceItem` does at load time. It fills in type names and
  `{{item.x}}` templates, expands `{#itemEntry}` references, and merges type, property and mastery text into
  the item's entries. So an item body is ready to show (`"Versatile ({@damage 1d10})"`, not `V`), and the app
  needs no lookup tables.

The cost is that shared text repeats in each body (every Versatile weapon carries the Versatile paragraph):
about 320 KB of JSON before compression, measured on the 2026-12 data. The repeats sit side by side in
blocks and compress well, and all packs total 3.5 MB.

**Measured** (Go 1.27, `go test ./internal/pack -bench .`):

| Benchmark | Result |
|---|---|
| Index load, 1,000 rows | 0.72 ms (≈ 11 ms for ~15k rows serially; packs load concurrently) |
| Body, cold (new reader, block decompressed) | 12 µs |
| Body, warm (cached block) | 4.5 µs |
| Largest entries tree in the MVP data (41 KB JSON), cold | 1.5 ms |

## Editing and backups

Packs are written only by `tntui-pack build` (and `import-5etools`, which runs it on a homebrew file)
and by `internal/store`, which the app's editor, `tntui-pack new` and `tntui-pack import` use. Nobody edits the binary by hand.

- **Opening:** `store.Open` reads a whole pack. Bodies and lore from an older content schema are
  migrated, and the save writes the current `schemaVersion`. A pack from a newer schema is refused,
  since saving it would drop what this version doesn't know. Sections this version doesn't know are
  kept byte for byte.
- **Saving:**
  - validates the entities changed since opening (`schema.Validate`), and computes their rows'
    page, aliases and facets from their bodies (`schema.Index`). Problems stop the save, with
    nothing written;
  - entities are written in the builder's order (kind, name, source);
  - a locked pack, or one locked on disk since it was opened, is refused.
- **Atomic replace:** the new pack is written to a temporary file in the same folder and synced.
  Only then do the backups shift and the temporary file get renamed over the pack, so a crash or a
  full disk leaves the old pack as it was.
- **Catalog cache:** the cache is trusted by file name (see below), so every save, restore and
  `tntui-pack lock`/`unlock` refreshes the written pack's entry (`catalog.UpdateCache`).
- **Backups:** the last 3 versions are kept as `<id>.pack.~1~` (newest) to `~3~`. tntui loads only
  `*.pack`, so it ignores them. `tntui-pack restore <pack> [n]` puts one back; the version it replaces
  becomes `~1~`, so restoring `1` again undoes it.

## Determinism

Writers emit sections in id order, and the builder keeps all content in a stable order. Building
unchanged input twice gives byte-identical packs.

## Catalog cache (`.catalog-cache`)

The catalog cache is not part of any pack. It is a single file in the packs directory that `tntui`
reads at launch in place of opening every pack. It is written by `tntui-pack build`,
and by `tntui` whenever it reads a pack the cache didn't have. All integers are little-endian;
varints are unsigned LEB128.

```
"DNDCACHE"  u16 cache version  u16 pack format version
uvarint count
count × { uvarint len, name · uvarint size · uvarint mtime (Unix ns) · uvarint len, prefix }
u32 CRC-32 (IEEE) of everything before it
```

`prefix` is the pack's first bytes, through the end of its manifest and index sections. Bodies are
always read from the pack itself.

A cache with a bad checksum, or with a cache or format version other than the app's, is ignored
and rewritten. Deleting the file is always safe.
