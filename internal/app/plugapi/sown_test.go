package plugapi

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestPluginsAddToLandOfTheGame keeps what the game knows of a chunk besides its blocks.
func TestPluginsAddToLandOfTheGame(t *testing.T) {
	r := newRig(t)
	stone, chest := r.state("minecraft:stone"), r.state("minecraft:chest")
	dim, at := r.levels[0].Dim, geom.ChunkPos{X: -2, Z: 3}
	low, high, fresh := geom.BlockPos{X: -30, Y: 5, Z: 52}, geom.BlockPos{X: -30, Y: 20, Z: 52}, geom.BlockPos{X: -29, Y: 6, Z: 52}
	made := 0
	under := fake.GeneratorFunc(func(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
		made++
		c := d.NewColumn(p)
		c.Extra = nbt.NewCompound().Put("structures", "a village")
		c.FluidTicks = []world.ScheduledTick{{Pos: low}}
		for _, at := range []geom.BlockPos{low, high} {
			c.Set(at.X, at.Y, at.Z, chest)
			c.PutEntity(&world.BlockEntity{Type: r.data.ID(tileRegistry, "minecraft:chest"), Pos: at, Extra: nbt.NewCompound().Put("LootTable", "of:game")})
		}
		c.BuildHeights()
		return c, []*nbt.Compound{nbt.NewCompound().Put("id", "minecraft:cow")}, nil
	})
	g := r.api.Sown(7, under)
	generate := func(what string, asked int, mobs int) *world.Column {
		t.Helper()
		made = 0
		c, all, err := g.Generate(t.Context(), dim, at)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if made != asked || len(all) != mobs || !c.Extra.Has("structures") || len(c.FluidTicks) != 1 {
			t.Errorf("%s: made %d times with %d entities, and the game keeps %v and %v", what, made, len(all), c.Extra, c.FluidTicks)
		}
		loot, _ := c.Entity(high).Extra.String("LootTable")
		if c.Get(high.X, high.Y, high.Z) != chest || loot != "of:game" {
			t.Errorf("%s: the chest above is %+v", what, c.Entity(high))
		}
		return c
	}
	generate("without a plugin", 1, 1).Release()

	var answer func(*event.ChunkGenerate)
	r.host.On(event.KindChunkGenerate, func(e event.Event) { answer(e.(*event.ChunkGenerate)) })
	answer = func(e *event.ChunkGenerate) {
		if e.W != 7 || e.X != -2 || e.Z != 3 || len(e.Tiles) != 2 || len(e.Entities) != 1 {
			t.Errorf("the plugin sees %+v", e)
		}
	}
	generate("a plugin that only looks", 1, 1).Release()

	cells := make([]uint16, world.Volume)
	cells[6<<8|4<<4|3], cells[6<<8|4<<4|4] = uint16(chest), uint16(stone)
	plant := func(e *event.ChunkGenerate) {
		e.Sections[1] = numbers(cells...)
		e.Tiles = append(e.Tiles[:0:0], e.Tiles...)
		for _, v := range e.Tiles {
			if y, _ := v.(*nbt.Compound).Int32("y"); y == low.Y {
				v.(*nbt.Compound).Put("y", fresh.Y).Put("x", fresh.X).Put("LootTable", "of:plugin")
			}
		}
		e.Entities = append(e.Entities, nbt.NewCompound().Put("id", "minecraft:sheep"))
		e.BlockTicks = []geom.BlockPos{fresh}
	}
	answer = func(e *event.ChunkGenerate) { e.Sections = append([][]byte{}, e.Sections...); plant(e) }
	c := generate("a plugin that plants", 1, 2)
	loot := ""
	if x := c.Entity(fresh); x != nil {
		loot, _ = x.Extra.String("LootTable")
	}
	if c.Get(fresh.X+1, fresh.Y, fresh.Z) != stone || c.Get(low.X, low.Y, low.Z) != 0 || c.Entity(low) != nil || loot != "of:plugin" || len(c.BlockTicks) != 1 {
		t.Errorf("what it planted is %v with %q and %d updates", c.Entities, loot, len(c.BlockTicks))
	}
	if h := c.Height(world.MotionBlocking, fresh.X+1, fresh.Z); h != fresh.Y+1 {
		t.Errorf("the height above a new stone is %d", h)
	}
	c.Release()

	answer = func(e *event.ChunkGenerate) {
		e.Sections, e.Entities = append([][]byte{}, e.Sections...), nil
		e.Sections[0], e.Sections[1] = numbers(uint16(stone)), numbers(65535)
	}
	c = generate("a plugin that is wrong", 2, 1)
	if c.Get(-32, dim.MinY, 48) == stone {
		t.Error("a part of what was wrong is there")
	}
	c.Release()
}

