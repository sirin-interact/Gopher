package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	claimReach = 48   // blocks
	claimSeen  = 16   // blocks from which a villager sees that something it has claimed is gone
	claimStray = 100  // blocks from its work up to which it minds that it finds no way there
	bellStray  = 150  // blocks from its bell at which it gives that up
	claimEvery = 20   // ticks between two looks
	claimPause = 100  // ticks between them after looks in vain, at most
	claimTries = 5    // places to which a villager looks for a way at once
	claimShut  = 64   // places without a way that it remembers
	claimLate  = 1200 // ticks in which a villager gets to its bed or its block at the time for it, or it gives that up
)

// claimNear is how many blocks from a place the way there may end.
var claimNear = [claimKinds]int32{homeClaim: 1, bellClaim: 6, siteClaim: 1, hopeClaim: 1}

// claimHours are the duties for which a villager goes there. The way to its first work may begin at any time but Rest.
var claimHours = [claimKinds]Duty{homeClaim: Rest, bellClaim: Meet, siteClaim: Work}

// search is how a villager looks for something to claim.
type search struct {
	next, pause [claimKinds]int32           // its age at the next look, for siteClaim at the next try to get there, and the ticks after the one before that
	shut        [claimKinds][]geom.BlockPos // what it cannot get to
	astray      [claimKinds]bool            // there was no way to what it has
}

// claiming lets villagers look for a bed, a bell and work, and give up what is gone or out of their reach.
func claiming() villagerPart {
	return villagerPart{act: claimsPlaces, renews: func(x, was *Villager) { x.search, x.Mind.shares = was.search, was.Mind.shares }, parts: (*Entities).dropsAll}
}

func claimsPlaces(t *thought, x *Villager) {
	if (t.e.Age+int32(t.e.ID))%claimEvery == 0 {
		t.missesPlaces(x)
	}
	if x.slumber.asleep || !t.b.OnGround && t.e.Vehicle == 0 {
		return
	}
	for _, c := range [...]claim{homeClaim, bellClaim, hopeClaim} {
		if t.e.Age >= x.search.next[c] && x.spot(c).Dim == "" && t.w.s.claimed[c] != 0 && t.wants(x, c) {
			t.seeks(x, c)
		}
	}
}

// wants reports whether a villager is one of those who look for something.
func (t *thought) wants(x *Villager, c claim) bool {
	switch c {
	case bellClaim:
		return !t.m.Baby()
	case hopeClaim:
		return t.seeksWork(x)
	}
	return true
}

// missesPlaces lets a villager give up what it does not get to, or what is no longer there.
func (t *thought) missesPlaces(x *Villager) {
	x.late(t)
	if x.Mind.Hope.Dim != "" && t.scheduledDuty() != Rest {
		x.Mind.lost[hopeClaim] += claimEvery
		t.plan(deed{do: yieldsHope})
	}
	for _, c := range [...]claim{bellClaim, siteClaim} {
		if !x.search.astray[c] {
			x.Mind.lost[c] = 0
		} else if x.day.now == claimHours[c] {
			x.Mind.lost[c] += claimEvery
		}
	}
	x.settles(t)
	for c := range claimKinds {
		at, late, unlearns := *x.spot(c), x.Mind.lost[c] > claimLate, c == siteClaim && t.w.s.unlearns(x)
		switch {
		case unlearns && t.e.Age < x.seeks.asks: // others have refused
		case at.Dim == "":
			if unlearns {
				t.plan(deed{do: losesClaim, n: float32(c)})
			}
		case late || t.forsakes(x, c, at) || c == homeClaim && t.outOfBed(x):
			t.plan(deed{do: losesClaim, n: float32(c)})
			if late { // others go first
				if c == siteClaim {
					c = hopeClaim
				}
				x.search.next[c] = t.e.Age + claimPause
				x.search.shuts(c, at.Pos)
			}
		case t.w.s.vacant(t.w.room, x, c):
			t.plan(deed{do: claimsAgain, n: float32(c)})
		}
	}
}

// shuts remembers a place without a way.
func (q *search) shuts(c claim, at geom.BlockPos) {
	if len(q.shut[c]) < claimShut && !slices.Contains(q.shut[c], at) {
		q.shut[c] = append(q.shut[c], at)
	}
}

// unlearns reports whether a villager has a job that it only keeps as long as it has a block for it.
func (s *Entities) unlearns(x *Villager) bool {
	return x.Trader.XP == 0 && x.Trader.Level <= 1 && !s.jobless(x)
}

// late counts for how long a villager has tried to get into its bed.
func (x *Villager) late(t *thought) {
	lost := &x.Mind.lost[homeClaim]
	switch {
	case t.sleeps:
	case x.slumber.asleep || x.Mind.Home.Dim == "" || x.customer != 0 || x.mood(t.e) != NoAlarm || !t.needs(homeClaim):
		*lost = 0
	default:
		*lost += claimEvery
	}
}

// outOfBed reports whether somebody else lies in the bed of a villager who has just come to sleep.
func (t *thought) outOfBed(x *Villager) bool {
	if x.slumber.asleep || !t.needs(homeClaim) || x.Mind.Home.Dim != t.w.room.Dim.Key || between(middle(x.Mind.Home.Pos), t.b.Pos) > bedReach*bedReach {
		return false
	}
	_, taken, _ := t.w.s.pillow(t.w.room, x.Mind.Home.Pos)
	return taken
}

