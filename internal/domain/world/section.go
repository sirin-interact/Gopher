package world

import (
	"fmt"
	"math/bits"
	"slices"
	"sync"
	"unsafe"
)

const (
	uniform = iota
	fourBit
	eightBit
	direct
)

// A full palette with at most this many live entries is compacted instead of moving to the next wider class.
const (
	keepFour  = 12
	keepEight = 224
)

func hashState(v uint16) uint32 { return uint32(v) * 0x9E3779B1 >> 23 }

// get needs 0 <= i < Volume. It relies on slot4 and slot8: indexes of 4 or 8 bits, then the palette at 1024<<Kind.
func (s *Section) get(m *memory, i int) uint16 {
	kind := s.Kind
	if kind == uniform {
		return s.Single
	}
	p := unsafe.Add(m.base, uintptr(s.Blocks)<<refShift)
	if kind == direct {
		return *(*uint16)(unsafe.Add(p, 2*i))
	}
	k := *(*uint8)(unsafe.Add(p, i>>(kind&1)))
	if kind == fourBit {
		k = k >> (i & 1 * 4) & 15
	}
	return *(*uint16)(unsafe.Add(p, 1024<<(kind&3)+2*int(k)))
}

// set fails only when a wider slot is needed and there is no memory for it. r may be nil and hears of it before more than one
// write is needed.
func (s *Section) set(m *memory, r *row, i int, v uint16) (old uint16, ok bool) {
	i &= Volume - 1
	for {
		switch s.Kind {
		case uniform:
			if s.Single == v {
				return v, true
			}
			// Nobody sees the new slot before v gets into its palette.
			if !s.splitUniform(m) {
				return s.Single, false
			}
		case fourBit:
			p := (*slot4)(m.at(s.Blocks))
			shift := uint(i&1) * 4
			cell := &p.data[i>>1]
			old = p.pal[*cell>>shift&15]
			if old == v {
				return old, true
			}
			n := int(s.Single)
			k := 0
			for k < n && k < 16 && p.pal[k] != v {
				k++
			}
			if k == n {
				r.begin()
				if n == 16 {
					if !s.makeRoomFour(m) {
						return old, false
					}
					continue
				}
				p.pal[n&15] = v
				s.Single++
			}
			*cell = *cell&^(15<<shift) | uint8(k)<<shift
			return old, true
		case eightBit:
			p := (*slot8)(m.at(s.Blocks))
			cell := &p.data[i]
			old = p.pal[*cell]
			if old == v {
				return old, true
			}
			k, h := p.find(v)
			if h >= 0 {
				r.begin()
				if s.Single == 256 {
					if !s.makeRoomEight(m) {
						return old, false
					}
					continue
				}
				k = uint8(s.Single)
				p.pal[k] = v
				p.hash[h&511] = k
				s.Single++
			}
			*cell = k
			return old, true
		default:
			cell := &(*slot16)(m.at(s.Blocks))[i]
			old = *cell
			*cell = v
			return old, true
		}
	}
}

// find returns the palette index of v, or the free hash position for it. Entry 0 is never in the hash.
func (p *slot8) find(v uint16) (index uint8, free int) {
	h := hashState(v)
	for {
		k := p.hash[h&511]
		if p.pal[k] == v {
			return k, -1
		}
		if k == 0 {
			return 0, int(h & 511)
		}
		h++
	}
}

func (p *slot8) rehash(n int) {
	clear(p.hash[:])
	for k := 1; k < n; k++ {
		h := hashState(p.pal[k])
		for p.hash[h&511] != 0 {
			h++
		}
		p.hash[h&511] = uint8(k)
	}
}

func (s *Section) splitUniform(m *memory) bool {
	r := m.slots.Alloc(Slot4)
	if r == 0 {
		return false
	}
	p := (*slot4)(m.at(r))
	clear(p.data[:])
	p.pal[0] = s.Single
	s.Blocks, s.Kind, s.Single = r, fourBit, 1
	return true
}

func (p *slot4) live() (mask uint16) {
	for _, w := range (*[256]uint64)(unsafe.Pointer(&p.data)) {
		if w == w&15*0x1111111111111111 {
			mask |= 1 << (w & 15)
			continue
		}
		for range 16 {
			mask |= 1 << (w & 15)
			w >>= 4
		}
	}
	return mask
}

