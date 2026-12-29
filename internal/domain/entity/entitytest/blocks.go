package entitytest

import (
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Blocks is a world of air with loaded chunks up to Radius around the middle.
type Blocks struct {
	Data   *registry.Data
	Radius int32
	states map[geom.BlockPos]registry.State
	column world.Column
}

func NewBlocks(d *registry.Data, radius int32) *Blocks {
	dim := &world.Dimension{MinY: -64, Sections: 24}
	if err := dim.Bind(noSlots{}, nil); err != nil {
		panic(err)
	}
	return &Blocks{Data: d, Radius: radius, states: map[geom.BlockPos]registry.State{}, column: world.Column{
		Status: world.Full, Dim: dim, Sec: make([]world.Section, 26),
	}}
}

// noSlots is the memory of a world that needs none.
type noSlots struct{}

func (noSlots) Base() unsafe.Pointer        { return nil }
func (noSlots) Alloc(world.Class) world.Ref { return 0 }
func (noSlots) Free(world.Ref)              {}
func (noSlots) Reclaim()                    {}

func (b *Blocks) loaded(p geom.ChunkPos) bool {
	return p.X >= -b.Radius && p.X < b.Radius && p.Z >= -b.Radius && p.Z < b.Radius
}

func (b *Blocks) Get(p geom.BlockPos) (registry.State, bool) {
	if !b.loaded(p.Chunk()) {
		return 0, false
	}
	return b.states[p], true
}

func (b *Blocks) Set(p geom.BlockPos, s registry.State) (registry.State, bool) {
	if !b.loaded(p.Chunk()) {
		return 0, false
	}
	old := b.states[p]
	b.states[p] = s
	return old, true
}

// Column returns the same empty chunk for every loaded position. It only tells that the chunk is there.
func (b *Blocks) Column(p geom.ChunkPos) *world.Column {
	if !b.loaded(p) {
		return nil
	}
	return &b.column
}

// Sunlight lets the light of the sky get everywhere, also into blocks.
func (b *Blocks) Sunlight() {
	b.column.LightValid = true
	for i := range b.column.Sec {
		if err := b.column.SetLevels(world.Sky, i, world.Uniform(true)); err != nil {
			panic(err)
		}
	}
}

// Put sets a block by its name and panics when there is none.
func (b *Blocks) Put(x, y, z int32, state string) { b.Fill(x, y, z, x, y, z, state) }

func (b *Blocks) Fill(x0, y0, z0, x1, y1, z1 int32, state string) {
	s, err := b.Data.ParseState(state)
	if err != nil {
		panic(err)
	}
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				b.states[geom.BlockPos{X: x, Y: y, Z: z}] = s
			}
		}
	}
}
