package contexts

import (
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"tntui/internal/catalog"
	"tntui/internal/model"
	"tntui/internal/render"
	"tntui/internal/tui"
)

// noEntity stands for a creature whose book isn't loaded.
const noEntity = ^catalog.EntityID(0)

// statBlocks is a pane of stat blocks: all of a table row's, one after the
// other under a bar each (T88), or the one chosen in an encounter (T89).
type statBlocks struct {
	env *Env
	// content is what to show now: key tells one set from another, for the
	// cache; text goes above the stat blocks.
	content func() (c blockContent, ok bool)
	pager   tui.Pager
	docs    map[blockKey]blockDoc
	shown   blockDoc // as last drawn
	w       int      // its width then
	cur     int      // the stat block n and N start from; -1 is the text
	seek    bool     // scroll to cur when next drawn
	// printing is the printing chosen with v for a creature, wherever this
	// pane shows it.
	printing map[catalog.GroupID]catalog.EntityID
	// card renders an entry: a stat block, or for :loot an item's card
	// (T95).
	card func(id catalog.EntityID, w int) render.Doc
}

type blockContent struct {
	key  int
	text func(w int) []render.Line // nil: none
	refs []model.Ref
	bare bool // one creature, named by the pane's title rather than a bar
}

type blockKey struct{ key, width int }

type blockDoc struct {
	doc    render.Doc
	ids    []catalog.EntityID // one for each stat block; noEntity when it isn't loaded
	starts []int
}

func newStatBlocks(env *Env, content func() (blockContent, bool)) statBlocks {
	return statBlocks{env: env, cur: -1, content: content, card: env.statBlock,
		docs: map[blockKey]blockDoc{}, printing: map[catalog.GroupID]catalog.EntityID{}}
}

// drop forgets the renders.
func (s *statBlocks) drop() { s.docs = map[blockKey]blockDoc{} }

// top shows new content from its start.
func (s *statBlocks) top() {
	s.pager.Top()
	s.cur, s.seek, s.shown = -1, false, blockDoc{}
}

// doc renders the content at width w.
func (s *statBlocks) doc(w int) (blockDoc, bool) {
	c, ok := s.content()
	if !ok || w < 1 {
		return blockDoc{}, false
	}
	k := blockKey{c.key, w}
	if d, ok := s.docs[k]; ok {
		return d, true
	}
	if len(s.docs) > 64 {
		s.drop()
	}
	var d blockDoc
	var blocks []render.CreatureBlock
	blocks, d.ids = s.env.creatureBlocks(c.refs, s.printing, s.card, w)
	var text []render.Line
	if c.text != nil {
		text = c.text(w)
	}
	switch {
	case !c.bare:
		d.doc, d.starts = s.env.Renderer.EncounterCreatures(text, blocks, w)
	case len(d.ids) > 0 && d.ids[0] == noEntity:
		d.doc = render.Finish(s.env.Renderer.Paragraph("Its stat block is in "+c.refs[0].Source+", which isn't in the packs loaded.", render.Dim, w), s.env.Renderer.Theme)
	case len(blocks) > 0:
		d.doc = blocks[0].Card
	}
	s.docs[k] = d
	return d, true
}

// now is the content as last drawn, or rendered at some width when the
// pane hasn't been on screen.
func (s *statBlocks) now() blockDoc {
	d, _ := s.doc(max(s.w, 40))
	return d
}

// move goes to the next or previous stat block. The pane scrolls there
// when next drawn: where it is depends on the width.
func (s *statBlocks) move(d int) {
	s.cur = max(min(s.cur+d, len(s.now().starts)-1), -1)
	s.seek = true
}

// update scrolls, or follows links.
func (s *statBlocks) update(k tea.KeyPressMsg) tea.Cmd {
	cmd := s.pager.Update(k)
	s.cur = -1
	for i, line := range s.shown.starts {
		if line <= s.pager.Offset() {
			s.cur = i
		}
	}
	return cmd
}

