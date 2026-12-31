package encounters

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// --- entities -----------------------------------------------------------------------------------------------------------

// being returns the saved form of an entity that is to be made, for create.
func being(name key.Key, at geom.Vec3, yaw float32) *nbt.Compound {
	return nbt.NewCompound().Put("id", string(name)).Put("Pos", nbt.NewList(nbt.Double, at.X, at.Y, at.Z)).Put("Rotation", nbt.NewList(nbt.Float, yaw, float32(0)))
}

// create brings an entity into the world. It returns nil when somebody objects.
func (s *Service) create(l *land, c *nbt.Compound, why entities.Reason) *entity.Entity {
	ents := s.env.Entities()
	e, err := ents.Load(c)
	if err != nil {
		s.env.Warn("Nothing appears: %v", err)
		return nil
	}
	e.Dim = l.Dim.Key
	if ok, err := ents.Introduce(e, l.Level, why); !ok || err != nil {
		return nil
	}
	return e
}

// here reports whether an entity is still in a land. Ask it again after every call that others may hear of.
func (s *Service) here(l *land, e *entity.Entity) bool {
	return e != nil && e.Removed == entity.Alive && l.ents.ByID(e.ID) == e
}

// lives reports whether a being is still in a land and alive.
func (s *Service) lives(l *land, e *entity.Entity) bool {
	return s.here(l, e) && !entities.LivingOf(e).Dead()
}

func (s *Service) mostHealth(e *entity.Entity) float32 {
	return float32(entities.LivingOf(e).Value(s.known.maxHealth))
}

func (s *Service) silent(e *entity.Entity) bool {
	silent, _ := e.Meta[s.known.silent].(bool)
	return silent
}

// move gives an entity a new body unless somebody objects. It stays where it is and returns false when nothing runs there, or when it is gone.
func (s *Service) move(l *land, e *entity.Entity, b entity.Body) bool {
	if !s.here(l, e) || !s.active(l, b.Pos) {
		return false
	}
	e.Next = b
	if s.env.Entities().AskMove(l.Level, e); !s.here(l, e) {
		return false
	}
	e.Body = e.Next
	l.ents.Moved(e)
	return true
}

func (s *Service) active(l *land, at geom.Vec3) bool { return s.runs(l, entity.ChunkAt(at)) }

func (s *Service) runs(l *land, p geom.ChunkPos) bool {
	return l.Blocks.Column(p) != nil && (s.env.Active == nil || s.env.Active(l.Level, p))
}

// near returns the entities that are up to reach away from a place, the closest first.
func (s *Service) near(l *land, at geom.Vec3, reach float64, is func(*entity.Entity) bool) (list []*entity.Entity) {
	l.ents.InBox(entity.Grow(geom.AABB{Min: at, Max: at}, reach, reach, reach), func(e *entity.Entity) bool {
		if apart(e.Body.Pos, at) <= reach && is(e) {
			list = append(list, e)
		}
		return true
	})
	slices.SortStableFunc(list, func(a, b *entity.Entity) int { return cmp.Compare(apart(a.Body.Pos, at), apart(b.Body.Pos, at)) })
	return list
}

// people returns the living players up to reach away from a place without the spectators, the closest first.
func (s *Service) people(l *land, at geom.Vec3, reach float64) (list []*entities.Player) {
	for _, p := range l.players {
		if s.here(l, p.Entity) && !p.Dead() && p.Mode != entities.Spectator && apart(p.Body.Pos, at) <= reach {
			list = append(list, p)
		}
	}
	slices.SortStableFunc(list, func(a, b *entities.Player) int { return cmp.Compare(apart(a.Body.Pos, at), apart(b.Body.Pos, at)) })
	return list
}

// watched reports whether any player at all is up to reach away from a place.
func (s *Service) watched(l *land, at geom.Vec3, reach float64) bool {
	return slices.ContainsFunc(l.players, func(p *entities.Player) bool { return s.here(l, p.Entity) && apart(p.Body.Pos, at) <= reach })
}

