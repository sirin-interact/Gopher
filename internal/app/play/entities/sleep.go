package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	bedSide     = 3.0
	bedUp       = 2.0
	lurksSide   = 8.0
	lurksUp     = 5.0
	pillow      = 0.6875 // height of a sleeper above its bed
	squeezed    = 1.1    // the same of somebody who finds no room to get up
	DeeplyAfter = 100    // ticks until a sleeper counts for the end of the night
	brightens   = 10     // ticks after it
)

// Bed is where somebody sleeps. Way leads from the foot to the head.
type Bed struct {
	Head, Foot geom.BlockPos
	Way        geom.Face
	Light      bool // nobody may sleep in it now
}

// Asleep returns the bed of a player who sleeps.
func (p *Player) Asleep() (Bed, bool) { return p.bed, p.sleeps }

// Slept returns for how many ticks a player has been asleep.
func (p *Player) Slept() int32 { return max(p.slept, 0) }

// sleepTimer is what the data of a player say about its sleep. It runs on for a moment in which the client gets bright again.
func (p *Player) sleepTimer() int32 {
	if n := p.Age - p.rose; !p.sleeps && p.rose != 0 && n >= 0 && n < brightens { // its age begins anew when it dies
		return DeeplyAfter + n
	}
	return p.Slept()
}

// GoToBed lets a player lie down. how is what speaks against it, seen from the world and the bed. It returns what has come of it.
func (s *Entities) GoToBed(p *Player, bed Bed, how BedResult) BedResult {
	if !alive(p.Entity) || p.Dead() || p.sleeps {
		return NoReason
	}
	switch {
	case !p.Reaches(bed):
		how = TooFar
	case how == Sleeps && p.Mode != Creative && s.lurking(s.roomOf(p.Entity), p, bed.Head):
		how = NotSafe
	}
	return s.tucksIn(p, bed, how)
}

// PutToBed is GoToBed for a plugin, however far away the bed is and whoever lurks there.
func (s *Entities) PutToBed(p *Player, bed Bed) BedResult {
	if !alive(p.Entity) || p.Dead() || p.sleeps {
		return NoReason
	}
	near := p.Reaches(bed)
	how := s.tucksIn(p, bed, Sleeps)
	if !near && how == Sleeps {
		p.put = true
	}
	return how
}

func (s *Entities) tucksIn(p *Player, bed Bed, how BedResult) BedResult {
	r := s.roomOf(p.Entity)
	if how = s.env.Listener.Resting(p, bed.Head, how, bed.Light); how != Sleeps || !s.in(r, p.Entity) || p.Dead() {
		return how
	}
	if p.Vehicle != 0 && !s.Dismount(p.Entity) {
		return NoReason
	}
	s.StopUsing(p)
	p.bed, p.sleeps, p.slept, p.dreams, p.put = bed, true, 0, false, false
	at := middle(bed.Head)
	at.Y += pillow
	s.setPose(p.Entity, s.known.sleeping)
	edit(p.Entity, func(b *entity.Body) { b.Pos, b.Vel = at, geom.Vec3{} })
	r.ents.Moved(p.Entity)
	p.Entity.Set(s.known.sleepsAt, &bed.Head)
	return Sleeps
}

// Reaches reports whether a bed is near enough to get into it.
func (p *Player) Reaches(bed Bed) bool { return p.closeTo(bed.Head) || p.closeTo(bed.Foot) }

func (p *Player) closeTo(b geom.BlockPos) bool {
	at, d := p.Body.Pos, middle(b)
	return math.Abs(at.X-d.X) <= bedSide && math.Abs(at.Y-d.Y) <= bedUp && math.Abs(at.Z-d.Z) <= bedSide
}

// lurking reports whether a monster keeps somebody awake.
func (s *Entities) lurking(r *room, p *Player, bed geom.BlockPos) (found bool) {
	r.ents.InBox(entity.Grow(entity.Size{}.At(middle(bed)), lurksSide, lurksUp, lurksSide), func(e *entity.Entity) bool {
		m, ok := e.Logic.(*Mob)
		if !ok || m.Dead() || !s.Types.Info(e.Type).Is("Monster") {
			return true
		}
		if x, ok := m.Nature.(*DeadPiglin); ok && !(x.raging(s.now(r.Level, e)) && (x.anyone || x.At == p.UUID)) {
			return true
		}
		found = true
		return false
	})
	return found
}

// WakeUp ends the sleep of a player, who then stands beside its bed.
func (s *Entities) WakeUp(p *Player) { s.getsUp(p, upBeside) }

// LosesBed is WakeUp for somebody whose bed is gone. It stays where it lies.
func (s *Entities) LosesBed(p *Player) { s.getsUp(p, upThere) }

// What comes after the sleep.
const (
	upBeside    = iota // beside the bed, if listeners agree
	upElsewhere        // to another place at once
	upThere
)

func (s *Entities) getsUp(p *Player, then int) {
	if !p.sleeps {
		return
	}
	bed := p.bed
	if alive(p.Entity) && !s.env.Listener.Rising(p, bed.Head) && !p.Dead() || !p.sleeps {
		return
	}
	p.sleeps, p.slept, p.rose = false, 0, p.Age
	if alive(p.Entity) {
		s.show(p.Entity, &out.Animation{ID: int32(p.ID), Code: out.WakeUp})
		s.setPose(p.Entity, s.known.standing) // whoever hears of it finds the player asleep
	}
	p.Entity.Set(s.known.sleepsAt, nil)
	if !alive(p.Entity) {
		return
	}
	r := s.roomOf(p.Entity)
	if then == upThere {
		p.put = true
		return
	}
	at, rot, ok := s.BesideBed(r.Index, bed, p.Body.Rot.Yaw)
	if !ok {
		at, rot = middle(bed.Head), geom.Rot{Yaw: -90}
		at.Y += squeezed
	}
	edit(p.Entity, func(b *entity.Body) { b.Pos, b.Vel = at, geom.Vec3{} })
	r.ents.Moved(p.Entity)
	if then == upBeside {
		s.setsDown(p, at, rot, OutOfBed)
	} else {
		edit(p.Entity, func(b *entity.Body) { b.Rot = rot })
	}
}
