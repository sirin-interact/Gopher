package plugapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Nature is what the code of the game makes for editors of worlds.
type Nature interface {
	// Fix brings something of an older version up to date. Any goroutine but that of the ticks.
	Fix(ctx context.Context, kind port.OldKind, from int32, thing []byte) ([]byte, error)
	// Painter and Remaker return what is good for a level, or nil. It runs on any goroutine but that of the ticks.
	Painter(l *tick.Level) func(context.Context, port.Painting) (*port.Painted, error)
	Remaker(l *tick.Level) func(ctx context.Context, seed *int64, p geom.ChunkPos) (*world.Column, error)
	// Sketcher returns what paints without the code of the game, or nil.
	Sketcher(l *tick.Level) Sketch
}

// Sketch paints in the chunks of a level that are in memory, on the tick goroutine, or aside on any other one. An error that wraps
// errors.ErrUnsupported or port.ErrUnsaved leaves the painting to the Painter.
type Sketch func(ctx context.Context, what port.Painting, aside bool) (*port.Painted, error)

const (
	natureLimit = 5 * time.Minute // the code of the game may have to start first
	mostRemade  = 64              // chunks at once
)

// prepared are ops of plugin threads for which the tick goroutine has done its part.
type prepared struct {
	Unsupported
	draw   func() (*Drawing, error)
	remake func() ([]NewChunk, error)
}

func (p prepared) WorldDraw(int32, geom.BlockPos, bool, string, int64) (*Drawing, error) {
	return p.draw()
}
func (p prepared) WorldRemake(int32, *int64, []int32, []int32) ([]NewChunk, error) { return p.remake() }

func (a *API) fix(ctx context.Context, kind uint8, from int32, thing []byte) ([]byte, error) {
	b, err := a.game.Nature.Fix(ctx, port.OldKind(kind), from, thing)
	if errors.Is(err, port.ErrStops) {
		return nil, fmt.Errorf("%w: %v", ErrGone, err)
	} else if err != nil {
		return nil, fmt.Errorf("something of an older version stays as it is: %w", err)
	}
	return b, nil
}

func (o ops) DataFix(kind uint8, from int32, thing []byte) ([]byte, error) {
	if o.api.game.Nature == nil {
		return nil, ErrUnsupported
	}
	if kind > uint8(OldChunk) {
		return nil, fmt.Errorf("%w: there is no kind %d of old things", ErrArgument, kind)
	}
	content := append([]byte{}, thing...)
	return asideFor(o.api, natureLimit, "the code of Minecraft, which reads something of an older version", func(ctx context.Context) ([]byte, error) {
		return o.api.fix(ctx, kind, from, content)
	})
}

func (t pluginThread) DataFix(kind uint8, _ int32, _ []byte) ([]byte, error) {
	if t.ops.api.game.Nature == nil || kind > uint8(OldChunk) {
		return nil, ErrUnsupported
	}
	return nil, t.retry
}

func (d detached) DataFix(kind uint8, from int32, thing []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), natureLimit)
	defer cancel()
	return d.api.fix(ctx, kind, from, thing)
}

// drawing is something that a plugin wants to have drawn.
type drawing struct {
	what   port.Painting
	level  *tick.Level
	paint  func(context.Context, port.Painting) (*port.Painted, error) // once the files of the level are up to date
	sketch Sketch                                                      // or nil
}

func (a *API) drawing(w int32, at geom.BlockPos, structure bool, name string, seed int64) (*drawing, error) {
	l, err := a.level(w)
	if err != nil {
		return nil, err
	}
	if a.game.Nature == nil {
		return nil, ErrUnsupported
	}
	d := &drawing{what: port.Painting{Kind: port.Feature, Name: key.Key(name), At: at, Seed: seed}, level: l, paint: a.game.Nature.Painter(l), sketch: a.game.Nature.Sketcher(l)}
	if d.paint == nil {
		return nil, ErrUnsupported
	}
	if structure {
		d.what.Kind = port.Structure
	}
	return d, nil
}

// inMemory draws without the files and the code of the game, and says whether that was possible.
func (d *drawing) inMemory(ctx context.Context, aside bool) (_ *Drawing, done bool, err error) {
	if d.sketch == nil {
		return nil, false, nil
	}
	p, err := d.sketch(ctx, d.what, aside)
	if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, port.ErrUnsaved) {
		return nil, false, nil // a chunk that is not loaded may be on the disk
	}
	return described(p), true, err
}

func (d *drawing) fromDisk(ctx context.Context) (*Drawing, error) {
	p, err := d.paint(ctx, d.what)
	if errors.Is(err, port.ErrUnsaved) {
		return nil, fmt.Errorf("%w: %w", ErrUnloaded, err)
	}
	return described(p), err
}

// described is nil for nothing.
func described(p *port.Painted) *Drawing {
	if p == nil {
		return nil
	}
	blocks := make([]BlockSet, len(p.Blocks))
	for i, b := range p.Blocks {
		blocks[i] = BlockSet{X: b.At.X, Y: b.At.Y, Z: b.At.Z, S: b.State}
	}
	rest := nbt.NewCompound().Put("tiles", compounds(p.Tiles)).Put("entities", compounds(p.Bodies))
	return &Drawing{Blocks: blocks, Rest: nbt.Encode(nil, "", rest)}
}

