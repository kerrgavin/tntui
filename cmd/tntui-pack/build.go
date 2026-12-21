package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tntui/internal/adapters"
	"tntui/internal/builder"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/version"
)

func runBuild(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "5etools-src/data", "5etools data directory")
	out := fs.String("out", "packs", "output directory for .pack files")
	verbose := fs.Bool("v", false, "list every problem, not just the count")
	force := fs.Bool("force", false, "overwrite packs tntui-pack build didn't make that share a built pack's id")
	srd := fs.String("srd", "", "build SRD-only packs instead: 5.1, 5.2 or both (default --out srd-packs)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack build [--data DIR] [--out DIR] [--srd 5.1|5.2|both] [--force] [-v]\n\n"+
			"Builds one pack per publication from 5etools data, or with --srd, packs of the System\n"+
			"Reference Document's content only (CC-BY-4.0), which may be shared.\n\n"+
			"Packs in --out that tntui-pack build didn't make (homebrew, or made in the app) are left alone;\n"+
			"one with the id of a pack being built stops the build unless --force.\n\nFlags:")
		fs.PrintDefaults()
	}
	if _, err := parseInterspersed(fs, args); err != nil {
		return err
	}

	start := time.Now()
	b := &builder.Builder{DataDir: *data, Adapters: adapters.All(), BuilderVersion: version.Version, Force: *force}
	if *srd != "" {
		eds, err := builder.ParseSRD(*srd)
		if err != nil {
			return err
		}
		b.SRD = eds
		outSet := false
		fs.Visit(func(f *flag.Flag) { outSet = outSet || f.Name == "out" })
		if !outSet {
			*out = "srd-packs"
		}
	}
	res, err := b.Build(*out)
	if err != nil {
		return err
	}

	totals := map[model.Kind]int{}
	for _, p := range res.Packs {
		for k, n := range p.Entities {
			totals[k] += n
		}
	}
	kinds := make([]model.Kind, 0, len(totals))
	for k := range totals {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })

	if err := catalog.RebuildCache(*out); err != nil {
		fmt.Fprintf(stderr, "tntui-pack: catalog cache not written (tntui will read the packs at launch): %v\n", err)
	}
	fmt.Fprintf(stdout, "Wrote %d packs to %s in %s\n", len(res.Packs), *out, time.Since(start).Round(time.Millisecond))
	for _, p := range res.Overwritten {
		fmt.Fprintf(stderr, "tntui-pack: warning: overwrote %s (--force)\n", p)
	}
	if len(res.Kept) > 0 {
		fmt.Fprintf(stdout, "Left alone (not made by tntui-pack build): %s\n", strings.Join(res.Kept, ", "))
	}
	for _, k := range kinds {
		fmt.Fprintf(stdout, "  %-16s %6d\n", k, totals[k])
	}
	for _, t := range res.Timings {
		fmt.Fprintf(stdout, "  stage %-10s %8s\n", t.Stage, t.Duration.Round(time.Millisecond))
	}
	fmt.Fprintf(stdout, "%d problems; %d of %d links resolve (%d to kinds not built yet)\n",
		len(res.Problems), res.Text.Resolved, res.Text.Links, res.Text.Links-res.Text.Resolved-missingLinks(res.Text))
	if res.SRD != nil {
		fmt.Fprintf(stdout, "SRD: %d renamed; %d links to content outside the SRD made plain text\n",
			res.SRD.Renamed, res.SRD.DroppedLinks)
	}
	report := filepath.Join(*out, "build-report.md")
	f, err := os.Create(report)
	if err != nil {
		return err
	}
	if err := builder.WriteReport(f, res, time.Since(start)); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Report: %s\n", report)
	if *verbose {
		for _, p := range res.Problems {
			fmt.Fprintln(stdout, "  "+p.String())
		}
	}
	return nil
}

func missingLinks(s builder.TextScan) int {
	n := 0
	for _, m := range s.Missing {
		n += m.Count
	}
	return n
}

// runImport5etools makes homebrew packs from 5etools homebrew or
// prerelease files (T76).
func runImport5etools(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("tntui-pack import-5etools", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "5etools-src/data", "5etools data, for entries copied from the books (_copy); \"\" for none")
	out := fs.String("out", "packs", "directory to write the packs to")
	edition := fs.String("edition", "", "rules edition, 2014 or 2024, of sources that don't say and have no release date")
	force := fs.Bool("force", false, "overwrite a pack with a source's id that wasn't imported")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: tntui-pack import-5etools [flags] <file.json>...\n\n"+
			"Makes a pack for each source in the files' _meta.sources, from 5etools homebrew or\n"+
			"prerelease files. The packs are homebrew, marked imported and locked: the books' versions\n"+
			"of the same things come first, and Ctrl-e in tntui makes your own version or a copy.\n"+
			"Importing a file again replaces its packs.\n\n"+
			"Entries copied from the books (_copy) need the 5etools data; without it they're\n"+
			"reported and skipped.\n\nFlags:")
		fs.PrintDefaults()
	}
	files, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		fs.Usage()
		return fmt.Errorf("need a file")
	}
	start := time.Now()
	b := &builder.Builder{Adapters: adapters.All(), BuilderVersion: version.Version, Force: *force}
	switch strings.TrimSpace(*edition) {
	case "":
	case "2014":
		b.HomebrewEdition = model.EditionClassic
	case "2024":
		b.HomebrewEdition = model.EditionOne
	default:
		return fmt.Errorf("--edition: %q is not 2014 or 2024", *edition)
	}
	if *data != "" {
		if _, err := os.Stat(filepath.Join(*data, "books.json")); err == nil {
			b.DataDir = *data
		} else {
			fmt.Fprintf(stderr, "tntui-pack: no 5etools data in %s: entries copied from the books will be skipped\n", *data)
		}
	}
	for _, f := range files {
		doc, err := builder.ReadHomebrew(f)
		if err != nil {
			return err
		}
		b.Homebrew = append(b.Homebrew, doc)
	}
	res, err := b.Build(*out)
	if err != nil {
		return err
	}
	if err := catalog.RebuildCache(*out); err != nil {
		fmt.Fprintf(stderr, "tntui-pack: catalog cache not written (tntui will read the packs at launch): %v\n", err)
	}
	for _, p := range res.Overwritten {
		fmt.Fprintf(stderr, "tntui-pack: warning: overwrote %s (--force)\n", p)
	}
	for _, p := range res.Packs {
		var parts []string
		for _, k := range model.Kinds() {
			if n := p.Entities[k]; n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", n, k))
			}
		}
		fmt.Fprintf(stdout, "%s: %s\n", p.Path, strings.Join(parts, ", "))
	}
	for _, p := range res.Problems {
		fmt.Fprintln(stdout, "  "+p.String())
	}
	fmt.Fprintf(stdout, "Imported %d packs in %s; %d problems\n", len(res.Packs), time.Since(start).Round(time.Millisecond), len(res.Problems))
	return nil
}
