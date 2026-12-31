package building

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// pen writes the blocks of a piece that is built block by block. Its places count from the corner of the piece, as seen by someone who
// looks to the north: x to the east, z away from him.
type pen struct {
	*job
	in     Box
	facing geom.Face // or Down for a piece without a direction
	pose   structure.Pose
	wood   [4]registry.ID // of blocks that are never replaced, as the wood of a mineshaft
}

func (j *job) pen(h *hall) *pen {
	p := &pen{job: j, in: h.box, facing: h.facing, wood: [4]registry.ID{registry.None, registry.None, registry.None, registry.None}}
	if h.still {
		p.facing = geom.Down
	}
	switch p.facing {
	case geom.South:
		p.pose.Mirror = structure.LeftRight
	case geom.West:
		p.pose = structure.Pose{Mirror: structure.LeftRight, Turn: structure.Clockwise}
	case geom.East:
		p.pose.Turn = structure.Clockwise
	}
	return p
}

// where returns the place in the world.
func (p *pen) where(x, y, z int32) (int32, int32, int32) {
	b := &p.in
	switch p.facing {
	case geom.Down:
		return x, y, z
	case geom.North:
		return b.X0 + x, b.Y0 + y, b.Z1 - z
	case geom.West:
		return b.X1 - z, b.Y0 + y, b.Z0 + x
	case geom.East:
		return b.X0 + z, b.Y0 + y, b.Z0 + x
	}
	return b.X0 + x, b.Y0 + y, b.Z0 + z
}

func (p *pen) get(x, y, z int32) uint16 {
	x, y, z = p.where(x, y, z)
	if !p.box.has(x, y, z) {
		return p.a.Air
	}
	return p.a.Get(x, y, z)
}

func (p *pen) turned(s uint16) uint16 {
	return uint16(p.pose.State(&p.p.Data.Turns, registry.State(s)))
}

func (p *pen) put(s uint16, x, y, z int32) {
	x, y, z = p.where(x, y, z)
	if p.box.has(x, y, z) && !p.kept(p.a.Get(x, y, z)) {
		p.write(p.turned(s), x, y, z)
	}
}

// kept reports whether a block is one of the blocks that a piece never replaces.
func (p *pen) kept(s uint16) bool {
	b := p.a.Block(s)
	for _, w := range p.wood {
		if w != registry.None && w == b {
			return true
		}
	}
	return false
}

// write changes a block. Some of them have to look at their neighbours when the chunk is done.
func (p *pen) write(s uint16, x, y, z int32) {
	p.a.Set(x, y, z, s)
	if p.p.unsure.Has(s) {
		p.a.FitLater(x, y, z)
	}
}

// fill puts a box of blocks, by y, x and z.
func (p *pen) fill(x0, y0, z0, x1, y1, z1 int32, s uint16) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				p.put(s, x, y, z)
			}
		}
	}
}

// shell puts a box with other blocks inside. With keep it leaves air as it is.
func (p *pen) shell(x0, y0, z0, x1, y1, z1 int32, edge, inside uint16, keep bool) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				if keep && p.a.IsAir(p.get(x, y, z)) {
					continue
				}
				if y == y0 || y == y1 || x == x0 || x == x1 || z == z0 || z == z1 {
					p.put(edge, x, y, z)
				} else {
					p.put(inside, x, y, z)
				}
			}
		}
	}
}

func (p *pen) maybe(chance float32, x, y, z int32, s uint16) {
	if p.r.Float() < chance {
		p.put(s, x, y, z)
	}
}

// down fills everything below a place that can be replaced, down to the ground.
func (p *pen) down(s uint16, x, y, z int32) {
	x, y, z = p.where(x, y, z)
	if !p.box.has(x, y, z) {
		return
	}
	for ; p.p.soft.Has(p.a.Get(x, y, z)) && y > p.a.Bottom+1; y-- {
		p.a.Set(x, y, z, s)
	}
}

// chest puts one that looks away from the wall behind it, and reports whether it did.
func (p *pen) chest(x, y, z int32, table string) bool {
	x, y, z = p.where(x, y, z)
	return p.chestAt(x, y, z, table, 0)
}

// chestAt is chest for a place in the world. A state of 0 stands for one that finds its direction.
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

// spawner puts one for a kind of mob.
func (j *job) spawner(x, y, z int32, mob string) {
	j.a.Set(x, y, z, j.p.known.spawner)
	j.a.PutTile(x, y, z, cage(mob))
}

// covered reports whether the place above is below the surface that the land had at first.
func (p *pen) covered(x, y, z int32) bool {
	x, y, z = p.where(x, y+1, z)
	return p.box.has(x, y, z) && y < p.a.Height(feature.FloorOfGround, x, z)
}

func (p *pen) with(s uint16, k block.Property, v int) uint16 {
	return uint16(p.a.Table.With(registry.State(s), k, v))
}

func (p *pen) toward(s uint16, f geom.Face) uint16 {
	return uint16(p.a.Table.Turn(registry.State(s), f))
}