// closestPart returns which part of a being is the closest to a place and how far away it is, or -1 when it has no parts. The neck
// of a dragon is all around its head, so it comes first.
func closestPart(e *entity.Entity, at geom.Vec3) (part int, distance float64) {
	part, distance = -1, math.Inf(1)
	m, _ := e.Logic.(*entities.Mob)
	if m == nil {
		return part, distance
	}
	for i, b := range m.Parts {
		if d := gap(b, at); d <= distance {
			part, distance = i, d
		}
	}
	return part, distance
}

// gap returns how far a place is away from a box.
func gap(b geom.AABB, at geom.Vec3) float64 {
	return length(geom.Vec3{X: max(b.Min.X-at.X, 0, at.X-b.Max.X), Y: max(b.Min.Y-at.Y, 0, at.Y-b.Max.Y), Z: max(b.Min.Z-at.Z, 0, at.Z-b.Max.Z)})
}

func (s *Service) eyes(e *entity.Entity) geom.Vec3 {
	at := e.Body.Pos
	_, height := s.env.Entities().Types.Size(e.Type, e.Body.Pose, false)
	at.Y += float64(height)
	return at
}

// extra returns what is saved with an entity besides what its logic knows.
func extra(e *entity.Entity) *nbt.Compound {
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	return e.Extra
}

func (s *Service) newUUID() (id entity.UUID) {
	for i := range id {
		id[i] = byte(s.rand.Uint32())
	}
	id[6], id[8] = id[6]&0x0F|0x40, id[8]&0x3F|0x80
	return id
}

func uuidInts(id entity.UUID) []int32 {
	list := make([]int32, 4)
	for i, b := range id {
		list[i/4] = list[i/4]<<8 | int32(b)
	}
	return list
}

func uuidOf(v any) (id entity.UUID, ok bool) {
	list, _ := v.([]int32)
	if len(list) != 4 {
		return id, false
	}
	for i := range id {
		id[i] = byte(list[i/4] >> (24 - 8*(i%4)))
	}
	return id, true
}

// --- things that fly ----------------------------------------------------------------------------------------------------

// flight is what is known of a thing that flies.
type flight struct {
	struck []entity.ID // who let it through
	away   bool        // it has left its owner
	age    int32
}

// margin is by how many blocks it may miss somebody.
func (f *flight) margin() float64 { return float64(min(max(f.age-2, 0), 6)) / 20 }

// around returns the box that somebody sweeps on a way, and one block more.
func around(b *entity.Body, way geom.Vec3) geom.AABB {
	box := b.Box()
	return entity.Grow(geom.AABB{
		Min: geom.Vec3{X: box.Min.X + min(way.X, 0), Y: box.Min.Y + min(way.Y, 0), Z: box.Min.Z + min(way.Z, 0)},
		Max: geom.Vec3{X: box.Max.X + max(way.X, 0), Y: box.Max.Y + max(way.Y, 0), Z: box.Max.Z + max(way.Z, 0)},
	}, 1, 1, 1)
}

// fly moves a thing along its speed until it meets a block, or somebody who can be hit. It does nothing to them. Nobody
// stops what is inside of him already.
func (s *Service) fly(l *land, e *entity.Entity, f *flight, owner *entity.Entity, hits func(*entity.Entity) bool) (h entities.Impact, met bool) {
	from := e.Body.Pos
	to := plus(from, e.Body.Vel)
	wall, met := l.space.Trace(from, to)
	if met {
		to = wall.At
		h = entities.Impact{Block: wall.Block, Face: wall.Face, At: wall.At}
	}
	way, margin, closest := minus(to, from), f.margin(), math.Inf(1)
	l.ents.InBox(around(&e.Body, way), func(o *entity.Entity) bool {
		if o == e || o == owner && !f.away || slices.Contains(f.struck, o.ID) || !hits(o) {
			return true
		}
		parts := []geom.AABB{o.Body.Box()}
		if m, _ := o.Logic.(*entities.Mob); m != nil && m.Parts != nil {
			parts = m.Parts
		}
		for _, x := range parts {
			if share, _, ok := entity.Clip(entity.Grow(x, margin, margin, margin), from, to); ok && share < closest {
				closest, met = share, true
				h = entities.Impact{Entity: o, At: plus(from, times(way, share))}
			}
		}
		return true
	})
	b := e.Body
	if b.Pos = to; met {
		b.Pos = h.At
	}
	if !s.move(l, e, b) {
		return entities.Impact{}, false
	}
	f.away = f.away || owner == nil || !entity.Overlap(around(&e.Body, e.Body.Vel), owner.Body.Box())
	return h, met
}

