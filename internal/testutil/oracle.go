package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// NeedOracle skips a test that runs 5etools' own code (tools/oracle) when
// its scripts aren't beside the data, or there's no Node new enough to run
// them.
func NeedOracle(t testing.TB) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(RepoRoot(t), "5etools-src", "js")); err != nil {
		t.Skip("5etools' own code isn't in 5etools-src/js")
	}
	out, err := exec.Command("node", "--version").Output()
	if err != nil {
		t.Skip("node not installed")
	}
	major, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(string(out)), "v"), ".")
	if n, _ := strconv.Atoi(major); n < 18 {
		t.Skipf("node %s is too old: the oracle needs 18", strings.TrimSpace(string(out)))
	}
}
