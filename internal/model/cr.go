package model

import (
	"strconv"
	"strings"
)

// crXP is Parser.XP_CHART_ALT: XP by challenge rating.
var crXP = map[string]int{
	"0": 10, "1/8": 25, "1/4": 50, "1/2": 100, "1": 200, "2": 450, "3": 700, "4": 1100, "5": 1800,
	"6": 2300, "7": 2900, "8": 3900, "9": 5000, "10": 5900, "11": 7200, "12": 8400, "13": 10000,
	"14": 11500, "15": 13000, "16": 15000, "17": 18000, "18": 20000, "19": 22000, "20": 25000,
	"21": 33000, "22": 41000, "23": 50000, "24": 62000, "25": 75000, "26": 90000, "27": 105000,
	"28": 120000, "29": 135000, "30": 155000,
}

// CRToXP returns the XP for a standard challenge rating ("1/4", "17").
func CRToXP(cr string) (int, bool) {
	xp, ok := crXP[strings.TrimSpace(cr)]
	return xp, ok
}

// CRNumber parses a challenge rating, including fractions. ok is false for
// non-numeric ratings such as "Unknown".
func CRNumber(cr string) (float64, bool) {
	cr = strings.TrimSpace(cr)
	if a, b, frac := strings.Cut(cr, "/"); frac {
		n, err1 := strconv.ParseFloat(a, 64)
		d, err2 := strconv.ParseFloat(b, 64)
		if err1 != nil || err2 != nil || d == 0 {
			return 0, false
		}
		return n / d, true
	}
	n, err := strconv.ParseFloat(cr, 64)
	return n, err == nil
}

// CRToPB returns the proficiency bonus for a challenge rating
// (Parser.crToPb): +2 below CR 5, then +1 per 4 CR. ok is false for
// non-numeric ratings.
func CRToPB(cr string) (int, bool) {
	n, ok := CRNumber(cr)
	if !ok || n < 0 {
		return 0, false
	}
	if n < 5 {
		return 2, true
	}
	return int((n+3)/4) + 1, true
}
