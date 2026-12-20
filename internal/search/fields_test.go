package search

import (
	"strings"
	"testing"
)

// Double quotes group words in a value (T49).
func TestParseQuoted(t *testing.T) {
	for in, want := range map[string][]string{
		`tool:"thieves' tools" dex`:     {"tool:thieves' tools", "dex"},
		`type:"fighting style" class:p`: {"type:fighting style", "class:p"},
		`consumes:"sorcery po`:          {"consumes:sorcery po"},
		`  a  b `:                       {"a", "b"},
		`""`:                            nil,
	} {
		if got := fields(in); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("fields(%q) = %q, want %q", in, got, want)
		}
	}
}
