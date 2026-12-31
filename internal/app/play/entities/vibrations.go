package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	vibrationSpeed = 1.0           // blocks per tick
	vibrationPause = 2 * perSecond // ticks after one in which a warden feels no other
	vibrationSight = 32.0          // blocks from which one sees it
	vibrationClick = float32(5)    // volume

	gameEvents key.Key = "minecraft:game_event"
)

// vibration is a noise that a warden has heard or is about to feel.
type vibration struct {
	on    bool
	ticks int32   // until it arrives
	far   float64 // squared
	at    geom.Vec3
	what  registry.ID
	when  int64       // age of the world
	by    entity.UUID // who or what has made it, none for nobody
	owner entity.UUID // of the projectile that did
}

// keen are the wardens of a level, as they were in a tick.
type keen struct {
	list []*entity.Entity
	seen uint64
}

// Keen returns the beings of a level that hear noises as sculk does.
func (s *Entities) Keen(l *tick.Level) []*entity.Entity {
	r := s.rooms[l.Index]
	kinds := s.classes["Warden"]
	if r == nil || !r.has(kinds) {
		return nil
	}
	if k := &r.keen; k.seen != s.clock+1 {
		k.list, k.seen = k.list[:0], s.clock+1
		for e := range r.ents.All() {
			if contains(kinds, e.Type) {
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
	ears := e.Body.Pos
	ears.Y += float64(m.eyes)
	far := between(at, ears)
	if !ok || x.numb(e) || x.heard.on && x.heard.far <= far {
		return
	}
	v := vibration{on: true, far: far, at: at, what: what}
	if s.env.Clock != nil {
		v.when = s.env.Clock(s.Level(e))
	}
	if by != nil {
		v.by = by.UUID
	}
	if missile, shot := entityLogic[*Projectile](by); shot {
		if by = s.shooterOf(by, missile); by != nil {
			v.owner = by.UUID
		}
	}
	if LivingOf(by) == nil || wardenMinds(e, by) {
		x.heard = v
	}
}

// numb reports whether a warden feels nothing at the moment. One that emerges still does in its first tick.
func (x *Warden) numb(e *entity.Entity) bool {
	return x.coming.on || x.dulled > 0 || x.buried() && e.Age > 1
}

// vibrates sends what a warden has heard on its way.
func vibrates(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	if x.numb(e) {
		return
	}
	x.coming, x.heard = x.heard, vibration{}
	x.coming.ticks = int32(math.Sqrt(x.coming.far) / vibrationSpeed)
	to := nbt.NewCompound().Put("type", "minecraft:entity").Put("source_entity", int32(e.ID)).Put("y_offset", m.eyes)
	shows := out.Particles{
		Type: s.data.ID(particleTypes, "minecraft:vibration"), Options: nbt.NewCompound().Put("destination", to).Put("arrival_in_ticks", x.coming.ticks),
		At: x.coming.at, Count: 1,
	}
	s.env.Audience.Near(s.Level(e), x.coming.at, vibrationSight, nil, &shows)
	if x.fresh {
		x.fresh = false
		s.env.Audience.Near(s.Level(e), x.coming.at, vibrationSight, nil, &shows)
	}
	x.coming.ticks-- // it has been on its way since the last tick
}

// vibrated is what happens when a vibration arrives.
func vibrated(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	v := x.coming
	x.coming, x.dulled = vibration{}, vibrationPause
	s.emit(e, "TENDRILS_SHIVER")
	s.play(e, "minecraft:entity.warden.tendril_clicks", vibrationClick, s.voice(), true)
	shot := v.owner != entity.UUID{}
	if shot {
		v.by = v.owner
	}
	by, points := s.roomOf(e).ents.ByUUID(v.by), int32(wardenNoticed)
	if !alive(by) || LivingOf(by) == nil { // it listens to things, but says nothing about them
		by = nil
	} else if shot {
		if points = x.shots(by.ID); between(by.Body.Pos, e.Body.Pos) > wardenShotReach*wardenShotReach {
			points = 0
		}
	}
	s.wardenNotices(e, m, by, points, &v.at)
}

func (x *Warden) loadVibration(s *Entities, c *nbt.Compound) {
	listener, saved := c.Compound("listener")
	selector, _ := listener.Compound("selector")
	x.coming, x.heard = s.loadNoise(listener), s.loadNoise(selector)
	x.coming.ticks = number(listener, "event_delay", 0)
	x.heard.when, _ = selector.Int64("tick")
	x.fresh = saved && !x.coming.on
}

func (s *Entities) loadNoise(from *nbt.Compound) vibration {
	one, _ := from.Compound("event")
	at, ok := vector(one, "pos")
	name, _ := one.String("game_event")
	what := s.data.ID(gameEvents, key.Full(name))
	if !ok || what == registry.None {
		return vibration{}
	}
	far := decimal(one, "distance", 0)
	v := vibration{on: true, far: far * far, at: at, what: what}
	source, _ := one.Get("source")
	v.by, _ = entity.ReadUUID(source)
	owner, _ := one.Get("projectile_owner")
	v.owner, _ = entity.ReadUUID(owner)
	return v
}

// saveVibration writes what a warden is about to feel, and in the selector what it has heard since its last tick.
func (x *Warden) saveVibration(s *Entities, c *nbt.Compound) {
	selector := nbt.NewCompound().Put("tick", int64(-1))
	if x.heard.on {
		s.saveNoise(selector.Put("tick", x.heard.when), x.heard)
	}
	listener := nbt.NewCompound().Put("selector", selector).Put("event_delay", max(x.coming.ticks, 0))
	if x.coming.on {
		s.saveNoise(listener, x.coming)
	}
	c.Put("listener", listener)
}

func (s *Entities) saveNoise(into *nbt.Compound, v vibration) {
	one := nbt.NewCompound().Put("distance", float32(math.Sqrt(v.far))).Put("game_event", string(s.data.Reg[gameEvents].Key(v.what))).Put("pos", doubles(v.at))
	if v.by != (entity.UUID{}) {
		one.Put("source", uuidInts(v.by))
	}
	if v.owner != (entity.UUID{}) {
		one.Put("projectile_owner", uuidInts(v.owner))
	}
	into.Put("event", one)
}
