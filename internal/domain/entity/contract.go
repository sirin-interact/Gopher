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

// Body is the part of an entity that others may read during the compute phase.
type Body struct {
	Pos      geom.Vec3
	Vel      geom.Vec3
	Rot      geom.Rot
	HeadYaw  float32
	Pose     uint8
	OnGround bool
}

// Entity is changed only by the tick goroutine. In the compute phase the owning region may write Next and Scratch, nothing else.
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
	Age      int32
	Seen     bool // its id crossed the bridge, so the JVM must be told when it goes
	Removed  Removal
}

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
	InChunk(geom.ChunkPos) []*Entity
	InBox(geom.AABB, func(*Entity) bool)
	Add(*Entity)
	Remove(ID, Removal)
	Moved(*Entity)
}
