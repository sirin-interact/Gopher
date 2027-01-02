package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Ears are the blocks that hear what beings do, such as sculk.
type Ears interface {
	// Noise tells that somebody does something. on is the block that has to do with it, or 0.
	Noise(l *tick.Level, what noise.Event, at geom.Vec3, by *entity.Entity, on registry.State)
	// Listens reports whether anything in a level hears noises. Within calls f with the chunks where it does, or returns true for
	// all of them.
	Listens(l *tick.Level) bool
	Within(l *tick.Level, f func(geom.ChunkPos)) (all bool)
	// Dies tells where somebody has died and what experience it leaves. It reports whether something takes that.
	Dies(l *tick.Level, at geom.Vec3, points int32) bool
}

const (
	stepLength = 0.6            // steps for each block
	leapLength = 10             // blocks in one tick that nobody walks
	glideEvery = 10             // ticks
	firstBeat  = 1 / stepLength // blocks on which somebody who flutters falls in silence, and then between two sounds
	nextBeat   = firstBeat / 2
)

// tread is what one has to remember of somebody who walks where sculk listens.
type tread struct {
	last  geom.Vec3
	seen  uint64 // when that was, in ticks of tickNoises
	steps float64
	next  float64
	drop  float64 // blocks it has fallen
	air   float64 // blocks it has fluttered
	beat  float64 // of these at which its wings are heard next
	wet   bool
	rides bool
}

// noise tells what a being does where it is.
func (s *Entities) noise(e *entity.Entity, what noise.Event) { s.noiseAt(e, what, e.Body.Pos) }

func (s *Entities) noiseAt(by *entity.Entity, what noise.Event, at geom.Vec3) {
	s.noiseIn(s.Level(by), what, at, by)
}

// noiseBy tells what somebody, or nobody, does with e.
func (s *Entities) noiseBy(e *entity.Entity, what noise.Event, by *entity.Entity) {
	s.noiseIn(s.Level(e), what, e.Body.Pos, by)
}

func (s *Entities) noiseIn(l *tick.Level, what noise.Event, at geom.Vec3, by *entity.Entity) {
	if s.feeling != nil && l != nil && s.feeling.Listens(l) {
		s.feeling.Noise(l, what, at, by, 0)
	}
}

// tickNoises listens to those who walk, swim, fall and glide, but only near what hears it.
func (s *Entities) tickNoises(*tick.Tick) {
	if s.listened++; s.feeling == nil {
		return
	}
	for _, r := range s.rooms {
		if r == nil || !s.feeling.Listens(r.Level) {
			continue
		}
		r.ents.Arrange()
		s.near = s.near[:0]
		add := func(p geom.ChunkPos) {
			for _, e := range r.ents.InChunk(p) {
				if LivingOf(e) != nil || isVessel(e) {
					s.near = append(s.near, e)
				}
			}
		}
		if s.feeling.Within(r.Level, add) {
			for p := range r.ents.Chunks() {
				add(p)
			}
		}
		for _, e := range s.near {
			if !s.in(r, e) {
				continue
			}
			if l := LivingOf(e); l != nil {
				s.tread(r, e, l)
			} else if v, ok := e.Logic.(vessel); ok {
				s.rolls(r, e, &v.hull().tread)
			}
		}
		clear(s.near)
		s.near = s.near[:0]
	}
}

func (s *Entities) tread(r *room, e *entity.Entity, l *Living) {
	t, b := &l.tread, &e.Body
	was, flat, known := t.goes(b.Pos, s.listened)
	wet := l.fluids.Water > 0
	entered := wet && !t.wet
	if t.wet = wet; t.rides { // nobody falls out of a saddle
		was.Y = b.Pos.Y
	}
	t.rides = e.Vehicle != 0
	if !known || flat > leapLength || t.rides || l.Dead() {
		t.drop = 0
		return
	}
	switch {
	case entered:
		s.treads(r, e, noise.Splash)
	case b.OnGround && (t.drop > 0 || was.Y > b.Pos.Y && !wet): // also after a single tick
		s.treads(r, e, s.comesDown(r, e))
	case e.Flag(s.known.flags, flagGliding) && s.clock%glideEvery == 0:
		s.treads(r, e, noise.Glide)
	case flaps(e) && s.clock%glideEvery == 0:
		s.treads(r, e, noise.Flap)
	case !b.OnGround && !wet && beatsWings(e) && t.beats(b.Pos.Minus(was)):
		s.treads(r, e, noise.Flap)
	}
	if b.OnGround || wet {
		t.air, t.beat = 0, firstBeat
	}
	if t.drop += max(was.Y-b.Pos.Y, 0); b.OnGround || wet {
		t.drop = 0
	}
	if !s.in(r, e) || !b.OnGround && !wet || !t.stepped(flat) {
		return
	}
	if wet {
		s.treads(r, e, noise.Swim)
	} else {
		s.treads(r, e, noise.Step)
	}
}

const soleDepth = 0.2 // blocks below the feet
