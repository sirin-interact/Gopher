package progress

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

// Prepare reads the advancements and what the recipe book says about recipes, on any goroutine. take makes them count. Everybody
// keeps what he has earned, also in advancements that are gone, and hears of everything anew. It must not run while a listener is asked.
func (s *Service) Prepare(items *item.Catalog, tables *loot.Tables) (take func()) {
	r := reader{items: items, loot: tables}
	t, err := r.tree(s.env.Disabled)
	if err != nil {
		s.env.Warn(err)
	}
	labels := recipe.Labels(items.Data)
	return func() { s.renew(t, labels) }
}

func (s *Service) renew(now *tree, labels map[key.Key]recipe.Label) {
	type goal struct {
		advancement key.Key
		criterion   string
	}
	was, players := s.tree, s.players
	saved, waiting := map[*state]*nbt.Compound{}, map[*state][]goal{}
	for _, st := range players {
		saved[st] = nbt.NewCompound().Put(savedAdvancements, s.progressOf(st))
		for _, at := range st.pending {
			if st.drop(at) {
				c := was.criteria[at]
				waiting[st] = append(waiting[st], goal{c.of.Name, c.name})
			}
		}
	}
	s.tree, s.players = now, make(map[entity.ID]*state, len(players))
	for _, a := range was.all { // parents come first
		if a.added && !a.removed && now.byName[a.Name] == nil {
			if err := s.Add(map[key.Key][]byte{a.Name: a.doc}); err != nil {
				s.env.Warn(fmt.Errorf("an advancement of a plugin is gone: %w", err))
			}
		}
	}
	for id, old := range players {
		st := s.stateOf(old.p, now)
		s.players[id] = st
		st.screen, st.joined, st.watch, st.learned = old.screen, old.joined, old.watch, old.learned
		st.learned.anew = st.joined
		s.loadAdvancements(st, saved[old])
		for _, g := range waiting[old] {
			if a := now.byName[g.advancement]; a != nil {
				if i, ok := a.find(g.criterion); ok {
					st.meet(int32(a.first + i))
				}
			}
		}
		if st.joined {
			st.screen.SetHooks(s.hooks(st))
		}
	}
	s.recipes.labels = labels
	s.recipes.stale = true
}