// layersWith has a bit for each layer in which entry k of the palette is used, the lowest layer first.
func (p *slot4) layersWith(k int) (layers uint16) {
	const ones = 0x1111111111111111
	words := (*[16][16]uint64)(unsafe.Pointer(&p.data))
	for y := range words {
		found := uint64(0) // the highest bit of a cell, where the entry is
		for _, w := range &words[y] {
			w ^= uint64(k) * ones
			found |= (w - ones) &^ w
		}
		if found&(ones<<3) != 0 {
			layers |= 1 << y
		}
	}
	return layers
}

func (p *slot8) live(seen *[256]uint8) (n int) {
	for _, k := range p.data {
		seen[k] = 1
	}
	for _, b := range seen {
		n += int(b)
	}
	return n
}

func (s *Section) dropDeadFour(p *slot4, live uint16) {
	var moved [16]uint8
	n := uint8(0)
	for ; live != 0; live &= live - 1 {
		k := bits.TrailingZeros16(live) & 15
		moved[k] = n
		p.pal[n&15] = p.pal[k]
		n++
	}
	var pairs [256]uint8
	for i := range pairs {
		pairs[i] = moved[i>>4]<<4 | moved[i&15]
	}
	for i, b := range p.data {
		p.data[i] = pairs[b]
	}
	s.Single = uint16(n)
}

func (s *Section) dropDeadEight(p *slot8, seen *[256]uint8) {
	var moved [256]uint8
	n := 0
	for k, used := range seen {
		if used != 0 {
			moved[k] = uint8(n)
			p.pal[n&255] = p.pal[k]
			n++
		}
	}
	for i, k := range p.data {
		p.data[i] = moved[k]
	}
	p.rehash(n)
	s.Single = uint16(n)
}

func (s *Section) makeRoomFour(m *memory) bool {
	p := (*slot4)(m.at(s.Blocks))
	if live := p.live(); bits.OnesCount16(live) <= keepFour {
		s.dropDeadFour(p, live)
		return true
	}
	r := m.slots.Alloc(Slot8)
	if r == 0 {
		return false
	}
	q := (*slot8)(m.at(r))
	wide := (*[512]uint64)(unsafe.Pointer(&q.data))
	for i, w := range (*[512]uint32)(unsafe.Pointer(&p.data)) {
		x := uint64(w)
		x = (x | x<<16) & 0x0000FFFF0000FFFF
		x = (x | x<<8) & 0x00FF00FF00FF00FF
		wide[i] = (x | x<<4) & 0x0F0F0F0F0F0F0F0F
	}
	copy(q.pal[:16], p.pal[:])
	q.rehash(16)
	m.slots.Free(s.Blocks)
	s.Blocks, s.Kind = r, eightBit
	return true
}

func (s *Section) makeRoomEight(m *memory) bool {
	p := (*slot8)(m.at(s.Blocks))
	var seen [256]uint8
	if p.live(&seen) <= keepEight {
		s.dropDeadEight(p, &seen)
		return true
	}
	r := m.slots.Alloc(Slot16)
	if r == 0 {
		return false
	}
	q := (*slot16)(m.at(r))
	for i, k := range p.data {
		q[i] = p.pal[k]
	}
	m.slots.Free(s.Blocks)
	s.Blocks, s.Kind, s.Single = r, direct, 0
	return true
}

// scratch assigns palette indexes while a section is built. index is all zero between uses.
type scratch struct {
	index [maxStates]uint16
	pal   [Volume]uint16
	count [Volume]uint16
	cells [Volume]uint16
}

var scratches = sync.Pool{New: func() any { return new(scratch) }}

// palette writes the kinds of cells into pal as they come, and how many there are of each into count. In land equal cells mostly come one after the other, so it counts such stretches and not every cell:
// a third to nine tenths less time for 1,664 sections of land, with every number of kinds. Cells that somebody throws dice for take up to 70 % longer this way, but there was no such section.
func (sc *scratch) palette(cells []uint16) (n int) {
	type part [64]uint16
	for from := 0; from < len(cells); {
		v, to := cells[from], from+1
		for to < len(cells) && cells[to] == v {
			if to++; to-from == longStretch {
				// The next ones belong to it as long as each equals the one before it.
				for to+len(part{}) <= len(cells) && *(*part)(cells[to:]) == *(*part)(cells[to-1:]) {
					to += len(part{})
				}
			}
		}
		k := sc.index[v]
		if k == 0 {
			sc.pal[n&(Volume-1)] = v
			sc.count[n&(Volume-1)] = 0
			n++
			k = uint16(n)
			sc.index[v] = k
		}
		sc.count[(k-1)&(Volume-1)] += uint16(to - from)
		from = to
	}
	return n
}

