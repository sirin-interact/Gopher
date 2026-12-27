package world

import (
	"math/rand/v2"
	"sync"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// heapSlots is an arena on the Go heap that notices leaks, double frees and reads after Reclaim.
type heapSlots struct {
	mu     sync.Mutex
	mem    []uint64
	next   int
	class  map[Ref]Class
	free   [Classes][]Ref
	queued []Ref
}

func newSlots(size int) *heapSlots {
	return &heapSlots{mem: make([]uint64, size/8), next: 1, class: map[Ref]Class{}}
}

func (h *heapSlots) Base() unsafe.Pointer { return unsafe.Pointer(&h.mem[0]) }

func (h *heapSlots) Alloc(c Class) Ref {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.free[c]); n > 0 {
		r := h.free[c][n-1]
		h.free[c] = h.free[c][:n-1]
		h.class[r] = c
		return r
	}
	r := Ref(h.next)
	if (h.next+slotSize[c]/64)*8 > len(h.mem) {
		return 0
	}
	h.next += slotSize[c] / 64
	h.class[r] = c
	return r
}

func (h *heapSlots) Free(r Ref) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.class[r]; !ok {
		panic("freed a slot that is not in use")
	}
	h.queued = append(h.queued, r)
	c := h.class[r]
	delete(h.class, r)
	h.class[r|1<<31] = c
}

func (h *heapSlots) Reclaim() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.queued {
		c := h.class[r|1<<31]
		delete(h.class, r|1<<31)
		slot := h.mem[int(r)*8 : int(r)*8+slotSize[c]/8]
		for i := range slot {
			slot[i] = ^uint64(0)
		}
		h.free[c] = append(h.free[c], r)
	}
	h.queued = h.queued[:0]
}

func (h *heapSlots) inUse() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.class) - len(h.queued)
}

const (
	air = iota
	stone
	water
	torch
	leaves
	wetSlab
	cobweb
	crop
	named
)

const testStates = 37840

var knownStates = [named]registry.StateInfo{
	air:     {Flags: registry.Air},
	stone:   {Flags: registry.Solid | registry.Occludes, Dampening: 15, Heightmaps: 0b111111},
	water:   {Fluid: 1, Dampening: 1, Heightmaps: 0b110011},
	torch:   {Light: 14, Heightmaps: 0b000011},
	leaves:  {Flags: registry.Solid | registry.TicksRandomly, Dampening: 1, Heightmaps: 0b011111},
	wetSlab: {Flags: registry.Solid | registry.Occludes | registry.ShapesLight, Dampening: 1, Fluid: 1, Occlusion: 1, Heightmaps: 0b111111},
	cobweb:  {Flags: registry.Solid, Dampening: 1, Heightmaps: 0b000011},
	crop:    {Flags: registry.TicksRandomly, Heightmaps: 0b000011},
}

// testData repeats the known states up to the size of a real version. Only state 0 is air.
func testData(biomeSize int) *registry.Data {
	d := &registry.Data{
		BiomeSize: biomeSize,
		Fluids:    []registry.FluidState{{}, {Amount: 8}},
		States:    make([]registry.StateInfo, testStates),
	}
	for i := range d.States {
		d.States[i] = knownStates[(i-1)%(named-1)+1]
	}
	return d
}

func testStatesOf(tb testing.TB, biomeSize int) *States {
	tb.Helper()
	s, err := NewStates(testData(biomeSize))
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

func testWorld(tb testing.TB, sections int32) (*World, *heapSlots) {
	tb.Helper()
	slots := newSlots(64 << 20)
	d := &Dimension{Key: "minecraft:test", MinY: -64, Sections: sections, SkyLight: true}
	if err := d.Bind(slots, testStatesOf(tb, Volume)); err != nil {
		tb.Fatal(err)
	}
	return New(d), slots
}

func addColumn(tb testing.TB, w *World, x, z int32) *Column {
	tb.Helper()
	c := w.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})
	if err := w.Add(c); err != nil {
		tb.Fatal(err)
	}
	return c
}

func must(tb testing.TB, err error) {
	if err != nil {
		tb.Helper()
		tb.Fatal(err)
	}
}

func seeded(a, b uint64) *rand.Rand { return rand.New(rand.NewPCG(a, b)) }
