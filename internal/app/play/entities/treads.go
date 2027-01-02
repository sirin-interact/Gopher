package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func treadOf(e *entity.Entity) *tread {
	if l := LivingOf(e); l != nil {
		return &l.tread
	}
	if v, ok := e.Logic.(vessel); ok {
		return &v.hull().tread
	}
	return nil
}

// goes remembers where somebody is by now, and returns where it was and how far it went, or false when that is unknown.
func (t *tread) goes(to geom.Vec3, now uint64) (was geom.Vec3, flat float64, known bool) {
	was, known = t.last, t.seen+1 == now
	t.last, t.seen = to, now
	return was, math.Hypot(to.X-was.X, to.Z-was.Z), known
}

// stepped adds to the way and reports whether that makes another step.
func (t *tread) stepped(flat float64) bool {
	if t.steps += flat * stepLength; t.steps <= t.next+1 {
		return false
	}
	t.next = math.Floor(t.steps)
	return true
}

// beats adds to the way in the air and reports whether the wings are heard.
func (t *tread) beats(way geom.Vec3) bool {
	if t.beat == 0 {
		t.beat = firstBeat
	}
	if t.air += math.Sqrt(way.Squared()); t.air < t.beat {
		return false
	}
	t.beat = t.air + nextBeat
	return true
}

// rolls tells of a minecart that is on its way, and of a boat that swims or falls into the water.
func (s *Entities) rolls(r *room, e *entity.Entity, t *tread) {
	_, flat, known := t.goes(e.Body.Pos, s.listened)
	x, boat := e.Logic.(*Boat)
	was := t.wet
	t.wet = boat && (x.place == onWater || x.place == underWater)
	if !known || flat > leapLength {
		return
	}
	if t.wet && !was {
		s.treads(r, e, noise.Splash)
	}
	if !t.stepped(flat) || !s.in(r, e) {
		return
	}
	switch x := e.Logic.(type) {
	case *Cart:
		if x.railed || e.Body.OnGround {
			s.treads(r, e, noise.Step)
		}
	case *Boat:
		if x.place == onWater {
			s.treads(r, e, noise.Swim)
		}
	}
}

// treads tells of a movement. Wool below somebody muffles that, and so does a carpet.
func (s *Entities) treads(r *room, e *entity.Entity, what noise.Event) {
	at := e.Body.Pos
	on, _ := r.Blocks.Get(blockAt(at))
	if !s.data.Tagged("minecraft:block", "minecraft:dampens_vibrations", s.data.States[on].Block) {
		on, _ = r.Blocks.Get(trodden(at))
	}
	s.feeling.Noise(r.Level, what, at, e, on)
}

// drops reports whether an item, an orb or a minecart beside rails comes down. In water a minecart does so in silence.
func drops(e *entity.Entity) bool {
	switch x := e.Logic.(type) {
	case *Cart:
		if x.railed || x.wet {
			return false
		}
	case *Item, *Orb:
	default:
		return false
	}
	return e.Next.OnGround && e.Next.Pos.Y < e.Body.Pos.Y
}

// comesDown is the noise of a landing: since 26.4 one bounces on slime, beds and shelf mushrooms, unless one sneaks.
func (s *Entities) comesDown(r *room, e *entity.Entity) noise.Event {
	on, _ := r.Blocks.Get(trodden(e.Body.Pos))
	switch s.data.BlockOf(on).Class {
	case "SlimeBlock", "BedBlock", "ShelfMushroomBlock":
		if !e.Flag(s.known.flags, flagSneaking) && s.data.Version.Data > version263 {
			return noise.Bounce
		}
	}
	return noise.HitGround
}

// resounds reports whether one hears who bounces on a block: shelf mushrooms only, no slime and no beds.
func (s *Entities) resounds(r *room, at geom.BlockPos) bool {
	on, _ := r.Blocks.Get(at)
	return s.data.BlockOf(on).Class == "ShelfMushroomBlock"
}

func (s *Entities) bounceLater(r *room, e *entity.Entity, at geom.BlockPos, dst []tick.Intent) []tick.Intent {
	if _, silent := e.Logic.(*Item); silent {
		return dst
	}
	return append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.bounceHeard(r, at) }})
}

func (s *Entities) bounceHeard(r *room, at geom.BlockPos) {
	s.soundExcept(r.Level, block.Middle(at), "minecraft:block.shelf_mushroom.bounce", sourceBlocks, 1, 1, nil)
}

const leastDrop = 2 * 0.08 * 0.98 // blocks: who falls no farther is not yet faster than gravity alone makes it, and stays down

// springs lets one hear a player bounce that has fallen some blocks. Its client does not tell how fast it is.
func (s *Entities) springs(r *room, e *entity.Entity, fallen float64) {
	if at := trodden(e.Body.Pos); fallen > leastDrop && !e.Flag(s.known.flags, flagSneaking) && s.resounds(r, at) {
		s.bounceHeard(r, at)
	}
}

// trodden is the block that somebody stands on.
func trodden(at geom.Vec3) geom.BlockPos {
	return blockAt(geom.Vec3{X: at.X, Y: at.Y - soleDepth, Z: at.Z})
}
