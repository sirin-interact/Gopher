package progress

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

// book is what the recipes of the server are to clients. No number stands for something else later.
type book struct {
	labels   map[key.Key]recipe.Label
	all      []*entry // by name
	byName   map[key.Key]*entry
	byID     map[int32]*entry
	groups   map[string]int32
	next     int32 // id
	stale    bool
	reported map[key.Key]bool
}

// entry is not changed any more, because messages keep its view.
type entry struct {
	id, group int32
	view      *recipe.View
	shown     bool     // to clients
	more      []*entry // for the same recipe
}

// all returns the numbers of a recipe.
func (e *entry) all() []int32 {
	ids := []int32{e.id}
	for _, m := range e.more {
		ids = append(ids, m.id)
	}
	return ids
}

// Label says how the recipe book shows a recipe that a plugin adds.
func (s *Service) Label(name key.Key, l recipe.Label) { s.recipes.labels[name] = l }

// RecipesChanged has the recipes read again before they are used the next time.
func (s *Service) RecipesChanged() { s.recipes.stale = true }

// current returns the recipes as they are now.
func (s *Service) current() *book {
	if s.recipes.stale {
		s.recipes.read(s)
	}
	return &s.recipes
}

// read keeps the entries of recipes that are still the same.
func (b *book) read(s *Service) {
	if b.labels == nil {
		b.labels, b.groups, b.reported = recipe.Labels(s.env.Items.Data), map[string]int32{"": 0}, map[key.Key]bool{}
	}
	views, before, old := s.env.Recipes.Views(b.labels), b.all, b.byName
	b.all, b.byName, b.byID, b.stale = make([]*entry, len(views)), make(map[key.Key]*entry, len(views)), make(map[int32]*entry, len(views)), false
	for i := range views {
		name := views[i].Name
		e := old[name]
		if e == nil || !reflect.DeepEqual(e.view, &views[i]) {
			e = b.add(s.env.Items, views[i])
			s.replaced(name, old[name], e)
		}
		if e.view.Category != "" && !e.shown && !b.reported[name] {
			b.reported[name] = true
			s.env.Warn(fmt.Errorf("recipe %s has no result that the recipe book could show", name))
		}
		b.all[i], b.byName[name], b.byID[e.id] = e, e, e
		for _, m := range e.more {
			b.byID[m.id] = m
		}
	}
	for _, e := range before {
		if name := e.view.Name; b.byName[name] == nil {
			s.replaced(name, e, nil)
		}
	}
}

// replaced has everybody who knows a recipe told that it is another one now. Either of the two may be nil.
func (s *Service) replaced(name key.Key, old, now *entry) {
	for _, st := range s.players {
		l := &st.learned
		if _, known := l.known[name]; !known {
			continue
		}
		toast, unsent := l.fresh[name]
		if old != nil && old.shown && !unsent {
			l.lost = append(l.lost, old.all()...)
		}
		if delete(l.fresh, name); now != nil {
			l.fresh[name] = toast
		}
	}
}

func (b *book) add(items *item.Catalog, v recipe.View) *entry {
	group, ok := b.groups[v.Group]
	if !ok {
		group = int32(len(b.groups))
		b.groups[v.Group] = group
	}
	b.next++
	e := &entry{id: b.next - 1, group: group, view: &v, shown: v.Category != "" && !items.Clean(v.Result).Empty()}
	for _, m := range v.More {
		e.more = append(e.more, b.add(items, m))
	}
	return e
}

// Recipes returns the names of all recipes in order, also of the special ones that nobody can learn.
func (s *Service) Recipes() []key.Key {
	b := s.current()
	names := make([]key.Key, len(b.all))
	for i, e := range b.all {
		names[i] = e.view.Name
	}
	for name := range b.labels {
		if s.special(b, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// HasRecipe reports whether a recipe is one of Recipes. Many may ask at once when somebody has asked since the last change.
func (s *Service) HasRecipe(recipe key.Key) bool {
	b := s.current()
	return b.byName[recipe] != nil || s.special(b, recipe)
}

// special reports whether a recipe is there, but not in the book.
func (s *Service) special(b *book, recipe key.Key) bool {
	return b.labels[recipe].Special && b.byName[recipe] == nil && s.env.Recipes.Has(recipe)
}

// may reports whether a player is allowed to craft a recipe. What nobody can learn, everybody may craft.
func (s *Service) may(st *state, recipe key.Key) bool {
	l := s.env.Entities().Level(st.p.Entity)
	if _, known := st.learned.known[recipe]; known || l == nil || s.env.Rule(l, "minecraft:limited_crafting") == 0 {
		return true
	}
	return s.Hidden(recipe)
}

// Hidden reports whether nobody can learn a recipe, because clients know nothing about it.
func (s *Service) Hidden(recipe key.Key) bool {
	b := s.current()
	return b.labels[recipe].Special && b.byName[recipe] == nil
}
