package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	claimReach = 48   // blocks
	claimStray = 150  // blocks from something that it has claimed at which a villager gives it up
	claimEvery = 40   // ticks between two looks
	claimPause = 15   // looks that are left out, at most
	claimTries = 8    // places in a row to which no way leads until a villager leaves out some looks
	claimShut  = 64   // of these places that it remembers
	claimLate  = 1200 // ticks in which a villager gets into its bed or to the block where it wants to work, or it gives it up
)

// search is how a villager looks for something to claim.
type search struct {
	rests, pause int32                       // looks that it leaves out
	shut         [claimKinds][]geom.BlockPos // what it cannot get to
}

// claiming lets villagers look for a bed and a bell now and then, and give up what is gone or out of their reach.
func claiming() villagerPart {
	return villagerPart{act: claimsPlaces, renews: func(x, was *Villager) { x.search, x.Mind.shares = was.search, was.Mind.shares }, parts: (*Entities).dropsAll}
}

func claimsPlaces(t *thought, x *Villager) {
	if (t.e.Age+int32(t.e.ID))%claimEvery != 0 {
		return
	}
	late := x.late(t)
	if late {
		x.search.shut[homeClaim] = append(x.search.shut[homeClaim], x.Mind.Home.Pos)
	}
	if x.Mind.Hope.Dim != "" {
		x.Mind.lost[hopeClaim] += claimEvery
	}
	for c := range claimKinds {
		at := *x.spot(c)
		if at.Dim == "" {
			continue
		}
		if t.forsakes(c, at) || c == homeClaim && late || c == hopeClaim && x.Mind.lost[c] > claimLate {
			t.plan(deed{do: losesClaim, n: float32(c)})
		} else if p, ok := t.w.room.places.At(at.Pos); ok && p.Taken == 0 && at.Dim == t.w.room.Dim.Key {
			t.plan(deed{do: claimsAgain, n: float32(c)})
		}
	}
	if x.search.rests > 0 {
		x.search.rests--
		return
	}
	if !t.b.OnGround {
		return
	}
	missed, more := false, false
	for _, c := range [...]claim{homeClaim, bellClaim} {
		if x.spot(c).Dim != "" || t.w.s.claimed[c] == 0 || c == bellClaim && t.m.Baby() {
			continue
		}
		if !t.mayLook() {
			return
		}
		shut := &x.search.shut[c]
		at, ok := t.closestFree(c, *shut)
		switch {
		case ok && t.arrives(at):
			t.plan(deed{do: takesClaim, at: middle(at), n: float32(c)})
			*shut = nil
		case ok && len(*shut) < claimShut:
			*shut = append(*shut, at)
			tries := len(*shut)%claimTries != 0
			missed, more = missed || !tries, more || tries
		default:
			missed, *shut = true, nil
		}
	}
	if more {
		return
	}
	if x.search.pause = min(2*x.search.pause+1, claimPause); !missed {
		x.search.pause = 0
	}
	x.search.rests = x.search.pause
}

// late reports whether a villager has tried for too long to get into its bed. It is asked in every look for something to claim.
func (x *Villager) late(t *thought) bool {
	lost := &x.Mind.lost[homeClaim]
	switch {
	case t.sleeps:
		return false
	case x.slumber.asleep || x.Mind.Home.Dim == "" || x.customer != 0 || x.mood(t.e) != NoAlarm || !t.w.s.resting(t.w.room.Level):
		*lost = 0
		return false
	}
	*lost += claimEvery
	return *lost > claimLate
}

// forsakes reports whether a place that a villager has is gone, or too far away. One in another dimension is only missed when it is needed.
func (t *thought) forsakes(c claim, at Spot) bool {
	if at.Dim != t.w.room.Dim.Key {
		return t.needs(c)
	}
	state, ok := t.w.room.Blocks.Get(at.Pos)
	return between(middle(at.Pos), t.b.Pos) > claimStray*claimStray || ok && !t.w.s.claimable(c, state)
}

// closestFree returns the closest place that can be claimed, without some of them.
func (t *thought) closestFree(c claim, without []geom.BlockPos) (geom.BlockPos, bool) {
	w := t.w
	w.places = w.room.places.Near(w.places[:0], blockAt(t.b.Pos), claimReach, w.s.claimed[c], true)
	for i := range w.places {
		if at := w.places[i].At; !slices.Contains(without, at) {
			return at, true
		}
	}
	return geom.BlockPos{}, false
}

// arrives reports whether a being could walk next to a place.
func (t *thought) arrives(at geom.BlockPos) bool {
	f := t.w.paths
	_, found := f.Find(nil, t.walker(), f.Surface(blockAt(t.b.Pos)), at, 2, claimReach, claimReach*visitsPerBlock)
	return found
}

// claimsAgain takes the ticket for a place that a villager remembers, but nobody has: it was put back, or somebody else who had it gave it up.
func claimsAgain(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, c, r := m.Nature.(*Villager), claim(d.n), s.roomOf(e)
	at := *x.spot(c)
	if p, ok := r.places.At(at.Pos); ok && p.Taken == 0 && at.Dim == r.Dim.Key && r.places.Take(at.Pos, s.claimed[c]) {
		x.Mind.shares[c] = false
	}
}

func takesClaim(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.takes(e, m.Nature.(*Villager), claim(d.n), blockAt(d.at))
}

// losesClaim lets a villager forget a place. Without its workplace one that has never traded has no job any more.
func losesClaim(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, c := m.Nature.(*Villager), claim(d.n)
	if none := s.data.ID(professions, noJob); c == siteClaim && x.Trader.XP == 0 && x.Trader.Level <= 1 && !s.jobless(x) && none != registry.None {
		r, at := s.roomOf(e), x.Mind.Site
		if x.customer != 0 || !s.env.Listener.Hiring(e, &none) || !s.in(r, e) || LivingOf(e).Dead() || villagerOf(e) != x || x.Mind.Site != at {
			return
		}
		if none != x.Job {
			s.SetJob(e, none, 1)
		}
	}
	s.drops(x, c)
}
