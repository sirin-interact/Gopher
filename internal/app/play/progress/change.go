package progress

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// mostRemoved is how many removed advancements stay. Plugins go on using them, because the real server only deletes their
// files. But some make a new one for every message, so the half that was removed first is forgotten.
const mostRemoved = 512

var (
	ErrTaken = errors.New("there is an advancement with this name already")
	errAlone = errors.New("the advancement above it is missing")
)

// Add reads further advancements in the form of a datapack. Either all of them are there afterwards or none.
func (s *Service) Add(files map[key.Key][]byte) error {
	r, list := reader{items: s.env.Items, loot: s.env.Loot}, make([]*advancement, 0, len(files))
	fresh := map[key.Key]*advancement{}
	for name, doc := range files {
		if !proper(string(name)) {
			return fmt.Errorf("%.80q is no name for an advancement", name)
		}
		if old := s.tree.byName[name]; old != nil && (!old.removed || len(old.children) > 0) {
			return fmt.Errorf("%s: %w", name, ErrTaken)
		}
		a, err := r.read(name, doc)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		a.added, a.doc = true, doc
		fresh[name] = a
		list = append(list, a)
	}
	// Parents come first, and the rest by name.
	slices.SortFunc(list, func(a, b *advancement) int { return strings.Compare(string(a.Name), string(b.Name)) })
	var ready []*advancement
	for len(list) > 0 {
		left := slices.DeleteFunc(slices.Clone(list), func(a *advancement) bool {
			waits := a.Parent != "" && (s.tree.byName[a.Parent] == nil || fresh[a.Parent] != nil) && !slices.Contains(ready, fresh[a.Parent])
			if !waits {
				ready = append(ready, a)
			}
			return !waits
		})
		if len(left) == len(list) {
			return fmt.Errorf("%s: %w: %s", left[0].Name, errAlone, left[0].Parent)
		}
		list = left
	}
	for _, a := range ready {
		if old := s.tree.byName[a.Name]; old != nil {
			s.forget(old)
		}
		s.enter(a)
	}
	return nil
}

// enter puts one advancement into the tree and into what is known of every player.
func (s *Service) enter(a *advancement) {
	t := s.tree
	t.byName[a.Name] = a
	if a.parent = t.byName[a.Parent]; a.parent != nil {
		at, _ := slices.BinarySearchFunc(a.parent.children, a, func(x, a *advancement) int { return strings.Compare(string(x.Name), string(a.Name)) })
		a.parent.children = slices.Insert(a.parent.children, at, a)
	}
	t.number(a)
	t.arrange(a)
	root := a.root()
	place(root)
	for _, st := range s.players {
		st.fit(t)
		st.count(a, 1)
		if !st.replaces(a) {
			if v, ok := st.gains.saved.Get(string(a.Name)); ok {
				st.recall(a, v)
			}
		}
		if root != a && st.view.shown != nil {
			st.redraw(root)
		}
	}
}

// replaces forgets what is still to be saved of advancements that had this name before.
func (st *state) replaces(a *advancement) (before bool) {
	for x := range st.gains.stale {
		if x.Name == a.Name {
			delete(st.gains.stale, x)
			before = true
		}
	}
	if before {
		st.touch(a)
	}
	return before
}

// arrange lists everything again, with a new root behind all others.
func (t *tree) arrange(fresh *advancement) {
	roots := []*advancement{}
	for i := 0; i < len(t.all); i = t.all[i].end {
		roots = append(roots, t.all[i])
	}
	if fresh != nil && fresh.parent == nil {
		roots = append(roots, fresh)
	}
	list := make([]*advancement, 0, len(t.all)+1)
	var add func(*advancement)
	add = func(a *advancement) {
		if t.byName[a.Name] != a {
			return
		}
		a.index = len(list)
		list = append(list, a)
		for _, x := range a.children {
			add(x)
		}
		a.end = len(list)
	}
	for _, a := range roots {
		add(a)
	}
	t.all = list
}

// fit makes room for what was added since.
func (st *state) fit(t *tree) {
	st.met = longer(st.met, len(t.criteria))
	st.done, st.lacks, st.open = longer(st.done, t.slots), longer(st.lacks, t.slots), longer(st.open, len(t.open))
	if st.view.shown != nil {
		st.view.shown = longer(st.view.shown, t.slots)
	}
}

