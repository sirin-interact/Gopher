package progress

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	mostGrants = 2000   // of what was met, for one player in one tick
	mostPaid   = 10_000 // at once, because a listener may grant without end
)

// gains is what a player has earned and not got yet.
type gains struct {
	asked  []int32 // criteria that wait for the answer of the listener, which may grant others meanwhile
	unpaid []int32 // criteria that finished an advancement, until its rewards are paid
	paying bool
	led    bool // a function ran since paying began, so the next one belongs to it
	richer bool // by experience that the client does not know of
	cut    int  // of the first in unpaid, whose functions are dropped with the one that led to them

	saved *nbt.Compound             // as it was loaded or written last, and never changed itself because others read it
	stale map[*advancement]struct{} // what is not in saved as it is now
}

// touch remembers that an advancement has to be saved anew.
func (st *state) touch(a *advancement) {
	if st.gains.stale == nil {
		st.gains.stale = map[*advancement]struct{}{}
	}
	st.gains.stale[a] = struct{}{}
}

// here reports whether a player is still the one it was before a listener was called.
func (s *Service) here(st *state) bool { return s.players[st.p.ID] == st }

// wants reports whether a criterion can still be met.
func (st *state) wants(c *criterion, at int32) bool { return st.met[at] == 0 && !st.done[c.of.slot] }

// count adds by to the open criteria of each trigger for every one of a that is wanted.
func (st *state) count(a *advancement, by int) {
	for i := range a.criteria {
		st.countOne(a, int32(a.first+i), by)
	}
}

func (st *state) countOne(a *advancement, at int32, by int) {
	if c := &a.criteria[int(at)-a.first]; c.trigger != nil && st.wants(c, at) {
		st.open[c.trigger.index] += by
	}
}

// finished reports whether every group has a criterion that is met and not in without.
func (st *state) finished(a *advancement, without []int32) bool {
	for i := range a.needs {
		next := (st.lacks[a.slot] + i) % len(a.needs)
		if !st.hasOne(a, a.needs[next], without) {
			st.lacks[a.slot] = next
			return false
		}
	}
	return true
}

func (st *state) hasOne(a *advancement, group []int, without []int32) bool {
	for _, i := range group {
		if at := a.first + i; st.met[at] != 0 && (len(without) == 0 || !slices.Contains(without, int32(at))) {
			return true
		}
	}
	return false
}

// set changes when some criteria of an advancement were met, 0 for never, and all that depends on it.
func (st *state) set(a *advancement, when int64, criteria ...int32) {
	for _, at := range criteria {
		st.countOne(a, at, -1)
		st.met[at] = when
		st.countOne(a, at, 1)
	}
	if done := st.finished(a, st.gains.asked); done != st.done[a.slot] {
		st.count(a, -1)
		st.done[a.slot] = done
		st.count(a, 1)
	}
	st.touch(a)
}

// settle grants what is pending, as far as the budget of a tick goes.
func (s *Service) settle(st *state) {
	s.pay(st)
	next := 0
	st.settles = true
	for granted := 0; next < len(st.pending) && granted < mostGrants && s.here(st); next++ {
		if at := st.pending[next]; st.drop(at) && st.wants(s.tree.criteria[at], at) {
			s.award(st, at, false)
			granted++
		}
	}
	st.settles = false
	st.pending = slices.Delete(st.pending, 0, next)
}

// award grants a criterion with everything that follows, and reports whether it was new and the listener agreed.
func (s *Service) award(st *state, at int32, quiet bool) bool {
	if st.met[at] != 0 {
		return false
	}
	c, g := s.tree.criteria[at], &st.gains
	a := c.of
	if s.tree.byName[a.Name] != a { // it was forgotten
		return false
	}
	g.asked = append(g.asked, at)
	st.set(a, max(s.env.Now().UnixMilli(), 1), at)
	allowed := s.env.Listener.Granting(st.p, a.Name, c.name)
	if !s.here(st) {
		return false
	}
	g.asked = g.asked[:len(g.asked)-1]
	if !allowed {
		st.set(a, 0, at)
	}
	if st.met[at] == 0 {
		return false
	}
	done := st.done[a.slot]
	st.changed(a, quiet)
	if st.set(a, st.met[at], at); st.done[a.slot] && !done { // it counts now that nobody is asked any more
		g.unpaid = append(g.unpaid, at)
		outer := g.paying
		g.paying = true
		s.learn(st, a.reward.recipes) // at once, or what Forget takes away meanwhile would come back, and before anything is paid
		g.paying = outer
		s.pay(st)
	}
	return true
}

