package progress

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// view is what the client of a player knows.
type view struct {
	shown   []bool                // by advancement, nil before the first message
	changes map[*advancement]bool // since the last message, true for those that may pop up
	tab     key.Key               // that the player opened last
}

// changed is told when a criterion of an advancement was met or taken back. quiet ones do not pop up.
func (st *state) changed(a *advancement, quiet bool) {
	if st.view.changes == nil {
		st.view.changes = map[*advancement]bool{}
	}
	st.view.changes[a] = st.view.changes[a] || !quiet
}

// showAdvancements sends everything at first, and later what has changed.
func (s *Service) showAdvancements(st *state) {
	v := &st.view
	first := v.shown == nil
	if !first && len(v.changes) == 0 {
		return
	}
	marked := map[*advancement]bool{}
	for a := range v.changes {
		marked[a.root()] = true
	}
	var tabs []*advancement
	for i := 0; i < len(s.tree.all); i = s.tree.all[i].end {
		if root := s.tree.all[i]; first || marked[root] {
			tabs = append(tabs, root)
		}
	}
	calm, loud := &out.Advancements{Reset: first}, &out.Advancements{Toasts: true}
	if first {
		v.shown = make([]bool, len(s.tree.all))
		clear(v.changes)
		s.byAge(st, tabs)
	}
	for _, root := range tabs {
		st.tell(s.tree.all[root.index:root.end], calm, loud)
	}
	clear(v.changes)
	if first || len(calm.Added)+len(calm.Removed)+len(calm.Progress) > 0 {
		st.p.Client.Send(calm)
	}
	if len(loud.Progress) > 0 {
		st.p.Client.Send(loud)
	}
}

// tell adds the changes of a tab to the messages. Only what may pop up is in loud.
func (st *state) tell(tab []*advancement, calm, loud *out.Advancements) {
	seen := st.visible(tab)
	for i, a := range tab {
		was := st.view.shown[a.index]
		st.view.shown[a.index] = seen[i]
		pops, changed := st.view.changes[a]
		switch {
		case was && !seen[i]:
			calm.Removed = append(calm.Removed, a.Name)
			continue
		case !seen[i] || was && !changed:
			continue
		case !was:
			calm.Added = append(calm.Added, &a.Advancement)
		}
		m := calm
		if pops {
			m = loud
		}
		p := out.AdvancementProgress{Name: a.Name, Criteria: make([]out.Criterion, len(a.criteria))}
		for c := range a.criteria {
			p.Criteria[c] = out.Criterion{Name: a.criteria[c].name, At: st.met[int32(a.first+c)]}
		}
		m.Progress = append(m.Progress, p)
	}
}

// visible tells which advancements of a tab the player may see: finished ones, all above them and what is close below.
func (st *state) visible(tab []*advancement) []bool {
	done, seen := make([]bool, len(tab)), make([]bool, len(tab)) // done counts what is below, too
	for i, a := range slices.Backward(tab) {
		done[i] = done[i] || st.done[a.index]
		seen[i] = seen[i] || a.Display != nil && (done[i] || st.near(a))
		if a.parent != nil { // the client needs it for what is below, even when it is not drawn
			up := a.parent.index - tab[0].index
			done[up], seen[up] = done[up] || done[i], seen[up] || seen[i]
		}
	}
	return seen
}

// near reports whether an advancement is at most two steps below a finished one, with nothing hidden or undrawn on the way.
func (st *state) near(a *advancement) bool {
	for range 3 {
		if a == nil {
			return false
		}
		if st.done[a.index] {
			return true
		}
		if a.Display == nil || a.Display.Hidden {
			return false
		}
		a = a.parent
	}
	return false
}

// byAge sorts tabs by when the player found them, because clients show them in the order in which they come.
func (s *Service) byAge(st *state, tabs []*advancement) {
	found := map[*advancement]int64{}
	for _, a := range s.tree.all {
		if a.Display == nil || !st.done[a.index] {
			continue
		}
		at, root := st.doneAt(a), a.root()
		if t, ok := found[root]; !ok || at < t {
			found[root] = at
		}
	}
	slices.SortStableFunc(tabs, func(a, b *advancement) int { return cmp.Compare(found[a], found[b]) })
}

// doneAt is when the last group of a finished advancement got its first criterion.
func (st *state) doneAt(a *advancement) (last int64) {
	for _, group := range a.needs {
		first := int64(math.MaxInt64)
		for _, i := range group {
			if at := st.met[int32(a.first+i)]; at > 0 {
				first = min(first, at)
			}
		}
		last = max(last, first)
	}
	return last
}

func (a *advancement) root() *advancement {
	for a.parent != nil {
		a = a.parent
	}
	return a
}

// Tab answers a player who has opened a tab.
func (s *Service) Tab(p *entities.Player, m in.AdvancementTab) {
	st, a := s.players[p.ID], s.tree.byName[m.Tab]
	if st == nil || st.view.shown == nil || a == nil || a.parent != nil || a.Display == nil {
		return
	}
	if !st.view.shown[a.index] || a.Name == st.view.tab {
		return
	}
	st.view.tab = a.Name
	p.Client.Send(&out.AdvancementTab{Tab: a.Name})
}
