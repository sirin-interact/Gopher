package world

import (
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Reader reads blocks that are close to each other faster than Blocks. Nobody may add or remove chunks as long as it is used, and
// nobody may change blocks between calls of Row.
type Reader struct {
	blocks Blocks
	world  *World     // nil for other kinds of blocks
	near   [4]visited // by the lowest bit of both coordinates
	sec    *Section   // that Row has read last
	air    uint64     // its index for air in all cells of a word
	airy   bool       // whether it has any
}

type visited struct {
	col   *Column
	at    geom.ChunkPos
	known bool
}

func ReaderOf(b Blocks) Reader {
	w, _ := b.(*World)
	return Reader{blocks: b, world: w}
}

func (r *Reader) column(at geom.ChunkPos) *Column {
	v := &r.near[at.X&1<<1|at.Z&1]
	if !v.known || at != v.at {
		v.at, v.col, v.known = at, r.world.Column(at), true
	}
	return v.col
}

// Get is Blocks.Get.
func (r *Reader) Get(p geom.BlockPos) (registry.State, bool) {
	if r.world == nil {
		return r.blocks.Get(p)
	}
	c := r.column(p.Chunk())
	if c == nil {
		return 0, false
	}
	return c.Get(p.X, p.Y, p.Z), true
}

// Hollow reports whether the section of a block holds nothing but air, as everything above and below the world does. It is false
// where that is not known: in chunks that are not loaded, and for other kinds of blocks.
func (r *Reader) Hollow(p geom.BlockPos) bool {
	if r.world == nil {
		return false
	}
	c := r.column(p.Chunk())
	if c == nil {
		return false
	}
	rel := uint32(p.Y - r.world.minY)
	return rel >= r.world.height || c.Sec[rel>>4+1].NonAir == 0
}

// Dry reports whether there is certainly no fluid between two corners. It looks at whole sections, so it is false for some more places.
func (r *Reader) Dry(from, to geom.BlockPos) bool {
	if r.world == nil {
		return false
	}
	low, high := max(from.Y-r.world.minY, 0)>>4, min(to.Y-r.world.minY, int32(r.world.height)-1)>>4
	for x := from.X >> 4; x <= to.X>>4; x++ {
		for z := from.Z >> 4; z <= to.Z>>4; z++ {
			c := r.column(geom.ChunkPos{X: x, Z: z})
			for i := low; c != nil && i <= high; i++ {
				if c.Sec[i+1].WithFluid != 0 {
					return false
				}
			}
		}
	}
	return true
}

// Found tells what Row has seen.
type Found uint8

const (
	Missing Found = iota // the chunk is not loaded
	Empty                // nothing but air
	Filled               // see the states
)

// Row reads up to most blocks from p on towards the east. It may stop earlier and tells how many it has read, at least one. It
// writes their states only when they are Filled.
func (r *Reader) Row(p geom.BlockPos, most int32, states *[16]registry.State) (n int32, found Found) {
	if r.world == nil {
		s, ok := r.blocks.Get(p)
		if states[0] = s; !ok {
			return 1, Missing
		}
		return 1, Filled
	}
	x := p.X & 15
	n = max(min(most, 16-x), 1)
	c := r.column(p.Chunk())
	if c == nil {
		return n, Missing
	}
	rel := uint32(p.Y - r.world.minY)
	if rel >= r.world.height {
		return n, Empty
	}
	s, m := &c.Sec[rel>>4+1], &r.world.mem
	if s.NonAir == 0 {
		return n, Empty
	}
	i := cell(0, int32(rel), p.Z)
	switch s.Kind {
	case fourBit:
		slot := (*slot4)(m.at(s.Blocks))
		if s != r.sec {
			r.sec, r.airy = s, false
			for k, v := range slot.pal[:min(s.Single, 16)] {
				if v == 0 {
					r.air, r.airy = uint64(k)*0x1111111111111111, true
				}
			}
		}
		w := (*[Volume / 16]uint64)(unsafe.Pointer(&slot.data))[i>>4]
		if r.airy && (w^r.air)>>(4*uint(x))<<(64-4*uint(n)) == 0 {
			return n, Empty
		}
		w >>= 4 * uint(x)
		for k := range n {
			states[k&15] = registry.State(slot.pal[w&15])
			w >>= 4
		}
	case eightBit:
		slot := (*slot8)(m.at(s.Blocks))
		for k, v := range slot.data[i+int(x) : i+int(x+n)] {
			states[k&15] = registry.State(slot.pal[v])
		}
	default:
		for k := range n {
			states[k&15] = registry.State(s.get(m, i+int(x+k)))
		}
	}
	return n, Filled
}
