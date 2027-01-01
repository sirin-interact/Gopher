package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Parts of a dragon in the order of their ids, which follow its own.
const (
	dragonHead = 0
	dragonNeck = 1
	dragonBody = 2
	dragonWing = 6 // and the other one after it
)

// dragonLimbs are the parts, seen from the middle between the feet.
var dragonLimbs = [8]struct {
	size            entity.Size
	ahead, side, up float64
}{
	dragonHead:     {size: entity.Size{Width: 1, Height: 1}, ahead: 6.5, up: 1},
	dragonNeck:     {size: entity.Size{Width: 3, Height: 3}, ahead: 5.5},
	dragonBody:     {size: entity.Size{Width: 5, Height: 3}, ahead: 0.5},
	3:              {size: entity.Size{Width: 2, Height: 2}, ahead: -2, up: 1},
	4:              {size: entity.Size{Width: 2, Height: 2}, ahead: -4, up: 1},
	5:              {size: entity.Size{Width: 2, Height: 2}, ahead: -6, up: 1},
	dragonWing:     {size: entity.Size{Width: 4, Height: 2}, side: 4.5, up: 2},
	dragonWing + 1: {size: entity.Size{Width: 4, Height: 2}, side: -4.5, up: 2},
}

// dragonAhead returns the way that a dragon flies. Clients draw it with its back to where it looks.
func dragonAhead(yaw float32) (x, z float64) {
	sin, cos := math.Sincos(float64(yaw) * math.Pi / 180)
	return sin, -cos
}

func dragonYaw(way geom.Vec3) float32 { return yawOf(way.Times(-1)) }

// dragonBends is how far the head and the neck of a dragon stay behind for each degree that it turns in a tick of flight, and
// dragonTilts how many degrees they point up for each block that it has climbed from 11 to 6 ticks ago.
const (
	dragonBends = 0.1 * 180 / math.Pi
	dragonTilts = 10
)

// level lets the head and the neck of a dragon point straight ahead.
func (m *dragonMind) level(y float64) {
	for i := range m.heights {
		m.heights[i] = y
	}
	m.left = y
}

// climb notes where a dragon is before it moves. Its head and neck come along when somebody else has moved it.
func (m *dragonMind) climb(y float64) {
	for i := range m.heights {
		m.heights[i] += y - m.left
	}
	copy(m.heights[1:], m.heights[:])
	m.heights[0] = y
}

// dragonParts writes the boxes of all parts into a list, which it makes when there is none. The head and the neck follow what
// the dragon has done before.
func dragonParts(b *entity.Body, m *dragonMind, to []geom.AABB) []geom.AABB {
	if len(to) != len(dragonLimbs) {
		to = make([]geom.AABB, len(dragonLimbs))
	}
	x, z := dragonAhead(b.Rot.Yaw - dragonBends*m.bent)
	up, flat := math.Sincos((m.heights[5] - m.heights[10]) * dragonTilts * math.Pi / 180)
	x, z = x*flat, z*flat
	behind := m.heights[0] - m.heights[5]
	for i, p := range dragonLimbs {
		if i == dragonBody {
			x, z = dragonAhead(b.Rot.Yaw)
			up, behind = 0, 0
		}
		to[i] = p.size.At(b.Pos.Plus(geom.Vec3{X: x*p.ahead - z*p.side, Y: p.up + up*p.ahead - behind, Z: z*p.ahead + x*p.side}))
	}
	return to
}

// shapeDragon puts the parts of a dragon where it is, and returns them.
func (s *Service) shapeDragon(l *land, e *entity.Entity) []geom.AABB {
	mob := e.Logic.(*entities.Mob)
	mob.Parts = dragonParts(&e.Body, l.dragons.mind(e), mob.Parts)
	return mob.Parts
}

// dragonMouth returns where a fireball starts, which is one block in front of its head.
func (s *Service) dragonMouth(l *land, e *entity.Entity) geom.Vec3 {
	head := s.shapeDragon(l, e)[dragonHead]
	x, z := dragonAhead(e.Body.HeadYaw)
	return geom.Vec3{X: (head.Min.X+head.Max.X)/2 + x, Y: head.Min.Y, Z: (head.Min.Z+head.Max.Z)/2 + z}
}

// --- what others do to it -----------------------------------------------------------------------------------------------

const (
	dragonMace  = "minecraft:mace"
	dragonSmash = 1.5 // blocks of a fall from which on a mace smashes
)

// Attack is a hit on an id that no entity has. It reports whether it was a part of a dragon.
func (s *Service) Attack(p *entities.Player, id entity.ID) bool {
	l := s.landWith(p.Entity)
	if l == nil {
		return false
	}
	i := slices.IndexFunc(l.dragons.list, func(e *entity.Entity) bool { return id > e.ID && id <= e.ID+entity.ID(len(dragonLimbs)) })
	if i < 0 {
		return false
	}
	e := l.dragons.list[i]
	part := int(id-e.ID) - 1
	if gap(s.shapeDragon(l, e)[part], s.eyes(p.Entity)) >= s.env.Entities().ReachOf(p) {
		return true
	}
	was := s.aim
	s.aim = aim{dragon: e.ID, part: part}
	e.Logic.(*entities.Mob).HurtLimb(part, func() { s.strikeDragon(p, e) })
	s.aim = was
	return true
}

// strikeDragon lets a player hit a dragon as if it stood on the ground, because no hit on a part is a critical one.
func (s *Service) strikeDragon(p *entities.Player, e *entity.Entity) {
	ents, fallen, stands, at := s.env.Entities(), p.Fallen, p.Body.OnGround, p.Body.Pos
	if held := p.Inventory.Get(p.Held); fallen > dragonSmash && held.Count > 0 && s.data.Items[held.Item].Key == dragonMace {
		p.Body.OnGround = true
		ents.Attack(p, e)
		p.Body.OnGround = stands
		return
	}
	p.Fallen = 0
	if ents.Attack(p, e); p.Body.Pos == at {
		p.Fallen = fallen
	}
}

