package port

import (
	"context"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Unavailable is an error of whoever makes or upgrades chunks that has nothing to do with the chunk: any other one would fail as well.
type Unavailable struct{ Reason error }

func (u Unavailable) Error() string { return u.Reason.Error() }
func (u Unavailable) Unwrap() error { return u.Reason }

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
