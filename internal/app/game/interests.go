package game

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// landmarks finds the blocks that villagers and bees care about.
type landmarks struct{ *Game }

const (
	interestReach  = 256 // blocks
	longestLook    = time.Minute
	interestSearch = interestReach>>4 + 1
)

// lookout looks for the nearest of some blocks around a place.
type lookout struct {
	from   geom.BlockPos
	kinds  map[registry.State]registry.ID
	best   int64 // squared distance
	at     geom.BlockPos
	kind   registry.ID
	buffer [world.Volume]uint16
}

func squareOf(a, b geom.BlockPos) int64 {
	x, y, z := int64(a.X-b.X), int64(a.Y-b.Y), int64(a.Z-b.Z)
	return x*x + y*y + z*z
}

// nearer reports whether a chunk can have something better.
func (o *lookout) nearer(p geom.ChunkPos) bool {
	gap := func(v, low int32) int64 { return int64(max(low-v, v-low-15, 0)) }
	x, z := gap(o.from.X, p.X<<4), gap(o.from.Z, p.Z<<4)
	return x*x+z*z < o.best
}

func (o *lookout) look(c *world.Column) {
	for i := 1; i <= int(c.Dim.Sections); i++ {
		b := c.Blocks(i)
		wanted := func(s uint16) bool { _, ok := o.kinds[registry.State(s)]; return ok }
		if b.Bits == 0 && !wanted(b.Single) || b.Palette != nil && !slices.ContainsFunc(b.Palette, wanted) {
			continue
		}
		b.Unpack(o.buffer[:])
		for n, s := range o.buffer {
			if !wanted(s) {
				continue
			}
			at := geom.BlockPos{X: c.Pos.X<<4 + int32(n&15), Y: c.Dim.MinY + int32(i-1)<<4 + int32(n>>8), Z: c.Pos.Z<<4 + int32(n>>4&15)}
			if d := squareOf(at, o.from); d < o.best {
				o.best, o.at, o.kind = d, at, o.kinds[registry.State(s)]
			}
		}
	}
}

func (g landmarks) Nearest(l *tick.Level, from geom.BlockPos, kinds []registry.ID, done func(*geom.BlockPos, registry.ID)) {
	o := &lookout{from: from, best: interestReach*interestReach + 1, kinds: map[registry.State]registry.ID{}}
	for _, kind := range kinds {
		for _, s := range g.data.Interests[kind] {
			o.kinds[s] = kind
		}
	}
	middle := from.Chunk()
	var away []geom.ChunkPos
	for x := middle.X - interestSearch; x <= middle.X+interestSearch; x++ {
		for z := middle.Z - interestSearch; z <= middle.Z+interestSearch; z++ {
			p := geom.ChunkPos{X: x, Z: z}
			if !o.nearer(p) {
				continue
			}
			if c := l.Blocks.Column(p); c != nil {
				o.look(c)
			} else {
				away = append(away, p)
			}
		}
	}
	finish := func() {
		if o.best > interestReach*interestReach {
			done(nil, registry.None)
			return
		}
		done(&o.at, o.kind)
	}
	away = slices.DeleteFunc(away, func(p geom.ChunkPos) bool { return !o.nearer(p) })
	if len(away) == 0 {
		finish()
		return
	}
	slices.SortFunc(away, func(a, b geom.ChunkPos) int {
		far := func(p geom.ChunkPos) int32 { x, z := p.X-middle.X, p.Z-middle.Z; return x*x + z*z }
		return int(far(a) - far(b))
	})
	aside(g.opt.Engine, findsSoon, func() (struct{}, error) {
		ctx, cancel := context.WithTimeout(context.Background(), longestLook)
		defer cancel()
		for _, p := range away {
			if !o.nearer(p) {
				continue
			}
			c, err := g.chunks.Peek(ctx, l, p, false)
			if errors.Is(err, chunks.ErrLoaded) || err != nil || c == nil { // or it was never made
				continue
			}
			o.look(c)
			c.Release()
		}
		return struct{}{}, nil
	}, func(struct{}, error) { finish() })
}
