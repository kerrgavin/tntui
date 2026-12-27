package extract

import (
	"testing"

	"tntui/internal/body"
	"tntui/internal/entries"
)

func TestReadChange(t *testing.T) {
	parts := func(lead string) *body.ClassFeature {
		return &body.ClassFeature{Name: "Lamp", Entries: entries.Nodes{entries.Text(lead),
			block1("Bright", "You have advantage on Wisdom (Perception) checks."), block1("Dim", "You have advantage on Dexterity (Stealth) checks.")}}
	}
	const after = `},{"part":"Bright","when":["chose Bright"],"advantage":{"on":["Perception"]}},{"part":"Dim","when":["chose Dim"],"advantage":{"on":["Stealth"]}}]`
	for _, tc := range []struct{ lead, want string }{
		{"You gain one of the following options of your choice. Whenever you finish a Long Rest, you can change your choice.",
			`[{"choose":{"what":"option","from":["Bright","Dim"],"change":"long rest"}` + after},
		{"Choose one of the following lamp models. You can change the lamp's model whenever you finish a short or long rest.",
			`[{"choose":{"what":"option","from":["Bright","Dim"],"change":"short rest"}` + after},
	} {
		if got := show(Effects(parts(tc.lead))); got != tc.want {
			t.Errorf("%s\n got %s\nwant %s", tc.lead, got, tc.want)
		}
	}
}
