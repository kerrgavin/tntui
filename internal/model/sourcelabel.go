package model

// sourceLabels are 5etools' display abbreviations where they differ from
// the source id (Parser.SOURCE_JSON_TO_ABV in js/parser.js): books printed
// in both editions carry their year, and anthology parts show the
// anthology.
var sourceLabels = map[string]string{
	"PHB": "PHB'14", "DMG": "DMG'14", "MM": "MM'14", "SAC": "SAC'14",
	"XPHB": "PHB'24", "XDMG": "DMG'24", "XMM": "MM'25", "XSAC": "SAC'25",
	"Screen": "Scr'14", "XScreen": "Scr'24",
	"ScreenWildernessKit": "ScrWild", "ScreenDungeonKit": "ScrDun", "ScreenSpelljammer": "ScrSJ",
	"XScreenRHW": "ScrRHW", "XScreenWoW": "ScrWoW",
	"TftYP-AtG": "TftYP", "TftYP-DiT": "TftYP", "TftYP-TFoF": "TftYP", "TftYP-THSoT": "TftYP",
	"TftYP-TSC": "TftYP", "TftYP-ToH": "TftYP", "TftYP-WPM": "TftYP",
	"UtHftLH": "UHftLH", "UATheMysticClass": "UAMy",
	"SRD51": "SRD5.1", "SRD52": "SRD5.2",
}

// SourceLabel is a source's short display label, as 5etools shows it:
// "PHB'24" for XPHB, "MM'14" for MM, the id itself for most books ("MPMM",
// "CoS").
func SourceLabel(id string) string {
	if l, ok := sourceLabels[id]; ok {
		return l
	}
	return id
}
