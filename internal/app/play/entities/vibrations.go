package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	vibrationSpeed = 1.0           // blocks per tick
	vibrationPause = 2 * perSecond // ticks after one in which a warden feels no other
	vibrationSight = 32.0          // blocks from which one sees it
	vibrationClick = float32(5)    // volume
)

// vibration is a noise that a warden has heard or is about to feel.
type vibration struct {
	on    bool
	ticks int32   // until it arrives
	far   float64 // squared
	at    geom.Vec3
	by    entity.ID // 0 for nobody
	shot  bool      // by a projectile of theirs
}

// keen are the wardens of a level, as they were in a tick.
type keen struct {
	list []*entity.Entity
	seen uint64
}

// Keen returns the beings of a level that hear noises as sculk does.
func (s *Entities) Keen(l *tick.Level) []*entity.Entity {
	r := s.rooms[l.Index]
	if r == nil || !r.has(s.classes["Warden"]) {
		return nil
	}
	if k := &r.keen; k.seen != s.clock+1 {
		k.list, k.seen = k.list[:0], s.clock+1
		for e := range r.ents.All() {
			if contains(s.classes["Warden"], e.Type) {
				k.list = append(k.list, e)
			}
		}
	}
	return r.keen.list
}

// Hear tells one of them of a noise. It feels the closest one of a tick. by is who made it, their projectile or nil.
func (s *Entities) Hear(e *entity.Entity, what registry.ID, at geom.Vec3, by *entity.Entity) {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || m.Dead() || m.Still {
		return
	}
	x, ok := m.Nature.(*Warden)
	far := between(at, e.Body.Pos)
	if !ok || x.numb() || x.heard.on && x.heard.far <= far {
		return
	}
	missile, shot := entityLogic[*Projectile](by)
	if shot {
		by = s.shooterOf(by, missile)
	}
	if LivingOf(by) != nil && !wardenMinds(e, by) {
		return
	}
	x.heard = vibration{on: true, far: far, at: at, shot: shot || what == s.data.ID("minecraft:game_event", "minecraft:projectile_shoot")}
	if by != nil {
		x.heard.by = by.ID
	}
}

// numb reports whether a warden feels nothing at the moment.
func (x *Warden) numb() bool { return x.coming.on || x.dulled > 0 || x.buried() }

// vibrates sends what a warden has heard on its way.
func vibrates(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	if x.numb() {
		return
	}
	x.coming, x.heard = x.heard, vibration{}
	x.coming.ticks = int32(math.Sqrt(x.coming.far) / vibrationSpeed)
	to := nbt.NewCompound().Put("type", "minecraft:entity").Put("source_entity", int32(e.ID)).Put("y_offset", m.eyes)
	s.env.Audience.Near(s.Level(e), x.coming.at, vibrationSight, nil, &out.Particles{
		Type: s.data.ID(particleTypes, "minecraft:vibration"), Options: nbt.NewCompound().Put("destination", to).Put("arrival_in_ticks", x.coming.ticks),
		At: x.coming.at, Count: 1,
	})
}

// vibrated is what happens when a vibration arrives.
func vibrated(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	v := x.coming
	x.coming, x.dulled, x.calm = vibration{}, vibrationPause, wardenCalm
	x.place, x.curious = v.at, true
	s.emit(e, "TENDRILS_SHIVER")
	s.play(e, "minecraft:entity.warden.tendril_clicks", vibrationClick, s.voice(), true)
	if by := s.roomOf(e).ents.ByID(v.by); alive(by) {
		points := int32(wardenNoticed)
		if v.shot {
			if points = x.shots(by.ID); between(by.Body.Pos, e.Body.Pos) > wardenShotReach*wardenShotReach {
				points = 0
			}
		}
		if points > 0 {
			s.wardenAngers(e, m, by, points)
		}
	}
	s.wardenHeeds(e, x)
}
