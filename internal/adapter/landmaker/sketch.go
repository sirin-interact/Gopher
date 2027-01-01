package landmaker

import (
	"context"
	"errors"
	"fmt"
	"math/bits"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

var _ port.Sketcher = (*Maker)(nil)

// Sketch puts a feature, a structure or a jigsaw into copies of the chunks that look shows and returns what is different in them then. Whatever
// stands in the way of that is for the other generator, and the error says what it was.
func (m *Maker) Sketch(ctx context.Context, d *world.Dimension, o port.Painting, look port.Look) (*port.Painted, error) {
	w := m.of(d)
	if w == nil || o.Written != nil {
		return nil, errors.ErrUnsupported
	}
	if what, rough := building.Unfinished()[string(o.Name)]; rough && o.Kind == port.Structure && !m.rough {
		return nil, fmt.Errorf("%w: %s", errors.ErrUnsupported, what)
	}
	s := &sketch{ctx: ctx, d: d, look: look}
	defer s.free()
	done, err := s.draw(w, &o)
	if gone := ctx.Err(); gone != nil {
		return nil, gone
	}
	if errors.Is(err, chunks.ErrAway) {
		return nil, port.ErrUnsaved
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errors.ErrUnsupported, err)
	}
	if !done {
		return nil, nil
	}
	return s.painted(), nil
}

func (s *sketch) draw(w *maker, o *port.Painting) (done bool, err error) {
	pen, name := w.gen.Drawer(), string(o.Name)
	if o.Kind == port.Feature {
		return pen.Feature(name, o.Seed, o.At, s)
	}
	err = w.land.With(func(k *chunks.Maker) (err error) {
		switch o.Kind {
		case port.Structure:
			done, err = pen.Structure(k.Land(), name, o.Seed, o.At, s)
		case port.Jigsaw:
			done, err = pen.Jigsaw(k.Land(), name, string(o.Target), o.Depth, o.Keeps, o.Seed, o.At, s)
		default:
			err = fmt.Errorf("painting of kind %d", o.Kind)
		}
		return err
	})
	return done, err
}

// sketch is the land that one painting sees.
type sketch struct {
	ctx   context.Context
	d     *world.Dimension
	look  port.Look
	order []*sketched                 // as they were asked for
	cells map[geom.ChunkPos]*sketched // the same, once there are more than a few
}

// few is how many chunks are found faster one after the other than in a map.
const few = 9

// sketched is a chunk of it.
type sketched struct {
	feature.Chunk
	from port.Scene
	low  int      // the first section of 16 blocks that it has
	was  []uint16 // the blocks as they were, in a part of the land. All of it would take too much memory
}

// sheets keeps the memory of the chunks, up to 200 KB for each.
var sheets sync.Pool

func (s *sketch) find(p geom.ChunkPos) *sketched {
	if s.cells != nil {
		return s.cells[p]
	}
	for _, c := range s.order {
		if c.X == p.X && c.Z == p.Z {
			return c
		}
	}
	return nil
}

func (s *sketch) At(x, z int32) *feature.Chunk {
	if c := s.find(geom.ChunkPos{X: x, Z: z}); c != nil {
		return &c.Chunk
	}
	return nil
}

