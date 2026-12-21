package encounter

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"tntui/internal/body"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

// The example the feature was agreed on: a Goblin Boss and 11 Goblins.
func TestAssessGoblins(t *testing.T) {
	gs := []Group{{"Goblin Boss", 200, true, ""}, {"Goblin", 50, true, "11"}}
	if r := Assess(model.EditionClassic, 5, 4, gs); r.XP != 750 || r.Adjusted != 2250 || r.Multiplier != 3 ||
		r.Monsters != 12 || r.About || r.Difficulty != "medium" {
		t.Errorf("2014: %+v", r)
	}
	if r := Assess(model.EditionOne, 5, 4, gs); r.XP != 750 || r.Adjusted != 750 || r.Difficulty != "low" {
		t.Errorf("2024: %+v", r)
	}
	if r := Assess(model.EditionClassic, 0, 4, gs); r.XP != 750 || r.Adjusted != 2250 || r.Difficulty != "" {
		t.Errorf("no level: %+v", r)
	}
	gs[1].Count = "3d6" // 10 on average
	if r := Assess(model.EditionClassic, 5, 4, gs); r.XP != 700 || !r.About {
		t.Errorf("dice: %+v", r)
	}
	gs = append(gs, Group{"Mystery", 0, false, "2"})
	if r := Assess(model.EditionClassic, 5, 4, gs); r.XP != 700 || !slices.Equal(r.Uncounted, []string{"Mystery"}) {
		t.Errorf("unrated: %+v", r)
	}
}

// Both sides of every boundary in the books' tables, for one monster.
func TestDifficultyBoundaries(t *testing.T) {
	for _, tc := range []struct {
		ed    model.Edition
		level int
		per   []int // boundaries per character
	}{
		{model.EditionClassic, 1, []int{25, 50, 75, 100}},
		{model.EditionClassic, 5, []int{250, 500, 750, 1100}},
		{model.EditionClassic, 20, []int{2800, 5700, 8500, 12700}},
		{model.EditionOne, 1, []int{50, 75, 100}},
		{model.EditionOne, 5, []int{500, 750, 1100}},
		{model.EditionOne, 20, []int{6400, 13200, 22000}},
	} {
		labels := Labels(tc.ed)
		for i, per := range tc.per {
			at := per * 4
			lo, hi := at-1, at // 2014: the threshold is the first of the next
			if tc.ed == model.EditionOne {
				lo, hi = at, at+1 // 2024: the budget is the last of this one
			}
			for xp, want := range map[int]string{lo: labels[i], hi: labels[i+1]} {
				r := Assess(tc.ed, tc.level, 4, []Group{{"X", xp, true, "1"}})
				if r.Difficulty != want {
					t.Errorf("%v level %d, %d XP: %q, want %q", tc.ed, tc.level, xp, r.Difficulty, want)
				}
			}
		}
	}
	for l := 1; l <= 20; l++ { // a mistyped number would break the order
		a, b := budget2024[l], thresholds2014[l]
		if a[0] >= a[1] || a[1] >= a[2] || b[0] >= b[1] || b[1] >= b[2] || b[2] >= b[3] ||
			(l > 1 && (a[2] <= budget2024[l-1][2] || b[3] <= thresholds2014[l-1][3])) {
			t.Errorf("level %d is out of order: %v %v", l, a, b)
		}
	}
}

func TestMultiplier(t *testing.T) {
	for _, tc := range []struct {
		monsters, characters int
		want                 float64
	}{{1, 4, 1}, {2, 4, 1.5}, {3, 4, 2}, {6, 4, 2}, {7, 4, 2.5}, {10, 4, 2.5}, {11, 4, 3}, {14, 4, 3}, {15, 4, 4},
		{1, 2, 1.5}, {15, 2, 5}, {1, 6, 0.5}, {15, 6, 3}, {2, 5, 1.5}, {2, 3, 1.5}} {
		if got := multiplier2014(tc.monsters, tc.characters); got != tc.want {
			t.Errorf("%d monsters, %d characters: ×%v, want ×%v", tc.monsters, tc.characters, got, tc.want)
		}
	}
}

func TestAverage(t *testing.T) {
	for in, want := range map[string]int{"": 1, "3": 3, "3d6": 10, "1d4 + 3": 5, "d12 + d8": 11, "2d4−1": 4, "d3": 2, "1d4-9": 0} {
		if n, _, ok := Average(in); !ok || n != want {
			t.Errorf("Average(%q) = %d, %v, want %d", in, n, ok, want)
		}
	}
	for _, in := range []string{"some", "d", "3x", "1d4 +"} {
		if _, _, ok := Average(in); ok {
			t.Errorf("Average(%q) read", in)
		}
	}
}

func TestMonsterXP(t *testing.T) {
	for _, tc := range []struct {
		cr   *body.ChallengeRating
		want int
		ok   bool
	}{{nil, 0, false}, {&body.ChallengeRating{CR: "1/4"}, 50, true}, {&body.ChallengeRating{CR: "Unknown"}, 0, false},
		{&body.ChallengeRating{CR: "5", XP: 2000}, 2000, true}} {
		if xp, ok := MonsterXP(&body.Monster{CR: tc.cr}); xp != tc.want || ok != tc.ok {
			t.Errorf("%+v: %d, %v", tc.cr, xp, ok)
		}
	}
}

// The tables match the books' text. (5etools' own constant for 2014's
// medium at level 18 is 4,100; the DMG prints 4,200.)
func TestTablesMatchBooks(t *testing.T) {
	for _, tc := range []struct {
		file, caption string
		per           func(level int) []int
	}{
		{"book/book-dmg.json", "XP Thresholds by Character Level", func(l int) []int { return thresholds2014[l][:] }},
		{"book/book-xdmg.json", "XP Budget per Character", func(l int) []int { return budget2024[l][:] }},
	} {
		var rows []any
		var find func(v any)
		find = func(v any) {
			switch v := v.(type) {
			case []any:
				for _, x := range v {
					find(x)
				}
			case map[string]any:
				if v["caption"] == tc.caption {
					rows = v["rows"].([]any)
				}
				for _, x := range v {
					find(x)
				}
			}
		}
		find(testutil.ReadJSON(t, tc.file))
		if len(rows) != 20 {
			t.Fatalf("%s: %d rows", tc.caption, len(rows))
		}
		for i, r := range rows {
			for j, want := range tc.per(i + 1) {
				got := strings.ReplaceAll(r.([]any)[j+1].(string), ",", "")
				if got != strconv.Itoa(want) {
					t.Errorf("%s, level %d, column %d: the book has %s, not %d", tc.caption, i+1, j+1, got, want)
				}
			}
		}
	}
}
