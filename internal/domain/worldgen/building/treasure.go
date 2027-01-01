package building

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// place lets the chest sink from the floor of the sea, or from the beach, until it lies on rock. The ground closes over it: a side that is
// open gets the block that was there before, or sand where that was water, and rock where nothing would hold it. All of that was measured
// from 160 chests of the game.
func (p treasurePiece) place(j *job) {
	a, x, z := j.a, p.at.X, p.at.Z
	if !j.box.has(x, a.Bottom+1, z) {
		return
	}
	open := func(s uint16) bool { return a.IsAir(s) || a.Fluid(s).Amount > 0 }
	y := a.Height(feature.FloorOfGround, x, z)
	for y > a.Bottom && !j.p.rocks.Has(a.Get(x, y-1, z)) {
		y--
	}
	if y <= a.Bottom {
		return
	}
	rock, cover := a.Get(x, y-1, z), a.Get(x, y, z)
	if open(cover) {
		cover = j.p.known.sand
	}
	for f := geom.Up; f <= geom.East; f++ {
		n := block.Next(geom.BlockPos{X: x, Y: y, Z: z}, f)
		if !open(a.Get(n.X, n.Y, n.Z)) {
			continue
		}
		if f != geom.Up && open(a.Get(n.X, n.Y-1, n.Z)) {
			a.Set(n.X, n.Y, n.Z, rock)
		} else {
			a.Set(n.X, n.Y, n.Z, cover)
		}
	}
	j.chestAt(x, y, z, "minecraft:chests/buried_treasure", 0)
}

// chestAt puts a chest that looks away from the wall behind it, and reports whether it did. A state of 0 stands for one that finds its direction.
func (j *job) chestAt(x, y, z int32, table string, s uint16) bool {
	if !j.box.has(x, y, z) || j.p.chests.Has(j.a.Get(x, y, z)) {
		return false
	}
	if s == 0 {
		s = j.chestFor(x, y, z)
	}
	j.a.Set(x, y, z, s)
	return j.loot(geom.BlockPos{X: x, Y: y, Z: z}, table)
}