func TestPluginsThatHangWhileTheyAdd(t *testing.T) {
	r := newRig(t)
	made := 0
	under := fake.GeneratorFunc(func(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
		made++
		return d.NewColumn(p), nil, nil
	})
	g := &sown{api: &API{bus: deaf{}, data: r.data, log: r.log}, under: under, patience: 20 * time.Millisecond}
	c, _, err := g.Generate(t.Context(), r.levels[0].Dim, geom.ChunkPos{})
	if err != nil || made != 2 || g.failures.Load() != 1 {
		t.Fatalf("made %d times: %v", made, err)
	}
	c.Release()
	g.api.bus = crashed{}
	if _, _, err := g.Generate(t.Context(), r.levels[0].Dim, geom.ChunkPos{}); !errors.Is(err, port.ErrHostGone) || g.failures.Load() != 1 {
		t.Errorf("without the program of the plugins: %v", err)
	}
	g.api.bus = deaf{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := g.Generate(ctx, r.levels[0].Dim, geom.ChunkPos{}); !errors.Is(err, context.Canceled) {
		t.Errorf("for a world that closes: %v", err)
	}
}

type crashed struct{ deaf }

func (crashed) FireAsync(context.Context, event.Event) error {
	return fmt.Errorf("crash: %w", port.ErrHostGone)
}

// distantLand works outside of this process.
type distantLand struct{ fake.GeneratorFunc }

func (distantLand) Parallel() int { return 7 }
func (distantLand) Origin(context.Context, *world.Dimension) (geom.ChunkPos, error) {
	return geom.ChunkPos{X: 5}, nil
}

func TestLandForPluginsIsFarAwayAsBefore(t *testing.T) {
	r := newRig(t)
	g := r.api.Sown(0, distantLand{})
	if n := g.(chunks.Remote).Parallel(); n != 7 {
		t.Errorf("%d chunks at once", n)
	}
	if at, err := g.(chunks.Seeker).Origin(t.Context(), nil); at.X != 5 || err != nil {
		t.Errorf("the spawn is around %v, %v", at, err)
	}
	g = r.api.Sown(0, fake.GeneratorFunc(nil))
	if _, seeks := g.(chunks.Seeker); seeks || g.(chunks.Remote).Parallel() < 1 {
		t.Error("land that does not know its spawn says it does, or a worker waits for plugins")
	}
}

// TestSpawnOfWorldsOfPlugins is looked for around 0 0 when the generator names no place, as on Paper since 26.3. Before, Paper asked the climate of the game.
func TestSpawnOfWorldsOfPlugins(t *testing.T) {
	r := newRig(t)
	for _, x := range []struct {
		data  int32
		under port.Generator
		want  int32
	}{{5023, distantLand{}, 0}, {5023, nil, 0}, {4903, distantLand{}, 5}, {4903, fake.GeneratorFunc(nil), 0}, {4903, nil, 0}} {
		r.data.Version.Data = x.data
		at, err := r.api.Maker(0, x.under).(chunks.Seeker).Origin(t.Context(), nil)
		if at != (geom.ChunkPos{X: x.want}) || err != nil {
			t.Errorf("version %d over %T: %v, %v", x.data, x.under, at, err)
		}
	}
}

var _ port.Generator = (*sown)(nil)
