// Package registry holds the immutable data of one Minecraft version.
package registry

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// ID is the network id inside one registry. None is -1.
type ID int32

const None ID = -1

// State is a global block state id. Loading fails when a version has more than 65536 states.
type State uint32

type Version struct {
	Name     string
	Protocol int32
	Data     int32
}

type Registry struct {
	Name   key.Key
	Keys   []key.Key
	ByKey  map[key.Key]ID
	Synced bool
	Values []*nbt.Compound // nil for built-in registries
}

type Property struct {
	Name   string
	Values []string
	Stride int32
}

type Block struct {
	Key                         key.Key
	Class                       string // behaviour is dispatched on this, never on Key
	Extra                       map[string]any
	First, Default              State
	Props                       []Property
	Item, Entity                ID
	Resistance, Friction, Speed float32
	Jump, Bounce, FallReduction float32
	XPMin, XPMax                int32
	Loot                        key.Key
	Offset                      uint8
	MaxOffsetXZ, MaxOffsetY     float32
	IgniteOdds, BurnOdds        uint8
	DynamicShape                bool
}

type StateFlag uint32

const (
	Air StateFlag = 1 << iota
	Replaceable
	Solid
	Occludes
	NeedsTool
	TicksRandomly
	Suffocates
	Conducts
	OutlineOffset
	CollisionOffset
	ContextCollision
)

type StateInfo struct {
	Block                                                  ID
	Flags                                                  StateFlag
	Hardness                                               float32
	Light, Dampening                                       uint8
	Push, MapColor, Instrument                             uint8
	Collision, Outline, Occlusion, Support, Interact, View uint16 // index into Data.Shapes
	Sturdy                                                 uint32 // bit face*3+type
	Fluid                                                  uint16 // index into Data.Fluids
	Sound, SpawnRule                                       uint16
}

type FluidState struct {
	Fluid           ID
	Amount          uint8
	Source, Falling bool
	Height          float32
	Block           State
}

type Component struct {
	Type  ID
	Value any    // persistent form, see package item
	Wire  []byte // network form of this version
}

type Item struct {
	Key              key.Key
	Block, Remainder ID
	Components       []Component
}

type MetaField struct {
	Class, Name string
	Index       uint8
	Serializer  ID
	Default     []byte
}

type EntityType struct {
	Key                  key.Key
	Class                string
	Width, Height, Eye   float32
	Category             uint8
	TrackRange, Interval int32
	Fields               []MetaField // sorted by index, inherited fields included
	Attributes           map[ID]float64
	FireImmune, Summon   bool
}

// Fuel is an item that burns. Fast is for smokers and blast furnaces.
type Fuel struct {
	Item             ID
	Ticks, FastTicks int32
	Speed, FastSpeed float32
}

type BrewFuel struct {
	Item  ID
	Uses  int32
	Speed float32
}

// Brew turns one bottle into another.
type Brew struct {
	Input, Reagent, Output  ID
	Potion, ResultingPotion ID // None: any, and unchanged
}

// Data is built once at start and never changes afterwards. Everything may read it without locks.
type Data struct {
	Version   Version
	Blocks    []Block
	States    []StateInfo
	Shapes    [][]geom.AABB
	Fluids    []FluidState
	Items     []Item
	Entities  []EntityType
	Fuels     []Fuel
	BrewFuels []BrewFuel
	Brews     []Brew // empty when the version keeps brewing in recipe files
	Reg       map[key.Key]*Registry
	Tags      map[key.Key]map[key.Key][]ID // registry, tag, sorted ids
	Enums     map[string][]string          // wire enum name, constant names by ordinal
	Files     func(path string) ([]byte, bool)
	StateBits uint8
	BiomeBits uint8
	BiomeSize int // entries per section: 64 or 4096
}