func longer[T any](list []T, n int) []T { return append(list, make([]T, max(n-len(list), 0))...) }

// Remove has an advancement that Add has brought not be saved any more. It stays as it is for those who use it, at least for a while.
func (s *Service) Remove(name key.Key) bool {
	a := s.tree.byName[name]
	if a == nil || !a.added || a.removed {
		return false
	}
	a.removed = true
	s.tree.removed = append(s.tree.removed, a)
	for _, st := range s.players {
		st.touch(a)
	}
	return true
}

// tidy forgets what was removed long ago, and gives its numbers free. Nobody may be in the middle of anything.
func (s *Service) tidy() {
	if len(s.tree.removed) <= s.keeps && len(s.tree.gone) == 0 {
		return
	}
	for _, st := range s.players {
		if len(st.gains.unpaid)+len(st.gains.asked) > 0 {
			return
		}
	}
	t := s.tree
	if len(t.removed) > s.keeps {
		s.forget(slices.DeleteFunc(slices.Clone(t.removed[:len(t.removed)-s.keeps/2]), func(a *advancement) bool { return len(a.children) > 0 })...)
	}
	t.free, t.gone = append(t.free, t.gone...), nil
}

// forget takes advancements without children out of everything.
func (s *Service) forget(list ...*advancement) {
	t := s.tree
	for _, a := range list {
		s.forgetOne(a)
	}
	t.removed = slices.DeleteFunc(t.removed, func(a *advancement) bool { return t.byName[a.Name] != a })
	t.arrange(nil)
	t.gone = append(t.gone, list...)
}

func (s *Service) forgetOne(a *advancement) {
	t := s.tree
	for _, st := range s.players {
		if st.view.shown != nil && st.view.shown[a.slot] {
			st.view.shown[a.slot] = false
			st.p.Client.Send(&out.Advancements{Removed: []key.Key{a.Name}})
		}
		if delete(st.view.changes, a); a.parent != nil {
			st.redraw(a.root())
		}
		st.count(a, -1)
		for i := range a.criteria {
			st.met[a.first+i] = 0
			delete(st.queued, int32(a.first+i))
		}
		st.done[a.slot], st.lacks[a.slot] = false, 0
		st.touch(a)
		delete(st.unknown, a)
	}
	for i := range a.criteria {
		t.unindex(&a.criteria[i], int32(a.first+i))
	}
	delete(t.byName, a.Name)
	if a.parent != nil {
		a.parent.children = slices.DeleteFunc(a.parent.children, func(x *advancement) bool { return x == a })
		place(a.root())
	}
}

func (t *tree) unindex(c *criterion, at int32) {
	g := c.trigger
	if g == nil {
		return
	}
	is := func(x int32) bool { return x == at }
	switch {
	case c.test.items != nil:
		for _, id := range c.test.items {
			g.byItem[id] = slices.DeleteFunc(g.byItem[id], is)
		}
	case c.test.names != nil:
		for _, name := range c.test.names {
			g.byName[name] = slices.DeleteFunc(g.byName[name], is)
		}
	case c.test.blocks != nil:
		for _, id := range c.test.blocks {
			if list := slices.DeleteFunc(g.byBlock[id], is); len(list) == 0 {
				delete(g.byBlock, id)
			} else {
				g.byBlock[id] = list
			}
		}
	default:
		g.any = slices.DeleteFunc(g.any, is)
	}
	t.open[g.index]--
}

func (s *Service) Exists(advancement key.Key) bool { return s.tree.byName[advancement] != nil }

// About is what plugins may know of an advancement.
type About struct {
	*out.Advancement
	Children  []key.Key
	Criteria  []string
	Announced bool
}

func (s *Service) About(name key.Key) (about About, ok bool) {
	a := s.tree.byName[name]
	if a == nil {
		return about, false
	}
	return About{&a.Advancement, namesOf(a.children), s.Criteria(name), a.announced}, true
}

// Met returns when the criteria of an advancement were met, in milliseconds since 1970 and 0 for never, in the order of Criteria.
func (s *Service) Met(e *entity.Entity, advancement key.Key) (at []int64, done, ok bool) {
	st, a := s.of(e), s.tree.byName[advancement]
	if st == nil || a == nil {
		return nil, false, false
	}
	return slices.Clone(st.met[a.first : a.first+len(a.criteria)]), st.done[a.slot], true
}
