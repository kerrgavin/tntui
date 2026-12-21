package contexts

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/settings"
	"tntui/internal/tui"
)

// T44: the edition and sources chosen in one run are restored in the
// next, before the first frame.
func TestSettingsRestored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings")
	a, m := newApp(t, 120, 30)
	cat := m.env.Catalog
	saves := 0
	a.SaveFilters = func() error {
		saves++
		return settings.Save(path, settings.FromCatalog(cat))
	}
	typeKeys(a, "e") // 2024 only
	typeKeys(a, ":sources", "enter", "/xanathar", "enter", " ", "esc", "/curse of str", "enter", " ", "esc", "esc")
	if saves != 3 {
		t.Errorf("%d saves, want 3 (e and two toggles)", saves)
	}
	want := settings.Settings{Edition: model.EditionOne, Disabled: []string{"CoS", "XGE"}}
	got, err := settings.Load(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("saved %+v, %v; want %+v", got, err, want)
	}

	// A new run: applied before the contexts are built.
	c, err := catalog.Load(packsDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	settings.Apply(c, got)
	b := tui.New(Registry(NewEnv(c)))
	b.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	screenHas(t, screen(b), "2024 only · 121/123 sources")
	if !reflect.DeepEqual(settings.FromCatalog(c), want) {
		t.Errorf("restored %+v", settings.FromCatalog(c))
	}

	// Unknown ids (a removed pack) are ignored, and dropped on the next save.
	settings.Apply(c, settings.Settings{Disabled: []string{"NOPE", "CoS"}})
	if s := settings.FromCatalog(c); !reflect.DeepEqual(s.Disabled, []string{"CoS"}) || s.Edition != model.EditionUnknown {
		t.Errorf("with an unknown id: %+v", s)
	}
	settings.Apply(c, settings.Settings{Disabled: []string{"NOPE"}})
	if s := settings.FromCatalog(c); s.Disabled != nil {
		t.Errorf("only unknown ids: %+v", s)
	}
	// Every source off stays every source off.
	var all []string
	for _, s := range c.TopSources() {
		all = append(all, s.ID)
	}
	settings.Apply(c, settings.Settings{Disabled: all})
	if s := settings.FromCatalog(c); len(s.Disabled) != len(all) {
		t.Errorf("all disabled: %d of %d restored", len(s.Disabled), len(all))
	}
}

// A failed save says so in the bottom bar.
func TestSettingsSaveError(t *testing.T) {
	a, _ := newApp(t, 120, 30)
	a.SaveFilters = func() error { return errors.New("read-only test") }
	typeKeys(a, "e")
	screenHas(t, screen(a), "settings not saved: read-only test")
}
