package progress

import (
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
	st.unknown = nbt.NewCompound()
	for name, v := range list.All() {
		a := s.tree.byName[key.Key(name)]
		if a == nil {
			st.unknown.Put(name, v)
			continue
		}
		entry, _ := v.(*nbt.Compound)
		criteria, _ := entry.Compound("criteria")
		rest := nbt.NewCompound()
		for c, when := range criteria.All() {
			i, ok := a.find(c)
			if !ok {
				rest.Put(c, when)
				continue
			}
			ms, _ := nbt.AsInt64(when)
			st.met[int32(a.first+i)] = max(ms, 1)
		}
		if rest.Len() > 0 {
			st.unknown.Put(name, nbt.NewCompound().Put("criteria", rest).PutBool("done", false))
		}
	}
	for _, a := range s.tree.all {
		st.done[a.index] = st.finished(a, nil)
		st.count(a, 1)
	}
}

// saveAdvancements hands out compounds that are never changed again, because another goroutine writes them.
func (s *Service) saveAdvancements(st *state, c *nbt.Compound) {
	if !s.env.Unsaved {
		c.Put(savedAdvancements, s.progressOf(st))
	}
}

func (s *Service) progressOf(st *state) *nbt.Compound {
	saved := st.gains.saved
	if saved == nil {
		without := s.unsettled(st)
		if saved = s.written(st, without); len(without) == 0 {
			st.gains.saved = saved
		}
	}
	return saved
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

// written builds what is saved, without some criteria.
func (s *Service) written(st *state, without []int32) *nbt.Compound {
	list := nbt.NewCompound()
	for _, at := range slices.Sorted(maps.Keys(st.met)) {
		if slices.Contains(without, at) {
			continue
		}
		c := s.tree.criteria[at]
		entry, ok := list.Compound(string(c.of.Name))
		if !ok {
			entry = nbt.NewCompound().Put("criteria", nbt.NewCompound()).PutBool("done", st.finished(c.of, without))
			list.Put(string(c.of.Name), entry)
		}
		criteria, _ := entry.Compound("criteria")
		criteria.Put(c.name, st.met[at])
	}
	for name, v := range st.unknown.All() {
		entry, ok := list.Compound(name)
		if !ok {
			list.Put(name, v)
			continue
		}
		criteria, _ := entry.Compound("criteria")
		rest, _ := v.(*nbt.Compound).Compound("criteria")
		for c, when := range rest.All() {
			criteria.Put(c, when)
		}
	}
	return list
}
