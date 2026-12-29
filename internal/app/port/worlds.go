package port

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// WorldStore keeps worlds beside those that a level has from the start. Its methods may wait for the disk.
type WorldStore interface {
	// AddWorld opens the folder of a world, or makes it. The world keeps the seed and the terrain it was made with.
	AddWorld(NewWorld) (*StoredWorld, error)
	PutWorld(*world.Dimension, WorldState) error
	// DropWorld gives the folder free, so that it can be moved or deleted.
	DropWorld(*world.Dimension) error
	// WorldFolder never waits. Any goroutine may ask.
	WorldFolder(*world.Dimension) string
}

// NewWorld says how to make a world that is not there yet.
type NewWorld struct {
	Key        key.Key
	Name       string  // also that of the folder up to 1.21.11
	Kind       key.Key // one of the three dimensions of the game
	Seed       int64
	Generator  *nbt.Compound // as in world_gen_settings
	Structures bool
	Difficulty uint8
}

type StoredWorld struct {
	Dimension *world.Dimension
	Seed      int64
	Generator *nbt.Compound
	ID        [16]byte
	State     WorldState
}

type WorldState struct {
	Spawn      geom.BlockPos
	SpawnRot   geom.Rot
	Difficulty uint8
	Begun      bool // the spawn has been chosen
}

// StructureStore keeps the structures that players and plugins save in the world. A LevelStore may implement it. Its methods
// wait for the disk, and any goroutine may call them.
type StructureStore interface {
	// ReadStructure returns nil when there is no such file.
	ReadStructure(name key.Key) ([]byte, error)
	WriteStructure(name key.Key, file []byte) error
	Structures() []key.Key
}
