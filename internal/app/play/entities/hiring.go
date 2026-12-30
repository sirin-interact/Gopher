package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	jobEvery = 40
	jobSide  = 4
)

// seeks is how a villager looks for a block to work at.
type seeks struct{}

// hiring gives villagers a job at a block that is close by.
func hiring() villagerPart {
	return villagerPart{act: func(t *thought, x *Villager) {
		if (t.e.Age+int32(t.e.ID))%jobEvery != 0 || !t.seeksWork(x) {
			return
		}
		if at, ok := t.workplace(x); ok {
			t.plan(deed{do: takesJob, at: middle(at)})
		}
	}}
}

// seeksWork reports whether a villager looks for a block to work at.
func (t *thought) seeksWork(x *Villager) bool {
	switch job := t.w.s.data.Reg[professions].Key(x.Job); {
	case t.m.Baby(), job == nitwit:
		return false
	case job == noJob:
		return x.Trader.XP == 0
	}
	return x.Mind.Site.Dim == ""
}

// employs reports whether a villager can work at a kind of places.
func (s *Entities) employs(kind registry.ID, x *Villager) bool {
	job := s.jobAt(kind)
	return job != registry.None && (job == x.Job || s.data.Reg[professions].Key(x.Job) == noJob)
}

// workplace finds a block around that makes a job and is free, or that the villager has a ticket for.
func (t *thought) workplace(x *Villager) (geom.BlockPos, bool) {
	w, here := t.w, blockAt(t.b.Pos)
	w.places = w.room.places.Near(w.places[:0], here, 2*jobSide, w.s.claimed[siteClaim], false)
	for i := range w.places {
		p := &w.places[i]
		at := Spot{w.room.Dim.Key, p.At}
		if p.Taken >= w.s.book.Seats(p.Kind) && at != x.Mind.Site && at != x.Mind.Hope {
			continue
		}
		if max(p.At.X-here.X, here.X-p.At.X, p.At.Z-here.Z, here.Z-p.At.Z) <= jobSide && max(p.At.Y-here.Y, here.Y-p.At.Y) <= 1 && w.s.employs(p.Kind, x) {
			return p.At, true
		}
	}
	return here, false
}

func takesJob(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, at, r := m.Nature.(*Villager), blockAt(d.at), s.roomOf(e)
	state, _ := r.Blocks.Get(at)
	kind := s.book.Kind(state)
	if !s.employs(kind, x) || s.resting(r.Level) || x.raided(e) || !s.takes(e, x, siteClaim, at) {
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
	}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
}