// --- what others see and hear -------------------------------------------------------------------------------------------

const inSight = 64 // blocks

func (s *Service) happen(l *land, at geom.Vec3, event registry.LevelEvent, data int32) {
	s.env.Audience.Near(l.Level, at, inSight, nil, &out.WorldEvent{Code: event, Pos: block.At(at), Data: data})
}

// everywhere lets all players hear something, unless a rule keeps it to those who are close.
func (s *Service) everywhere(l *land, at geom.Vec3, event registry.LevelEvent) {
	if !s.rule(l, "minecraft:global_sound_events") {
		s.env.Audience.Near(l.Level, at, s.heard(l, event), nil, &out.WorldEvent{Code: event, Pos: block.At(at)})
		return
	}
	s.env.Audience.Everyone(&out.WorldEvent{Code: event, Pos: block.At(at), Global: true})
}

const hostile = 5 // source of a sound

func (s *Service) play(l *land, at geom.Vec3, name key.Key, volume, pitch float32) {
	s.env.Audience.Near(l.Level, at, float64(16*max(volume, 1)), nil, s.sound(at, name, hostile, volume, pitch))
}

func (s *Service) sound(at geom.Vec3, name key.Key, source uint8, volume, pitch float32) *out.Sound {
	return &out.Sound{
		ID: s.data.ID("minecraft:sound_event", name), Name: name, Range: -1, Source: source, At: at, Entity: -1, Volume: volume, Pitch: pitch, Seed: s.rand.Int64(),
	}
}

// voice is the pitch of a being.
func (s *Service) voice() float32 { return (s.rand.Float32()-s.rand.Float32())*0.2 + 1 }

// blast lets an entity explode. It returns false when somebody objects before that.
func (s *Service) blast(l *land, x blocks.Explosion) bool {
	if x.Source != nil && (!s.ears.Priming(x.Source, &x.Power, &x.Fire) || !s.here(l, x.Source)) {
		return false
	}
	x.Decay = s.rule(l, "minecraft:mob_explosion_drop_decay")
	s.env.Blocks().Explode(l.Level, x)
	return true
}

func (s *Service) rule(l *land, name key.Key) bool { return s.env.Rules.Rule(l.Level, name) != 0 }

func (s *Service) difficulty(l *land) uint8 { return s.env.Rules.Difficulty(l.Level) }

const (
	peaceful uint8 = iota
	easy
	normal
	hard
)

// --- places -------------------------------------------------------------------------------------------------------------

func plus(a, b geom.Vec3) geom.Vec3 { return geom.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }

func minus(a, b geom.Vec3) geom.Vec3 { return geom.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z} }

func times(a geom.Vec3, by float64) geom.Vec3 {
	return geom.Vec3{X: a.X * by, Y: a.Y * by, Z: a.Z * by}
}

func dot(a, b geom.Vec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }

func length(a geom.Vec3) float64 { return math.Sqrt(a.X*a.X + a.Y*a.Y + a.Z*a.Z) }

func apart(a, b geom.Vec3) float64 { return length(minus(a, b)) }

// yawOf returns the way that something looks which moves along v.
func yawOf(v geom.Vec3) float32 { return float32(math.Atan2(-v.X, v.Z) * 180 / math.Pi) }

// turned turns from one yaw to another, by at most so many degrees.
func turned(from, to, most float32) float32 {
	by := float32(math.Remainder(float64(to-from), 360))
	return float32(math.Remainder(float64(from+min(max(by, -most), most)), 360))
}
