package world

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	biomeUniform = iota
	biomeTwo
	biomeFour
	biomeEight
	biomeDirect
	biomeNoise
)

const biomeShift = 4

func (s *Section) biomeKind() uint8 { return s.Light >> biomeShift & 7 }

func (s *Section) freeBiomes(m *memory) {
	if s.biomeKind() != biomeUniform {
		m.slots.Free(s.Biomes)
	}
	s.Biomes, s.Biome = 0, 0
	s.Light &= 1<<biomeShift - 1
}

func biomeWidthFor(n, cells int) (kind uint8, class Class) {
	switch {
	case n == 1:
		return biomeUniform, 0
	case cells == 64:
		return biomeNoise, SlotNoise
	case n <= 4:
		return biomeTwo, Slot2
	case n <= 16:
		return biomeFour, Slot4
	case n <= 256:
		return biomeEight, Slot8
	}
	return biomeDirect, Slot16
}

func (s *Section) fillBiomes(m *memory, cells []uint16) error {
	sc := scratches.Get().(*scratch)
	defer scratches.Put(sc)
	n := sc.palette(cells)
	defer sc.done(n)
	kind, class := biomeWidthFor(n, len(cells))
	r := Ref(0)
	if kind != biomeUniform {
		if r = m.slots.Alloc(class); r == 0 {
			return ErrFull
		}
	}
	s.freeBiomes(m)
	s.Biomes, s.Biome = r, uint16(n)
	s.Light |= kind << biomeShift
	switch kind {
	case biomeUniform:
		s.Biome = cells[0]
	case biomeTwo:
		p := (*slot2)(m.at(r))
		copy(p.pal[:], sc.pal[:n])
		for i := range p.data {
			q := cells[i*4 : i*4+4 : i*4+4]
			p.data[i] = uint8(sc.index[q[0]]-1) | uint8(sc.index[q[1]]-1)<<2 | uint8(sc.index[q[2]]-1)<<4 | uint8(sc.index[q[3]]-1)<<6
		}
	case biomeFour:
		p := (*slot4)(m.at(r))
		copy(p.pal[:], sc.pal[:n])
		pack4(&p.data, (*[Volume]uint16)(cells), &sc.index)
	case biomeEight:
		p := (*slot8)(m.at(r))
		copy(p.pal[:], sc.pal[:n])
		pack8(&p.data, (*[Volume]uint16)(cells), &sc.index)
	case biomeNoise:
		s.Biome = 0
		copy((*slotNoise)(m.at(r))[:], cells)
	case biomeDirect:
		s.Biome = 0
		copy((*slot16)(m.at(r))[:], cells)
	}
	return nil
}

func (s *Section) biomeAt(m *memory, i int) uint16 {
	switch s.biomeKind() {
	case biomeTwo:
		p := (*slot2)(m.at(s.Biomes))
		return p.pal[p.data[i>>2]>>(uint(i&3)*2)&3]
	case biomeFour:
		p := (*slot4)(m.at(s.Biomes))
		return p.pal[p.data[i>>1]>>(uint(i&1)*4)&15]
	case biomeEight:
		p := (*slot8)(m.at(s.Biomes))
		return p.pal[p.data[i]]
	case biomeDirect:
		return (*slot16)(m.at(s.Biomes))[i]
	case biomeNoise:
		return (*slotNoise)(m.at(s.Biomes))[i>>10<<4|i>>6&3<<2|i>>2&3]
	}
	return s.Biome
}

