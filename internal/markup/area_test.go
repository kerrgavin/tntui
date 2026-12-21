package markup

import "testing"

// {@area} shows its text, as "area text" unless flagged "x" (T53).
func TestAreaDisplay(t *testing.T) {
	for in, want := range map[string]string{
		"{@area Calculated DCs|07d|x}": "Calculated DCs",
		"{@area C3|01a}":               "area C3",
		"{@area C3|01a|u}":             "Area C3",
	} {
		if got := Plain(in); got != want {
			t.Errorf("Plain(%q) = %q, want %q", in, got, want)
		}
	}
}
