package builder

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"tntui/internal/entries"
	"tntui/internal/markup"
	"tntui/internal/model"
)

// TextScan is what a build found in the text of the bodies it wrote: link
// tags and whether they resolve, and markup the tool does not understand.
type TextScan struct {
	Links    int // followable links seen
	Resolved int
	// Missing are links to built kinds whose target is in no pack, by target.
	Missing []MissingLink
	// NotBuilt counts links to kinds no adapter builds yet.
	NotBuilt map[model.Kind]int
	// UnknownTags counts unrecognised {@tag} names; UnknownNodes counts
	// entry node types the decoder kept as entries.Unknown.
	UnknownTags  map[string]int
	UnknownNodes map[string]int
}

// MissingLink is a link target that no built entity matches.
type MissingLink struct {
	Target model.Ref
	Count  int
	From   []model.Ref // up to maxReferrers referring entities
}

const maxReferrers = 3

// scanText walks every converted body for link tags and unknown markup.
// srdCovers maps a lower-cased book source to the SRD sources that cover
// it, for SRD builds.
func scanText(groups map[string][]converted, srdCovers map[string][]string) TextScan {
	built := map[string]bool{}
	kinds := map[model.Kind]bool{}
	for _, g := range groups {
		for _, c := range g {
			built[c.row.Ref().Key()] = true
			kinds[c.row.Kind] = true
			// Aliases resolve like names in the same source, as in the catalog
			// (e.g. "+1 Longsword|DMG" is an alias of "+1 Weapon|DMG").
			for _, a := range c.row.Aliases {
				built[model.Ref{Kind: c.row.Kind, Name: a, Source: c.row.Source}.Key()] = true
			}
		}
	}
	scan := TextScan{NotBuilt: map[model.Kind]int{}, UnknownTags: map[string]int{}, UnknownNodes: map[string]int{}}
	missing := map[string]*MissingLink{}
	resolves := func(r model.Ref) (ok, kindBuilt bool) {
		family := model.LinkKinds(r.Kind)
		srcs := append([]string{r.Source}, srdCovers[strings.ToLower(r.Source)]...)
		for _, k := range family {
			if kinds[k] {
				kindBuilt = true
				r.Kind = k
				for _, src := range srcs { // the book, then SRD copies of it (T54)
					r.Source = src
					if built[r.Key()] {
						return true, true
					}
				}
			}
		}
		return false, kindBuilt
	}
	for _, id := range sortedKeys(groups) {
		for _, c := range groups[id] {
			from := c.row.Ref()
			values := []reflect.Value{reflect.ValueOf(c.body)}
			if c.lore != nil { // lore links count too (T51)
				values = append(values, reflect.ValueOf(c.lore))
			}
			for _, v := range values {
				visitText(v, func(s string) {
					forEachTag(s, func(t markup.Tag) {
						if t.Class() == markup.ClassUnknown {
							scan.UnknownTags[t.Name]++
							return
						}
						l, ok := t.Link()
						if !ok || !l.Followable() {
							return
						}
						scan.Links++
						ok, kindBuilt := resolves(l.Ref)
						switch {
						case ok:
							scan.Resolved++
						case !kindBuilt:
							scan.NotBuilt[l.Ref.Kind]++
						default:
							key := l.Ref.Key()
							m := missing[key]
							if m == nil {
								m = &MissingLink{Target: l.Ref}
								missing[key] = m
							}
							m.Count++
							if len(m.From) < maxReferrers && (len(m.From) == 0 || m.From[len(m.From)-1] != from) {
								m.From = append(m.From, from)
							}
						}
					})
				}, func(typ string) { scan.UnknownNodes[typ]++ })
			}
		}
	}
	for _, m := range missing {
		scan.Missing = append(scan.Missing, *m)
	}
	sort.Slice(scan.Missing, func(i, j int) bool {
		a, b := scan.Missing[i], scan.Missing[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Target.Key() < b.Target.Key()
	})
	return scan
}

// forEachTag calls fn for every tag in s, nested tags included.
func forEachTag(s string, fn func(markup.Tag)) {
	if !strings.Contains(s, "{@") {
		return
	}
	for _, seg := range markup.Parse(s) {
		if t, ok := seg.(markup.Tag); ok {
			fn(t)
			forEachTag(t.Text, fn)
		}
	}
}

var unknownNodeType = reflect.TypeOf(entries.Unknown{})

// visitText calls text for every string reachable from v and unknown for
// every entries.Unknown node (whose raw JSON is not scanned).
func visitText(v reflect.Value, text func(string), unknown func(string)) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			visitText(v.Elem(), text, unknown)
		}
	case reflect.String:
		text(v.String())
	case reflect.Struct:
		if v.Type() == unknownNodeType {
			unknown(v.Interface().(entries.Unknown).Type)
			return
		}
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				visitText(v.Field(i), text, unknown)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			visitText(v.Index(i), text, unknown)
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			visitText(iter.Value(), text, unknown)
		}
	}
}

