// Package heap allocates and collects Java objects. ARCHITECTURE.md describes the layout of objects and the collector.
package heap

import (
	"sync/atomic"

	"github.com/sirin-interact/gopher/roma/mem"
)

// Ref is the offset of an object in the space, 0 is null.
type Ref uint32

// Kinds of references that the collector treats apart.
const (
	Strong = iota
	Soft
	Weak
	Final
	Phantom
)

// Layout says what the collector has to know about the objects of a class.
type Layout struct {
	Size     uint32   // of an instance with its header, 0 for arrays
	Refs     []uint32 // offsets of references in an instance
	Array    bool
	RefElems bool  // elements are references
	First    uint8 // offset of the first element
	Shift    uint8 // log2 of the size of an element
	Kind     uint8 // Strong, or the kind of java.lang.ref.Reference
}

// Options of a heap.
type Options struct {
	From, To uint32 // the part of the space, multiples of BlockSize
	Stress   bool
}

// BlockSize is the unit in which the heap gives out memory.
const BlockSize = 64 << 10

// Heap of a VM.
type Heap struct {
	space   *mem.Space
	marking atomic.Bool
}

// Marking reports whether overwritten references have to be recorded with Pre.
func (h *Heap) Marking() bool { return h.marking.Load() }
