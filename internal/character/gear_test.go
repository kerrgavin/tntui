package character

import (
	"reflect"
	"testing"
)

func TestReadGear(t *testing.T) {
	for _, c := range []struct {
		line string
		want [][]Gear
	}{
		{"{@item chain mail|phb} / {@item leather armor|phb}; 2 {@item handaxe|phb}", [][]Gear{
			{{Item: "chain mail|phb", Name: "chain mail"}},
			{{Item: "leather armor|phb", Name: "leather armor"}, {Item: "handaxe|phb", Name: "handaxe", Count: 2}}}},
		{"any martial weapon; Shield / any 2 martial weapons", [][]Gear{
			{{Name: "martial weapon", Kinds: []string{"martial weapon"}}, {Name: "Shield", text: "Shield"}},
			{{Name: "martial weapon", Kinds: []string{"martial weapon"}, Count: 2}}}},
		{"any musical instrument or artisan's tools", [][]Gear{
			{{Name: "musical instrument or artisan's tools", Kinds: []string{"musical instrument", "artisan's tools"}}}}},
		{"{@item book|phb|lamp log}; 1,500 gp; 3 sp", [][]Gear{
			{{Item: "book|phb", Name: "lamp log"}, {Name: "1,500 gp", Coins: Coins{GP: 1500}}, {Name: "3 sp", Coins: Coins{SP: 3}}}}},
		{"20 arrows; {@item rope} ;", [][]Gear{
			{{Name: "arrows", Count: 20, text: "20 arrows"}, {Item: "rope|DMG", Name: "rope"}}}},
		{" / ;", nil},
		{"", nil},
	} {
		if got := ReadGear(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q\n got %+v\nwant %+v", c.line, got, c.want)
		}
	}
	for line, want := range map[string]string{
		"8 {@item javelin|xphb}": "8 × javelin", "any 2 simple weapons": "any 2 simple weapons",
		"any gaming set": "any gaming set", "5 lamp wicks": "5 lamp wicks", "15 gp": "15 gp",
	} {
		if got := ReadGear(line)[0][0].Text(); got != want {
			t.Errorf("%q reads %q", line, got)
		}
	}
}
