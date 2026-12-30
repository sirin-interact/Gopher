package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	catBedReach  = 10  // blocks to an owner who sleeps
	catBedside   = 2.5 // squared distance at which it lies down
	catBeside    = 2   // blocks around the owner in which others lie
	catSettles   = 16  // ticks until it lies
	catGiftOdds  = 0.7
	catGiftFrom  = 23667 // ticks of the day
	catGiftUntil = 362
	catGiftTries = 10
	catHopSide   = 5 // blocks that it jumps away with its gift
	catHopUp     = 2

	catGifts key.Key = "minecraft:gameplay/cat_morning_gift"
	catShuns key.Key = "minecraft:cat_does_not_teleport_to"
)

// catSleeper returns the owner of a cat when that is asleep close by and the cat may go to it.
func catSleeper(t *thought) (*Player, Bed) {
	o := t.master()
	if o == nil || petOf(t.m).Sits {
		return nil, Bed{}
	}
	p, ok := o.Logic.(*Player)
	if !ok {
		return nil, Bed{}
	}
	bed, asleep := p.Asleep()
	at := middle(bed.Head)
	at.Y++
	if !asleep || !petNear(at, t.b.Pos, catBedReach) {
		return nil, Bed{}
	}
	return p, bed
}

// catCrowded reports whether another cat has lain down beside a sleeping player before.
func catCrowded(t *thought, p *Player) (yes bool) {
	x := t.m.Nature.(*Cat)
	t.w.room.ents.Around(entity.Grow(p.Body.Box(), catBeside, catBeside, catBeside), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != t.e && !m.Dead() {
			y, cat := m.Nature.(*Cat)
			yes = cat && y.posed >= catNestles && (x.pose < catNestles || o.ID < t.e.ID)
		}
		return !yes
	})
	return yes
}

// catGoesToBed takes a cat to its sleeping owner, where the first one lies down.
func catGoesToBed(rank int8) goal {
	with := func(t *thought) bool {
		p, _ := catSleeper(t)
		return p != nil && t.e.Vehicle == 0
	}
	return goal{name: "cat_relax_on_owner", rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return with(t)
	}, stay: with, run: func(t *thought) {
		x, m := t.m.Nature.(*Cat), &t.m.mind
		p, bed := catSleeper(t)
		beside := between(p.Body.Pos, t.b.Pos) < catBedside
		if beside && !catCrowded(t, p) {
			t.halt()
			if x.pose, x.abed = catNestles, x.abed+2; x.abed > catSettles {
				x.pose = catLies
			}
			return
		}
		if x.pose, x.abed = catStands, 0; beside {
			t.halt()
			return
		}
		if m.retry--; m.retry <= 0 && !t.walking() && t.mayLook() {
			m.retry = 5
			t.climbsOnto(bed.Foot)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Cat)
		x.pose, x.abed = catStands, 0
		t.halt()
	}}
}

// waits remembers how long the owner sleeps with its cat beside it, and lets the cat bring something when it is over.
func (x *Cat) waits(t *thought) {
	if !x.owned() {
		return
	}
	if p, _ := catSleeper(t); p != nil && (x.abed > 0 || t.e.Vehicle != 0) {
		x.slept = max(p.Slept(), 1)
	} else if x.slept > 0 {
		if o := t.master(); x.slept >= DeeplyAfter && o != nil && !isAsleep(o) {
			t.plan(deed{do: catGives})
		}
		x.slept = 0
	}
}

func isAsleep(e *entity.Entity) bool {
	p, ok := e.Logic.(*Player)
	return ok && p.sleeps
}

// catGives makes a cat bring its owner something at dawn. It jumps to a place around it first unless it sits in a boat.
func catGives(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, day := s.roomOf(e), int64(0)
	if s.env.Sky != nil {
		day = s.env.Sky.DayTime(r.Level) % 24000
	}
	if day >= catGiftUntil && day < catGiftFrom || s.rand.Float64() >= catGiftOdds {
		return
	}
	for range catGiftTries {
		if e.Vehicle != 0 {
			break
		}
		at := plus(e.Body.Pos, geom.Vec3{X: float64(s.rand.Int32N(2*catHopSide+1) - catHopSide), Y: float64(s.rand.Int32N(2*catHopUp+1) - catHopUp), Z: float64(s.rand.Int32N(2*catHopSide+1) - catHopSide)})
		if spot, ok := s.landing(r, r.space, e.Body.Size, at); ok && petNear(spot, e.Body.Pos, 2*catHopSide) && !s.shunned(r, e.Body.Size, spot, catShuns) {
			s.Teleport(e, Place{Level: r.Level, Pos: spot, Rot: e.Body.Rot}, byItself)
			break
		}
	}
	if !s.still(r, e, m) {
		return
	}
	for _, st := range s.roll(e, catGifts, Occasion{}) {
		s.shed(e, r.Level, e.Body.Pos, geom.Vec3{}, st)
	}
}
