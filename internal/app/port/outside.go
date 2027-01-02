package port

import (
	"context"
	"errors"
	"net/netip"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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

type balancerKey struct{}

// WithBalancer says through which proxy in front of the server a connection comes. Everybody else gets the address of the client.
func WithBalancer(ctx context.Context, at netip.AddrPort) context.Context {
	return context.WithValue(ctx, balancerKey{}, at)
}

// BalancerOf returns what WithBalancer has said, or no address.
func BalancerOf(ctx context.Context) netip.AddrPort {
	at, _ := ctx.Value(balancerKey{}).(netip.AddrPort)
	return at
}

// Balanced is a Link or a Guest that may come through such a proxy.
type Balanced interface{ Balancer() netip.AddrPort }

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

// OldKind is what a Fixer gets. Blocks, items and biomes are texts, such as minecraft:oak_log[axis=x], the others compounds.
type OldKind uint8

const (
	OldBlock OldKind = iota
	OldItem
	OldBiome
	OldBlockEntity
	OldEntity
	OldChunk // of an overworld
)

// ErrStops means that something was given up because the server stops.
var ErrStops = errors.New("the server stops")

// ErrHostGone means that no plugin could see something, because the program that runs them has ended.
var ErrHostGone = errors.New("the plugin host is gone")

// Fixer brings single things of older versions up to date. A Generator may implement it. It may take seconds.
type Fixer interface {
	// Fix gets and returns a text or uncompressed NBT.
	Fix(ctx context.Context, kind OldKind, from int32, thing []byte) ([]byte, error)
}

// Remaker makes chunks as if nobody had ever been there. A Generator may implement it. It may take minutes.
type Remaker interface {
	// Remake leaves the world as it is. Without a seed it takes that of the world. The caller releases the chunk.
	Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error)
}

// Parts are those of the land that the game makes.
type Parts uint8

const (
	Noise Parts = 1 << iota // the ground itself
	Surface
	Caves // without those that are a part of the ground
	Decorations
	Mobs // that new land begins with, without those of structures
	Structures
	AllParts = Noise | Surface | Caves | Decorations | Mobs | Structures
)

// Trimmer leaves parts out of new land. A Generator may implement it.
type Trimmer interface {
	// Trim counts for the chunks of a dimension that are made from now on.
	Trim(dim key.Key, without Parts) error
}

// Grower goes on with land that somebody else has shaped. Grows tells which parts it can add, and shape is asked for chunks around as well.
type Grower interface {
	Trimmer
	Grows() Parts
	Grow(ctx context.Context, d *world.Dimension, p geom.ChunkPos, shape Shaper) (*world.Column, []*nbt.Compound, error)
}

// Shaper makes a chunk of which the blocks and biomes count.
type Shaper func(context.Context, *world.Dimension, geom.ChunkPos) (*world.Column, error)

// Painter puts features and structures of the game into a world. A Generator may implement it. It may take minutes.
type Painter interface {
	// Paint tells what would be different then, or returns nil when there is no way to do it. The chunks have to be on the disk;
	// ErrUnsaved means that one is not.
	Paint(ctx context.Context, d *world.Dimension, o Painting) (*Painted, error)
}

var ErrUnsaved = errors.New("a chunk is missing")

// ErrWritten is what the game has against the definition of a Painting.
type ErrWritten string

func (e ErrWritten) Error() string { return string(e) }

type PaintingKind uint8

const (
	Feature PaintingKind = iota
	Structure
	Jigsaw
)

type Painting struct {
	Kind PaintingKind
	Name key.Key // of the feature, structure or pool
	At   geom.BlockPos
	Seed int64

	// Only for features since 26.3 that have no name.
	Written *nbt.Compound

	// Only for jigsaws: the name of the one to start with, how many pieces follow each other, and whether jigsaw blocks stay.
	Target key.Key
	Depth  int32
	Keeps  bool
}

type Painted struct {
	Blocks        []PaintedBlock
	Tiles, Bodies []*nbt.Compound // block entities with their place, and entities
}

type PaintedBlock struct {
	At    geom.BlockPos
	State registry.State
}
