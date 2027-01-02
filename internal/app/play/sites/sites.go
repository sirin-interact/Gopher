// Package sites shows levels to the conditions of loot tables and predicates.
package sites

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Site is a level as conditions see it.
type Site struct {
	*tick.Level
	Data *registry.Data
}

var _ loot.Site = Site{}

func (s Site) Block(p geom.BlockPos) (registry.State, bool) { return s.Blocks.Get(p) }

func (s Site) Biome(p geom.BlockPos) registry.ID {
	c := s.Blocks.Column(p.Chunk())
	if c == nil || !s.Inside(p.Y) {
		return registry.None
	}
	return c.Biome(p.X, p.Y, p.Z)
}

var _ loot.Bounded = Site{}

func (s Site) Inside(y int32) bool { return y >= s.Dim.MinY && y < s.Dim.MinY+16*s.Dim.Sections }

// Ends returns what the usual generator fills. It leaves the upper half of the Nether and of the End empty.
func (s Site) Ends() (bottom, top, sea int32) {
	switch s.Dim.Key {
	case "minecraft:the_nether":
		return 0, 128, 32
	case "minecraft:the_end":
		return 0, 128, 0
	}
	return s.Dim.MinY, s.Dim.MinY + 16*s.Dim.Sections, 63
}

func (s Site) Surface(kind string, x, z int32) (y int32, ok bool) {
	c := s.Blocks.Column(geom.BlockPos{X: x, Z: z}.Chunk())
	if c == nil {
		return 0, false
	}
	return c.Height(heightMaps[kind], x, z), true
}

var heightMaps = map[string]uint8{
	"WORLD_SURFACE": world.WorldSurface, "OCEAN_FLOOR": world.OceanFloor, "MOTION_BLOCKING": world.MotionBlocking, "MOTION_BLOCKING_NO_LEAVES": world.MotionBlockingNoLeaves,
}

func (s Site) Dimension() key.Key { return s.Dim.Key }

// Place returns the level.
func (s Site) Place() *tick.Level { return s.Level }

const smokeRises = 5 // blocks above a campfire

// Smokey looks for a burning campfire below. Smoke gets through one solid block, if that lies right on the campfire.
func (s Site) Smokey(p geom.BlockPos) bool {
	covered := false
	for range smokeRises {
		p.Y--
		state, ok := s.Blocks.Get(p)
		if !ok {
			return false
		}
		b := s.Data.BlockOf(state)
		if b.Class == "CampfireBlock" {
			if lit, _ := b.Value(state, "lit"); lit == "true" {
				return true
			}
		}
		if covered {
			return false
		}
		switch b.Class {
		case "CarpetBlock", "WoolCarpetBlock", "MossyCarpetBlock", "WeatheringCopperGrateBlock", "WaterloggedTransparentBlock":
		default:
			covered = slices.ContainsFunc(s.Data.Shapes[s.Data.States[state].Collision], inTheMiddle)
		}
	}
	return false
}

// inTheMiddle tells the walls that smoke meets from those beside it, such as an open trapdoor.
func inTheMiddle(b geom.AABB) bool {
	return b.Min.X < 0.5 && b.Max.X > 0.5 && b.Min.Z < 0.5 && b.Max.Z > 0.5
}

const structures = "minecraft:worldgen/structure"

// Within reports whether a piece of one of some structures is at a place.
func (s Site) Within(p geom.BlockPos, ids []registry.ID) bool {
	r := s.Data.Reg[structures]
	return r != nil && len(ids) > 0 && len(world.RuinsAt(s.Blocks, p, func(name string) bool {
		return slices.Contains(ids, r.ID(key.Key(name)))
	})) > 0
}