// longStretch is how many equal cells say that more will follow.
const longStretch = 16

func (sc *scratch) done(n int) {
	for _, v := range sc.pal[:n] {
		sc.index[v] = 0
	}
}

func (s *Section) freeBlocks(m *memory) {
	if s.Kind != uniform {
		m.slots.Free(s.Blocks)
	}
	s.Blocks, s.Kind, s.Single = 0, uniform, 0
}

// widthFor is the narrowest class for n block states.
func widthFor(n int) (kind uint8, class Class) {
	switch {
	case n == 1:
		return uniform, 0
	case n <= 16:
		return fourBit, Slot4
	case n <= 256:
		return eightBit, Slot8
	}
	return direct, Slot16
}

// fill replaces all blocks and counters. row may be nil and hears of it before it can be seen, and not at all when it fails.
func (s *Section) fill(m *memory, row *row, cells *[Volume]uint16) error {
	sc := scratches.Get().(*scratch)
	defer scratches.Put(sc)
	n := sc.palette(cells[:])
	defer sc.done(n)
	if v := slices.Max(sc.pal[:n]); int(v) >= m.states.count {
		return fmt.Errorf("world: unknown block state %d", v)
	}
	kind, class := widthFor(n)
	r := Ref(0)
	if kind != uniform {
		if r = m.slots.Alloc(class); r == 0 {
			return ErrFull
		}
	}
	single := uint16(n)
	switch kind {
	case uniform:
		single = cells[0]
	case fourBit:
		p := (*slot4)(m.at(r))
		copy(p.pal[:], sc.pal[:n])
		pack4(&p.data, cells, &sc.index)
	case eightBit:
		p := (*slot8)(m.at(r))
		copy(p.pal[:], sc.pal[:n])
		pack8(&p.data, cells, &sc.index)
		p.rehash(n)
	case direct:
		single = 0
		*(*slot16)(m.at(r)) = *cells
	}
	row.begin() // not earlier, because whoever reads meanwhile would have to wait for all that
	s.freeBlocks(m)
	s.Blocks, s.Kind, s.Single = r, kind, single
	s.NonAir, s.WithFluid, s.Ticking = 0, 0, 0
	for k, v := range sc.pal[:n] {
		s.count(m.states.traits[v], sc.count[k])
	}
	return nil
}

func (s *Section) count(traits uint8, n uint16) {
	s.NonAir += n * uint16(traits/notAir&1)
	s.WithFluid += n * uint16(traits/hasFluid&1)
	s.Ticking += n * uint16(traits/ticks&1)
}

func pack4(dst *[2048]uint8, cells *[Volume]uint16, index *[maxStates]uint16) {
	for i := range dst {
		dst[i] = uint8(index[cells[2*i]]-1) | uint8(index[cells[2*i+1]]-1)<<4
	}
}

func pack8(dst *[4096]uint8, cells *[Volume]uint16, index *[maxStates]uint16) {
	for i := range dst {
		dst[i] = uint8(index[cells[i]] - 1)
	}
}

// compact drops unused palette entries and moves to the narrowest class. Writes never do, so that a section cannot flap.
func (s *Section) compact(m *memory) {
	switch s.Kind {
	case fourBit:
		p := (*slot4)(m.at(s.Blocks))
		live := p.live()
		switch n := bits.OnesCount16(live); {
		case n == 1:
			v := p.pal[bits.TrailingZeros16(live)&15]
			s.freeBlocks(m)
			s.Single = v
		case n < int(s.Single):
			s.dropDeadFour(p, live)
		}
	case eightBit:
		p := (*slot8)(m.at(s.Blocks))
		var seen [256]uint8
		switch n := p.live(&seen); {
		case n <= 16:
			s.refill(m)
		case n < int(s.Single):
			s.dropDeadEight(p, &seen)
		}
	case direct:
		s.refill(m)
	}
}

// refill keeps the section as it is when there is no memory for a second copy.
func (s *Section) refill(m *memory) {
	sc := scratches.Get().(*scratch)
	s.blocks(m).Unpack(sc.cells[:])
	_ = s.fill(m, nil, &sc.cells)
	scratches.Put(sc)
}