// forsakes reports whether a place that a villager has is gone, or its bell too far away. It sees that from close by, and beds and bells only
// when it needs them. In another dimension it misses everything only when it needs it.
func (t *thought) forsakes(x *Villager, c claim, at Spot) bool {
	if at.Dim != t.w.room.Dim.Key {
		return c == hopeClaim || t.needs(c)
	}
	far := between(middle(at.Pos), t.b.Pos)
	if c == bellClaim && far > bellStray*bellStray {
		return true
	}
	state, ok := t.w.room.Blocks.Get(at.Pos)
	return ok && (c >= siteClaim || t.needs(c)) && far <= claimSeen*claimSeen && !t.w.s.befits(x, c, t.w.s.book.Kind(state))
}

// befits reports whether a villager can go on having a kind of places. A block is only for its own job, or for one that others have given it there.
func (s *Entities) befits(x *Villager, c claim, kind registry.ID) bool {
	return s.claimed[c].Has(kind) && (c < siteClaim || s.employs(kind, x) || c == siteClaim && x.seeks.odd.Has(kind))
}

// vacant reports whether nobody has the ticket for a place that a villager remembers.
func (s *Entities) vacant(r *room, x *Villager, c claim) bool {
	at := x.spot(c)
	p, ok := r.places.At(at.Pos)
	return ok && p.Taken == 0 && at.Dim == r.Dim.Key && s.befits(x, c, p.Kind)
}

// seeks lets a villager claim the closest place that it gets to. What it does not get to has to wait until it has tried all others.
func (t *thought) seeks(x *Villager, c claim) {
	w, q := t.w, &x.search
	list := w.room.places.Near(w.places[:0], blockAt(t.b.Pos), claimReach, w.s.claimed[c], true)
	w.places = list
	open := func(p places.Place) bool { return !slices.Contains(q.shut[c], p.At) && t.suits(x, c, &p) }
	i := slices.IndexFunc(list, open)
	if i < 0 && len(q.shut[c]) > 0 {
		q.shut[c] = q.shut[c][:0]
		i = slices.IndexFunc(list, open)
	}
	if i < 0 {
		if q.next[c] = t.e.Age + claimEvery; c == hopeClaim { // chance decides who of several gets new work
			q.next[c] += t.m.mind.dice.below(claimEvery)
		}
		return
	}
	for tries := 0; i < len(list) && tries < claimTries; i++ {
		if !open(list[i]) {
			continue
		}
		if !t.mayLook() {
			return // and goes on with the next one as soon as it may
		}
		if tries++; t.arrives(list[i].At, claimNear[c]) {
			t.plan(deed{do: takesClaim, at: middle(list[i].At), n: float32(c)})
			q.shut[c], q.pause[c], q.next[c] = nil, 0, t.e.Age+claimEvery
			return
		}
		q.shuts(c, list[i].At)
	}
	q.pause[c] = min(max(2*q.pause[c], claimEvery), claimPause)
	q.next[c] = t.e.Age + min(q.pause[c]+t.m.mind.dice.below(claimEvery), claimPause)
}

// suits reports whether a free place is one for a villager.
func (t *thought) suits(x *Villager, c claim, p *places.Place) bool {
	switch c {
	case hopeClaim:
		return t.w.s.employs(p.Kind, x)
	case homeClaim:
		_, taken, _ := t.w.s.pillow(t.w.room, p.At)
		return !taken
	}
	return true
}

// arrives reports whether a being could walk to within a few blocks of a place.
func (t *thought) arrives(at geom.BlockPos, near int32) bool {
	_, found := t.wayTo(nil, at, near)
	return found
}

// wayTo appends the way to within a few blocks of a place, or towards it when there is none.
func (t *thought) wayTo(dst []geom.BlockPos, at geom.BlockPos, near int32) ([]geom.BlockPos, bool) {
	f := t.w.paths
	before := f.Looked
	dst, found := f.Find(dst, t.walker(), f.Surface(blockAt(t.b.Pos)), at, near, claimReach, claimReach*visitsPerBlock)
	t.w.toll = int32(f.Looked - before) // others who have to wait count with that
	return dst, found
}

// heads lets a villager walk to a place that it has claimed. As long as there is no way it counts the time that it loses.
func (t *thought) heads(x *Villager, c claim, pace float64) bool {
	at := x.spot(c).Pos
	way, found := t.wayTo(nil, at, claimNear[c])
	x.search.astray[c] = !found && between(middle(at), t.b.Pos) <= claimStray*claimStray
	return len(way) > 0 && t.strolls(middle(way[len(way)-1]), pace)
}

// claimsAgain takes the ticket for a place that a villager remembers, but nobody has: it was put back, or somebody else who had it gave it up.
func claimsAgain(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, c, r := m.Nature.(*Villager), claim(d.n), s.roomOf(e)
	if s.vacant(r, x, c) && r.places.Take(x.spot(c).Pos, s.claimed[c]) {
		x.Mind.shares[c] = false
	}
}

func takesClaim(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, c, at := m.Nature.(*Villager), claim(d.n), blockAt(d.at)
	if c == hopeClaim && s.standsBack(e, x, at) {
		return
	}
	if s.takes(e, x, c, at) && c != hopeClaim {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
	}
}

// losesClaim lets a villager forget a place. Without its workplace one that has never traded has no job any more.
func losesClaim(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, c := m.Nature.(*Villager), claim(d.n)
	if none := s.data.ID(professions, noJob); c == siteClaim && s.unlearns(x) && none != registry.None {
		r, at := s.roomOf(e), x.Mind.Site
		x.seeks.asks = e.Age + jobEvery
		if x.customer != 0 || !s.env.Listener.Hiring(e, &none) || !s.in(r, e) || LivingOf(e).Dead() || villagerOf(e) != x || x.Mind.Site != at {
			return
		}
		if none != x.Job {
			s.SetJob(e, none, 1)
		}
		if s.jobless(x) {
			x.seeks.asks = e.Age // it may look for another one at once
		}
	}
	if c == hopeClaim && x.Mind.lost[c] > claimLate {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.angry})
	}
	s.drops(x, c)
}
