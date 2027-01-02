package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The orders and conditions here are those of the game, asked with some 1400 beds and anchors among random blocks in 1.21.11 and 26.4.1.

// BesideBed returns where somebody gets up from a bed or comes back to life there, looking at its head. The way goes around the bed, from beside the
// head on the side to which the yaw does not point, and ends on the bed itself. ok is false when there is no room.
func (s *Entities) BesideBed(level int16, bed Bed, yaw float32) (at geom.Vec3, rot geom.Rot, ok bool) {
	ahead := geom.BlockPos{X: bed.Head.X - bed.Foot.X, Z: bed.Head.Z - bed.Foot.Z}
	side := geom.BlockPos{X: -ahead.Z, Z: ahead.X} // on the right of who looks along the bed
	const upright = 1e-6                           // below this the yaw is a right angle
	if sin, cos := math.Sincos(float64(yaw) * math.Pi / 180); cos*float64(side.Z)-sin*float64(side.X) > upright {
		side = geom.BlockPos{X: -side.X, Z: -side.Z}
	}
	cells := make([]geom.BlockPos, 0, 12)
	for _, c := range [...][2]int32{{0, 1}, {-1, 1}, {-2, 1}, {-2, 0}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 0}, {-1, 0}} {
		cells = append(cells, block.Add(bed.Head, c[0]*ahead.X+c[1]*side.X, 0, c[0]*ahead.Z+c[1]*side.Z))
	}
	return s.standsIn(level, cells, bed.Head)
}

// BesideAnchor is BesideBed for a respawn anchor. One comes back on the same height, or else below or above, and at last on top of it.
func (s *Entities) BesideAnchor(level int16, anchor geom.BlockPos) (at geom.Vec3, rot geom.Rot, ok bool) {
	cells := make([]geom.BlockPos, 0, 25)
	for _, up := range [...]int32{0, -1, 1} {
		for _, c := range [...][2]int32{{0, -1}, {-1, 0}, {0, 1}, {1, 0}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
			cells = append(cells, block.Add(anchor, c[0], up, c[1]))
		}
	}
	return s.standsIn(level, append(cells, block.Add(anchor, 0, 1, 0)), anchor)
}

// standsIn returns the first place where a player can stand, and only when there is no other one where it hurts.
func (s *Entities) standsIn(level int16, cells []geom.BlockPos, sees geom.BlockPos) (at geom.Vec3, rot geom.Rot, ok bool) {
	r := s.rooms[level]
	size, _ := s.Types.Size(s.known.player, s.known.standing, false)
	for _, hurts := range [...]bool{false, true} {
		for _, c := range cells {
			if at, ok = s.standsAt(r, size, c, hurts); ok {
				to := middle(sees)
				yaw := math.Atan2(to.Z-at.Z, to.X-at.X)*180/math.Pi - 90
				if yaw < -180 {
					yaw += 360
				}
				return at, geom.Rot{Yaw: float32(yaw)}, true
			}
		}
	}
	return at, rot, false
}

func (s *Entities) standsAt(r *room, size entity.Size, p geom.BlockPos, hurts bool) (geom.Vec3, bool) {
	at := middle(p)
	here, _ := r.Blocks.Get(p)
	head, _ := r.Blocks.Get(block.Next(p, geom.Up))
	below, _ := r.Blocks.Get(block.Next(p, geom.Down))
	bars := func(b registry.State) bool {
		return s.data.Tagged(blocks, "minecraft:invalid_spawn_inside", s.data.States[b].Block)
	}
	if !hurts && s.stings(r, here, p) || bars(here) || bars(head) {
		return at, false
	}
	floor := s.floorOn(here)
	if floor <= 0 {
		if floor = s.floorOn(below) - 1; floor < 0 || !hurts && s.touchOf(below).kind == hot {
			return at, false
		}
	}
	at.Y += float64(floor)
	return at, floor < 1 && r.space.Free(size.At(at), entity.Stance{})
}

func (s *Entities) touchOf(b registry.State) *touch { return &s.touches[s.data.States[b].Block] }

// floorOn is how high somebody stands on a block. Nobody does on what one climbs.
func (s *Entities) floorOn(b registry.State) float32 {
	if t := s.touchOf(b); t.climbs || t.lid && s.property(b, "open") == "true" {
		return 0
	}
	return s.terrain.Top(b)
}

// stings reports whether a block hurts who stands in it.
func (s *Entities) stings(r *room, b registry.State, p geom.BlockPos) bool {
	switch s.touchOf(b).kind {
	case bush, snow, flame, spines, wilts:
		return true
	case embers:
		return s.property(b, "lit") == "true"
	}
	_, lava := r.space.Fluids(b, p)
	return lava > 0
}

// Forced returns where somebody comes back at a place that needs no bed. ok is false when a block is in the way.
func (s *Entities) Forced(level int16, p geom.BlockPos) (at geom.Vec3, ok bool) {
	r := s.rooms[level]
	for _, q := range [...]geom.BlockPos{p, block.Next(p, geom.Up)} {
		if b, _ := r.Blocks.Get(q); s.data.States[b].Flags&(registry.Solid|registry.Liquid) != 0 && !slices.Contains(roomy, s.data.BlockOf(b).Class) {
			return at, false
		}
	}
	at = middle(p)
	at.Y += 0.1
	return at, true
}

// roomy are the blocks that count as solid and still leave room for a player.
var roomy = []string{"StandingSignBlock", "WallSignBlock", "CeilingHangingSignBlock", "WallHangingSignBlock", "BannerBlock", "WallBannerBlock", "PressurePlateBlock", "WeightedPressurePlateBlock"}
