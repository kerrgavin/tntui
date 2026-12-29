package extract

import (
	"regexp"
	"strings"

	"tntui/internal/effect"
)

// Extra damage a feature adds to a hit: "the target takes an extra 1d6 cold
// damage", and how it grows: "increasing to 3d6 at 5th level", "When you
// reach 14th level, the extra damage increases to 2d8".
var (
	extraRe     = regexp.MustCompile(`(?i)\b(?:deals?|takes?) an (?:extra|additional) (\d*d\d+)\b[^.;]{0,60}?\bdamage\b( for each)?`)
	notYoursRe  = regexp.MustCompile(`(?i)\b(?:drake|beast|familiar|companion|sidekick)'s\b|\bthe sidekick\b`)
	growsRe     = regexp.MustCompile(`(?i)\bdamage\b[^.]*?\bincreas(?:es?|ing)\b`)
	diceThenRe  = regexp.MustCompile(`(?i)\b(\d*d\d+) (?:damage )?(?:at|when you reach) (?:[a-z]+ )?(?:level )?(\d+)`)
	levelThenRe = regexp.MustCompile(`(?i)\bwhen you reach (?:[a-z]+ )?(?:level )?(\d+)[^.]*? to (\d*d\d+)\b`)
)

// readDice reads the extra damage in a feature's text; nil if there's none,
// or there are several kinds to choose from.
func readDice(name, text string) *effect.Dice {
	roll := ""
	for _, s := range sentences(text) {
		if !strings.Contains(strings.ToLower(s), "you") && !strings.Contains(strings.ToLower(s), "target takes") || notYoursRe.MatchString(s) {
			continue
		}
		for _, m := range extraRe.FindAllStringSubmatch(s, -1) {
			if m[2] != "" || roll != "" && roll != m[1] {
				return nil
			}
			roll = m[1]
		}
	}
	if roll == "" {
		return nil
	}
	for _, s := range sentences(text) {
		if !growsRe.MatchString(s) {
			continue
		}
		steps := diceThenRe.FindAllStringSubmatch(s, -1)
		for _, m := range levelThenRe.FindAllStringSubmatch(s, -1) {
			steps = append(steps, []string{"", m[2], m[1]})
		}
		for _, m := range steps {
			roll += " then " + m[1] + " at " + m[2]
		}
	}
	return &effect.Dice{Name: name, Roll: effect.Roll(roll)}
}
