package extract

import (
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
)

func TestReadCharges(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"dice", "This wand has 7 charges and regains 1d6 + 1 expended charges daily at dawn.", `[{"use":{"name":"Lamp","max":"7","reset":"dawn","back":"1d6 + 1"}}]`},
		{"apart", "The lamp has 3 charges. It glows. It regains all expended charges daily at dawn.", `[{"use":{"name":"Lamp","max":"3","reset":"dawn"}}]`},
		{"never", "The lamp has 36 charges and goes out when they are spent.", `[{"use":{"name":"Lamp","max":"36","reset":"never"}}]`},
		{"rest", "The lamp has 2 charges and regains all expended charges when you finish a long rest.", `[{"use":{"name":"Lamp","max":"2","reset":"long rest"}}]`},
		{"once", "Once the lamp is lit this way, it can't be used again until the next dawn.", `[{"use":{"name":"Lamp","max":"1","reset":"dawn"}}]`},
		{"creature", "The lamp can't heal that creature again until the next dawn.", `[]`},
		{"two kinds", "The oil has 3 charges. The wick has 4 charges.", `[]`},
		{"slot", "You regain one expended spell slot of level 3 or lower. The lamp can't be used again until the next dawn.",
			`[{"use":{"name":"Lamp","max":"1","reset":"dawn"}},{"regain":{"name":"Lamp","what":"spell slots","amount":"1","level":"3"}}]`},
	} {
		got := show(Effects(&body.Item{Name: "Lamp", Entries: entries.Nodes{entries.Text(tc.text)}}))
		if got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}
