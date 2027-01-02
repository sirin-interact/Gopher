package plugapi

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const sownPatience = 2 * time.Minute // for one chunk, whose neighbours may have to be made first

// sown lets plugins add to the land that the game makes. What they do wrong costs only their own part of a chunk.
type sown struct {
	api      *API
	w        int32
	under    port.Generator
	patience time.Duration
	failures atomic.Int64
}

// Sown returns the generator of a world whose chunks come from the game, with what plugins add to them.
func (a *API) Sown(w int32, under port.Generator) port.Generator {
	s := &sown{api: a, w: w, under: under, patience: sownPatience}
	if seeker, ok := under.(chunks.Seeker); ok {
		return struct {
			*sown
			chunks.Seeker
		}{s, seeker}
	}
	return s
}

// Parallel keeps the workers free, which may not wait for a plugin.
func (s *sown) Parallel() int {
	if far, ok := s.under.(chunks.Remote); ok {
		return far.Parallel()
	}
	return 2 * runtime.GOMAXPROCS(0)
}

func (s *sown) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, entities, err := s.under.Generate(ctx, d, p)
	if err != nil || !s.api.bus.Wants(event.KindChunkGenerate) {
		return c, entities, err
	}
	e := event.ChunkGenerate{W: s.w, X: p.X, Z: p.Z}
	describe(&e, c, entities)
	was := e
	limited, cancel := context.WithTimeout(ctx, s.patience)
	defer cancel()
	if err = s.api.bus.FireAsync(limited, &e); err == nil {
		var all []*nbt.Compound
		if all, err = s.api.amend(c, &e, &was); err == nil {
			return c, all, nil
		}
	}
	c.Release()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if errors.Is(err, port.ErrHostGone) { // the next plugins get a chance
		return nil, nil, err
	}
	if n := s.failures.Add(1); n&(n-1) == 0 { // and not once for each chunk
		s.api.log.Errorf("Plugins could not add to chunk %d %d of %s, which stays as the game made it. That was number %d: %v", p.X, p.Z, d.Key, n, err)
	}
	return s.under.Generate(ctx, d, p)
}
