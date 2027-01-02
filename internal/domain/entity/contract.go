// Package entity holds entities and their stores.
package entity

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ID is the network id. It is never reused while the process lives, so a stale handle can only miss.
type ID int32

type UUID [16]byte

type Size struct{ Width, Height float32 }

// Body is the part of an entity that others may read during the compute phase.
type Body struct {
	Pos      geom.Vec3 // middle of the lower side of its box
	Vel      geom.Vec3
	Rot      geom.Rot
	HeadYaw  float32
	Size     Size
	Pose     uint8
	OnGround bool
	Hold     *Hold // nil for everything that does not hang
}

// Hold is how something hangs on a block. It never changes, whoever moves the thing puts another one in its place.
type Hold struct {
	Block geom.BlockPos // it is in. Clients hear of this one instead of the position
	Space geom.AABB     // it takes up, seen from the position
}

// Entity is changed only by the tick goroutine. In the compute phase the owning region may write Next, Scratch and Age, nothing else.
type Entity struct {
	ID       ID
	UUID     UUID
	Type     registry.ID
	Dim      key.Key
	Body     Body
	Next     Body
	Scratch  any
	Meta     []any  // index = metadata index; nil = default
	MetaDirt uint64 // changed since the last publish
	Tags     []string
	Vehicle  ID
	Riders   []ID
	Logic    any // *Living, *Item, *Projectile, *Player ...
	Extra    *nbt.Compound
	Filed    any // what is known of the file that has it
	Age      int32
	Origin   geom.Vec3 // where it came into the world, unless it is Stored. Beings have that in Extra
	Stored   bool      // it comes from a file
	Seen     bool      // its id crossed the bridge, so the JVM must be told when it goes
	Still    bool      // a plugin moves it, so its logic rests
	Alight   bool      // it looks as if it was on fire
	Posed    bool      // it stays in its pose, whatever it does
	Friction Verdict
	Removed  Removal
}

// Keeps returns the share of its speed that an entity has left where the air or the ground leaves it the given one.
func (e *Entity) Keeps(share float64) float64 {
	if e.Friction == Never {
		return 1
	}
	return share
}

// Verdict is what a plugin says instead of the game. It has the order of TriState in the plugin API.
type Verdict uint8

const (
	Unsaid Verdict = iota
	Never
	Always
)

type Removal uint8

const (
	Alive Removal = iota
	Killed
	Discarded
	Unloaded
	ChangedWorld
	Quit
)

// Store indexes the entities of one dimension by id, uuid and chunk.
type Store interface {
	ByID(ID) *Entity
	ByUUID(UUID) *Entity
	// InChunk returns the entities in the order they were created. The result is valid until the store changes.
	InChunk(geom.ChunkPos) []*Entity
	// InBox visits the entities whose box overlaps the given one until visit returns false. visit must not change the store.
	InBox(box geom.AABB, visit func(*Entity) bool)
	// Add makes the entity alive.
	Add(*Entity)
	Remove(ID, Removal)
	// Moved must be called after Body.Pos or Body.Size changed.
	Moved(*Entity)
}
