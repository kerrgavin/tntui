package contexts

import (
	"reflect"
	"testing"

	"tntui/internal/model"
)

// TestZarielGroup: every Zariel stat block, including BGDIA's Archduke, is
// one version group (versions_overrides.yaml).
func TestZarielGroup(t *testing.T) {
	env := loadEnv(t)
	cat := env.Catalog
	id, ok := cat.Resolve(model.Ref{Kind: model.KindMonster, Name: "Archduke Zariel of Avernus", Source: "BGDIA"})
	if !ok {
		t.Fatal("Archduke Zariel of Avernus|BGDIA missing")
	}
	var srcs []string
	for _, v := range cat.Group(cat.GroupOf(id)) {
		srcs = append(srcs, cat.Entity(v).Row.Source)
	}
	if want := []string{"MPMM", "MTF", "CoA", "BGDIA"}; !reflect.DeepEqual(srcs, want) {
		t.Errorf("Zariel versions = %v, want %v", srcs, want)
	}
}