// putBiome writes one stored entry. It fails when there is no room for another biome.
func (s *Section) putBiome(m *memory, i int, v uint16) bool {
	p := m.at(s.Biomes)
	kind := s.biomeKind()
	var pal []uint16
	switch kind {
	case biomeTwo:
		pal = (*slot2)(p).pal[:]
	case biomeFour:
		pal = (*slot4)(p).pal[:]
	case biomeEight:
		pal = (*slot8)(p).pal[:]
	case biomeDirect:
		(*slot16)(p)[i] = v
		return true
	case biomeNoise:
		(*slotNoise)(p)[i] = v
		return true
	default:
		return false
	}
	n := int(s.Biome)
	k := slices.Index(pal[:n], v)
	if k < 0 {
		if n == len(pal) {
			return false
		}
		k = n
		pal[n] = v
		s.Biome++
	}
	width := 1 << kind
	b := &(*[Volume]uint8)(p)[i*width>>3]
	shift := i * width & 7
	*b = *b&^uint8((1<<width-1)<<shift) | uint8(k)<<shift
	return true
}

func (s *Section) compactBiomes(m *memory) {
	kind := s.biomeKind()
	if kind == biomeUniform {
		return
	}
	sc := scratches.Get().(*scratch)
	defer scratches.Put(sc)
	cells := sc.cells[:m.states.biomeSize]
	s.biomes(m).Unpack(cells)
	n := sc.palette(cells)
	sc.done(n)
	if best, _ := biomeWidthFor(n, len(cells)); best != kind || n < int(s.Biome) {
		_ = s.fillBiomes(m, cells) // without memory the section stays as it is
	}
}

// Biome returns the biome at a block. Below and above the world it is that of the nearest section.
func (c *Column) Biome(x, y, z int32) registry.ID {
	rel := int32(min(max(int(y)-int(c.Dim.MinY), 0), int(c.Dim.Height())-1))
	return registry.ID(c.Sec[rel>>4+1].biomeAt(&c.Dim.mem, cell(x, rel, z)))
}

// BiomeBits returns the biomes that may be in a loaded column, one bit for each id modulo 64. A biome that is not among them is
// nowhere in it, and one that has been replaced may still be.
func (c *Column) BiomeBits() uint64 {
	if c.lives == 0 {
		return ^uint64(0)
	}
	return c.lives
}

func (c *Column) findBiomes() (bits uint64) {
	m := &c.Dim.mem
	for i := range c.Sec[1 : len(c.Sec)-1] {
		s := &c.Sec[i+1]
		var some []uint16
		switch s.biomeKind() {
		case biomeTwo:
			some = (*slot2)(m.at(s.Biomes)).pal[:s.Biome]
		case biomeFour:
			some = (*slot4)(m.at(s.Biomes)).pal[:s.Biome]
		case biomeEight:
			some = (*slot8)(m.at(s.Biomes)).pal[:s.Biome]
		case biomeDirect:
			some = (*slot16)(m.at(s.Biomes))[:]
		case biomeNoise:
			some = (*slotNoise)(m.at(s.Biomes))[:]
		default:
			bits |= 1 << (s.Biome & 63)
		}
		for _, id := range some {
			bits |= 1 << (id & 63)
		}
	}
	return bits
}

// SetBiome changes the biome at a block, or of its 4x4x4 cell in versions that store no more than that.
func (c *Column) SetBiome(x, y, z int32, id registry.ID) bool {
	rel := y - c.Dim.MinY
	if uint32(rel) >= uint32(c.Dim.Height()) || uint32(id) >= maxStates {
		return false
	}
	m := &c.Dim.mem
	s := &c.Sec[rel>>4+1]
	i := cell(x, rel, z)
	if s.biomeAt(m, i) == uint16(id) {
		return true
	}
	r := c.row(int(rel>>4 + 1))
	r.begin()
	if m.states.biomeSize == 64 {
		i = i>>10<<4 | i>>6&3<<2 | i>>2&3
	}
	if !s.putBiome(m, i, uint16(id)) {
		var cells [Volume]uint16 // not above, because clearing it takes longer than putBiome
		all := cells[:m.states.biomeSize]
		s.biomes(m).Unpack(all)
		all[i] = uint16(id)
		if s.fillBiomes(m, all) != nil {
			r.changed(s)
			return false
		}
	}
	r.changed(s)
	if c.lives != 0 {
		c.lives |= 1 << (id & 63)
	}
	c.changes.worn.Add(int(rel>>4 + 1))
	c.touch()
	return true
}
