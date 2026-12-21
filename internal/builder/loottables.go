package builder

import (
	"regexp"
	"strings"

	"tntui/internal/model"
)

// LootAliases is the RawEntity.Data key where a loot table lists other
// names 5etools' {@table} links use for it, as "Name|Source": the books'
// captions, "Treasure Hoard: Challenge 0—4|DMG".
const LootAliases = "_tableAliases"

// tableTag is a 5etools table link: {@table name|source|display}. The
// source defaults to the DMG, as in render.js.
var tableTag = regexp.MustCompile(`\{@table ([^|{}]*)(?:\|([^|{}]*))?(?:\|([^{}]*))?\}`)

// RetargetTables rewrites the {@table} links that name a loot table as
// {@lootTable} links, which the app can follow (T93). Other {@table}
// links stay as they are, and are shown as text.
func RetargetTables(s *Store) {
	targets := map[string]model.Ref{}
	key := func(name, source string) string {
		if source == "" {
			source = model.KindLootTable.DefaultSource()
		}
		return strings.ToLower(strings.TrimSpace(name) + "|" + strings.TrimSpace(source))
	}
	for _, e := range s.All() {
		if e.Kind != model.KindLootTable {
			continue
		}
		targets[key(e.Name, e.Source)] = e.Ref()
		aliases, _ := e.Data[LootAliases].([]string)
		for _, a := range aliases {
			name, source, _ := strings.Cut(a, "|")
			targets[key(name, source)] = e.Ref()
		}
	}
	if len(targets) == 0 {
		return
	}
	retarget := func(str string) string {
		if !strings.Contains(str, "{@table ") {
			return str
		}
		return tableTag.ReplaceAllStringFunc(str, func(tag string) string {
			m := tableTag.FindStringSubmatch(tag)
			ref, ok := targets[key(m[1], m[2])]
			if !ok {
				return tag
			}
			display := m[3]
			if display == "" {
				display = strings.TrimSpace(m[1]) // as printed: an alias reads as the book has it
			}
			out := "{@lootTable " + ref.Name + "|" + ref.Source
			if display != ref.Name {
				out += "|" + display
			}
			return out + "}"
		})
	}
	for _, e := range s.All() {
		mapStrings(e.Data, retarget)
	}
}
