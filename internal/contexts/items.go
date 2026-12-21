package contexts

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tntui/internal/body"
	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/pack"
	"tntui/internal/render"
	"tntui/internal/search"
	"tntui/internal/tui"
)

// itemKinds are the kinds the items context lists: items (and item
// groups), base items, generic magic variants, and the item properties and
// weapon masteries their cards link to.
var itemKinds = []model.Kind{model.KindItem, model.KindBaseItem, model.KindMagicVariant,
	model.KindItemProperty, model.KindItemMastery}

// Items is the item lookup context: a list, the active filters and the
// selected item's card.
type Items struct {
	env      *Env
	b        *tui.Browser
	query    search.Query
	queryErr string
}

// NewItems returns the items context.
func NewItems(env *Env) *Items {
	it := &Items{env: env}
	list := &tui.List{
		Columns: []tui.Column{
			{Title: "Name", Min: 10},
			{Title: "Type", Width: 10, Hide: 46},
			{Title: "Rarity", Width: 9, Hide: 38},
			{Title: "", Width: 1, Hide: 34}, // A: requires attunement, a: optional
			{Title: "Source", Width: 6},
		},
		Cells: it.cells,
		Query: it.search,
	}
	it.b = newBrowser(env, list, it.render)
	return it
}

func (it *Items) Name() string      { return "items" }
func (it *Items) Aliases() []string { return []string{"it"} }
func (it *Items) Keys() []key.Binding {
	return append(it.b.Keys(), treasureKeys.Add, treasureKeys.Other)
}

func (it *Items) Layout() tui.Node {
	listTitle := "Items"
	if f, _ := it.b.List.Filter(); f != "" {
		listTitle += " /" + f
	}
	return tui.Row(
		tui.Item{Size: tui.Size{Weight: 2, Min: 30}, Node: tui.Col(
			tui.Item{Size: tui.Size{Weight: 1}, Node: tui.Pane{ID: "list", Title: listTitle}},
			tui.Item{Size: tui.Size{Fixed: 4}, Node: tui.Pane{ID: "filters", Title: "Filters"}},
		)},
		tui.Item{Size: tui.Size{Weight: 3}, Node: tui.Pane{ID: "detail", Title: it.b.DetailTitle(), Short: it.b.DetailShortTitle()}},
	)
}

func (it *Items) CapturesInput() bool { return it.b.CapturesInput() || it.env.Editor.Choosing() }

// Overlay draws the version picker, or asks which encounter.
func (it *Items) Overlay(w, h int) string {
	if it.env.Editor.Choosing() {
		return it.env.Editor.Chooser(w, h)
	}
	return it.b.Overlay(w, h)
}

func (it *Items) Update(msg tea.Msg, focus string) (tui.Context, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		it.env.foundOn = nil
		switch {
		case it.env.Editor.Choosing():
			return it, it.env.Editor.ChooserKey(k)
		case it.b.CapturesInput():
		case key.Matches(k, addKeys.Add, addKeys.Other): // to an encounter's treasure (T96)
			id, ok := it.b.Current()
			if !ok {
				return it, nil
			}
			ref := it.env.Catalog.Entity(id).Row.Ref()
			if k := ref.Kind; k != model.KindItem && k != model.KindBaseItem && k != model.KindMagicVariant {
				return it, tui.Status(ref.Name + " is a rule for items, not one: it can't be treasure")
			}
			return it, it.env.Editor.AddTreasure(ref.Name, itemTag(ref), key.Matches(k, addKeys.Other))
		}
		if focus == "detail" && key.Matches(k, tui.LinkKeys.Follow) { // "Found On:" opens the table at this item (T95)
			if id, ok := it.b.Current(); ok {
				ref := it.env.Catalog.Entity(id).Row.Ref()
				it.env.foundOn = &ref
			}
		}
		return it, it.b.Update(k, focus, "list", "detail")
	}
	return it, nil
}

func (it *Items) Focus(ref model.Ref) (tui.Context, tea.Cmd, bool) {
	if !it.b.Focus(ref) {
		return it, nil, false
	}
	return it, tui.FocusPane("detail"), true
}

func (it *Items) View(pane string, w, h int, focused bool) string {
	switch pane {
	case "list":
		return it.b.ListView(w, h, focused)
	case "filters":
		return filtersView(it.query, it.queryErr, []string{"rarity", "type", "attune"}, it.env.tagsOf(itemKinds...), w)
	case "detail":
		return it.b.DetailView(w, h)
	}
	return ""
}

func (it *Items) search(text string) ([]search.Result, string) {
	q, err := search.Parse(text)
	it.queryErr = ""
	if err != nil {
		it.queryErr = err.Error()
	}
	q.Kinds, q.NotKinds = itemKinds, false
	it.query = q
	return it.env.Index.Search(q), ""
}

// shortTypes shortens type names for the list's Type column.
var shortTypes = map[string]string{
	"wondrous item": "wondrous", "adventuring gear": "gear", "spellcasting focus": "focus",
	"treasure (art object)": "art object", "treasure (gemstone)": "gemstone", "treasure (coinage)": "coinage",
	"treasure": "treasure", "food and drink": "food", "tack and harness": "tack", "artisan's tools": "tools",
	"gaming set": "game set", "vehicle (water)": "ship", "vehicle (air)": "airship", "vehicle (land)": "vehicle",
	"vehicle (space)": "spaceship", "generic variant": "variant", "trade good": "trade good",
}

func (it *Items) cells(r search.Result) []string {
	row := &it.env.Catalog.Entity(r.Entity).Row
	return []string{row.Name, itemTypeCell(row), itemRarityCell(row), itemAttuneCell(row),
		it.env.Catalog.SourceBadge(row.Source)}
}

func itemTypeCell(row *pack.IndexRow) string {
	switch row.Kind {
	case model.KindItemProperty:
		return "property"
	case model.KindItemMastery:
		return "mastery"
	case model.KindMagicVariant:
		return "variant"
	}
	types := row.Facet("type")
	if contains(types, "weapon") {
		return "weapon"
	}
	if len(types) == 0 {
		return ""
	}
	if s, ok := shortTypes[types[0]]; ok {
		return s
	}
	return types[0]
}

func itemRarityCell(row *pack.IndexRow) string {
	r := row.Facet("rarity")
	if len(r) == 0 {
		return ""
	}
	switch r[0] {
	case "none":
		return ""
	case "unknown (magic)":
		return "unknown"
	}
	return r[0]
}

func itemAttuneCell(row *pack.IndexRow) string {
	switch a := row.Facet("attune"); {
	case contains(a, "required"):
		return "A"
	case contains(a, "optional"):
		return "a"
	}
	return ""
}

func (it *Items) render(id catalog.EntityID, w int) render.Doc { return it.env.itemCard(id, w) }

// itemCard renders an item, a property or a mastery.
func (env *Env) itemCard(id catalog.EntityID, w int) render.Doc {
	cat := env.Catalog
	failed := func(err error) render.Doc {
		return render.Doc{Lines: []string{"could not load: " + err.Error()}}
	}
	switch cat.Entity(id).Row.Kind {
	case model.KindItemProperty:
		var p body.ItemProperty
		if err := cat.Body(id, &p); err != nil {
			return failed(err)
		}
		return env.Renderer.PropertyCard(&p, w)
	case model.KindItemMastery:
		var m body.ItemMastery
		if err := cat.Body(id, &m); err != nil {
			return failed(err)
		}
		return env.Renderer.MasteryCard(&m, w)
	}
	var item body.Item
	if err := cat.Body(id, &item); err != nil {
		return failed(err)
	}
	return env.Renderer.ItemCard(&item, w)
}