// problemSections orders the report's problem sections; any other stage
// follows them.
var problemSections = []struct{ stage, title string }{
	{"load", "Load errors"},
	{"sources", "Unclassified sources"},
	{"copy", "Unresolved `_copy` entries"},
	{"versions", "Version expansion"},
	{"signals", "Version links (unlinked same names, stale overrides)"},
	{"convert", "Conversion errors"},
}

// WriteReport writes res as Markdown.
func WriteReport(w io.Writer, res *Result, elapsed time.Duration) error {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	totals, lore := map[model.Kind]int{}, map[model.Kind]int{}
	var kinds []model.Kind
	var size int64
	for _, pk := range res.Packs {
		for k, n := range pk.Entities {
			if totals[k] == 0 {
				kinds = append(kinds, k)
			}
			totals[k] += n
		}
		for k, n := range pk.Lore {
			lore[k] += n
		}
		if fi, err := os.Stat(pk.Path); err == nil {
			size += fi.Size()
		}
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })

	p("# Build report\n\n")
	p("%d packs (%.2f MB), %d problems, built in %s.\n\n", len(res.Packs), float64(size)/1e6, len(res.Problems),
		elapsed.Round(time.Millisecond))
	p("| Kind | Entities | With lore |\n|---|---:|---:|\n")
	for _, k := range kinds {
		l := ""
		if lore[k] > 0 {
			l = fmt.Sprintf("%d (%d%%)", lore[k], lore[k]*100/totals[k])
		}
		p("| %s | %d | %s |\n", k, totals[k], l)
	}

	s := res.Text
	p("\n## Links\n\n")
	p("%d followable links: %d resolve, %d point at missing entities, %d at kinds not built yet.\n",
		s.Links, s.Resolved, sumMissing(s.Missing), sumKinds(s.NotBuilt))
	if len(s.NotBuilt) > 0 {
		p("\n### Kinds not built yet\n\n| Kind | Links |\n|---|---:|\n")
		for _, k := range sortedKinds(s.NotBuilt) {
			p("| %s | %d |\n", k, s.NotBuilt[k])
		}
	}
	p("\n### Unresolved links (%d targets)\n\n", len(s.Missing))
	if len(s.Missing) == 0 {
		p("None.\n")
	} else {
		p("| Target | Kind | Links | From |\n|---|---|---:|---|\n")
		for _, m := range s.Missing {
			var from []string
			for _, r := range m.From {
				from = append(from, r.String())
			}
			p("| %s | %s | %d | %s |\n", cell(m.Target.String()), m.Target.Kind, m.Count, cell(strings.Join(from, ", ")))
		}
	}

	x := res.Scripts
	p("\n## What entries do to a character\n\n")
	p("%d of %d features, feats, species, backgrounds, options and items have a script, %d of them written by hand.\n", x.With, x.Entries, x.ByHand)
	for _, l := range []struct {
		title string
		list  []string
	}{{"Proficiencies in words that aren't understood", x.Unread}, {"Hand-written scripts for nothing there is", x.Unused}} {
		p("\n### %s (%d)\n\n", l.title, len(l.list))
		if len(l.list) == 0 {
			p("None.\n")
		}
		for _, t := range l.list {
			p("- %s\n", t)
		}
	}

	byStage := map[string][]Problem{}
	for _, pr := range res.Problems {
		byStage[pr.Stage] = append(byStage[pr.Stage], pr)
	}
	sections := problemSections
	known := map[string]bool{}
	for _, sec := range problemSections {
		known[sec.stage] = true
	}
	for _, st := range sortedKeys(byStage) {
		if !known[st] {
			sections = append(sections, struct{ stage, title string }{st, "Stage " + st})
		}
	}
	p("\n## Problems\n")
	for _, sec := range sections {
		list := byStage[sec.stage]
		p("\n### %s (%d)\n\n", sec.title, len(list))
		if len(list) == 0 {
			p("None.\n")
		}
		for _, pr := range list {
			p("- %s\n", pr)
		}
	}

	p("\n## Unknown markup\n\n")
	writeCounts(&b, "Unknown entry node types", "Type", s.UnknownNodes)
	writeCounts(&b, "Unknown tags", "Tag", s.UnknownTags)

	p("\n## Timings\n\n| Stage | Time |\n|---|---:|\n")
	for _, t := range res.Timings {
		p("| %s | %s |\n", t.Stage, t.Duration.Round(time.Millisecond))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeCounts(b *strings.Builder, title, col string, m map[string]int) {
	fmt.Fprintf(b, "### %s (%d)\n\n", title, len(m))
	if len(m) == 0 {
		b.WriteString("None.\n\n")
		return
	}
	fmt.Fprintf(b, "| %s | Count |\n|---|---:|\n", col)
	for _, k := range sortedKeys(m) {
		fmt.Fprintf(b, "| %s | %d |\n", cell(k), m[k])
	}
	b.WriteString("\n")
}

// cell escapes text for a Markdown table cell.
func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func sumMissing(ms []MissingLink) int {
	n := 0
	for _, m := range ms {
		n += m.Count
	}
	return n
}

func sumKinds(m map[model.Kind]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func sortedKinds(m map[model.Kind]int) []model.Kind {
	out := make([]model.Kind, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
