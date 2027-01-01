package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	jobEvery  = 40   // ticks until a villager asks again for a job, or to lose one, when others have refused
	jobReach  = 2.0  // blocks to the centre of a block at which a villager is hired
	jobYields = 16.0 // blocks around one without a job in which those of the trade come first
	jobPace   = 0.5
	lookNow   = -1 // the age at which one looks for a block that somebody else has left to it
)

// seeks is how a villager gets its job.
type seeks struct {
	asks int32        // its age when it may ask again
	odd  places.Kinds // blocks for other jobs at which it may work, because others have given it its job there. Any right after it was loaded
}

// hiring gives villagers a job at the block that they have claimed for that, as soon as they are there.
func hiring() villagerPart {
	return villagerPart{goals: []goal{villagerApplies(4)}, act: reports, renews: func(x, was *Villager) { x.seeks = was.seeks },
		load: func(_ *Entities, x *Villager, _ *nbt.Compound) { x.seeks.odd = ^places.Kinds(0) }}
}

// settles forgets the blocks for other jobs besides the one that a villager has.
func (x *Villager) settles(t *thought) {
	if p, ok := t.w.room.places.At(x.Mind.Site.Pos); !ok || x.Mind.Site.Dim != t.w.room.Dim.Key {
		return
	} else if x.seeks.odd &= 1 << p.Kind; t.w.s.employs(p.Kind, x) {
		x.seeks.odd = 0
	}
}

// seeksWork reports whether a villager looks for a block to work at.
func (t *thought) seeksWork(x *Villager) bool {
	switch job := t.w.s.data.Reg[professions].Key(x.Job); {
	case t.m.Baby(), job == nitwit, x.Mind.Site.Dim != "", x.raided(t.e), t.e.Age < x.seeks.asks:
		return false
	case job == noJob:
		return x.Trader.XP == 0
	}
	return true
}

// employs reports whether a villager can work at a kind of places.
func (s *Entities) employs(kind registry.ID, x *Villager) bool {
	job := s.jobAt(kind)
	return job != registry.None && (job == x.Job || s.data.Reg[professions].Key(x.Job) == noJob)
}

// standsBack lets a villager without a job leave a block to somebody close by who has lost the one for that job. That one looks for a way next, and
// has to wait again if it does not.
func (s *Entities) standsBack(e *entity.Entity, x *Villager, at geom.BlockPos) (found bool) {
	r := s.roomOf(e)
	p, ok := r.places.At(at)
	if !ok || !s.jobless(x) {
		return false
	}
	job := s.jobAt(p.Kind)
	r.ents.InBox(entity.Grow(e.Body.Box(), jobYields, jobYields, jobYields), func(o *entity.Entity) bool {
		y := villagerOf(o)
		if y == nil || y.Job != job || o.Logic.(*Mob).Baby() || LivingOf(o).Dead() || y.slumber.asleep || y.raided(o) || o.Age < y.seeks.asks ||
			y.Mind.Site.Dim != "" || y.Mind.Hope.Dim != "" || y.search.next[hopeClaim] == lookNow || slices.Contains(y.search.shut[hopeClaim], at) ||
			between(o.Body.Pos, e.Body.Pos) > jobYields*jobYields {
			return true
		}
		y.search.next[hopeClaim], found = lookNow, true
		return false
	})
	return found
}

// yieldsHope is for those who are on their way to a block already.
func yieldsHope(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(*Villager); x.Mind.Hope.Dim == s.roomOf(e).Dim.Key && s.standsBack(e, x, x.Mind.Hope.Pos) {
		s.drops(x, hopeClaim)
	}
}

// workplace returns the block at which a villager wants to begin to work.
func (t *thought) workplace(x *Villager) (geom.BlockPos, bool) {
	for _, at := range [...]Spot{x.Mind.Hope, x.Mind.Site} {
		if at.Dim == t.w.room.Dim.Key && (at == x.Mind.Hope || t.w.s.jobless(x) && x.Trader.XP == 0) {
			return at.Pos, true
		}
	}
	return geom.BlockPos{}, false
}

// within reports whether the feet of a being are close to the centre of a block.
func (t *thought) within(at geom.BlockPos, reach float64) bool {
	centre := middle(at)
	centre.Y += 0.5
	return between(centre, t.b.Pos) <= reach*reach
}

// villagerApplies lets a villager walk to the block at which it wants to begin to work. At night it waits.
func villagerApplies(rank int8) goal {
	seeks := func(t *thought) bool {
		at, ok := t.workplace(t.villager())
		return ok && !t.within(at, jobReach) && t.scheduledDuty() != Rest
	}
	return farmRarely(claimEvery, goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		return seeks(t) && t.villager().Mind.Hope.Dim != "" && t.mayLook() && t.heads(t.villager(), hopeClaim, jobPace)
	}, stay: func(t *thought) bool { return t.walking() && seeks(t) }, end: halts})
}

// reports asks for the job as soon as a villager is at its block. One that has just appeared gets it at night, too, before it looks at the time.
func reports(t *thought, x *Villager) {
	if x.Mind.Hope.Dim == "" && x.Mind.Site.Dim == "" || t.m.Baby() || t.e.Age < x.seeks.asks || x.customer != 0 {
		return
	}
	if at, ok := t.workplace(x); ok && t.within(at, jobReach) && x.day.now != Rest {
		t.plan(deed{do: takesJob, at: middle(at)})
	}
}

func takesJob(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, at, r := m.Nature.(*Villager), blockAt(d.at), s.roomOf(e)
	state, _ := r.Blocks.Get(at)
	kind := s.book.Kind(state)
	x.seeks.asks = e.Age + jobEvery
	if !s.employs(kind, x) || x.raided(e) || !s.takes(e, x, siteClaim, at) {
		return
	}
	if job := s.jobAt(kind); job != x.Job {
		if !s.env.Listener.Hiring(e, &job) {
			s.drops(x, siteClaim)
			return
		}
		if !s.in(r, e) || LivingOf(e).Dead() || villagerOf(e) != x || x.Mind.Site != (Spot{r.Dim.Key, at}) { // but others may have rewritten it
			return
		}
		s.SetJob(e, job, 1)
		if x.seeks.odd = 0; !s.employs(kind, x) {
			x.seeks.odd = 1 << kind
		}
		s.stock(e, x, 1)
	}
	if alive(e) {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
	}
}