func compounds(list []*nbt.Compound) *nbt.List {
	l := nbt.NewList(nbt.CompoundKind)
	for _, c := range list {
		l.Items = append(l.Items, c)
	}
	return l
}

const drawingIs = "the code of Minecraft, which puts something into the world for a plugin"

func (o ops) WorldDraw(w int32, at geom.BlockPos, structure bool, name string, seed int64) (*Drawing, error) {
	d, err := o.api.drawing(w, at, structure, name, seed)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	if got, done, err := d.inMemory(ctx, false); done {
		return got, err
	}
	if err := o.api.game.Chunks.WriteLevel(ctx, d.level); err != nil {
		return nil, err
	}
	return asideFor(o.api, natureLimit, drawingIs, d.fromDisk)
}

// WorldDraw has a feature at once. A structure may be large, so the thread of the plugin draws that itself, in copies.
func (t pluginThread) WorldDraw(w int32, at geom.BlockPos, structure bool, name string, seed int64) (*Drawing, error) {
	d, err := t.ops.api.drawing(w, at, structure, name, seed)
	if err != nil {
		return nil, err
	}
	if !structure {
		if got, done, err := d.inMemory(context.Background(), false); done {
			return got, err
		}
	}
	return nil, &Retry{With: prepared{draw: func() (*Drawing, error) {
		ctx, cancel := context.WithTimeout(context.Background(), natureLimit)
		defer cancel()
		if structure {
			if got, done, err := d.inMemory(ctx, true); done {
				return got, err
			}
		}
		saved := make(chan error, 1)
		t.ops.api.opt.Loop.Post(func() { t.ops.api.game.Chunks.SaveAll(false, func(err error) { saved <- err }) })
		select {
		case err := <-saved:
			if err != nil {
				return nil, err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return d.fromDisk(ctx)
	}}}
}

func (a *API) remaking(w int32, seed *int64, x, z []int32) (func(context.Context) ([]NewChunk, error), error) {
	l, err := a.level(w)
	if err != nil {
		return nil, err
	}
	if len(x) != len(z) || len(x) > mostRemade {
		return nil, fmt.Errorf("%w: at most %d chunks at once", ErrArgument, mostRemade)
	}
	places := make([]geom.ChunkPos, len(x))
	for i := range x {
		if places[i] = (geom.ChunkPos{X: x[i], Z: z[i]}); checkChunk(places[i]) != nil {
			return nil, checkChunk(places[i])
		}
	}
	if a.game.Nature == nil {
		return nil, ErrUnsupported
	}
	remake := a.game.Nature.Remaker(l)
	if remake == nil {
		return nil, ErrUnsupported
	}
	return func(ctx context.Context) ([]NewChunk, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		type result struct {
			i   int
			c   NewChunk
			err error
		}
		made := make(chan result, len(places))
		for i, p := range places {
			go func() {
				c, err := remake(ctx, seed, p)
				if err != nil {
					made <- result{i: i, err: err}
					return
				}
				defer c.Release()
				made <- result{i: i, c: newChunk(c)}
			}()
		}
		list := make([]NewChunk, len(places))
		for range places {
			r := <-made
			if r.err != nil {
				return nil, r.err
			}
			list[r.i] = r.c
		}
		return list, nil
	}, nil
}

func newChunk(c *world.Column) NewChunk {
	n := NewChunk{X: c.Pos.X, Z: c.Pos.Z}
	var s section
	for y := range c.Dim.Sections {
		y += c.Dim.MinY >> 4
		n.Blocks = append(n.Blocks, append([]byte{}, s.blocks(c, y)...))
		n.Biomes = append(n.Biomes, append([]byte{}, s.biomes(c, y)...))
	}
	var tiles []*nbt.Compound
	for _, at := range tilesOf(c) {
		if e := c.Entity(at); e != nil && e.Extra != nil {
			tiles = append(tiles, e.Extra.Clone().Put("x", at.X).Put("y", at.Y).Put("z", at.Z))
		}
	}
	n.Tiles = nbt.Encode(nil, "", nbt.NewCompound().Put("tiles", compounds(tiles)))
	return n
}

func (o ops) WorldRemake(w int32, seed *int64, x, z []int32) ([]NewChunk, error) {
	remake, err := o.api.remaking(w, seed, x, z)
	if err != nil {
		return nil, err
	}
	return asideFor(o.api, natureLimit, "the code of Minecraft, which makes new land for a plugin", remake)
}

func (t pluginThread) WorldRemake(w int32, seed *int64, x, z []int32) ([]NewChunk, error) {
	remake, err := t.ops.api.remaking(w, seed, x, z)
	if err != nil {
		return nil, err
	}
	return nil, &Retry{With: prepared{remake: func() ([]NewChunk, error) {
		ctx, cancel := context.WithTimeout(context.Background(), natureLimit)
		defer cancel()
		return remake(ctx)
	}}}
}
