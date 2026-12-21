// Command tntui-pack builds and inspects pack files.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"tntui/internal/version"
)

// command is a tntui-pack subcommand.
type command struct {
	name    string
	summary string
	run     func(args []string, stdout, stderr io.Writer) error
}

var commands = []command{
	{"build", "build packs from 5etools data", runBuild},
	{"dump", "dump a pack's manifest, index or entities as JSON", runDump},
	{"ls", "list the packs in a directory", runLs},
	{"new", "create an empty pack", runNew},
	{"restore", "put back an earlier version of a pack", runRestore},
	{"rename", "rename an entity, keeping links to it", runRename},
	{"export", "write a pack as YAML or JSON", runExport},
	{"import", "put a YAML or JSON file's entries into a pack", runImport},
	{"import-5etools", "make homebrew packs from 5etools homebrew files", runImport5etools},
	{"lock", "protect packs from editing in the app", runLock},
	{"unlock", "allow editing packs in the app", runUnlock},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "-help", "--help", "help":
		usage(stdout)
		return 0
	case "-version", "--version", "version":
		fmt.Fprintln(stdout, "tntui-pack", version.Version)
		return 0
	}
	for _, c := range commands {
		if c.name != args[0] {
			continue
		}
		if err := c.run(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "tntui-pack %s: %v\n", c.name, err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stderr, "tntui-pack: unknown command %q\n\n", args[0])
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: tntui-pack <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-15s %s\n", c.name, c.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'tntui-pack <command> -h' for a command's flags.")
}