// nextPrinting shows the current creature's next printing (2014, 2024, …).
func (s *statBlocks) nextPrinting() tea.Cmd {
	ids := s.now().ids
	i := max(s.cur, 0)
	if i >= len(ids) || ids[i] == noEntity {
		return tui.Status("no stat block to change here")
	}
	cat := s.env.Catalog
	next, ok := otherPrinting(cat, ids[i])
	if !ok {
		return tui.Status(cat.Entity(ids[i]).Row.Name + " has no other printing in the books in use")
	}
	s.printing[cat.GroupOf(next)] = next
	s.drop()
	s.seek = s.cur >= 0
	return nil
}

// otherPrinting is the printing after id in its group, around the end.
func otherPrinting(cat *catalog.Catalog, id catalog.EntityID) (catalog.EntityID, bool) {
	vs := cat.Versions(cat.GroupOf(id))
	if len(vs) == 0 {
		return id, false
	}
	next := vs[(slices.Index(vs, id)+1)%len(vs)] // the first, when id's book is off
	return next, next != id
}

// view draws the pane.
func (s *statBlocks) view(w, h int) string {
	d, ok := s.doc(w)
	if !ok {
		return ""
	}
	s.w, s.shown = w, d
	if s.seek {
		line := 0
		if s.cur >= 0 && s.cur < len(d.starts) {
			line = d.starts[s.cur]
		}
		s.pager.ScrollTo(line)
		s.seek = false
	}
	return s.pager.View(d.doc, h)
}

// blocksPlace is where the pane is, for a context's snapshot.
type blocksPlace struct{ cur, scroll, link int }

func (s *statBlocks) place() blocksPlace {
	return blocksPlace{s.cur, s.pager.Offset(), s.pager.LinkIndex()}
}

func (s *statBlocks) restore(p blocksPlace) {
	s.cur = p.cur
	s.pager.ScrollTo(p.scroll)
	s.pager.SetLinkIndex(p.link)
}

// creatureShown is the stat block to show for ref: the printing it names,
// even when its book is turned off, unless printing has another, or it's one
// you made your own version of (as links do, T73). The badge is its book
// and page. id is noEntity when it isn't loaded.
func (env *Env) creatureShown(ref model.Ref, printing map[catalog.GroupID]catalog.EntityID) (id catalog.EntityID, name, badge string) {
	cat := env.Catalog
	id, ok := cat.Linked(ref)
	if !ok {
		return noEntity, ref.Name, ref.Source + " · not in the packs loaded"
	}
	if p, ok := printing[cat.GroupOf(id)]; ok {
		id = p
	}
	row := &cat.Entity(id).Row
	badge = cat.SourceBadge(row.Source)
	if row.Page > 0 {
		badge += " p" + strconv.Itoa(row.Page)
	}
	if n := len(cat.Versions(cat.GroupOf(id))); n > 1 {
		badge += fmt.Sprintf(" ⧉%d", n)
	}
	return id, row.Name, badge
}

// creatureBlocks renders the stat blocks of refs, one for each kind of
// creature; ids are theirs. Those not loaded come last, without one.
func (env *Env) creatureBlocks(refs []model.Ref, printing map[catalog.GroupID]catalog.EntityID, card func(catalog.EntityID, int) render.Doc, w int) (blocks []render.CreatureBlock, ids []catalog.EntityID) {
	var missing []render.CreatureBlock
	for _, ref := range refs {
		id, name, badge := env.creatureShown(ref, printing)
		b := render.CreatureBlock{Name: name, Badge: badge}
		if id == noEntity {
			missing = append(missing, b)
			continue
		}
		if slices.Contains(ids, id) {
			continue
		}
		b.Card = env.withVersionLinks(id, card(id, w), w)
		blocks, ids = append(blocks, b), append(ids, id)
	}
	for range missing {
		ids = append(ids, noEntity)
	}
	return append(blocks, missing...), ids
}
