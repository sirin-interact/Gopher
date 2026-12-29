package progress

import (
	"cmp"
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const savedAdvancements = "advancements"

// loadAdvancements takes the progress out of saved, pays nothing and tells nobody. What the data does not have is kept.
func (s *Service) loadAdvancements(st *state, saved *nbt.Compound) {
	list, _ := saved.Compound(savedAdvancements)
	saved.Delete(savedAdvancements)
	if list == nil {
		list = nbt.NewCompound()
	}
	st.gains.saved = list
	for name, v := range list.All() {
		if a := s.tree.byName[key.Key(name)]; a != nil {
			st.recall(a, v)
		}
	}
}

// recall reads what is saved of one advancement.
func (st *state) recall(a *advancement, saved any) {
	entry, _ := saved.(*nbt.Compound)
	criteria, _ := entry.Compound("criteria")
	done, known := entry.Bool("done")
	exact, rest := known && entry.Len() == 2 && criteria.Len() > 0, (*nbt.Compound)(nil)
	st.count(a, -1)
	next := 0
	for c, when := range criteria.All() {
		i, ok := next, next < len(a.criteria) && a.criteria[next].name == c // they were saved in this order
		if !ok {
			i, ok = a.find(c)
		}
		if next = i + 1; !ok {
			if rest == nil {
				rest = nbt.NewCompound()
			}
			rest.Put(c, when)
			continue
		}
		ms, _ := when.(int64)
		if ms < 1 {
			ms, _ = nbt.AsInt64(when)
			ms, exact = max(ms, 1), false
		}
		st.met[a.first+i] = ms
	}
	st.done[a.slot] = st.finished(a, nil)
	st.count(a, 1)
	if !exact || done != st.done[a.slot] {
		st.touch(a)
	}
	if rest != nil {
		if st.unknown == nil {
			st.unknown = map[*advancement]*nbt.Compound{}
		}
		st.unknown[a] = rest
	}
}

// saveAdvancements hands out compounds that are never changed again, because another goroutine writes them.
func (s *Service) saveAdvancements(st *state, c *nbt.Compound) {
	if !s.env.Unsaved {
		c.Put(savedAdvancements, s.progressOf(st))
	}
}

func (s *Service) progressOf(st *state) *nbt.Compound {
	without, g := s.unsettled(st), &st.gains
	for _, at := range without {
		st.touch(s.tree.criteria[at].of)
	}
	if len(g.stale) > 0 {
		list := g.saved.Copy()
		for _, a := range slices.SortedFunc(maps.Keys(g.stale), func(a, b *advancement) int { return cmp.Compare(a.slot, b.slot) }) {
			if entry := st.written(a, without); entry != nil {
				list.Put(string(a.Name), entry)
			} else {
				list.Delete(string(a.Name))
			}
		}
		g.saved = list
		clear(g.stale)
		for _, at := range without {
			st.touch(s.tree.criteria[at].of)
		}
	}
	return g.saved
}

// unsettled returns the criteria that must be earned again if the player leaves now, because the rewards would be lost with them.
func (s *Service) unsettled(st *state) []int32 {
	list := slices.Clone(st.gains.asked)
	for _, at := range st.gains.unpaid {
		a := s.tree.criteria[at].of
		for _, group := range a.needs {
			if slices.Contains(group, int(at)-a.first) {
				for _, i := range group {
					list = append(list, int32(a.first+i))
				}
			}
		}
	}
	return list
}

// written builds what is saved of one advancement, without some criteria, or returns nil when there is nothing.
func (st *state) written(a *advancement, without []int32) *nbt.Compound {
	criteria := nbt.NewCompound()
	for i := range a.criteria {
		if at := int32(a.first + i); st.met[at] != 0 && !slices.Contains(without, at) {
			criteria.Put(a.criteria[i].name, st.met[at])
		}
	}
	for c, when := range st.unknown[a].All() {
		criteria.Put(c, when)
	}
	if a.removed || criteria.Len() == 0 {
		return nil
	}
	return nbt.NewCompound().Put("criteria", criteria).PutBool("done", st.finished(a, without))
}
