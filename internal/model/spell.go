package model

import "strings"

var spellSchools = map[string]string{"A": "Abjuration", "C": "Conjuration", "D": "Divination", "E": "Enchantment",
	"I": "Illusion", "N": "Necromancy", "T": "Transmutation", "V": "Evocation"}

// SpellSchoolName is a 5etools school code's name ("V" → "Evocation").
// Unknown codes are returned as they are.
func SpellSchoolName(code string) string {
	if n, ok := spellSchools[strings.ToUpper(code)]; ok {
		return n
	}
	return code
}