func (s *sketch) Want(x0, z0, x1, z1, low, high int32) error {
	if len(s.order) > 0 && len(s.order[0].States) < int(s.d.Height())<<8 {
		s.free() // it was only a part of the land
	}
	var room [few]geom.ChunkPos
	missing := room[:0]
	for z := z0; z <= z1; z++ {
		for x := x0; x <= x1; x++ {
			if p := (geom.ChunkPos{X: x, Z: z}); s.find(p) == nil {
				missing = append(missing, p)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	scenes, err := s.look(s.ctx, missing)
	if err != nil {
		return err
	}
	if len(s.order)+len(missing) > few && s.cells == nil {
		s.cells = make(map[geom.ChunkPos]*sketched, len(missing))
		for _, c := range s.order {
			s.cells[geom.ChunkPos{X: c.X, Z: c.Z}] = c
		}
	}
	for i, from := range scenes {
		if from == nil {
			continue
		}
		c, _ := sheets.Get().(*sketched)
		if c == nil {
			c = &sketched{}
		}
		c.copy(s.d, missing[i], from, int(low-s.d.MinY)>>4, int(high-s.d.MinY)>>4)
		if s.order = append(s.order, c); s.cells != nil {
			s.cells[missing[i]] = c
		}
	}
	return nil
}

// free gives the memory back.
func (s *sketch) free() {
	for _, c := range s.order {
		c.from, c.Chunk = nil, feature.Chunk{States: c.States, Tiles: c.Tiles[:0]}
		sheets.Put(c)
	}
	s.order, s.cells = s.order[:0], nil
}

// copy makes the chunk what the scene shows from one section to below another.
func (c *sketched) copy(d *world.Dimension, p geom.ChunkPos, from port.Scene, low, high int) {
	n := (high - low) << 12
	if cap(c.States) < n {
		c.States = make([]uint16, n)
	}
	c.X, c.Z, c.States, c.from, c.low = p.X, p.Z, c.States[:n], from, low
	for i := low; i < high; i++ {
		from.Blocks(i + 1).Unpack(c.States[(i-low)<<12:][:world.Volume])
	}
	width := bits.Len32(uint32(d.Height()))
	mask := uint64(1)<<width - 1
	for _, kind := range [...]uint8{feature.Surface, feature.Floor, feature.Blocking, feature.BlockingNoLeaves} {
		to := c.Heights[kind][:0]
		for _, w := range from.HeightWords(kind) {
			for left := min(64/width, 256-len(to)); left > 0; left-- {
				to, w = append(to, d.MinY+int32(w&mask)), w>>width
			}
		}
	}
	c.Living()
	if c.was = c.was[:0]; n < int(d.Height())<<8 {
		c.was = append(c.was, c.States...)
		return
	}
	c.Learn = func() []uint16 { return biomesOf(d, from) }
}

// biomesOf returns the biome of each block.
func biomesOf(d *world.Dimension, from port.Scene) []uint16 {
	all := make([]uint16, d.Height()<<8)
	var cubes [world.Volume >> 6]uint16
	for i := range int(d.Sections) {
		to := all[i<<12:][:world.Volume]
		if d.BiomeSize() == world.Volume {
			from.Biomes(i + 1).Unpack(to)
			continue
		}
		from.Biomes(i + 1).Unpack(cubes[:])
		for k := range to {
			to[k] = cubes[k>>10<<4|k>>6&3<<2|k>>2&3]
		}
	}
	return all
}

// painted compares the copies with what they were made from.
func (s *sketch) painted() *port.Painted {
	p := &port.Painted{}
	var room [world.Volume]uint16
	for _, c := range s.order {
		for from := 0; from < len(c.States); from += world.Volume {
			was, now, section := &room, (*[world.Volume]uint16)(c.States[from:]), c.low+from>>12
			if len(c.was) > 0 {
				was = (*[world.Volume]uint16)(c.was[from:])
			} else {
				c.from.Blocks(section + 1).Unpack(was[:])
			}
			if *was == *now {
				continue
			}
			for k, state := range now {
				if state != was[k] {
					p.Blocks = append(p.Blocks, port.PaintedBlock{
						At:    geom.BlockPos{X: c.X<<4 + int32(k&15), Y: s.d.MinY + int32(section<<4+k>>8), Z: c.Z<<4 + int32(k>>4&15)},
						State: registry.State(state),
					})
				}
			}
		}
		for _, t := range c.Tiles {
			p.Tiles = append(p.Tiles, t.Data.Copy().Put("x", t.X).Put("y", t.Y).Put("z", t.Z))
		}
		p.Bodies = append(p.Bodies, c.Beings...)
	}
	return p
}

var _ chunks.Sight = (*sketch)(nil)
