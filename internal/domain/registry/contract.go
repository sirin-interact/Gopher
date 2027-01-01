// Package registry holds the immutable data of one Minecraft version.
package registry

import (
	"sync/atomic"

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
	Packs    string // format of datapacks, such as 94.1
}

type Registry struct {
	Name   key.Key
	Keys   []key.Key
	ByKey  map[key.Key]ID
	Synced bool
	Values []*nbt.Compound // nil for built-in registries; an entry is nil when it is not synced or not a compound
	Wire   [][]byte        // network NBT by id, sent unchanged; nil for registries that are not synced
	Custom []bool          // entries a datapack added or changed, unknown to clients; nil when there are none

	Display []ID // vanilla entries for the server-only suffix of a built-in registry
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
	FallDamage                  float32 // multiplier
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
	ShapesLight // light is blocked by the faces of the occlusion shape
)

type StateInfo struct {
	Block                                                  ID
	Flags                                                  StateFlag
	Hardness                                               float32
	Light, Dampening                                       uint8
	Push, MapColor, Instrument                             uint8
	Heightmaps                                             uint8  // bit per heightmap type id that counts the state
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
	Entity           ID     // placed by boats, minecarts and spawn eggs
	Dye              ID     // index into Enums["DyeColor"]
	Transformer      string // Transform.Tool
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
	Classes              []string // Class and all it extends, up to Entity
	Width, Height, Eye   float32
	Category             uint8 // index into Data.Categories
	TrackRange, Interval int32
	Fields               []MetaField // sorted by index, inherited fields included
	Attributes           map[ID]float64
	Immune               []ID // blocks that do not hurt it, sorted
	Poses                []Pose
	FireImmune, Summon   bool
	Loot                 key.Key     // table of what it drops, "" for none
	Seats                []geom.Vec3 // where riders sit, above the middle of its feet
	Grip                 geom.Vec3   // point of it that touches the seat below
	Placement            string      // where it appears by itself: "on_ground", "in_water", "in_lava", "no_restrictions", "" for never
	Leaves               bool        // it may appear on top of leaves
	SpawnsFar            bool        // also appears farther from players than it lives
	Peaceful             bool        // also appears in peaceful worlds
}

// Category is a group of beings that share limits for how many appear by themselves.
type Category struct {
	Name       string
	Cap        int32 // for each player, below 0 for no limit
	Friendly   bool
	Persistent bool  // its members never vanish
	Vanish     int32 // blocks from the nearest player where they vanish at once
	Stay       int32 // blocks within which they never vanish
}

// Pose is the size of an entity in one pose.
type Pose struct {
	ID                 uint8 // index into Enums["Pose"]
	Baby               bool
	Width, Height, Eye float32
}

// Attribute holds the limits of an attribute. Only synced ones are sent to clients.
type Attribute struct {
	Default, Min, Max float64
	Synced            bool
}

// GameRule holds the limits of a game rule. Switches are 0 or 1.
type GameRule struct {
	Switch, Hidden    bool // hidden rules belong to a feature that is off
	Default, Min, Max int32
}

// GameEvent is something that sculk may hear.
type GameEvent struct {
	Radius    int32 // blocks
	Frequency uint8 // that sensors give as a signal, 0 for what is no vibration
}

// EffectType is a status effect. Rhythms holds the ticks between two times it works, by level, 0 where it does not work by itself.
type EffectType struct {
	Harmful, Instant bool
	Color            int32
	Rhythms          []int32
	Boosts           []EffectBoost
	Sound            ID // when somebody gets it, or None
}

// EffectBoost changes an attribute while an effect lasts, by the amount once more for every level.
type EffectBoost struct {
	Attribute ID
	Key       key.Key
	Amount    float64
	Op        uint8
}

type PotionEffect struct {
	Effect                 ID
	Level, Ticks           int32 // the first level is 0
	Ambient, Visible, Icon bool
}

// Data is built once at start. Only Renew changes it afterwards, so everything may read it without locks and nothing may write to it.
type Data struct {
	Version      Version
	Blocks       []Block
	States       []StateInfo
	Turns        Turns
	Shapes       [][]geom.AABB
	Fluids       []FluidState
	Items        []Item
	Entities     []EntityType
	Categories   []Category
	Attributes   []Attribute
	GameRules    []GameRule
	GameEvents   []GameEvent // by id of minecraft:game_event
	Reg          map[key.Key]*Registry
	Features     []key.Key                        // that are on, minecraft:vanilla first
	Tags         map[key.Key]map[key.Key][]ID     // registry, tag, sorted ids; as they were at first, see TagsOf
	Enums        map[string][]string              // wire enum name, constant names by ordinal
	LevelEvents  map[string]LevelEvent            // by constant name
	EntityEvents map[string]EntityEvent           // by constant name
	Packets      map[string][]string              // "play.clientbound", packet names by id
	Sounds       []BlockSound                     // StateInfo.Sound
	Spawns       [][]ID                           // StateInfo.SpawnRule, sorted entity types that may spawn there
	Interests    [][]State                        // by id of minecraft:point_of_interest_type, the blocks that are one
	Fuels        []Fuel                           // sorted by item
	Composts     []Compost                        // sorted by item
	BrewingFuels []BrewingFuel                    // sorted by item
	Brewing      []Brewing                        // sorted by container, potion and reagent
	Effects      []EffectType                     // by id of minecraft:mob_effect
	Potions      [][]PotionEffect                 // by id of minecraft:potion
	Transforms   []Transform                      // the first one of a tool that has the block wins
	Dispense     []Dispense                       // by item id
	Files        func(path string) ([]byte, bool) // as they were at first, see File
	Dir          func(prefix string) []string     // sorted paths known to Files, see List
	Altered      []string                         // sorted paths of the files that datapacks have brought, see Changed
	StateBits    uint8                            // width on the wire, independent of states added by plugins
	BiomeBits    uint8
	BiomeSize    int // entries per section: 64 or 4096

	DisplayStates []uint16 // vanilla state for each state added by plugins, in order
	DisplayStacks []uint8  // max stack size overrides for added items, zero if the display item agrees

	fresh atomic.Pointer[Fresh]
}
