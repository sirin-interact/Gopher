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
	far := between(at, e.Body.Pos)
	if !ok || x.numb() || x.heard.on && x.heard.far <= far {
		return
	}
	v := vibration{on: true, far: far, at: at, what: what}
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
	shot := v.owner != entity.UUID{} || v.what == s.data.ID(gameEvents, "minecraft:projectile_shoot")
	if v.owner != (entity.UUID{}) {
		v.by = v.owner
	}
	if by := s.roomOf(e).ents.ByUUID(v.by); alive(by) {
		points := int32(wardenNoticed)
		if shot {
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

func (x *Warden) loadVibration(s *Entities, c *nbt.Compound) {
	listener, _ := c.Compound("listener")
	one, _ := listener.Compound("event")
	at, ok := vector(one, "pos")
	name, _ := one.String("game_event")
	what := s.data.ID(gameEvents, key.Full(name))
	if !ok || what == registry.None {
		return
	}
	far := decimal(one, "distance", 0)
	x.coming = vibration{on: true, ticks: number(listener, "event_delay", 0), far: far * far, at: at, what: what}
	source, _ := one.Get("source")
	x.coming.by, _ = entity.ReadUUID(source)
	owner, _ := one.Get("projectile_owner")
	x.coming.owner, _ = entity.ReadUUID(owner)
}

// saveVibration writes what a warden is about to feel. What it has just heard is on its way, too.
func (x *Warden) saveVibration(s *Entities, c *nbt.Compound) {
	v := x.coming
	if !v.on {
		v = x.heard
		v.ticks = int32(math.Sqrt(v.far) / vibrationSpeed)
	}
	listener := nbt.NewCompound().Put("selector", nbt.NewCompound().Put("tick", int64(-1))).Put("event_delay", v.ticks)
	if v.on {
		one := nbt.NewCompound().Put("distance", float32(math.Sqrt(v.far))).Put("game_event", string(s.data.Reg[gameEvents].Key(v.what))).Put("pos", doubles(v.at))
		if v.by != (entity.UUID{}) {
			one.Put("source", uuidInts(v.by))
		}
		if v.owner != (entity.UUID{}) {
			one.Put("projectile_owner", uuidInts(v.owner))
		}
		listener.Put("event", one)
	}
	c.Put("listener", listener)
}
