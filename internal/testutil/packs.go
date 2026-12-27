package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// PacksDir is the folder of the book packs tests use: packs/, or the one
// $TNTUI_TEST_PACKS names, to try freshly built packs before using them.
func PacksDir(tb testing.TB) string {
	if d := os.Getenv("TNTUI_TEST_PACKS"); d != "" {
		return d
	}
	return filepath.Join(RepoRoot(tb), "packs")
}
