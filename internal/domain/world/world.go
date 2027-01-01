package world

import (
	"fmt"
	"iter"
	"math/bits"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// World holds the loaded chunks of one dimension.
type World struct {
	Dim *Dimension
	// Time is the game time in ticks. The tick engine advances it before anything is scheduled or run.
	Time int64

	BlockTicks, FluidTicks TickQueue

	mem    memory
	minY   int32
	height uint32
	table  []entry
	shift  uint
	list   []*Column

	touched  touched
	edits    atomic.Uint64
	watch    func(x, y, z int32)
	coming   func(geom.ChunkPos)
	detach   func(*BlockEntity)
	clearing func()
	mindful  Mindful

	directory *Directory // nil when no other process reads this world
	number    int32      // in the directory
}

// Edits returns a number that is another one after every change of a block, and after a chunk has come or gone. Whoever
// remembers something about blocks compares it to know whether that still holds.
func (w *World) Edits() uint64 { return w.edits.Load() }

type entry struct {
	key uint64
	col *Column
	sec *Section // first element of col.Sec
}

var _ Blocks = (*World)(nil)

const (
	smallestTable = 1 << 8
	hashFactor    = 0x9E3779B97F4A7C15
	freeKey       = 1 << 63 // no chunk is that far out
)

// New returns an empty world. The dimension must be bound.
func New(d *Dimension) *World {
	w := &World{Dim: d, mem: d.mem, minY: d.MinY, height: uint32(d.Height())}
	w.BlockTicks = TickQueue{world: w, kind: 0, order: new(uint32)}
	w.FluidTicks = TickQueue{world: w, kind: 1, order: w.BlockTicks.order}
	w.resize(smallestTable)
	return w
}

func tableKey(p geom.ChunkPos) uint64 { return uint64(uint32(p.X))<<32 | uint64(uint32(p.Z)) }

func (w *World) resize(size int) {
	old := w.table
	w.table = make([]entry, size)
	for i := range w.table {
		w.table[i].key = freeKey
	}
	w.shift = uint(64 - bits.TrailingZeros(uint(size)))
	for _, e := range old {
		if e.col != nil {
			*w.lookup(e.key) = e
		}
	}
}

// lookup returns the entry of key, or the free entry where it belongs.
func (w *World) lookup(key uint64) *entry {
	i := key * hashFactor >> (w.shift & 63)
	for {
		e := &w.table[i&uint64(len(w.table)-1)]
		if e.key == key || e.key == freeKey {
			return e
		}
		i++
	}
}

// Column returns the loaded chunk at p, or nil.
func (w *World) Column(p geom.ChunkPos) *Column {
	return w.lookup(tableKey(p)).col
}

// Get returns the state at p. Above and below the build height there is air.
func (w *World) Get(p geom.BlockPos) (registry.State, bool) {
	sec := w.lookup(tableKey(geom.ChunkPos{X: p.X >> 4, Z: p.Z >> 4})).sec
	if sec == nil {
		return 0, false
	}
	rel := uint32(p.Y - w.minY)
	if rel >= w.height {
		return 0, true
	}
	s := (*Section)(unsafe.Add(unsafe.Pointer(sec), uintptr(rel>>4+1)*unsafe.Sizeof(Section{})))
	return registry.State(s.get(&w.mem, cell(p.X, int32(rel), p.Z))), true
}

// Set changes one block. It fails when the chunk is not loaded, p is outside the build height, v is unknown or memory runs out.
func (w *World) Set(p geom.BlockPos, v registry.State) (old registry.State, ok bool) {
	c := w.lookup(tableKey(geom.ChunkPos{X: p.X >> 4, Z: p.Z >> 4})).col
	if c == nil {
		return 0, false
	}
	return c.Set(p.X, p.Y, p.Z, v)
}

// Len returns the number of loaded chunks.
func (w *World) Len() int { return len(w.list) }

// OnDetach tells the owner of block entities when a cached reference must
// be dropped. The callback may only update the owner's bookkeeping.
func (w *World) OnDetach(f func(*BlockEntity)) { w.detach = f }

// All yields the loaded chunks, always in the same order after the same calls of Add and Remove. Neither may run meanwhile.
func (w *World) All() iter.Seq[*Column] { return slices.Values(w.list) }

// Columns yields the loaded chunks in an inclusive rectangle, in no particular
// order. For a very large rectangle it is cheaper to test the loaded chunks.
func (w *World) Columns(low, high geom.ChunkPos) iter.Seq[*Column] {
	return func(yield func(*Column) bool) {
		width, depth := int64(high.X)-int64(low.X)+1, int64(high.Z)-int64(low.Z)+1
		if width <= 0 || depth <= 0 {
			return
		}
		if width > int64(len(w.list))/depth { // the area may not fit in an int64
			for _, c := range w.list {
				p := c.Pos
				if p.X >= low.X && p.X <= high.X && p.Z >= low.Z && p.Z <= high.Z && !yield(c) {
					return
				}
			}
			return
		}
		for z := range depth {
			for x := range width {
				if c := w.Column(geom.ChunkPos{X: low.X + int32(x), Z: low.Z + int32(z)}); c != nil && !yield(c) {
					return
				}
			}
		}
	}
}

// Add puts a chunk into the world. Its ticks hold delays until now and become due relative to Time.
func (w *World) Add(c *Column) error {
	if c.Dim != w.Dim {
		return fmt.Errorf("world: chunk %d,%d belongs to another dimension", c.Pos.X, c.Pos.Z)
	}
	if tableKey(c.Pos) == freeKey {
		return fmt.Errorf("world: chunk %d,%d is too far out", c.Pos.X, c.Pos.Z)
	}
	if len(c.Sec) != int(w.Dim.Sections)+2 {
		return fmt.Errorf("world: chunk %d,%d has %d sections, the dimension %d", c.Pos.X, c.Pos.Z, len(c.Sec)-2, w.Dim.Sections)
	}
	if 2*(len(w.list)+1) > len(w.table) {
		w.resize(2 * len(w.table))
	}
	key := tableKey(c.Pos)
	e := w.lookup(key)
	if e.col != nil {
		return fmt.Errorf("world: chunk %d,%d is already loaded", c.Pos.X, c.Pos.Z)
	}
	*e = entry{key, c, &c.Sec[0]}
	c.changes.world = w
	c.changes.index = len(w.list)
	w.list = append(w.list, c)
	if c.LightValid && w.Dim.SkyLight && c.completeSky() != nil {
		c.LightValid = false
	}
	c.changes.joined = true
	w.edits.Add(1)
	c.list()
	if w.directory != nil {
		w.directory.add(w.number, c)
	}
	w.BlockTicks.attach(c)
	w.FluidTicks.attach(c)
	if w.coming != nil {
		w.coming(c.Pos)
	}
	return nil
}

// Remove takes a chunk out of the world and frees it. Keep its Image before if it has to be saved.
func (w *World) Remove(p geom.ChunkPos) bool {
	key := tableKey(p)
	c := w.lookup(key).col
	if c == nil {
		return false
	}
	mask := uint64(len(w.table) - 1)
	hole := key * hashFactor >> w.shift
	for w.table[hole].key != key {
		hole = (hole + 1) & mask
	}
	for i := (hole + 1) & mask; w.table[i].key != freeKey; i = (i + 1) & mask {
		home := w.table[i].key * hashFactor >> w.shift
		if (i-home)&mask >= (i-hole)&mask {
			w.table[hole] = w.table[i]
			hole = i
		}
	}
	w.table[hole] = entry{key: freeKey}

	last := len(w.list) - 1
	moved := w.list[last]
	w.list[c.changes.index] = moved
	moved.changes.index = c.changes.index
	w.list[last] = nil
	w.list = w.list[:last]

	w.BlockTicks.detach(c)
	w.FluidTicks.detach(c)
	if w.detach != nil {
		for _, e := range c.Entities {
			w.detach(e)
		}
	}
	w.touched.remove(c)
	w.edits.Add(1)
	minded := c.changes.minded.Any()
	if w.directory != nil {
		w.directory.remove(c)
	}
	c.Release()
	if minded {
		w.mindful.Lost(p)
	}
	if w.coming != nil {
		w.coming(p)
	}
	return true
}
