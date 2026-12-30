package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// seek finds the closest block with one of some sorted states, up to side blocks away sideways and up blocks above and below.
func (t *thought) seek(side, up int32, wants []registry.State) (at geom.BlockPos, found bool) {
	return t.seekBut(side, up, wants, nil)
}

// seekBut is seek that skips some places.
func (t *thought) seekBut(side, up int32, wants []registry.State, skip []geom.BlockPos) (at geom.BlockPos, found bool) {
	return t.seekFrom(blockAt(t.b.Pos), side, up, wants, func(p geom.BlockPos) bool { return !slices.Contains(skip, p) })
}

// seekFrom is seek around another place, for blocks that also fit.
func (t *thought) seekFrom(here geom.BlockPos, side, up int32, wants []registry.State, fits func(geom.BlockPos) bool) (at geom.BlockPos, found bool) {
	best := int32(math.MaxInt32)
	t.around(here, side, up, best, wants, func(p geom.BlockPos, far int32) int32 {
		if fits(p) {
			best, at, found = far, p, true
		}
		return best
	})
	return at, found
}

// anyOf finds one of the blocks up to so many blocks away, each of them as likely as the others.
func (t *thought) anyOf(reach int32, wants []registry.State) (at geom.BlockPos, found bool) {
	n, most := int32(0), reach*reach+1
	t.around(blockAt(t.b.Pos), reach, reach, most, wants, func(p geom.BlockPos, _ int32) int32 {
		if n++; t.m.mind.dice.below(n) == 0 {
			at, found = p, true
		}
		return most
	})
	return at, found
}

// around shows see the blocks with one of some sorted states in a box, and the squares of their distances, which are below most. see
// returns what they have to be below from then on.
func (t *thought) around(here geom.BlockPos, side, up, most int32, wants []registry.State, see func(p geom.BlockPos, far int32) int32) {
	low, high := geom.BlockPos{X: here.X - side, Y: here.Y - up, Z: here.Z - side}, geom.BlockPos{X: here.X + side, Y: here.Y + up, Z: here.Z + side}
	for cx := low.X >> 4; cx <= high.X>>4; cx++ {
		for cz := low.Z >> 4; cz <= high.Z>>4; cz++ {
			c := t.w.room.Blocks.Column(geom.ChunkPos{X: cx, Z: cz})
			if c == nil {
				continue
			}
			bottom := c.Dim.MinY
			for i := max(low.Y-bottom, 0) >> 4; i <= (high.Y-bottom)>>4 && i < c.Dim.Sections; i++ {
				if !mayHold(c.Blocks(int(i)+1), wants) {
					continue
				}
				base := bottom + i<<4
				for y := max(low.Y, base); y <= min(high.Y, base+15); y++ {
					for z := max(low.Z, cz<<4); z <= min(high.Z, cz<<4+15); z++ {
						for x := max(low.X, cx<<4); x <= min(high.X, cx<<4+15); x++ {
							dx, dy, dz := x-here.X, y-here.Y, z-here.Z
							p, far := geom.BlockPos{X: x, Y: y, Z: z}, dx*dx+dy*dy+dz*dz
							if far < most && isOne(wants, c.Get(x, y, z)) {
								most = see(p, far)
							}
						}
					}
				}
			}
		}
	}
}

// mayHold reports whether a section may contain one of the given states.
func mayHold(p world.Packed, wants []registry.State) bool {
	switch {
	case p.Bits == 0:
		return isOne(wants, registry.State(p.Single))
	case p.Palette == nil:
		return true
	}
	return slices.ContainsFunc(p.Palette, func(v uint16) bool { return isOne(wants, registry.State(v)) })
}

func isOne(sorted []registry.State, s registry.State) bool {
	_, ok := slices.BinarySearch(sorted, s)
	return ok
}

// statesOf returns all states of the blocks that fit, sorted. It is for the start, not for a tick.
func (s *Entities) statesOf(fits func(b *registry.Block, id registry.ID) bool) (list []registry.State) {
	for i := range s.data.Blocks {
		if b := &s.data.Blocks[i]; fits(b, registry.ID(i)) {
			for v := b.First; v < b.First+b.Count(); v++ {
				list = append(list, v)
			}
		}
	}
	slices.Sort(list)
	return list
}
