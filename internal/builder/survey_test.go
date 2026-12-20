package builder

import (
	"path/filepath"
	"testing"

	"tntui/internal/builder/sources"
	"tntui/internal/model"
	"tntui/internal/testutil"
)

// mvpProps maps each MVP data property to its kind.
var mvpProps = map[string]model.Kind{
	"monster": model.KindMonster, "legendaryGroup": model.KindLegendaryGroup, "spell": model.KindSpell,
	"item": model.KindItem, "itemGroup": model.KindItem, "baseitem": model.KindBaseItem, "magicvariant": model.KindMagicVariant,
	"itemMastery": model.KindItemMastery,
	"feat":        model.KindFeat, "condition": model.KindCondition, "disease": model.KindDisease,
	"status": model.KindStatus, "variantrule": model.KindVariantRule, "action": model.KindAction,
	"sense": model.KindSense, "skill": model.KindSkill, "class": model.KindClass,
	"subclass": model.KindSubclass, "classFeature": model.KindClassFeature,
	"subclassFeature": model.KindSubclassFeature,
}

// loadMVP loads every MVP entity from the real data and runs copy
// resolution and version expansion, as the pipeline does.
func loadMVP(t *testing.T) (*Store, *sources.Catalog) {
	t.Helper()
	data := testutil.DataDir(t)
	store := &Store{byKey: map[string]*RawEntity{}}
	for _, f := range testutil.MVPFiles(t) {
		if filepath.Base(f) == "template.json" {
			continue
		}
		root, err := ReadJSON(filepath.Join(data, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, prop := range sortedKeys(root) {
			kind, ok := mvpProps[prop]
			if !ok {
				continue
			}
			for _, e := range Extract(root, prop, kind, f) {
				store.add(&e)
			}
		}
	}
	templates, err := LoadTemplates(data)
	if err != nil {
		t.Fatal(err)
	}
	if probs := append(ResolveCopies(store, templates), ExpandVersions(store, templates)...); len(probs) > 0 {
		t.Fatalf("%d problems, first: %s", len(probs), probs[0])
	}
	cat, err := sources.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return store, cat
}