// pay gives a player the rewards of what it has finished. What a listener or a reward finishes meanwhile has to wait.
func (s *Service) pay(st *state) {
	g := &st.gains
	if g.paying || !st.joined || len(st.learned.asking) > 0 { // one may have skipped the recipe that the listener is asked about
		return
	}
	g.paying, g.led = true, false
	for paid := 0; paid < mostPaid && len(g.unpaid) > 0 && s.here(st); paid++ {
		a := s.tree.criteria[g.unpaid[0]].of
		owed := !a.reward.empty()
		if !owed {
			g.unpaid = g.unpaid[1:] // so that it is saved when the listener makes the player leave
		}
		message := s.message(st, a)
		if s.env.Listener.Done(st.p, a.Name, &message); !s.here(st) {
			return
		}
		if owed {
			g.unpaid = g.unpaid[1:]
			s.reward(st, a)
		}
		if len(a.reward.recipes) > 0 && s.here(st) {
			s.sendChanges(st)
		}
		s.follow(st, a)
		if message != nil {
			s.env.Say(*message)
		}
	}
	g.paying = false
}

// empty reports whether nothing is paid. The player knows the recipes already.
func (r *reward) empty() bool { return r.experience == 0 && r.function == "" && len(r.loot) == 0 }

// reward stops when one part of it makes the player leave.
func (s *Service) reward(st *state, a *advancement) {
	r := &a.reward
	if r.experience != 0 {
		s.env.Entities().AddExperience(st.p, r.experience)
		st.gains.richer = true
	}
	for _, x := range s.goods(st, a) {
		if s.here(st) {
			inv := st.screen.Inv
			rev := inv.Rev()
			if s.env.Give(st.p, x); inv.Rev() != rev { // or it fell to the ground
				s.env.Entities().Pocket(st.p.Entity)
			}
		}
	}
}

// follow runs the function of what was just paid. After another one those without a function count, too, or a chain with enough of them would never end.
func (s *Service) follow(st *state, a *advancement) {
	g := &st.gains
	switch {
	case !s.here(st) || s.env.Run == nil:
	case g.cut > 0:
		g.cut--
	case g.led || a.reward.function != "":
		ran, over := s.run(st.p, a, !g.led)
		if !ran {
			s.late.add(errand{st.p, a.Name})
			return
		}
		if g.led = true; over {
			g.cut = len(g.unpaid)
		}
	}
}

// goods rolls the loot of an advancement.
func (s *Service) goods(st *state, a *advancement) (list []item.Stack) {
	if len(a.reward.loot) == 0 {
		return nil
	}
	e := st.p.Entity
	l := s.env.Entities().Level(e)
	x := loot.Context{Rand: s.env.Rand, This: s.being(e, l, e.Body.Pos), At: command.BlockAt(e.Body.Pos), Exact: e.Body.Pos, IsExact: true}
	if l != nil {
		s.locate(&x, l)
	}
	for _, what := range a.reward.loot {
		var err error
		table, written := what.(*loot.Table)
		if !written {
			table, err = s.env.Loot.Table(what.(key.Key))
		}
		if err == nil {
			list, err = s.env.Loot.RollTable(list, table, &x)
		}
		if err != nil {
			s.env.Warn(fmt.Errorf("reward of advancement %s: %w", a.Name, err))
		}
	}
	return list
}

var frames = [...]string{"task", "challenge", "goal"}

const challenge = 1 // the frame

// message is what everybody reads about a finished advancement, or nil.
func (s *Service) message(st *state, a *advancement) *text.Text {
	l := s.env.Entities().Level(st.p.Entity)
	if a.Display == nil || !a.announced || l == nil || s.env.Rule(l, "minecraft:show_advancement_messages") == 0 {
		return nil
	}
	title, _ := s.Title(a.Name)
	m := command.Translate("chat.type.advancement."+frames[a.Display.Frame], s.env.Entities().Titled(st.p.Entity), title)
	return &m
}

// Title is how messages show an advancement.
func (s *Service) Title(advancement key.Key) (title text.Text, ok bool) {
	a := s.tree.byName[advancement]
	if a == nil {
		return title, false
	}
	if a.Display == nil {
		return text.Plain(string(a.Name)), true
	}
	color := "green"
	if a.Display.Frame == challenge {
		color = "dark_purple"
	}
	about := followed(a.Display.Description)
	if _, own := about.Get("color"); !own {
		about.Put("color", color)
	}
	hint := followed(a.Display.Title, "\n", about)
	name := followed(a.Display.Title).Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", hint))
	title = command.Translate("chat.square_brackets", text.Text{Value: name})
	title.Value.(*nbt.Compound).Put("color", color)
	return title, true
}

