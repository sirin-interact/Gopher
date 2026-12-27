package publish

import (
	"cmp"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	minView = 2
	maxView = 32
)

// area is what a client gets of a level: a square of chunks without its corners.
type area struct {
	center geom.ChunkPos
	radius int32 // 0 for nothing
}

func (a area) has(p geom.ChunkPos) bool {
	x, z := int64(max(0, abs(p.X-a.center.X)-1)), int64(max(0, abs(p.Z-a.center.Z)-1))
	return x*x+z*z < int64(a.radius)*int64(a.radius)
}

// atEdge reports whether a chunk of the area has a neighbour outside of it.
func (a area) atEdge(p geom.ChunkPos) bool {
	for z := p.Z - 1; z <= p.Z+1; z++ {
		for x := p.X - 1; x <= p.X+1; x++ {
			if !a.has(geom.ChunkPos{X: x, Z: z}) {
				return true
			}
		}
	}
	return false
}

func (a area) each(f func(geom.ChunkPos)) {
	for z := a.center.Z - a.radius; z <= a.center.Z+a.radius; z++ {
		for x := a.center.X - a.radius; x <= a.center.X+a.radius; x++ {
			if p := (geom.ChunkPos{X: x, Z: z}); a.has(p) {
				f(p)
			}
		}
	}
}

// inOrder lists the chunks of an area around 0, 0, the closest ones first.
func inOrder(radius int32) (list []geom.ChunkPos) {
	area{radius: radius}.each(func(p geom.ChunkPos) { list = append(list, p) })
	slices.SortStableFunc(list, func(a, b geom.ChunkPos) int { return cmp.Compare(a.X*a.X+a.Z*a.Z, b.X*b.X+b.Z*b.Z) })
	return list
}

func distance(a, b geom.ChunkPos) int32 { return max(abs(a.X-b.X), abs(a.Z-b.Z)) }

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// chunkSet holds chunks that lie so close together that their low coordinate bits tell them apart.
type chunkSet struct {
	side int32
	bits bitSet
}

func newChunkSet(radius int32) chunkSet {
	side := int32(1) << bits.Len32(uint32(2*radius+1))
	return chunkSet{side, make(bitSet, (side*side+63)/64)}
}

func (s *chunkSet) index(p geom.ChunkPos) uint32 {
	return uint32((p.Z&(s.side-1))*s.side + p.X&(s.side-1))
}

func (s *chunkSet) has(p geom.ChunkPos) bool { return s.bits.has(s.index(p)) }
func (s *chunkSet) add(p geom.ChunkPos)      { s.bits.add(s.index(p)) }
func (s *chunkSet) remove(p geom.ChunkPos)   { s.bits.remove(s.index(p)) }

type bitSet []uint64

func (s bitSet) has(i uint32) bool { return s[i/64]>>(i%64)&1 != 0 }
func (s bitSet) add(i uint32)      { s[i/64] |= 1 << (i % 64) }
func (s bitSet) remove(i uint32)   { s[i/64] &^= 1 << (i % 64) }

// grown returns the set with room for n entries.
func (s bitSet) grown(n int) bitSet {
	words := (n + 63) / 64
	if words <= len(s) {
		return s
	}
	return append(s, make(bitSet, max(words, 2*len(s))-len(s))...)
}
