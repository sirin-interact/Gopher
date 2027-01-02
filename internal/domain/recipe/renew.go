package recipe

import (
	"reflect"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Renew takes over the recipes of a book that was loaded from newer files. What was added or taken away since the start stays so.
func (b *Book) Renew(fresh *Book) {
	b.rev++
	was, now := b.first, lists{b.crafting, b.ovens, b.cooked, b.cutting, b.smithing, b.brews}
	b.crafting, b.ovens, b.cooked, b.cutting, b.smithing = fresh.crafting, fresh.ovens, fresh.cooked, fresh.cutting, fresh.smithing
	b.brews, b.bottles, b.brewsFiled, b.first, b.listed = fresh.brews, fresh.bottles, fresh.brewsFiled, nil, fresh.listed
	if was != nil {
		b.keep()
		old, present := was.entries(), now.entries()
		added := map[key.Key]bool{}
		for name, r := range present {
			before, known := old[name]
			added[name] = !known || !reflect.DeepEqual(before, r)
		}
		// A file with the name of something that was added does not count either.
		b.drop(func(name key.Key) bool { return added[name] || old[name] != nil && present[name] == nil })
		b.add(&now, added)
	}
	b.reindex()
}

// entries names all recipes.
func (l *lists) entries() map[key.Key]any {
	all := map[key.Key]any{}
	for _, e := range l.crafting {
		all[e.Name] = e
	}
	for _, o := range l.ovens {
		all[o.Name] = o
	}
	for _, r := range l.cutting {
		all[r.Name] = r
	}
	for _, r := range l.smithing {
		all[r.Name] = r
	}
	for reagent, rows := range l.brews {
		for _, r := range rows {
			of, _ := all[r.name].(map[registry.ID][]brew)
			if of == nil {
				of = map[registry.ID][]brew{}
				all[r.name] = of
			}
			of[reagent] = append(of[reagent], r)
		}
	}
	return all
}

func (b *Book) drop(which func(key.Key) bool) {
	b.crafting = slices.DeleteFunc(b.crafting, func(e *Entry) bool { return which(e.Name) })
	b.cutting = slices.DeleteFunc(slices.Clone(b.cutting), func(r Cutting) bool { return which(r.Name) })
	b.smithing = slices.DeleteFunc(b.smithing, func(r Smithing) bool { return which(r.Name) })
	b.ovens = slices.DeleteFunc(b.ovens, func(o oven) bool {
		gone := which(o.Name)
		if gone {
			delete(b.cooked, o.Name)
		}
		return gone
	})
	b.brews = brewsWith(b.brews, func(x key.Key) bool { return !which(x) })
}

// add puts some recipes of other lists where the methods that add one would have put them.
func (b *Book) add(from *lists, which map[key.Key]bool) {
	crafting := slices.DeleteFunc(slices.Clone(from.crafting), func(e *Entry) bool { return !which[e.Name] })
	ovens := slices.DeleteFunc(slices.Clone(from.ovens), func(o oven) bool { return !which[o.Name] })
	cutting := slices.DeleteFunc(slices.Clone(from.cutting), func(r Cutting) bool { return !which[r.Name] })
	smithing := slices.DeleteFunc(slices.Clone(from.smithing), func(r Smithing) bool { return !which[r.Name] })
	for _, o := range ovens {
		b.cooked[o.Name] = o.Cooking
	}
	b.crafting, b.ovens = slices.Concat(crafting, b.crafting), slices.Concat(ovens, b.ovens)
	b.cutting, b.smithing = slices.Concat(b.cutting, cutting), slices.Concat(smithing, b.smithing)
}
