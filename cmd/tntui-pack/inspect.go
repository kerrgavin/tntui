package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/schema"
)

// parseInterspersed parses flags that may appear before or after positional
// arguments ("dump x.pack --index" as well as "dump --index x.pack") and
// returns the positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func runLs(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack ls", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack ls [dir]\n\nLists the packs in dir (default: packs): origin (official or homebrew), lock, and entity counts per kind.")
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	dir := "packs"
	if len(pos) > 0 {
		dir = pos[0]
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.pack"))
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("no .pack files in %s", dir)
	}
	sort.Strings(paths)

	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PACK\tNAME\tORIGIN\tLOCK\tSOURCES\tENTITIES\tSIZE")
	var notes []string
	for _, p := range paths {
		m, rows, size, err := readPackSummary(p)
		if err != nil {
			fmt.Fprintf(tw, "%s\t(error: %v)\t\t\t\t\t\n", filepath.Base(p), err)
			continue
		}
		ids := make([]string, len(m.Sources))
		for i, s := range m.Sources {
			ids[i] = s.ID
		}
		lock := "-"
		if m.IsLocked() {
			lock = "locked"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", m.ID, m.Name, m.OriginLabel(), lock,
			strings.Join(ids, ","), kindCounts(rows), humanSize(size))
		if m.License != "" {
			notes = append(notes, m.ID+": "+m.License)
		}
		if err := schema.Check(m); err != nil { // tntui skips it (T61)
			notes = append(notes, m.ID+": tntui skips this pack: "+err.Error())
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, l := range notes { // attribution the licence requires (T54), and skips
		fmt.Fprintln(stdout, "\n"+l)
	}
	return nil
}

func readPackSummary(path string) (pack.Manifest, []pack.IndexRow, int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return pack.Manifest{}, nil, 0, err
	}
	r, err := pack.Open(path)
	if err != nil {
		return pack.Manifest{}, nil, 0, err
	}
	defer r.Close()
	m, err := r.Manifest()
	if err != nil {
		return m, nil, 0, err
	}
	rows, err := r.Index()
	return m, rows, st.Size(), err
}

// kindCounts summarises rows as "312 monster, 14 legendarygroup", largest first.
func kindCounts(rows []pack.IndexRow) string {
	if len(rows) == 0 {
		return "-"
	}
	counts := map[model.Kind]int{}
	for _, r := range rows {
		counts[r.Kind]++
	}
	kinds := make([]model.Kind, 0, len(counts))
	for k := range counts {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool {
		if counts[kinds[i]] != counts[kinds[j]] {
			return counts[kinds[i]] > counts[kinds[j]]
		}
		return kinds[i] < kinds[j]
	})
	parts := make([]string, len(kinds))
	for i, k := range kinds {
		parts[i] = fmt.Sprintf("%d %s", counts[k], k)
	}
	return strings.Join(parts, ", ")
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func runDump(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack dump", flag.ContinueOnError)
	fs.SetOutput(stderr)
	index := fs.Bool("index", false, "print every index row as a JSON line")
	entity := fs.String("entity", "", "print the decoded body of entities with this name (case-insensitive)")
	kind := fs.String("kind", "", "with --entity: only entities of this kind, e.g. monster")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack dump <file.pack> [--index | --entity NAME [--kind KIND]]")
		fmt.Fprintln(fs.Output(), "\nWith no flags, prints the manifest. Output is JSON, for jq or an editor.\n\nFlags:")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return fmt.Errorf("expected exactly one pack file")
	}
	if *index && *entity != "" {
		return fmt.Errorf("--index and --entity are mutually exclusive")
	}
	var wantKind model.Kind
	if *kind != "" {
		k, ok := model.ParseKind(*kind)
		if !ok {
			return fmt.Errorf("unknown kind %q", *kind)
		}
		wantKind = k
	}

	r, err := pack.Open(pos[0])
	if err != nil {
		return err
	}
	defer r.Close()

	switch {
	case *index:
		rows, err := r.Index()
		if err != nil {
			return err
		}
		enc := json.NewEncoder(stdout)
		for _, row := range rows {
			if err := enc.Encode(row); err != nil {
				return err
			}
		}
		return nil
	case *entity != "":
		return dumpEntities(r, *entity, wantKind, stdout)
	default:
		m, err := r.Manifest()
		if err != nil {
			return err
		}
		return writeIndented(stdout, m)
	}
}

func dumpEntities(r *pack.Reader, name string, kind model.Kind, stdout io.Writer) error {
	rows, err := r.Index()
	if err != nil {
		return err
	}
	found := 0
	for _, row := range rows {
		if model.NameKey(row.Name) != model.NameKey(name) || (kind.Valid() && row.Kind != kind) {
			continue
		}
		body, err := r.BodyRaw(row)
		if err != nil {
			return err
		}
		if err := writeIndented(stdout, struct {
			Row  pack.IndexRow   `json:"row"`
			Body json.RawMessage `json:"body"`
		}{row, body}); err != nil {
			return err
		}
		found++
	}
	if found == 0 {
		return fmt.Errorf("no entity named %q", name)
	}
	return nil
}

func writeIndented(w io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return err
	}
	buf.WriteByte('\n')
	_, err = w.Write(buf.Bytes())
	return err
}
