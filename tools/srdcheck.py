#!/usr/bin/env python3
"""Lists text in an SRD pack that isn't in the SRD document.

    bin/tntui-pack export --dir srd-packs --json SRD52 > srd52.json
    pdftotext SRD_CC_v5.2.1.pdf srd52.txt
    python3 tools/srdcheck.py srd52.json srd52.txt [--short]

Each sentence's letters are compared in runs of 16, so spacing, hyphens and
line breaks don't matter. A sentence is listed when less than half of its
runs are in the document. --short lists short texts instead (table cells,
names), where they aren't in it at all; those with numbers are left out.
"""
import json
import re
import sys

RUN = 16
SHORT = 40  # letters; anything shorter is looked up whole
TAG = re.compile(r"\{@(\w+) ?([^|{}]*)(?:\|[^|{}]*)?(?:\|([^|{}]*))?[^{}]*\}")
# Relations and lookup data rather than text.
SKIP = {"classes", "subclasses", "features", "options", "source", "t", "style", "rarity", "types", "definedIn",
        "colStyles", "damage", "weight", "value", "ref", "caster", "range", "time", "duration", "legendaryGroup",
        "short", "shortTitle", "env", "gear", "group", "typeLine", "subType", "school"}


def display(m):
    tag, name, shown = m.groups()
    return shown if shown and not tag.startswith(("filter", "scale")) else name


def plain(s):
    while TAG.search(s):
        s = TAG.sub(display, s)
    return s


def letters(s):
    return re.sub(r"[^a-z0-9]", "", s.lower())


def texts(v):
    if isinstance(v, str):
        yield v
    elif isinstance(v, dict):
        for k, x in v.items():
            if k not in SKIP and not k.startswith("_"):
                yield from texts(x)
    elif isinstance(v, list):
        for x in v:
            yield from texts(x)


def main():
    short = "--short" in sys.argv
    args = [a for a in sys.argv[1:] if a != "--short"]
    if len(args) != 2:
        sys.exit(__doc__)
    with open(args[0], encoding="utf-8") as f:
        pack = json.load(f)
    with open(args[1], encoding="utf-8") as f:
        doc = letters(re.sub(r"System\s+Reference\s+Document\s+5[.\d]*\s+\d+", "", f.read()))  # page footers
    runs = {doc[i:i + RUN] for i in range(len(doc) - RUN + 1)}
    seen, listed = set(), 0
    for kind, entries in pack.items():
        if kind == "pack":
            continue
        for e in entries:
            for text in texts(e):
                for sentence in re.split(r"(?<=[.!?])\s+|\n", plain(text)):
                    q = letters(sentence)
                    if len(q) < 6 or q in seen or (len(q) < SHORT) != short or short and re.search(r"[\d|]", sentence):
                        continue
                    seen.add(q)
                    if len(q) < SHORT:
                        found = 1.0 if q in doc else 0.0
                    else:
                        n = len(q) - RUN + 1
                        found = sum(q[i:i + RUN] in runs for i in range(n)) / n
                    if found < 0.5:
                        listed += 1
                        print(f"{found:4.0%}  {kind} {e['name']}: {sentence}")
    print(f"{listed} of {len(seen)} not found")


if __name__ == "__main__":
    main()
