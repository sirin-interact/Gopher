package progress

import (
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
		advancement *advancement
		criterion   string
	}
	was := s.tree
	for id, old := range s.players {
		saved := nbt.NewCompound().Put(savedAdvancements, s.progressOf(old))
		var waiting []goal
		for _, at := range old.pending {
			if old.queued[at] {
				waiting = append(waiting, goal{was.criteria[at].of, was.criteria[at].name})
			}
		}
		st := s.stateOf(old.p, now)
		st.screen, st.joined, st.watch, st.learned, st.view.tab = old.screen, old.joined, old.watch, old.learned, old.view.tab
		s.tree = now // which load looks at
		s.loadAdvancements(st, saved)
		for _, g := range waiting {
			if a := now.byName[g.advancement.Name]; a != nil {
				if i, ok := a.find(g.criterion); ok {
					st.meet(int32(a.first + i))
				}
			}
		}
		s.tree = was
		s.players[id] = st
		if st.joined {
			st.screen.SetHooks(s.hooks(st))
		}
	}
	s.tree = now
	s.recipes.labels = labels
	s.recipes.stale = true
}
