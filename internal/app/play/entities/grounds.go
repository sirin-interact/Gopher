package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Rules for places where beings appear by themselves. They get the dice by value, so that the ones of the caller stay off the heap.

func inTheDark(w *worker, d dice, at geom.BlockPos) bool { return w.gloomy(&d, at) }

func underTheSky(w *worker, d dice, at geom.BlockPos) bool {
	return w.room.Open(at) && w.gloomy(&d, at)
}

// onBlocks lets animals appear on the blocks of a tag.
func onBlocks(tag key.Key) func(*worker, dice, geom.BlockPos) bool {
	return func(w *worker, _ dice, at geom.BlockPos) bool { return w.greets(at, tag) }
}

const (
	pleasant            = 12 // the light from which on animals appear away from grass and mycelium
	usualGround key.Key = "minecraft:animals_spawnable_on"
)

// greets reports whether an animal may appear on the blocks of a tag. On grass and mycelium it needs a place that the sky or a lamp reaches,
// whatever the time is, and elsewhere light enough right now. Trial spawners ask less.
func (w *worker) greets(at geom.BlockPos, tag key.Key) bool {
	if !w.stands(at, tag) {
		return false
	}
	if lit := w.room.shine(at) > animalLight; !lit || w.trial {
		return w.trial && (lit || tag == usualGround)
	}
	return w.invites(at)
}

// invites reports whether a place is one that animals like: on grass or in the light.
func (w *worker) invites(at geom.BlockPos) bool {
	below, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
	return w.s.pasture[w.s.data.States[below].Block] || w.room.brightness(at) >= pleasant
}

func (w *worker) stands(at geom.BlockPos, tag key.Key) bool {
	below, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
	return w.s.data.Tagged(blocks, tag, w.s.data.States[below].Block)
}

func (w *worker) wet(at geom.BlockPos) bool {
	state, _ := w.room.Blocks.Get(at)
	return w.s.shapes.Water(state)
}

// soaked reports whether the feet of somebody are in water. In a boat they stay dry.
func (w *worker) soaked(o *entity.Entity) bool {
	_, rows := entityLogic[*Boat](w.room.ents.ByID(o.Vehicle))
	return !rows && w.wet(blockAt(o.Body.Pos))
}

// lamps returns the light of blocks at a place.
func (w *worker) lamps(at geom.BlockPos) uint8 {
	c := w.room.Blocks.Column(at.Chunk())
	if c == nil || !c.LightValid {
		return 15
	}
	return c.LightAt(world.Glow, at.X, at.Y, at.Z)
}

// lonely reports whether no player is within some blocks.
func (w *worker) lonely(at geom.BlockPos, reach float64) bool {
	for _, p := range w.room.players {
		if p.Mode != Spectator && between(p.Body.Pos, middle(at)) < reach*reach {
			return false
		}
	}
	return true
}

// floats reports whether the blocks at a place let a type float there that lives in a fluid.
func (s *Entities) floats(r *room, kind registry.ID, at geom.BlockPos) bool {
	fits := s.shapes.Water
	switch s.data.Entities[kind].Placement {
	case "in_water":
	case "in_lava":
		fits = s.shapes.Lava
	default:
		return false
	}
	if state, _ := r.Blocks.Get(at); !fits(state) {
		return false
	}
	above, _ := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y + 1, Z: at.Z})
	return s.data.States[above].Flags&registry.FullCollision == 0
}

// strewn is a place next to a being for others that come with it.
func (s *Entities) strewn(r *room, e *entity.Entity, size entity.Size, side int32) (geom.Vec3, bool) {
	at := e.Body.Pos
	at.X += float64(s.rand.Int32N(2*side+1) - side)
	at.Z += float64(s.rand.Int32N(2*side+1) - side)
	for _, up := range [...]float64{0, 1, -1} {
		to := geom.Vec3{X: at.X, Y: at.Y + up, Z: at.Z}
		if y := r.floorBelow(s, to); y > at.Y-2 {
			to.Y = y
			if r.space.Free(size.At(to), entity.Stance{}) {
				return to, true
			}
		}
	}
	return at, false
}
