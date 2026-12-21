package sources

import "tntui/internal/model"

// This file holds every judgement call about sources. Each entry is meant to
// be reviewed line by line (task T08).

// extraSources are sources that 5etools entities use but that appear in
// neither books.json nor adventures.json. Names and dates come from
// Parser.SOURCE_JSON_TO_FULL / SOURCE_JSON_TO_DATE in 5etools-src/js/parser.js.
var extraSources = []extraSource{
	// Anthology and boxed-set parents. Their parts list them as parentSource,
	// so each becomes one pack (PLAN D13).
	{"TftYP", "Tales from the Yawning Portal", "2017-04-04", "supplement", model.SourceAdventure},          // 7 dungeon parts
	{"AitFR", "Adventures in the Forgotten Realms", "2021-06-30", "supplement-alt", model.SourceAdventure}, // 5 short adventures
	{"NRH", "NERDS Restoring Harmony", "2021-09-01", "supplement-alt", model.SourceAdventure},              // 7 short adventures
	{"DrDe", "Dragon Delves", "2025-07-08", "supplement", model.SourceAdventure},                           // 10 short adventures
	// Boxed sets. The parent's own entities (if any) are rules content; the
	// parts keep their own kinds (e.g. DIP stays an adventure).
	{"ESK", "Essentials Kit", "2019-06-24", "supplement", model.SourceRulebook},                          // sidekick rules + DIP, DC, SDW, SLW
	{"SAiS", "Spelljammer: Adventures in Space", "2022-08-16", "setting", model.SourceRulebook},          // AAG + BAM + LoX
	{"PAitM", "Planescape: Adventures in the Multiverse", "2023-10-17", "setting", model.SourceRulebook}, // MPP + SatO + ToFW

	// Small official products. Per PLAN D16 small supplements count as rulebooks.
	{"EEPC", "Elemental Evil Player's Companion", "2015-03-10", "supplement-alt", model.SourceRulebook},
	{"EET", "Elemental Evil: Trinkets", "2015-03-10", "supplement-alt", model.SourceRulebook},
	{"MFF", "Mordenkainen's Fiendish Folio", "2019-11-12", "supplement-alt", model.SourceRulebook},
	{"SADS", "Sapphire Anniversary Dice Set", "2019-12-12", "supplement-alt", model.SourceRulebook},
	{"VD", "Vecna Dossier", "2022-06-09", "supplement-alt", model.SourceRulebook},
	{"HAT-LMI", "Honor Among Thieves: Legendary Magic Items", "2023-03-31", "supplement-alt", model.SourceRulebook},
	{"MCV2DC", "Monstrous Compendium Volume 2: Dragonlance Creatures", "2022-12-05", "supplement-alt", model.SourceRulebook},
	{"MCV3MC", "Monstrous Compendium Volume 3: Minecraft Creatures", "2023-03-28", "supplement-alt", model.SourceRulebook},
	{"MisMV1", "Misplaced Monsters: Volume 1", "2023-05-03", "supplement-alt", model.SourceRulebook},
	{"MisMV2", "Misplaced Monsters: Volume 2", "2026-12-02", "supplement-alt", model.SourceRulebook},

	// Supplementary material for an adventure: ranks as an adventure.
	{"RoTOS", "The Rise of Tiamat Online Supplement", "2014-11-04", "supplement-alt", model.SourceAdventure},

	// Unearthed Arcana: playtest material, ranked below adventures (D16).
	{"UATheMysticClass", "Unearthed Arcana: The Mystic Class", "2017-03-13", "", model.SourcePlaytest},
}

// aliases map a source id used by entities to the books.json id holding its
// metadata. 5etools data uses "PSZ" while books.json lists "PS-Z"; the
// entity id is kept, only the metadata is borrowed.
var aliases = map[string]string{
	"PSZ": "PS-Z", // Plane Shift: Zendikar
	"PSI": "PS-I", // Plane Shift: Innistrad
	"PSK": "PS-K", // Plane Shift: Kaladesh
	"PSA": "PS-A", // Plane Shift: Amonkhet
	"PSX": "PS-X", // Plane Shift: Ixalan
	"PSD": "PS-D", // Plane Shift: Dominaria
}

// editionOverrides force a source's edition where the publish-date rule
// (on or after the 2024 PHB → 2024 rules) is wrong. Empty: the rule agrees
// with all 556 entities that state their edition explicitly (checked while
// doing T08). Add entries here with a comment if that ever changes.
var editionOverrides = map[string]model.Edition{}

// edition2024Start is the publication date of the 2024 Player's Handbook.
const edition2024Start = "2024-09-17"

// rulebookGroups are the books.json groups classed as rulebooks (D16). Every
// group in books.json is currently a rulebook group; the others (screens,
// recipes, Sage Advice, ...) hold no lookup content, and are listed so a
// future group is noticed rather than silently classified.
var rulebookGroups = map[string]bool{
	"core": true, "supplement": true, "setting": true, "supplement-alt": true, "setting-alt": true,
	"screen": true, "recipe": true, "homecraft": true, "other": true, "organized-play": true,
}

type extraSource struct {
	ID, Name, Published, Group string
	Kind                       model.SourceKind
}
