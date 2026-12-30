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
	dragonBody:     {size: entity.Size{Width: 5, Height: 3}, ahead: -0.5},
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

func dragonYaw(way geom.Vec3) float32 { return yawOf(times(way, -1)) }

// dragonBends is how far the head and the neck of a dragon stay behind for each degree that it turns in a tick.
const dragonBends = 0.1 * 180 / math.Pi

// dragonParts writes the boxes of all parts into a list, which it makes when there is none. turns is what it has turned
// in the last tick.
func dragonParts(b *entity.Body, turns float32, to []geom.AABB) []geom.AABB {
	if len(to) != len(dragonLimbs) {
		to = make([]geom.AABB, len(dragonLimbs))
	}
	x, z := dragonAhead(b.Rot.Yaw - dragonBends*turns)
	for i, p := range dragonLimbs {
		if i == dragonBody {
			x, z = dragonAhead(b.Rot.Yaw)
		}
		to[i] = p.size.At(plus(b.Pos, geom.Vec3{X: x*p.ahead - z*p.side, Y: p.up, Z: z*p.ahead + x*p.side}))
	}
	return to
}

// shapeDragon puts the parts of a dragon where it is, and returns them.
func (s *Service) shapeDragon(l *land, e *entity.Entity) []geom.AABB {
	mob := e.Logic.(*entities.Mob)
	mob.Parts = dragonParts(&e.Body, l.dragons.mind(e).turns, mob.Parts)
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
	s.strikeDragon(p, e)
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
	dragonHurls   = 2 // blocks per tick, at most
	dragonLifts   = 0.2
)

// touchDragon hurts and throws those who get in its way, unless it was hurt just before.
func (s *Service) touchDragon(l *land, e *entity.Entity, phase int32) {
	mob, ents, parts := e.Logic.(*entities.Mob), s.env.Entities(), s.shapeDragon(l, e)
	if mob.Pause() > mob.MostPause()/2 {
		return
	}
	src := entities.Source{Type: ents.Damage("minecraft:mob_attack").Type, By: e}
	var wings, front [2]geom.AABB
	for i := range 2 {
		wings[i], front[i] = entity.Grow(parts[dragonWing+i], 4, 2, 4), entity.Grow(parts[dragonHead+i], 1, 1, 1)
		wings[i].Min.Y, wings[i].Max.Y = wings[i].Min.Y-2, wings[i].Max.Y-2
	}
	middle := e.Body.Pos
	for _, o := range s.dragonVictims(l, wings) {
		if !s.lives(l, e) {
			return
		}
		if s.here(l, o) && !dragonRests(phase) {
			ents.Hurt(o, src, dragonWingHit)
		}
		if !s.here(l, o) {
			continue
		}
		way := minus(o.Body.Pos, middle)
		way.Y = 0
		if far := length(way); far > 0 {
			way = times(way, min(dragonGust/far, dragonHurls)/far)
		}
		force := length(way)
		way.Y = dragonLifts
		ents.Fling(o, e, entities.ShovedAside, force, way)
	}
	for _, o := range s.dragonVictims(l, front) {
		if !s.lives(l, e) {
			return
		}
		if s.here(l, o) {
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

// crashDragon breaks the blocks that its head, neck and body run into.
func (s *Service) crashDragon(l *land, e *entity.Entity) {
	if !s.rule(l, "minecraft:mob_griefing") {
		return
	}
	var list []geom.BlockPos
	for _, b := range s.shapeDragon(l, e)[dragonHead : dragonBody+1] {
		from, to := block.At(b.Min), block.At(b.Max)
		for x := from.X; x <= to.X; x++ {
			for y := from.Y; y <= to.Y; y++ {
				for z := from.Z; z <= to.Z; z++ {
					at := geom.BlockPos{X: x, Y: y, Z: z}
					if s.dragonBreaks(l.stateAt(at)) && !slices.Contains(list, at) {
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

func (s *Service) dragonBreaks(st registry.State) bool {
	if s.table.Any(st, registry.Air) {
		return false
	}
	kind := s.table.Block(st)
	return !s.known.dragonProof.has(kind) && !s.known.dragonPasses.has(kind) && s.table.Fluid(st).Block != st
}