// --- what it does to others ---------------------------------------------------------------------------------------------

const (
	dragonWingHit = 5
	dragonHeadHit = 10
	dragonGust    = 4 // speed of who is one block away from its middle
	dragonLifts   = 0.2
	dragonSole    = 1e-6 // blocks below it that a resting one touches, so that the ground on which it stands slows it
)

// dragonFront returns the boxes of the head and the neck.
func (s *Service) dragonFront(l *land, e *entity.Entity) [2]geom.AABB {
	return [2]geom.AABB(s.shapeDragon(l, e)[dragonHead:dragonBody])
}

// touchDragon hurts and throws those who get in its way, unless it was hurt just before. Its head and neck hit where they were a
// tick ago, which is front.
func (s *Service) touchDragon(l *land, e *entity.Entity, phase int32, front [2]geom.AABB) {
	mob, ents, parts := e.Logic.(*entities.Mob), s.env.Entities(), s.shapeDragon(l, e)
	if mob.Pause() > mob.MostPause()/2 {
		return
	}
	src := entities.Source{Type: ents.Damage("minecraft:mob_attack").Type, By: e}
	var wings [2]geom.AABB
	for i := range 2 {
		wings[i], front[i] = entity.Grow(parts[dragonWing+i], 4, 2, 4), entity.Grow(front[i], 1, 1, 1)
		wings[i].Min.Y, wings[i].Max.Y = wings[i].Min.Y-2, wings[i].Max.Y-2
	}
	middle := parts[dragonBody].Min.Plus(parts[dragonBody].Max).Times(0.5)
	for _, o := range s.dragonVictims(l, wings) {
		if !s.lives(l, e) {
			return
		}
		if !s.here(l, o) {
			continue
		}
		way := o.Body.Pos.Minus(middle)
		way.Y = 0
		if far := length(way); far > 0 {
			way = way.Times(dragonGust / (far * far))
		}
		force := length(way)
		way.Y = dragonLifts
		ents.Fling(o, e, entities.ShovedAside, force, way)
		if s.lives(l, e) && s.here(l, o) && !dragonRests(phase) && !ents.Mates(o, e) { // the knockback of the hit halves the throw
			ents.Hurt(o, src, dragonWingHit)
		}
	}
	for _, o := range s.dragonVictims(l, front) {
		if !s.lives(l, e) {
			return
		}
		if s.here(l, o) && !ents.Mates(o, e) {
			ents.Hurt(o, src, dragonHeadHit)
		}
	}
}

// dragonVictims returns the living in two boxes, without dragons and those whom nothing touches.
func (s *Service) dragonVictims(l *land, boxes [2]geom.AABB) (list []*entity.Entity) {
	for _, b := range boxes {
		l.ents.InBox(b, func(o *entity.Entity) bool {
			life, p := entities.LivingOf(o), dragonPlayer(o)
			if life != nil && !life.Dead() && o.Type != s.known.dragon && (p == nil || p.Mode != entities.Spectator && p.Mode != entities.Creative) && !slices.Contains(list, o) {
				list = append(list, o)
			}
			return true
		})
	}
	return list
}

// crashDragon breaks the blocks that its head, neck and body run into. Others hold it up.
func (s *Service) crashDragon(l *land, e *entity.Entity, m *dragonMind) {
	breaks := s.rule(l, "minecraft:mob_griefing")
	m.stuck = false
	var list []geom.BlockPos
	for _, b := range s.shapeDragon(l, e)[dragonHead : dragonBody+1] {
		if dragonRests(dragonPhase(e)) {
			b.Min.Y -= dragonSole
		}
		from, to := block.At(b.Min), block.At(b.Max)
		for x := from.X; x <= to.X; x++ {
			for y := from.Y; y <= to.Y; y++ {
				for z := from.Z; z <= to.Z; z++ {
					at := geom.BlockPos{X: x, Y: y, Z: z}
					st := l.stateAt(at)
					if !s.meetsDragon(st) {
						continue
					}
					if !breaks || s.known.dragonProof.has(s.table.Block(st)) {
						m.stuck = true
					} else if !slices.Contains(list, at) {
						list = append(list, at)
					}
				}
			}
		}
	}
	if len(list) == 0 {
		return
	}
	blast := &blocks.Blast{Level: l.Level, At: e.Body.Pos, Source: e, Blocks: list, How: blocks.BreaksBlocks}
	if !s.floor.Exploding(blast) {
		return
	}
	ground, broken := s.env.Blocks(), 0
	var changes []blocks.Change
	for _, at := range blast.Blocks {
		if c := l.Blocks.Column(at.Chunk()); c == nil {
			continue
		} else if c.Entity(at) == nil {
			changes = append(changes, blocks.Change{Pos: at, State: s.table.Fluid(l.stateAt(at)).Block})
		} else if ground.BreakAt(l.Level, at, false, e) { // what it holds falls out
			broken++
		}
	}
	if broken += ground.SetAll(l.Level, changes, true); broken > 0 {
		s.happen(l, block.Middle(blast.Blocks[s.rand.IntN(len(blast.Blocks))]), s.known.dragonBreaks, 0)
	}
}

// meetsDragon reports whether a dragon does not fly through a block.
func (s *Service) meetsDragon(st registry.State) bool {
	return !s.table.Any(st, registry.Air) && !s.known.dragonPasses.has(s.table.Block(st)) && s.table.Fluid(st).Block != st
}
