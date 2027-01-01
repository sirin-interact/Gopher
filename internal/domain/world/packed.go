package world

import "unsafe"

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

// Unpack writes the value of every cell to dst, which must have one entry per cell. Whole words are taken apart without a loop, since nearly all
// sections have four or eight bits for each cell.
func (p Packed) Unpack(dst []uint16) {
	switch p.Bits {
	case 0:
		if len(dst) == 0 {
			return
		}
		dst[0] = p.Single
		for n := 1; n < len(dst); n *= 2 {
			copy(dst[n:], dst[:n])
		}
	case 4:
		var full [16]uint16
		copy(full[:], p.Palette)
		for i, w := range p.Words {
			d := (*[16]uint16)(dst[i*16:])
			d[0], d[1], d[2], d[3] = full[w&15], full[w>>4&15], full[w>>8&15], full[w>>12&15]
			d[4], d[5], d[6], d[7] = full[w>>16&15], full[w>>20&15], full[w>>24&15], full[w>>28&15]
			d[8], d[9], d[10], d[11] = full[w>>32&15], full[w>>36&15], full[w>>40&15], full[w>>44&15]
			d[12], d[13], d[14], d[15] = full[w>>48&15], full[w>>52&15], full[w>>56&15], full[w>>60]
		}
	case 8:
		var full [256]uint16
		copy(full[:], p.Palette)
		for i, w := range p.Words {
			d := (*[8]uint16)(dst[i*8:])
			d[0], d[1], d[2], d[3] = full[w&255], full[w>>8&255], full[w>>16&255], full[w>>24&255]
			d[4], d[5], d[6], d[7] = full[w>>32&255], full[w>>40&255], full[w>>48&255], full[w>>56]
		}
	case 16:
		for i, w := range p.Words {
			d := dst[i*4 : i*4+4 : i*4+4]
			d[0], d[1], d[2], d[3] = uint16(w), uint16(w>>16), uint16(w>>32), uint16(w>>48)
		}
	default: // two bits
		for i, w := range p.Words {
			d := (*[32]uint16)(dst[i*32:])
			for k := range d {
				d[k] = p.Palette[w>>(2*k)&3]
			}
		}
	}
}
