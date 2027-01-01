// Package landmaker makes the land of the worlds of the server in Go.
package landmaker

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// most is how many chunks one world keeps in its Land, finished and unfinished together. A chunk of the overworld takes about
// 400 kB, so this holds about 240 MB of one world while it is made. The Land keeps a little more of its own before it drops
// the oldest.
const most = 600

// Maker makes the chunks of the worlds of the server. Each world that Go can make has a chunks.Generator of its own; a world
// that Go cannot make yet, and everything else, goes to other, the generator of the server for the rest.
type Maker struct {
	data  *registry.Data
	other port.Generator
	log   func(format string, args ...any)

	mu     sync.RWMutex
	worlds map[key.Key]*maker
}

// maker is what one registered world keeps: its seed and the Land that hands its chunks out.
type maker struct {
	seed int64
	land *chunks.Land
}

var (
	_ port.Generator = (*Maker)(nil)
	_ port.Locator   = (*Maker)(nil)
	_ port.Treasurer = (*Maker)(nil)
	_ port.Painter   = (*Maker)(nil)
	_ port.Fixer     = (*Maker)(nil)
	_ port.Remaker   = (*Maker)(nil)
	_ port.Renewer   = (*Maker)(nil)
)

// New returns a Maker that makes what it knows itself and gives the rest to other. log may be nil.
func New(data *registry.Data, other port.Generator, log func(format string, args ...any)) *Maker {
	if log == nil {
		log = func(string, ...any) {}
	}
	return &Maker{data: data, other: other, log: log, worlds: map[key.Key]*maker{}}
}

// home says how each dimension of the server is made here: the noise settings, the biomes and the name of the place, by the key
// of the dimension. The settings are the names of the files of the version pack, as the tests of the chunks package name them.
var home = map[key.Key][3]string{
	"minecraft:overworld":  {"minecraft:overworld", "overworld", "overworld"},
	"minecraft:the_nether": {"minecraft:nether", "nether", "nether"},
	"minecraft:the_end":    {"minecraft:end", "the_end", "end"},
}

// Register prepares a world. The land of one of the three dimensions of the server is read at once. One that has something this
// package cannot make yet goes to other for good, and so does one that is none of the three.
func (m *Maker) Register(d *world.Dimension, seed int64, structures bool) error {
	if d == nil {
		return errors.New("worldgen: there is no dimension to register")
	}
	home, known := home[d.Key]
	if !known {
		return fmt.Errorf("worldgen: %s is made by the other generator, not by Go", d.Key)
	}
	return m.register(d.Key, dimensionOptions(m.data, seed, home[0], home[1], d.MinY, d.Height(), structures))
}

// register makes the generator of a world with these settings. An error that wraps feature.ErrUnsupported leaves the world to
// other; every other error is returned.
func (m *Maker) register(k key.Key, o chunks.Options) error {
	g, err := chunks.New(o)
	if errors.Is(err, feature.ErrUnsupported) {
		m.Drop(k)
		m.log("%s: the other generator makes the land: %v", k, err)
		return nil
	}
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.worlds[k] = &maker{seed: o.Seed, land: g.NewLand(most)}
	m.mu.Unlock()
	return nil
}

// Drop forgets a world. Chunks that are being made go on and finish; nobody gets them any more.
func (m *Maker) Drop(k key.Key) {
	m.mu.Lock()
	delete(m.worlds, k)
	m.mu.Unlock()
}

// of returns the world of d, if it is registered.
func (m *Maker) of(d *world.Dimension) *maker {
	if d == nil {
		return nil
	}
	m.mu.RLock()
	w := m.worlds[d.Key]
	m.mu.RUnlock()
	return w
}

// Generate makes a chunk of a registered world, or asks the other generator for it.
func (m *Maker) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	w := m.of(d)
	if w == nil {
		if m.other == nil {
			return nil, nil, fmt.Errorf("worldgen: no generator for the dimension %s", d.Key)
		}
		return m.other.Generate(ctx, d, p)
	}
	var col *world.Column
	var beings []*nbt.Compound
	err := w.land.Chunk(ctx, p.X, p.Z, func(c *feature.Chunk) error {
		got, what, err := column(d, m.data, c)
		if err != nil {
			return err
		}
		col, beings = got, what
		return nil
	})
	if err != nil {
		if col != nil {
			col.Release()
		}
		return nil, nil, err
	}
	return col, beings, nil
}

// handOver gives a call that a world of its own does not answer to the other generator when it can take it. what and then are
// what comes back when the other generator cannot do it, as the router gives them today.
func handOver[T, R any](o port.Generator, take func(T) (R, error), what R, then error) (R, error) {
	if o == nil {
		return what, then
	}
	if t, ok := o.(T); ok {
		return take(t)
	}
	return what, then
}

// seeker is the place where a world begins. Not every generator has one.
type seeker interface {
	Origin(context.Context, *world.Dimension) (geom.ChunkPos, error)
}

// Locate hands a search to the other generator: nothing near enough when it cannot search.
func (m *Maker) Locate(ctx context.Context, d *world.Dimension, s port.Search) (*port.Spot, error) {
	return handOver(m.other, func(l port.Locator) (*port.Spot, error) { return l.Locate(ctx, d, s) }, nil, nil)
}

// Treasure hands a search for structures to the other generator: nothing near enough when it cannot find them.
func (m *Maker) Treasure(ctx context.Context, d *world.Dimension, w port.Treasure) (*port.Found, error) {
	return handOver(m.other, func(t port.Treasurer) (*port.Found, error) { return t.Treasure(ctx, d, w) }, nil, nil)
}

// Paint hands a painting to the other generator.
func (m *Maker) Paint(ctx context.Context, d *world.Dimension, o port.Painting) (*port.Painted, error) {
	return handOver(m.other, func(p port.Painter) (*port.Painted, error) { return p.Paint(ctx, d, o) }, nil, errors.ErrUnsupported)
}

// Fix hands one thing of an older version to the other generator.
func (m *Maker) Fix(ctx context.Context, kind port.OldKind, from int32, thing []byte) ([]byte, error) {
	return handOver(m.other, func(f port.Fixer) ([]byte, error) { return f.Fix(ctx, kind, from, thing) }, nil, errors.ErrUnsupported)
}

// Remake makes a chunk as if nobody had ever been there. A seed other than that of the world is a question for the other generator: a
// world of Go knows only its own.
func (m *Maker) Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error) {
	if w := m.of(d); w != nil && (seed == nil || *seed == w.seed) {
		col, _, err := m.Generate(ctx, d, p)
		return col, err
	}
	return handOver(m.other, func(r port.Remaker) (*world.Column, error) { return r.Remake(ctx, d, seed, p) }, nil, errors.ErrUnsupported)
}

// renewer brings the blocks of a structure of an older version up to date. Not every generator has one.
type renewer interface {
	Structure(context.Context, int32, []byte) ([]byte, error)
}

// Structure hands a structure of an older version to the other generator.
func (m *Maker) Structure(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return handOver(m.other, func(r renewer) ([]byte, error) { return r.Structure(ctx, from, data) }, nil, errors.ErrUnsupported)
}

// Origin hands the place where a world begins to the other generator: that place when it has no other.
func (m *Maker) Origin(ctx context.Context, d *world.Dimension) (geom.ChunkPos, error) {
	return handOver(m.other, func(s seeker) (geom.ChunkPos, error) { return s.Origin(ctx, d) }, geom.ChunkPos{}, nil)
}
