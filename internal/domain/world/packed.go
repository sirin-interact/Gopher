package world

import (
	"slices"
	"unsafe"
)

// Packed is a read-only view of the blocks or biomes of a section. Cells are ordered y, z, x, the first one in the lowest bits.
type Packed struct {
	Bits    uint8    // 0, 2, 4, 8 or 16 for each cell
	Single  uint16   // the value of every cell when Bits is 0
	Palette []uint16 // nil when Bits is 0 or 16
	Words   []uint64 // nil when Bits is 0
}

func (s *Section) blocks(m *memory) Packed {
	switch s.Kind {
	case fourBit:
		return m.packed4(s.Blocks, s.Single)
	case eightBit:
		return m.packed8(s.Blocks, s.Single)
	case direct:
		return m.packed16(s.Blocks)
	}
	return Packed{Single: s.Single}
}

func (s *Section) biomes(m *memory) Packed {
	switch s.biomeKind() {
	case biomeTwo:
		p := (*slot2)(m.at(s.Biomes))
		return Packed{Bits: 2, Palette: p.pal[:s.Biome], Words: (*[128]uint64)(unsafe.Pointer(&p.data))[:]}
	case biomeFour:
		return m.packed4(s.Biomes, s.Biome)
	case biomeEight:
		return m.packed8(s.Biomes, s.Biome)
	case biomeDirect:
		return m.packed16(s.Biomes)
	case biomeNoise:
		return Packed{Bits: 16, Words: (*[16]uint64)(m.at(s.Biomes))[:]}
	}
	return Packed{Single: s.Biome}
}

func (m *memory) packed4(r Ref, n uint16) Packed {
	p := (*slot4)(m.at(r))
	return Packed{Bits: 4, Palette: p.pal[:n], Words: (*[256]uint64)(unsafe.Pointer(&p.data))[:]}
}

func (m *memory) packed8(r Ref, n uint16) Packed {
	p := (*slot8)(m.at(r))
	return Packed{Bits: 8, Palette: p.pal[:n], Words: (*[512]uint64)(unsafe.Pointer(&p.data))[:]}
}

func (m *memory) packed16(r Ref) Packed {
	return Packed{Bits: 16, Words: (*[1024]uint64)(m.at(r))[:]}
}

// Cells returns how many cells the words hold, 0 when Bits is 0.
func (p Packed) Cells() int {
	if p.Bits == 0 {
		return 0
	}
	return len(p.Words) * 64 / int(p.Bits)
}

// May reports whether a cell can have a value that is wanted. It looks into the palette, which is much shorter than the section
// and may still have values that no cell has any more.
func (p Packed) May(wanted func(uint16) bool) bool {
	if p.Bits == 0 {
		return wanted(p.Single)
	}
	return p.Palette == nil || slices.ContainsFunc(p.Palette, wanted)
}

// Unpack writes the value of every cell to dst, which must have one entry per cell.
func (p Packed) Unpack(dst []uint16) {
	if p.Bits == 0 {
		for i := range dst {
			dst[i] = p.Single
		}
		return
	}
	width := uint(p.Bits)
	per := 64 / int(width)
	mask := uint64(1)<<width - 1
	if p.Bits == 16 {
		for i, w := range p.Words {
			d := dst[i*4 : i*4+4 : i*4+4]
			d[0], d[1], d[2], d[3] = uint16(w), uint16(w>>16), uint16(w>>32), uint16(w>>48)
		}
		return
	}
	var full [256]uint16
	copy(full[:], p.Palette)
	for i, w := range p.Words {
		for k := range dst[i*per : i*per+per] {
			dst[i*per+k] = full[w>>(uint(k)*width)&mask&255]
		}
	}
}
