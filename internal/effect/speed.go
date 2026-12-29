package effect

import (
	"regexp"
	"strconv"
	"strings"
)

var speedRe = regexp.MustCompile(`(?i)^(walk|climb|fly|swim|burrow)(?: (\d+)(?: ft\.?)?)?$`)

// ReadSpeed reads "fly 60 ft."; feet is 0 for one as fast as walking.
func ReadSpeed(s string) (mode string, feet int, ok bool) {
	m := speedRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", 0, false
	}
	feet, _ = strconv.Atoi(m[2])
	return strings.ToLower(m[1]), feet, true
}
