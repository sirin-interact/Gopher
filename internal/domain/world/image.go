package world

import (
	"strings"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	sectionSize = int(unsafe.Sizeof(Section{}))
	heightsSize = int(unsafe.Sizeof(Column{}.Heights))
)

// eachSlot calls f for every slot the section owns.
func (s *Section) eachSlot(f func(r *Ref, class Class)) {
	if s.Kind != uniform {
		f(&s.Blocks, [...]Class{fourBit: Slot4, eightBit: Slot8, direct: Slot16}[s.Kind&3])
	}
	if kind := s.biomeKind(); kind != biomeUniform {
		f(&s.Biomes, [8]Class{biomeTwo: Slot2, biomeFour: Slot4, biomeEight: Slot8, biomeDirect: Slot16, biomeNoise: SlotNoise}[kind])
	}
	for _, l := range [...]Light{Sky, Glow} {
		if s.LightKind(l) == LightArray {
			f(s.lightRef(l), SlotLight)
		}
	}
}

// NewImage copies blocks, biomes, light and height maps. The rest of the chunk goes into data.
func NewImage(c *Column, data *nbt.Compound) *Image {
	// Layout: the sections, the height maps, then the slots at multiples of 64 bytes with refs relative to the start.
	start := (len(c.Sec)*sectionSize + heightsSize + 63) &^ 63
	end := start
	var few [34]Section
	sections := append(few[:0], c.Sec...)
	for i := range sections {
		sections[i].eachSlot(func(r *Ref, class Class) {
			*r = Ref(end >> refShift)
			end += slotSize[class]
		})
	}
	var b strings.Builder // does not clear its memory first, which would take as long as the copy
	b.Grow(end)
	b.Write(unsafe.Slice((*byte)(unsafe.Pointer(&sections[0])), len(sections)*sectionSize))
	b.Write(unsafe.Slice((*byte)(unsafe.Pointer(&c.Heights)), heightsSize))
	b.Write(make([]byte, start-b.Len(), 64))
	for i := range c.Sec {
		c.Sec[i].eachSlot(func(r *Ref, class Class) {
			b.Write(unsafe.Slice((*byte)(c.Dim.mem.at(*r)), slotSize[class]))
		})
	}
	content := unsafe.Slice(unsafe.StringData(b.String()), end)
	return &Image{Pos: c.Pos, Dim: c.Dim, Data: content, NBT: data, Rev: c.Rev, LightValid: c.LightValid && !c.changes.relight.Any()}
}

func (im *Image) section(i int) (*Section, memory) {
	n := int(im.Dim.Sections) + 2
	return &unsafe.Slice((*Section)(unsafe.Pointer(&im.Data[0])), n)[i], memory{base: unsafe.Pointer(&im.Data[0])}
}

// Sections is the number of sections, including the two that carry only light.
func (im *Image) Sections() int { return int(im.Dim.Sections) + 2 }

// Section returns the header of section i. Its refs have no meaning outside this package.
func (im *Image) Section(i int) Section {
	s, _ := im.section(i)
	return *s
}

// Blocks returns the storage of section i.
func (im *Image) Blocks(i int) Packed {
	s, m := im.section(i)
	return s.blocks(&m)
}

// Biomes returns the storage of section i.
func (im *Image) Biomes(i int) Packed {
	s, m := im.section(i)
	return s.biomes(&m)
}

// Levels returns the light of section i for reading. Without data it is dark.
func (im *Image) Levels(l Light, i int) *Levels {
	s, m := im.section(i)
	return s.levels(&m, l)
}

// HeightWords returns the packed height map in the form used on disk.
func (im *Image) HeightWords(kind uint8) []uint64 {
	at := im.Sections()*sectionSize + int(placeOf[kind&7])*wordsPerMap*8
	return unsafe.Slice((*uint64)(unsafe.Pointer(&im.Data[at])), wordsPerMap)[:im.Dim.mem.heights.words]
}
