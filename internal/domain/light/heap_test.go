package light

import (
	"sync"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var slotSize = [world.Classes]int{1088, 2112, 5120, 8192, 2048, 128}

// heapSlots is an arena on the Go heap that notices leaks and double frees.
type heapSlots struct {
	mu     sync.Mutex
	mem    []uint64
	next   int
	class  map[world.Ref]world.Class
	used   map[world.Ref]bool
	free   [world.Classes][]world.Ref
	queued []world.Ref
}

func newSlots(size int) *heapSlots {
	return &heapSlots{mem: make([]uint64, size/8), next: 1, class: map[world.Ref]world.Class{}, used: map[world.Ref]bool{}}
}

func (h *heapSlots) Base() unsafe.Pointer { return unsafe.Pointer(&h.mem[0]) }

func (h *heapSlots) Alloc(c world.Class) (r world.Ref) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.free[c]); n > 0 {
		r = h.free[c][n-1]
		h.free[c] = h.free[c][:n-1]
		h.used[r] = true
		return r
	}
	if (h.next+slotSize[c]/64)*8 > len(h.mem) {
		return 0
	}
	r = world.Ref(h.next)
	h.next += slotSize[c] / 64
	h.class[r] = c
	h.used[r] = true
	return r
}

func (h *heapSlots) Free(r world.Ref) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.used[r] {
		panic("freed a slot that is not in use")
	}
	delete(h.used, r)
	h.queued = append(h.queued, r)
}

func (h *heapSlots) inUse() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.used)
}

func (h *heapSlots) Reclaim() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.queued {
		h.free[h.class[r]] = append(h.free[h.class[r]], r)
	}
	h.queued = h.queued[:0]
}

const (
	air = iota
	stone
	glass
	leaves
	torch
	glowstone
	slabLow
	slabHigh
	stairs
	carpet
	snow
	lamp
	ember
	kinds
)

func box(x0, y0, z0, x1, y1, z1 float64) geom.AABB {
	return geom.AABB{Min: geom.Vec3{X: x0 / 16, Y: y0 / 16, Z: z0 / 16}, Max: geom.Vec3{X: x1 / 16, Y: y1 / 16, Z: z1 / 16}}
}

func testData() *registry.Data {
	const shaped = registry.Occludes | registry.ShapesLight
	return &registry.Data{
		BiomeSize: 4096,
		Fluids:    []registry.FluidState{{}},
		Blocks:    []registry.Block{{Class: "Block"}},
		Shapes: [][]geom.AABB{
			nil, {box(0, 0, 0, 16, 16, 16)}, {box(0, 0, 0, 16, 8, 16)}, {box(0, 8, 0, 16, 16, 16)},
			{box(0, 0, 0, 16, 8, 16), box(0, 8, 8, 16, 16, 16)}, {box(0, 0, 0, 16, 1, 16)}, {box(0, 0, 0, 16, 10, 16)},
		},
		States: []registry.StateInfo{
			air:       {Flags: registry.Air},
			stone:     {Flags: registry.Solid | registry.Occludes, Occlusion: 1, Dampening: 15},
			glass:     {Flags: registry.Solid},
			leaves:    {Flags: registry.Solid, Dampening: 1},
			torch:     {Light: 14},
			glowstone: {Flags: registry.Solid | registry.Occludes, Occlusion: 1, Dampening: 15, Light: 15},
			slabLow:   {Flags: registry.Solid | shaped, Occlusion: 2},
			slabHigh:  {Flags: registry.Solid | shaped, Occlusion: 3},
			stairs:    {Flags: registry.Solid | shaped, Occlusion: 4, Dampening: 1},
			carpet:    {Flags: registry.Occludes, Occlusion: 5},
			snow:      {Flags: shaped, Occlusion: 6},
			lamp:      {Flags: registry.Solid | shaped, Occlusion: 2, Light: 9},
			ember:     {Flags: registry.Solid | registry.Occludes, Occlusion: 1, Dampening: 15, Light: 3},
		},
	}
}

func must(tb testing.TB, err error) {
	if err != nil {
		tb.Helper()
		tb.Fatal(err)
	}
}

type fixture struct {
	rules *Rules
	data  *registry.Data
	slots *heapSlots
	world *world.World
}

func newFixture(tb testing.TB, d *registry.Data, minY, sections int32, sky bool) *fixture {
	tb.Helper()
	rules, err := NewRules(d)
	if err != nil {
		tb.Fatal(err)
	}
	f := &fixture{rules: rules, data: d, slots: newSlots(128 << 20)}
	f.world = f.newWorld(tb, minY, sections, sky)
	return f
}

func (f *fixture) newWorld(tb testing.TB, minY, sections int32, sky bool) *world.World {
	tb.Helper()
	states, err := world.NewStates(f.data)
	if err != nil {
		tb.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:test", MinY: minY, Sections: sections, SkyLight: sky}
	must(tb, dim.Bind(f.slots, states))
	return world.New(dim)
}