// followed returns a copy of a text with others behind it that take over its style. The first one of a list is what the others follow.
func followed(t text.Text, more ...any) *nbt.Compound {
	var c *nbt.Compound
	switch v := t.Value.(type) {
	case *nbt.Compound:
		if inner, ok := v.Get(""); ok && v.Len() == 1 { // how lists of several kinds hold strings and lists
			return followed(text.Text{Value: inner}, more...)
		}
		c = v.Copy()
	case *nbt.List:
		if v.Len() == 0 {
			return nbt.NewCompound().Put("text", "")
		}
		return followed(text.Text{Value: v.Items[0]}, slices.Concat(v.Items[1:], more)...)
	default:
		c = nbt.NewCompound().Put("text", v)
	}
	if len(more) == 0 {
		return c
	}
	parts := make([]text.Text, 0, len(more)+1)
	if old, ok := c.List("extra"); ok {
		for _, x := range old.Items {
			parts = append(parts, text.Text{Value: x})
		}
	}
	for _, x := range more {
		parts = append(parts, text.Text{Value: x})
	}
	all, _ := command.Join(parts...).Value.(*nbt.Compound).Get("extra")
	return c.Put("extra", all)
}

// Grant and Revoke change one criterion, or the whole advancement for "". They report whether that did anything.
func (s *Service) Grant(e *entity.Entity, advancement key.Key, criterion string, toast bool) bool {
	st, a := s.of(e), s.tree.byName[advancement]
	if st == nil || a == nil || criterion == "" && st.done[a.slot] {
		return false
	}
	changed := false
	for _, at := range a.named(criterion) {
		if s.here(st) && s.award(st, at, !toast) {
			changed = true
		}
	}
	return changed
}

func (s *Service) Revoke(e *entity.Entity, advancement key.Key, criterion string) bool {
	st, a := s.of(e), s.tree.byName[advancement]
	if st == nil || a == nil {
		return false
	}
	list := a.named(criterion)
	if !st.settles {
		for _, at := range list {
			delete(st.queued, at) // it was met before this
		}
	}
	list = slices.DeleteFunc(list, func(at int32) bool {
		return st.met[at] == 0 || !s.here(st) || !s.env.Listener.Revoking(st.p, a.Name, a.criteria[int(at)-a.first].name)
	})
	if len(list) == 0 || s.tree.byName[advancement] != a || !s.here(st) {
		return false
	}
	was := st.done[a.slot]
	st.set(a, 0, list...)
	st.changed(a, false)
	if was && !st.done[a.slot] {
		s.env.Listener.Undone(st.p, a.Name)
	}
	return true
}

// named returns the numbers of the criteria with a name, or of all of them for "".
func (a *advancement) named(criterion string) (list []int32) {
	for i := range a.criteria {
		if criterion == "" || a.criteria[i].name == criterion {
			list = append(list, int32(a.first+i))
		}
	}
	return list
}

// Has reports whether an advancement is done, or whether one of its criteria is met.
func (s *Service) Has(e *entity.Entity, advancement key.Key, criterion string) bool {
	st, a := s.of(e), s.tree.byName[advancement]
	if st == nil || a == nil {
		return false
	}
	if criterion == "" {
		return st.done[a.slot]
	}
	return slices.ContainsFunc(a.named(criterion), func(at int32) bool { return st.met[at] != 0 })
}

// Advancements returns all names, parents first.
func (s *Service) Advancements() []key.Key { return namesOf(s.tree.all) }

func namesOf(list []*advancement) []key.Key {
	out := make([]key.Key, len(list))
	for i, a := range list {
		out[i] = a.Name
	}
	return out
}

func (s *Service) Criteria(advancement key.Key) (list []string) {
	if a := s.tree.byName[advancement]; a != nil {
		for i := range a.criteria {
			list = append(list, a.criteria[i].name)
		}
	}
	return list
}

// Related returns an advancement with all before it, the nearest one first, all after it, or both.
func (s *Service) Related(name key.Key, before, after bool) []key.Key {
	a := s.tree.byName[name]
	if a == nil {
		return nil
	}
	var list []*advancement
	for p := a.parent; before && p != nil; p = p.parent {
		list = append(list, p)
	}
	list = append(list, a)
	if after {
		list = append(list, s.tree.all[a.index+1:a.end]...)
	}
	return namesOf(list)
}
