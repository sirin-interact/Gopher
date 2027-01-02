package loot

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Context is everything a roll can depend on. A condition about something that is missing fails. Only one goroutine at a
// time may roll with it.
type Context struct {
	Rand  enchant.Rand
	Luck  float32
	Tool  item.Stack
	Bare  bool            // an empty Tool is a hand that holds nothing, which conditions can ask for
	State *registry.State // the block, for blocks and what was cut or brushed

	Explosion float32 // radius, 0 without an explosion
	ByPlayer  bool    // a player had a part in the kill

	This, Attacker, Direct Entity
	Player                 Entity      // that had a part in the kill
	DamageType             registry.ID // ignored without Damage
	Damage                 bool
	Target                 Entity // that a command asks about
	Toucher                Entity // that uses something on a block
	Thunder, Rain          bool   // weather at the place

	At    geom.BlockPos
	World World // nil: no place

	Hoarding bool // stacks may be larger than their item allows

	// Exact is the place of an entity, which is not the middle of At. It counts with IsExact.
	Exact   geom.Vec3
	IsExact bool

	// BlockEntity returns a component of the block entity.
	BlockEntity func(t registry.ID) (any, bool)
	// BlockData returns the saved form of the block entity, which nobody may change. It may be nil.
	BlockData func() *nbt.Compound
	// Active says whether the enchantment that asks works at present. Nil: no enchantment asks.
	Active *bool
	// Treasure makes a map to a structure of an item. Nil leaves the item as it is, as the game does when there is no structure.
	Treasure func(item.Stack, Treasure) item.Stack
	// Dynamic returns the content that only the block knows, such as the sherds of a pot.
	Dynamic func(name key.Key) []item.Stack

	Seeded bool // Rand has a seed of its own, which counts more than the sequence of a table
	Hollow bool // stacks without items count too, as they do for commands

	// Container has the slots that a command names, Pocket those of an entity. Without it nobody can change them. New slots appear
	// in the items inside when a command is Filling them.
	Container Pocket
	Pocket    func(*entity.Entity) Pocket
	Filling   bool
	// Most is the effort after which no more slots come, 0 for the usual limit. Room takes bytes that are about to be written into an
	// item, and reports false when that is too much. What is not done by then stays as it was.
	Most int
	Room func(bytes int) bool

	// The state of a roll. Its lists are kept, so a context that is used again costs no memory.
	items     *item.Catalog
	rolled    []item.Stack
	modifiers []modifier // around the present entry
	options   []option
	active    []*Table // those being rolled, the outermost first
	effort    int      // so far, in random numbers that take as long to draw
	rolls     int
	wrong     string // why the present number cannot be worked out
	stopped   bool   // no more slots
	surcharge int32
	level     int32 // of the enchantment that asks
	err       error // of a table inside another one
}

// Treasure is what a map is to lead to.
type Treasure struct {
	Destination string // a tag of structures
	Decoration  string
	Radius      int32
	Fresh       bool // leaves out where somebody has been
	Zoom        uint8
}

// World answers questions about the place of a roll.
type World interface {
	Block(geom.BlockPos) (registry.State, bool)
	Biome(geom.BlockPos) registry.ID
	Open(geom.BlockPos) bool // to the sky
}

// Entity answers questions about an entity.
type Entity interface {
	Type() registry.ID
	Vehicle() Entity // nil without one
	Equipment(slot string) item.Stack
	// Flag reads is_on_fire, is_sneaking, is_sprinting, is_swimming, is_flying, is_on_ground or is_baby.
	Flag(name string) bool
	// Component reads a variant such as minecraft:sheep/color, or returns nil.
	Component(name key.Key) any
	// Detail reads a fact of one kind of entity: sheep sheared, cube_mob size, fishing_hook in_open_water, raider has_raid and is_captain.
	// The result is a bool, a number or nil.
	Detail(kind, name string) any
}
