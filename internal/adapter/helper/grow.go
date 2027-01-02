package helper

import (
	"context"
	"encoding/binary"
	"fmt"
	"maps"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	shapeReach = 2    // so far around a finished chunk the others need more than their shape
	mostShapes = 1024 // that are remembered for the chunks around, some ten kilobytes each
	oneStep    = 5023 // the data version from which on the shape of a chunk, its surface and its caves are one step
)

// shapes are chunks that somebody else has shaped, in the form of the files.
type shapes struct {
	mu    sync.Mutex
	known map[shapeKey]*shape
}

type shapeKey struct {
	of *opened
	at geom.ChunkPos
}

type shape struct {
	done  chan struct{}
	err   error
	bytes []byte
	tiles map[uint32]*world.BlockEntity
}

func (s *shapes) forget(of *opened) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.known, func(k shapeKey, _ *shape) bool { return k.of == of })
}

func (h *Helper) Grows() port.Parts {
	if h.o.Data.Version.Data >= oneStep {
		return port.Decorations | port.Mobs | port.Structures
	}
	return port.AllParts &^ port.Noise
}

// Grow has the game put its own things on land that somebody else shapes.
func (h *Helper) Grow(ctx context.Context, d *world.Dimension, p geom.ChunkPos, shaper port.Shaper) (*world.Column, []*nbt.Compound, error) {
	h.mu.Lock()
	of := h.places[d.Key]
	h.mu.Unlock()
	if of == nil {
		return nil, nil, ErrNoWorld
	}
	var all []byte
	var own *shape
	for x := p.X - shapeReach; x <= p.X+shapeReach; x++ {
		for z := p.Z - shapeReach; z <= p.Z+shapeReach; z++ {
			at := geom.ChunkPos{X: x, Z: z}
			s, err := h.shapeOf(ctx, d, shapeKey{of, at}, shaper)
			if err != nil {
				return nil, nil, fmt.Errorf("the shape of chunk %d %d: %w", x, z, err)
			}
			if at == p {
				own = s
			}
			for _, n := range [...]int32{x, z, int32(len(s.bytes))} {
				all = binary.BigEndian.AppendUint32(all, uint32(n))
			}
			all = append(all, s.bytes...)
		}
	}
	c, entities, err := h.generate(ctx, d.Key, d, p, all)
	if err != nil {
		return nil, nil, err
	}
	for at, tile := range own.tiles { // the game keeps the block, but may say nothing about what is in it
		block := h.o.Data.States[c.Get(tile.Pos.X, tile.Pos.Y, tile.Pos.Z)].Block
		if c.Entities[at] == nil && h.o.Data.Blocks[block].Entity == tile.Type {
			c.PutEntity(&world.BlockEntity{Type: tile.Type, Pos: tile.Pos, Extra: tile.Extra.Clone()})
		}
	}
	return c, entities, nil
}

// shapeOf asks for a chunk only once. Whoever comes second waits for the first.
func (h *Helper) shapeOf(ctx context.Context, d *world.Dimension, k shapeKey, shaper port.Shaper) (*shape, error) {
	for {
		h.shapes.mu.Lock()
		s := h.shapes.known[k]
		if s == nil {
			if h.shapes.known == nil || len(h.shapes.known) >= mostShapes {
				h.shapes.known = map[shapeKey]*shape{}
			}
			s = &shape{done: make(chan struct{})}
			h.shapes.known[k] = s
			h.shapes.mu.Unlock()
			if s.err = h.fillShape(ctx, d, k.at, s, shaper); s.err != nil {
				h.shapes.mu.Lock()
				if h.shapes.known[k] == s {
					delete(h.shapes.known, k)
				}
				h.shapes.mu.Unlock()
			}
			close(s.done)
			return s, s.err
		}
		h.shapes.mu.Unlock()
		select {
		case <-s.done:
			if s.err == nil {
				return s, nil
			}
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
}

func (h *Helper) fillShape(ctx context.Context, d *world.Dimension, p geom.ChunkPos, s *shape, shaper port.Shaper) error {
	c, err := shaper(ctx, d, p)
	if err != nil {
		return err
	}
	defer c.Release()
	s.tiles = c.Entities
	s.bytes, err = h.o.Encode(c)
	return err
}
