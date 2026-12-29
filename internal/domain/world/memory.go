package world

import (
	"errors"
	"fmt"
	"unsafe"
)

// ErrFull means that Slots has no memory left. The operation changed nothing.
var ErrFull = errors.New("world: no memory left for sections")

// Volume is the number of cells of a section.
const Volume = 4096

// MaxSections is what light can count: 64 with the two that carry only light and the ones above and below them.
const MaxSections = 60

const refShift = 6

type memory struct {
	base    unsafe.Pointer
	slots   Slots
	states  *States
	heights *heightLayout
}

type slot2 struct {
	data [1024]uint8
	pal  [4]uint16
}

type slot4 struct {
	data [2048]uint8
	pal  [16]uint16
}

type slot8 struct {
	data [4096]uint8
	pal  [256]uint16
	hash [512]uint8
}

type slot16 [Volume]uint16

type slotNoise [64]uint16

var slotSize = [Classes]int{Slot2: 1088, Slot4: 2112, Slot8: 5120, Slot16: 8192, SlotLight: 2048, SlotNoise: 128}

func (m *memory) at(r Ref) unsafe.Pointer { return unsafe.Add(m.base, uintptr(r)<<refShift) }

// Bind connects the dimension to its memory and block states. It must run before the first column is made.
func (d *Dimension) Bind(slots Slots, states *States) error {
	if d.Sections < 1 || d.Sections > MaxSections {
		return fmt.Errorf("world: dimension %s has a height of %d blocks, supported are 16 to %d", d.Key, d.Sections*16, MaxSections*16)
	}
	if d.MinY&15 != 0 {
		return fmt.Errorf("world: dimension %s starts at y %d, which is not a multiple of 16", d.Key, d.MinY)
	}
	d.mem = memory{base: slots.Base(), slots: slots, states: states, heights: newHeightLayout(d.Height())}
	return nil
}

// Height is the number of blocks between the lowest and the highest one.
func (d *Dimension) Height() int32 { return d.Sections << 4 }
