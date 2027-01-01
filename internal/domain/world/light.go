package world

import "unsafe"

// Light selects one of the two kinds of light.
type Light uint8

const (
	Sky Light = iota
	Glow
)

// States of the light of a section.
const (
	LightNone uint8 = iota // nothing is known
	LightZero
	LightFull
	LightArray
)

// Levels holds 4 bits per cell, two cells a byte, the first in the low bits.
type Levels [2048]uint8

func (l *Levels) At(i int) uint8 { return l[i>>1&2047] >> (uint(i&1) * 4) & 15 }

func (l *Levels) Set(i int, v uint8) {
	b := &l[i>>1&2047]
	shift := uint(i&1) * 4
	*b = *b&^(15<<shift) | v<<shift
}

var (
	dark   Levels
	bright = func() (l Levels) {
		for i := range l {
			l[i] = 0xFF
		}
		return l
	}()
)

// Uniform returns shared read-only levels, all 15 or all 0.
func Uniform(full bool) *Levels {
	if full {
		return &bright
	}
	return &dark
}

// kind returns LightZero or LightFull when every cell has that level.
func (l *Levels) kind() uint8 {
	switch l {
	case &dark:
		return LightZero
	case &bright:
		return LightFull
	}
	first := l[0]
	if first != 0 && first != 0xFF {
		return LightArray
	}
	want := uint64(first) * 0x0101010101010101
	for _, w := range (*[256]uint64)(unsafe.Pointer(l)) {
		if w != want {
			return LightArray
		}
	}
	if first == 0 {
		return LightZero
	}
	return LightFull
}

// LightKind returns LightNone, LightZero, LightFull or LightArray.
func (s *Section) LightKind(l Light) uint8 { return s.Light >> (l * 2) & 3 }

func (s *Section) lightRef(l Light) *Ref {
	if l == Sky {
		return &s.Sky
	}
	return &s.Glow
}

func (s *Section) putLight(l Light, kind uint8, r Ref) {
	s.Light = s.Light&^(3<<(l*2)) | kind<<(l*2)
	*s.lightRef(l) = r
}

func (s *Section) freeLight(m *memory, l Light) {
	if s.LightKind(l) == LightArray {
		m.slots.Free(*s.lightRef(l))
	}
	s.putLight(l, LightNone, 0)
}

func (s *Section) levels(m *memory, l Light) *Levels {
	switch s.LightKind(l) {
	case LightArray:
		return (*Levels)(m.at(*s.lightRef(l)))
	case LightFull:
		return &bright
	}
	return &dark
}

// Levels returns the light of section i for reading. Without data it is dark.
func (c *Column) Levels(l Light, i int) *Levels { return c.Sec[i].levels(&c.Dim.mem, l) }

// SetLevels copies light into section i. Uniform light takes no memory, nil means that nothing is known. It can fail with ErrFull.
func (c *Column) SetLevels(l Light, i int, from *Levels) error {
	s := &c.Sec[i]
	m := &c.Dim.mem
	kind, r := LightNone, Ref(0)
	if from != nil {
		kind = from.kind()
	}
	if kind == LightArray {
		if r = m.slots.Alloc(SlotLight); r == 0 {
			return ErrFull
		}
		*(*Levels)(m.at(r)) = *from
	}
	row := c.lightRow(i)
	row.beginLight()
	s.freeLight(m, l)
	s.putLight(l, kind, r)
	row.lit(s, l)
	return nil
}

// LightAt returns the level at a block. Above the world the sky is 15.
func (c *Column) LightAt(l Light, x, y, z int32) uint8 {
	i := (int(y)-int(c.Dim.MinY))>>4 + 1
	if i < 0 || i >= len(c.Sec) {
		if l == Sky && i > 0 && c.Dim.SkyLight {
			return 15
		}
		return 0
	}
	return c.Sec[i].levels(&c.Dim.mem, l).At(cell(x, y, z))
}

// completeSky fills in sections that vanilla does not save: dark ones, and those far from blocks, which continue the layer above.
func (c *Column) completeSky() error {
	above := &bright
	for i := len(c.Sec) - 1; i >= 0; i-- {
		if c.Sec[i].LightKind(Sky) == LightNone {
			if !c.farFromBlocks(i) {
				above = &dark
			} else if above.kind() == LightArray {
				var copied Levels
				for y := range 16 {
					copy(copied[y*128:y*128+128], above[:128])
				}
				above = &copied
			}
			if err := c.SetLevels(Sky, i, above); err != nil {
				return err
			}
		}
		above = c.Levels(Sky, i)
	}
	return nil
}

func (c *Column) farFromBlocks(i int) bool {
	for n := max(i-1, 0); n <= min(i+1, len(c.Sec)-1); n++ {
		if c.Sec[n].NonAir != 0 {
			return false
		}
	}
	return true
}

// LightEdit is a private copy of the light of one section, visible at once and settled by EndLight or CancelLight.
type LightEdit struct {
	Column  *Column
	Section int
	Light   Light

	kind uint8
	ref  Ref
}

// Editing reports whether section i has an edit that is not settled.
func (c *Column) Editing(l Light, i int) bool { return c.changes.editing[l].Has(i) }

// BeginLight gives section i an array that may be written. It can fail with ErrFull.
func (c *Column) BeginLight(l Light, i int) (LightEdit, error) {
	s := &c.Sec[i]
	m := &c.Dim.mem
	e := LightEdit{Column: c, Section: i, Light: l, kind: s.LightKind(l), ref: *s.lightRef(l)}
	r := m.slots.Alloc(SlotLight)
	if r == 0 {
		return e, ErrFull
	}
	*(*Levels)(m.at(r)) = *s.levels(m, l)
	s.putLight(l, LightArray, r)
	c.changes.editing[l].Add(i)
	return e, nil
}

// CancelLight brings back the light from before BeginLight.
func (c *Column) CancelLight(e LightEdit) {
	s := &c.Sec[e.Section]
	c.changes.editing[e.Light].drop(int(e.Section))
	c.Dim.mem.slots.Free(*s.lightRef(e.Light))
	s.putLight(e.Light, e.kind, e.ref)
}

// EndLight keeps the smallest form of the result and reports whether any level changed.
func (c *Column) EndLight(e LightEdit) bool {
	s := &c.Sec[e.Section]
	m := &c.Dim.mem
	c.changes.editing[e.Light].drop(int(e.Section))
	ref := *s.lightRef(e.Light)
	now := s.levels(m, e.Light)
	s.putLight(e.Light, e.kind, e.ref)
	if *now == *s.levels(m, e.Light) {
		m.slots.Free(ref)
		if e.kind == LightNone {
			s.putLight(e.Light, LightZero, 0)
		}
		return false
	}
	r := c.lightRow(e.Section)
	r.beginLight()
	s.freeLight(m, e.Light)
	if kind := now.kind(); kind == LightArray {
		s.putLight(e.Light, LightArray, ref)
	} else {
		m.slots.Free(ref)
		s.putLight(e.Light, kind, 0)
	}
	r.lit(s, e.Light)
	c.changes.light[e.Light].Add(int(e.Section))
	c.touch()
	return true
}
