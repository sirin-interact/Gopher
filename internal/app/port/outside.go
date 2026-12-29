package port

import (
	"context"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Unavailable is an error of whoever makes or upgrades chunks that has nothing to do with the chunk: any other one would fail as well.
type Unavailable struct{ Reason error }

func (u Unavailable) Error() string { return u.Reason.Error() }
func (u Unavailable) Unwrap() error { return u.Reason }

// Treasurer finds structures. A Generator may implement it. It may take minutes.
type Treasurer interface {
	// Treasure returns nil when there is no such structure near enough.
	Treasure(ctx context.Context, d *world.Dimension, w Treasure) (*Found, error)
}

// Treasure is what a map is to lead to.
type Treasure struct {
	From        geom.BlockPos
	Destination string // a tag of structures
	Radius      int32  // in chunks, counted as the game does
	Fresh       bool   // leaves out where somebody has been
	Zoom        uint8  // scale of the map
}

type Found struct {
	At     struct{ X, Z int32 } // the structure, in blocks
	X, Z   int32                // the middle of the map
	Pixels []byte
}

// Census is what monitoring programs learn about the server.
type Census struct {
	MOTD, Version, Map string
	Online, Max        int
	Host               string
	Port               uint16
	Names              []string // of players
	Software           string
	Plugins            []string // names with versions
}

// Locator finds structures and biomes. A Generator may implement it. It may take minutes.
type Locator interface {
	// Locate returns nil when there is none near enough.
	Locate(ctx context.Context, d *world.Dimension, s Search) (*Spot, error)
}

// Search is what somebody looks for: a structure or a biome, by its name or by a tag with a # in front.
type Search struct {
	From  geom.BlockPos
	Biome bool
	Name  string
}

type Spot struct {
	At   geom.BlockPos
	Name key.Key
}

// StagedStore is a ChunkStore that has another process work on some chunks. Load waits for it, and Begin leaves that to the caller.
type StagedStore interface {
	ChunkStore
	// Begin returns a chunk like Load, or else what is still to do for it.
	Begin(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, *Later, error)
	// Parallel is how many chunks the other process takes at once without a loss of speed.
	Parallel() int
}

// Later is the rest of reading a chunk.
type Later struct {
	Wait   func(context.Context) error // for the other process, which takes no processor here
	Finish func() (*world.Column, []*nbt.Compound, error)
}

// Renewer brings structures of older versions up to date. A Generator may implement it. It may take seconds.
type Renewer interface {
	// Structure gets and returns uncompressed NBT.
	Structure(ctx context.Context, from int32, data []byte) ([]byte, error)
}
