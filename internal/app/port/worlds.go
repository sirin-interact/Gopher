package port

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// WorldStore keeps worlds beside those that a level has from the start. Its methods may wait for the disk.
type WorldStore interface {
	// AddWorld opens the folder of a world, or makes it. The world keeps the seed and the terrain it was made with. It does not wait
	// until the disk has a new one.
	AddWorld(NewWorld) (*StoredWorld, error)
	// FinishWorld does. Whatever else writes to the world waits for that as well.
	FinishWorld(*world.Dimension) error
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
	ByPlugin   bool          // a plugin makes the chunks, or changes those of Generator
	Structures bool
	BonusChest bool
	Difficulty uint8
	Hardcore   bool
}

type StoredWorld struct {
	Dimension *world.Dimension
	Seed      int64
	Generator *nbt.Compound
	ID        [16]byte
	State     WorldState

	Structures, BonusChest bool // as its settings say
}

type WorldState struct {
	Spawn      geom.BlockPos
	SpawnRot   geom.Rot
	Difficulty uint8
	Hardcore   bool // the difficulty is hard, too
	Locked     bool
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

// PackSource says where a datapack comes from.
type PackSource uint8

const (
	OfGame     PackSource = iota // and always counts
	Experiment                   // of the game, which nobody gets without asking
	OfWorld
	OfPlugin
)

// Datapack is one that a world may use.
type Datapack struct {
	Name        string // file/ and the name of the file, the plugin and its name for it, or one that comes with the game
	Description text.Text
	Source      PackSource
	Problem     string    // why it cannot be used, empty when it can
	Features    []key.Key // experiments that it needs

	// What a plugin wants for its own: Always counts at every start, whatever somebody has chosen before. Bottom comes before the
	// others of the world instead of after them, and with Fixed it goes back to its place at every start.
	Always, Bottom, Fixed bool
}

// OrderPacks returns the datapacks that count, lowest priority first: those in use that are there, and then all new ones.
func OrderPacks(found []Datapack, enabled, disabled []string, atStart bool) (names []string) {
	for _, name := range enabled {
		if i := slices.IndexFunc(found, func(x Datapack) bool { return x.Name == name }); i >= 0 && !(atStart && found[i].Fixed) {
			names = append(names, name)
		}
	}
	for i, x := range found {
		wanted := !slices.Contains(disabled, x.Name) && x.Source != Experiment || atStart && x.Always
		switch {
		case slices.Contains(names, x.Name):
		case x.Source == OfGame:
			names = slices.Insert(names, min(i, len(names)), x.Name)
		case x.Problem != "" || !wanted && !(x.Fixed && slices.Contains(enabled, x.Name)):
		case x.Bottom:
			names = slices.Insert(names, min(1, len(names)), x.Name)
		default:
			names = append(names, x.Name)
		}
	}
	return names
}

// DatapackStore finds and reads the datapacks of the world. Its methods wait for the disk, and any goroutine may call them.
type DatapackStore interface {
	Datapacks() ([]Datapack, error)
	// ReadDatapacks reads those with the given names, lowest priority first. It fails when one of them is damaged. warn hears of
	// mistakes that spoil only a part of them.
	ReadDatapacks(names []string, warn func(error)) (*registry.Fresh, error)
	// Bundle returns the files in which data differs from that of the game, in the form that plugins read.
	Bundle(*registry.Data) []byte
	// MakeDatapack creates an empty one. It fails with fs.ErrExist when there is one of this name.
	MakeDatapack(name string, about text.Text) error
}
