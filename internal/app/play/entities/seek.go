package entities

import (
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
	here, best := blockAt(t.b.Pos), int32(1<<31-1)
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
							if far < best && isOne(wants, c.Get(x, y, z)) && !slices.Contains(skip, p) {
								best, at, found = far, p, true
							}
						}
					}
				}
			}
		}
	}
	return at, found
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
