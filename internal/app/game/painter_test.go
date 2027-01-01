package game

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// artist knows a few things by heart and does the rest from the disk.
type artist struct {
	guide
	state registry.State
	log   chan string
}

func (a *artist) one(o port.Painting) *port.Painted {
	return &port.Painted{Blocks: []port.PaintedBlock{{At: o.At, State: a.state}}}
}

func (a *artist) Paint(_ context.Context, _ *world.Dimension, o port.Painting) (*port.Painted, error) {
	a.log <- "disk " + string(o.Name)
	return a.one(o), nil
}

func (a *artist) Sketch(ctx context.Context, _ *world.Dimension, o port.Painting, look port.Look) (*port.Painted, error) {
	scenes, err := look(ctx, []geom.ChunkPos{o.At.Chunk()})
	if err != nil {
		return nil, err
	}
	switch s := scenes[0].(type) {
	case nil:
		a.log <- "away " + string(o.Name)
		return nil, port.ErrUnsaved
	case *world.Column:
		a.log <- "column " + string(o.Name)
	case *world.Image:
		a.log <- "image " + string(o.Name)
	default:
		return nil, fmt.Errorf("a chunk is a %T", s)
	}
	switch o.Name {
	case "minecraft:strange":
		return nil, errors.ErrUnsupported
	case "minecraft:big":
		return nil, nil
	}
	return a.one(o), nil
}

func (a *artist) said() (l []string) {
	for len(a.log) > 0 {
		l = append(l, <-a.log)
	}
	return l
}

// TestPaintingsInMemory has commands put things down. Features are there at once, structures come from copies of the chunks, and only what
// cannot be done that way goes over the disk.
func TestPaintingsInMemory(t *testing.T) {
	data := testData()
	a := &artist{state: stateOf(data, "minecraft:glass"), log: make(chan string, 20)}
	r := start(t, newDisk(data), func(o *Options) { o.Terrain = a })
	r.join("Alice")
	r.until("the land around her", func() (ok bool) {
		r.do(func() { ok = r.main().level.Blocks.Column(geom.ChunkPos{}) != nil })
		return ok
	})
	far := geom.BlockPos{X: 100000, Y: 20}
	for i, c := range []struct {
		kind port.PaintingKind
		name key.Key
		at   geom.BlockPos
		log  []string
		err  error
		now  bool // before Paint returns
	}{
		{port.Feature, "minecraft:tree", geom.BlockPos{X: 3, Y: 20, Z: 3}, []string{"column minecraft:tree"}, nil, true},
		{port.Structure, "minecraft:hut", geom.BlockPos{X: 4, Y: 20, Z: 3}, []string{"image minecraft:hut"}, nil, false},
		{port.Jigsaw, "minecraft:pool", geom.BlockPos{X: 5, Y: 20, Z: 3}, []string{"image minecraft:pool"}, nil, false},
		{port.Feature, "minecraft:strange", geom.BlockPos{X: 6, Y: 20, Z: 3}, []string{"column minecraft:strange", "disk minecraft:strange"}, nil, false},
		{port.Structure, "minecraft:strange", geom.BlockPos{X: 7, Y: 20, Z: 3}, []string{"image minecraft:strange", "disk minecraft:strange"}, nil, false},
		{port.Feature, "minecraft:big", geom.BlockPos{X: 8, Y: 20, Z: 3}, []string{"column minecraft:big"}, cmds.ErrNoRoom, true},
		{port.Structure, "minecraft:big", geom.BlockPos{X: 9, Y: 20, Z: 3}, []string{"image minecraft:big"}, cmds.ErrNoRoom, false},
		{port.Feature, "minecraft:tree", far, nil, port.ErrUnsaved, true},
		{port.Structure, "minecraft:hut", far, []string{"away minecraft:hut"}, port.ErrUnsaved, false},
	} {
		answer, now := make(chan error, 1), false
		r.do(func() {
			r.painter().Paint(r.main().level, port.Painting{Kind: c.kind, Name: c.name, At: c.at}, func(err error) { answer <- err })
			now = len(answer) > 0
		})
		if err := <-answer; !errors.Is(err, c.err) || (err == nil) != (c.err == nil) {
			t.Errorf("%d: %v", i, err)
		}
		if got := a.said(); fmt.Sprint(got) != fmt.Sprint(c.log) || now != c.now {
			t.Errorf("%d: %q, done at once %t", i, got, now)
		}
		if there := r.block(c.at) == a.state; there != (c.err == nil && c.at != far) {
			t.Errorf("%d: the block is there: %t", i, there)
		}
	}
	r.stop(server.ExitOK)
}

// TestDrawingsForPlugins has plugins ask for what would be different. The world stays as it is.
func TestDrawingsForPlugins(t *testing.T) {
	data := testData()
	a := &artist{state: stateOf(data, "minecraft:glass"), log: make(chan string, 20)}
	h := &host{}
	r := startWithHost(t, newDisk(data), h, func(o *Options) { o.Terrain = a })
	r.join("Alice")
	r.until("the land around her", func() (ok bool) {
		r.do(func() { ok = r.main().level.Blocks.Column(geom.ChunkPos{}) != nil })
		return ok
	})
	at := geom.BlockPos{X: 3, Y: 20, Z: 3}
	for _, c := range []struct {
		aside, structure bool // on a thread of the plugin
		name             string
		retry            bool
		log              string
	}{
		{false, false, "minecraft:tree", false, "[column minecraft:tree]"},
		{false, true, "minecraft:hut", false, "[column minecraft:hut]"},
		{false, false, "minecraft:strange", false, "[column minecraft:strange disk minecraft:strange]"},
		{true, false, "minecraft:tree", false, "[column minecraft:tree]"},
		{true, true, "minecraft:hut", true, "[image minecraft:hut]"},
		{true, false, "minecraft:strange", true, "[column minecraft:strange disk minecraft:strange]"},
		{true, true, "minecraft:strange", true, "[image minecraft:strange disk minecraft:strange]"},
	} {
		core := r.API().Core()
		if c.aside {
			core = r.API().Async()
		}
		var got *plugapi.Drawing
		var err error
		r.do(func() { got, err = core.WorldDraw(0, at, c.structure, c.name, 7) })
		var again *plugapi.Retry
		if errors.As(err, &again) != c.retry {
			t.Errorf("%+v: %v", c, err)
			continue
		}
		if c.retry {
			got, err = again.With.WorldDraw(0, at, c.structure, c.name, 7)
		}
		if err != nil || got == nil || len(got.Blocks) != 1 || got.Blocks[0] != (plugapi.BlockSet{X: 3, Y: 20, Z: 3, S: a.state}) {
			t.Errorf("%+v: %+v, %v", c, got, err)
		}
		if said := fmt.Sprint(a.said()); said != c.log {
			t.Errorf("%+v: %s", c, said)
		}
		if r.block(at) == a.state {
			t.Errorf("%+v: the drawing came into the world", c)
		}
	}
	r.stop(server.ExitOK)
}
