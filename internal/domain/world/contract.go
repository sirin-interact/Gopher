// Package world stores blocks, biomes, light and block entities.
package world

import (
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Class is a slot size class.
type Class uint8

const (
	Slot2     Class = iota // 1088 bytes: 1024 data, 4 x u16 palette
	Slot4                  // 2112: 2048 data, 16 x u16 palette
	Slot8                  // 5120: 4096 data, 256 x u16 palette, 512 byte hash
	Slot16                 // 8192: direct
	SlotLight              // 2048
	SlotNoise              // 128: 64 biome entries, direct u16
	Classes
)

// Ref is a slot address: byte offset from the base divided by 64. Zero is never valid.
type Ref uint32

// Slots is the memory behind sections. internal/platform/offheap implements it.
// Free only queues the slot: it is reused after Reclaim, which the tick engine calls when nobody here can read it any more.
// The other process of a Directory may still do that, and finds out by the versions there.
type Slots interface {
	Base() unsafe.Pointer
	Alloc(Class) Ref // 0 when no memory is left
	Free(Ref)
	Reclaim()
}

// Section is 32 bytes and has no pointers.
type Section struct {
	Blocks, Biomes    Ref
	Sky, Glow         Ref
	Rev               uint32
	Single            uint16 // state of a uniform section, or palette length
	Biome             uint16 // same for biomes
	NonAir, WithFluid uint16
	Ticking           uint16
	Kind              uint8 // 0 uniform, 1 four bit, 2 eight bit, 3 direct
	Light             uint8 // bits 0-1 sky, 2-3 block (0 none, 1 zero, 2 full, 3 array); 4-6 biome kind
}

type Status uint8

const (
	Partial Status = iota // kept on disk exactly as it was read, never ticked or sent
	Full
)

type Dimension struct {
	Key      key.Key
	Type     registry.ID
	MinY     int32
	Sections int32 // without the two light-only sections
	SkyLight bool
	Coord    float64
	Logical  int32 // height that portals keep to, such as below the roof of the nether; 0 for all of it

	mem memory
}

type BlockEntity struct {
	Type  registry.ID
	Pos   geom.BlockPos
	Data  any           // owned by the behaviour of the block class
	Extra *nbt.Compound // keys nobody models, written back unchanged
}

type ScheduledTick struct {
	Pos      geom.BlockPos
	Target   registry.ID // block or fluid
	At       int64
	Priority int8
	Seq      uint32
}

// Column is one loaded chunk. Sec[0] and Sec[len-1] carry light only.
type Column struct {
	Pos        geom.ChunkPos
	Dim        *Dimension
	Status     Status
	Dirty      bool
	LightValid bool
	Awake      bool // its blocks and entities run unless the whole level rests, as whoever keeps the chunks says
	Rev        uint32
	Sec        []Section
	lives      uint64                  // see BiomeBits, 0 while nobody knows
	ticking    []uint16                // see Ticking
	few        [28]uint16              // behind ticking, unless there are more sections
	Heights    [4][wordsPerMap]uint64  // see HeightMap
	Entities   map[uint32]*BlockEntity // y<<8 | z<<4 | x, y relative to MinY
	BlockTicks []ScheduledTick
	FluidTicks []ScheduledTick
	Inhabited  int64
	Extra      *nbt.Compound

	changes changes
	queued  [2]*tickIndex
	place   *place // in the directory of the world
	rows    []row  // behind it, one for each section, nil when no other process reads this column
}

// Image is a frozen copy of a column, made on the tick goroutine and handed to the store.
type Image struct {
	Pos  geom.ChunkPos
	Dim  *Dimension
	Data []byte // copied sections and slots, read through the methods of Image
	NBT  *nbt.Compound
	Rev  uint32

	LightValid bool // false also while changed blocks still wait for light
}

// Blocks is the only way other packages touch blocks. Get never allocates and never locks.
type Blocks interface {
	Get(geom.BlockPos) (registry.State, bool) // false: chunk not loaded
	Set(geom.BlockPos, registry.State) (old registry.State, ok bool)
	Column(geom.ChunkPos) *Column
}
