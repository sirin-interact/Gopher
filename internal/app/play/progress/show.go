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
	changes map[*advancement]int  // since the last message, by when each may pop up, 0 for never
	count   int                   // of all changes since then
	quiet   int                   // the last one that must not pop up, and neither must those before it
	moved   map[*advancement]bool // roots of tabs whose advancements have other places than the client knows
	tab     key.Key               // that the player opened last
}

// changed is told when a criterion of an advancement was met or taken back. quiet ones do not pop up.
func (st *state) changed(a *advancement, quiet bool) {
	v := &st.view
	if v.changes == nil {
		v.changes = map[*advancement]int{}
	}
	if v.count++; quiet {
		v.quiet, v.changes[a] = v.count, max(v.changes[a], 0)
	} else {
		v.changes[a] = v.count
	}
}

// redraw is told when something new in a tab has moved the rest.
func (st *state) redraw(root *advancement) {
	if st.view.moved == nil {
		st.view.moved = map[*advancement]bool{}
	}
	st.view.moved[root] = true
}

// showAdvancements sends everything at first, and later what has changed.
func (s *Service) showAdvancements(st *state) {
	v := &st.view
	first := v.shown == nil
	if !first && len(v.changes)+len(v.moved) == 0 {
		return
	}
	marked := map[*advancement]bool{}
	for root := range v.moved {
		marked[root] = true
	}
	for a := range v.changes {
		marked[a.root()] = true
	}
	var tabs []*advancement
	for i := 0; i < len(s.tree.all); i = s.tree.all[i].end {
		if root := s.tree.all[i]; first || marked[root] {
			tabs = append(tabs, root)
		}
	}
	// All goes out in one message. What must not pop up needs one of its own before it, which then also brings and removes.
	loud := &out.Advancements{Reset: first, Toasts: true}
	calm := loud
	if !first && len(v.moved)+v.quiet > 0 {
		calm = &out.Advancements{}
	}
	if first {
		v.shown = make([]bool, s.tree.slots)
		clear(v.changes)
		s.byAge(st, tabs)
	}
	for _, root := range tabs {
		tab := s.tree.all[root.index:root.end]
		if v.moved[root] && !first {
			for _, a := range tab { // a client takes them away before it adds others
				if v.shown[a.slot] {
					calm.Removed, v.shown[a.slot] = append(calm.Removed, a.Name), false
				}
			}
		}
		st.tell(tab, calm, loud)
	}
	clear(v.changes)
	clear(v.moved)
	v.count, v.quiet = 0, 0
	if calm != loud && len(calm.Added)+len(calm.Removed)+len(calm.Progress) > 0 {
		st.p.Client.Send(calm)
	}
	if first || len(loud.Added)+len(loud.Removed)+len(loud.Progress) > 0 {
		st.p.Client.Send(loud)
	}
}

// tell adds the changes of a tab to the messages. Whatever is in loud may pop up.
func (st *state) tell(tab []*advancement, calm, loud *out.Advancements) {
	seen := st.visible(tab)
	for i, a := range tab {
		was := st.view.shown[a.slot]
		st.view.shown[a.slot] = seen[i]
		when, changed := st.view.changes[a]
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
		if when > st.view.quiet {
			m = loud
		}
		p := out.AdvancementProgress{Name: a.Name, Criteria: make([]out.Criterion, len(a.criteria))}
		for c := range a.criteria {
			p.Criteria[c] = out.Criterion{Name: a.criteria[c].name, At: st.met[int32(a.first+c)]}
		}
		m.Progress = append(m.Progress, p)
	}
}

// visible tells which advancements of a tab the client gets: finished ones, all above them and what is close below. Clients also
// hear of finished ones that are not drawn, such as those that teach recipes.
func (st *state) visible(tab []*advancement) []bool {
	done, seen := make([]bool, len(tab)), make([]bool, len(tab)) // done counts what is below, too
	for i, a := range slices.Backward(tab) {
		done[i] = done[i] || st.done[a.slot]
		seen[i] = seen[i] || done[i] || a.Display != nil && st.near(a)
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
		if st.done[a.slot] {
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
		if a.Display == nil || !st.done[a.slot] {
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
	if !st.view.shown[a.slot] || a.Name == st.view.tab {
		return
	}
	st.view.tab = a.Name
	p.Client.Send(&out.AdvancementTab{Tab: a.Name})
}
