package helper

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestShapesAreMadeOnce although chunks share those around them. A failure counts only for those who wait for it.
func TestShapesAreMadeOnce(t *testing.T) {
	data := smallData()
	h, _ := pretended(t, func(o *Options) {
		o.Data = data
		o.Encode = func(c *world.Column) ([]byte, error) { return []byte{byte(c.Pos.X)}, nil }
	})
	d := smallDimension(t, data)
	var made atomic.Int32
	shaper := func(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, error) {
		made.Add(1)
		c := d.NewColumn(p)
		c.PutEntity(&world.BlockEntity{Pos: geom.BlockPos{X: p.X * 16, Z: p.Z * 16}, Extra: nbt.NewCompound()})
		return c, nil
	}
	if _, _, err := h.Grow(t.Context(), d, geom.ChunkPos{}, shaper); !errors.Is(err, ErrNoWorld) {
		t.Errorf("land of a world that is not open: %v", err)
	}
	here, there := &opened{}, &opened{}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for _, of := range []*opened{here, there} {
				s, err := h.shapeOf(t.Context(), d, shapeKey{of, geom.ChunkPos{X: 3, Z: 1}}, shaper)
				if err != nil || string(s.bytes) != "\x03" || len(s.tiles) != 1 {
					t.Errorf("the shape is %+v, %v", s, err)
				}
			}
		})
	}
	group.Wait()
	if n := made.Load(); n != 2 {
		t.Errorf("two worlds have asked for a chunk %d times", n)
	}
	broken, k := errors.New("broken"), shapeKey{here, geom.ChunkPos{X: 4}}
	if _, err := h.shapeOf(t.Context(), d, k, func(context.Context, *world.Dimension, geom.ChunkPos) (*world.Column, error) { return nil, broken }); !errors.Is(err, broken) {
		t.Errorf("a plugin that fails: %v", err)
	}
	if _, err := h.shapeOf(t.Context(), d, k, shaper); err != nil {
		t.Errorf("after that: %v", err)
	}
	if h.shapes.forget(here); len(h.shapes.known) != 1 {
		t.Errorf("%d shapes are kept, and one is of a world that is still open", len(h.shapes.known))
	}
}

func TestVersionsGrowDifferentParts(t *testing.T) {
	for version, want := range map[int32]port.Parts{4903: port.AllParts &^ port.Noise, 5023: port.Decorations | port.Mobs | port.Structures} {
		data := smallData()
		data.Version.Data = version
		if got := New(Options{Data: data}).Grows(); got != want {
			t.Errorf("data version %d grows %b", version, got)
		}
	}
}
