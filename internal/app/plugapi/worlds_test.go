package plugapi

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestWorldsOfPlugins(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	var loaded []int32
	stay := true
	r.host.On(event.KindWorldLoad, func(e event.Event) { loaded = append(loaded, e.(*event.WorldLoad).W) })
	r.host.On(event.KindWorldUnload, func(e event.Event) { e.(*event.WorldUnload).Cancelled = stay })
	r.do(func() {
		core := r.api.Core()
		for _, key := range []string{"", "arena", ":arena", "minecraft:"} {
			_, err := core.WorldCreate(NewWorld{Key: key, Name: "arena"})
			r.wantErr("a world with the key "+key, err, ErrArgument)
		}
		_, err := core.WorldCreate(NewWorld{Key: "minecraft:arena", Name: "Arena", Spawn: &Loc{Y: math.NaN()}})
		r.wantErr("a world that begins nowhere", err, ErrArgument)
		_, err = core.WorldCreate(NewWorld{Key: "minecraft:overworld", Name: "world"})
		r.wantErr("a second overworld", err, ErrState)
		info, err := core.WorldCreate(NewWorld{Key: "minecraft:arena", Name: "Arena"})
		if err != nil || info.W != 2 || info.Key != "minecraft:arena" || !slices.Equal(loaded, []int32{2}) {
			t.Fatalf("got %+v, %v, loaded %v", info, err, loaded)
		}
		if last := r.host.worlds[len(r.host.worlds)-1]; last.W != 2 {
			t.Errorf("the plugins know %+v", last)
		}
		if v, err := core.WorldGet(2, "data"); err != nil || nbt.Format(v) != "{}" {
			t.Errorf("a new world has the data %v, %v", v, err)
		}
		if err := core.WorldSet(2, "data", nbt.NewCompound().Put("a", "b")); err != nil {
			t.Error(err)
		}
		if v, _ := core.WorldGet(2, "data"); !v.(*nbt.Compound).Has("a") {
			t.Error("the world does not keep its data itself")
		}
		if ok, err := core.WorldTickets(2, 0, 0, "Arenas", true); !ok || err != nil {
			t.Errorf("a ticket: %v, %v", ok, err)
		}
		if _, err := core.WorldChunk(2, 0, 0, true); err != nil {
			t.Error(err)
		}
		if ok, err := core.WorldUnload(0, true); ok || err != nil {
			t.Errorf("the main world: %v, %v", ok, err)
		}
		if ok, err := core.WorldUnload(2, true); ok || err != nil {
			t.Errorf("another plugin keeps the world: %v, %v", ok, err)
		}
		stay = false
		r.api.game.Worlds.(*atlas).fail = errors.New("disk is full")
		if ok, err := core.WorldUnload(2, true); ok || err != nil || !slices.Contains(r.log.lines, "ERROR The world minecraft:arena stays: disk is full") {
			t.Errorf("a world that cannot be saved: %v, %v", ok, err)
		}
		r.api.game.Worlds.(*atlas).fail = nil
		if ok, err := core.WorldUnload(2, true); !ok || err != nil {
			t.Errorf("unload: %v, %v", ok, err)
		}
		if !slices.Contains(r.host.log, "no world 2") || len(r.api.tickets) != 0 {
			t.Errorf("%d tickets are left, the plugins heard %q", len(r.api.tickets), r.host.log)
		}
		_, err = core.WorldUnload(2, true)
		r.wantErr("a world that is gone", err, ErrGone)
		if list, _ := core.ServerWorlds(); len(list) != 2 {
			t.Errorf("worlds are %+v", list)
		}
	})
}

// TestNobodyArrivesInAClosedWorld has a plugin that closes a world when it hears that something appears there.
func TestNobodyArrivesInAClosedWorld(t *testing.T) {
	r := newRig(t)
	var w int32
	var heard []string
	r.host.On(event.KindItemSpawn, func(event.Event) {
		if heard = append(heard, "appears"); len(heard) == 1 {
			if ok, err := r.api.Core().WorldUnload(w, false); !ok || err != nil {
				t.Errorf("unload: %v, %v", ok, err)
			}
		}
	})
	r.host.On(event.KindEntityEnters, func(event.Event) { heard = append(heard, "enters") })
	r.host.On(event.KindBlockDrops, func(event.Event) { heard = append(heard, "drops") })
	r.do(func() {
		info, err := r.api.Core().WorldCreate(NewWorld{Key: "minecraft:arena", Name: "Arena"})
		if err != nil {
			t.Fatal(err)
		}
		w = info.W
		if _, err := r.api.Core().WorldMake(Loc{W: w, X: 8, Y: 5, Z: 8}, r.typeOf("cow"), nil); err != nil {
			t.Fatal(err)
		}
		l, err := r.api.level(w)
		if err != nil {
			t.Fatal(err)
		}
		for range 3 {
			r.entities.DropItem(l, geom.Vec3{X: 8, Y: 5, Z: 8}, geom.Vec3{}, r.stones(1), 0)
		}
		r.entities.Award(l, geom.Vec3{X: 8, Y: 5, Z: 8}, 3)
		if left := r.api.Yielding(nil, blocks.Place{Level: l}, []*entity.Entity{r.entities.Loose(l, geom.Vec3{X: 8, Y: 5, Z: 8}, r.stones(1))}); len(left) != 0 {
			t.Errorf("a block of the closed world drops %d items", len(left))
		}
		if !slices.Equal(heard, []string{"appears"}) {
			t.Errorf("the plugins heard %q", heard)
		}
		if len(r.host.gone) != 2 || r.host.log[len(r.host.log)-1] != "no world 2" {
			t.Errorf("a cow that was made and an item go before their world: %+v, %q", r.host.gone, r.host.log)
		}
		for _, one := range r.host.gone {
			if one.last.At.W != w {
				t.Errorf("one was in the world %d in the end", one.last.At.W)
			}
		}
	})
}

func TestAWorldWithPlayersStays(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		if ok, err := r.api.Core().EntityTeleport(c.id, Loc{W: 1, X: 8, Y: 0, Z: 8}, "PLUGIN", 0); !ok || err != nil {
			t.Fatal(ok, err)
		}
	})
	r.ticks(2)
	r.do(func() {
		if ok, err := r.api.Core().WorldUnload(1, false); ok || err != nil {
			t.Errorf("unloaded: %v, %v", ok, err)
		}
	})
}

// TestPartsOfNewLand come from the plugin that makes the chunks.
func TestPartsOfNewLand(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core, worlds := r.api.Core(), r.api.game.Worlds.(*atlas)
		for _, parts := range []port.Parts{port.Noise | port.Mobs, 0, port.AllParts} {
			if err := core.WorldSet(0, "parts", int32(parts)); err != nil || worlds.parts != parts {
				t.Errorf("%b has become %b, %v", parts, worlds.parts, err)
			}
		}
		for _, v := range []any{int32(-1), int32(port.AllParts) + 1, "all"} {
			r.wantErr("parts that nobody knows", core.WorldSet(0, "parts", v), ErrArgument)
		}
	})
}

// numbers is the form of a section or its biomes on the way to a plugin.
func numbers(list ...uint16) (b []byte) {
	for _, v := range list {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	return b
}

func TestChunksOfPlugins(t *testing.T) {
	r := newRig(t)
	stone, chest := uint16(r.data.Blocks[r.data.ID("minecraft:block", "minecraft:stone")].Default), uint16(r.data.Blocks[r.data.ID("minecraft:block", "minecraft:chest")].Default)
	dim, at := r.levels[0].Dim, geom.ChunkPos{X: -2, Z: 3}
	cells := make([]uint16, world.Volume)
	cells[5<<8|4<<4|3] = chest
	var seen *event.ChunkGenerate
	m := r.api.Maker(7, func(port.Shaper) (port.Generator, error) { return nil, nil })
	if _, _, err := m.Generate(t.Context(), dim, at); !errors.Is(err, errNoMaker) {
		t.Errorf("without a plugin: %v", err)
	}
	answer := func(e *event.ChunkGenerate) {
		e.Sections, e.Biomes = [][]byte{numbers(stone), numbers(cells...)}, [][]byte{numbers(1)}
		e.Tiles = []any{nbt.NewCompound().Put("x", int32(-32+3)).Put("y", int32(5)).Put("z", int32(48+4)).Put("id", "minecraft:chest").Put("LootTable", "a:b")}
		e.Entities = []any{nbt.NewCompound().Put("id", "minecraft:cow")}
		e.BlockTicks, e.FluidTicks = []geom.BlockPos{{X: -29, Y: 5, Z: 52}}, []geom.BlockPos{{X: -29, Y: 5, Z: 52}}
	}
	r.host.On(event.KindChunkGenerate, func(e event.Event) { seen = e.(*event.ChunkGenerate); answer(seen) })
	c, mobs, err := m.Generate(t.Context(), dim, at)
	if err != nil {
		t.Fatal(err)
	}
	if seen.W != 7 || seen.X != -2 || seen.Z != 3 || len(mobs) != 1 {
		t.Errorf("the plugin was asked for %+v and made %d entities", seen, len(mobs))
	}
	if c.Get(-32, -16, 48) != 1 && uint16(c.Get(-32, -16, 48)) != stone || uint16(c.Get(-29, 5, 52)) != chest || c.Get(-32, 20, 48) != 0 {
		t.Error("the blocks are wrong")
	}
	if c.Biome(-32, -16, 48) != 1 || c.Biome(-32, 20, 48) != 0 {
		t.Error("the biomes are wrong")
	}
	if e := c.Entity(geom.BlockPos{X: -29, Y: 5, Z: 52}); e == nil || !e.Extra.Has("LootTable") || e.Extra.Has("x") {
		t.Errorf("the chest is %+v", e)
	}
	if len(c.BlockTicks) != 1 || c.BlockTicks[0].Target != r.data.ID("minecraft:block", "minecraft:chest") || len(c.FluidTicks) != 0 {
		t.Errorf("updates of blocks %+v and of fluids where none are %+v", c.BlockTicks, c.FluidTicks)
	}
	if h := c.Height(world.MotionBlocking, -29, 52); h != 6 {
		t.Errorf("height is %d", h)
	}
	c.Release()

	under := fake.GeneratorFunc(func(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
		c := d.NewColumn(p)
		c.FluidTicks = []world.ScheduledTick{{Pos: geom.BlockPos{X: -30, Y: 5, Z: 52}}}
		c.Extra = nbt.NewCompound().Put("structures", nbt.NewCompound())
		cells := [world.Volume]uint16(cells)
		return c, []*nbt.Compound{nbt.NewCompound()}, c.Fill(2, &cells)
	})
	var given int
	answer = func(e *event.ChunkGenerate) { given = len(e.Sections[1]) }
	c, mobs, err = r.api.Maker(7, func(port.Shaper) (port.Generator, error) { return under, nil }).Generate(t.Context(), dim, at)
	if err != nil || given != stateBytes*world.Volume || uint16(c.Get(-29, 5, 52)) != chest || len(mobs) != 1 || len(c.FluidTicks) != 1 || !c.Extra.Has("structures") {
		t.Errorf("what is underneath got lost: %d bytes, %v", given, err)
	}
	c.Release()

	var asked []int
	answer = func(e *event.ChunkGenerate) {
		if asked = append(asked, len(e.Sections)); len(e.Sections) == 0 {
			e.Sections = [][]byte{numbers(stone)}
		}
	}
	c, _, err = r.api.Maker(7, func(shape port.Shaper) (port.Generator, error) {
		return fake.GeneratorFunc(func(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
			c, err := shape(ctx, d, p)
			if err == nil {
				c.Set(-32, 20, 48, registry.State(chest))
			}
			return c, nil, err
		}), nil
	}).Generate(t.Context(), dim, at)
	if err != nil || len(asked) != 2 || asked[0] != 0 || asked[1] == 0 || uint16(c.Get(-32, -16, 48)) != stone || uint16(c.Get(-32, 20, 48)) != chest {
		t.Errorf("the game goes on with what the plugin was asked for with %v sections, %v", asked, err)
	}
	c.Release()

	for what, spoil := range map[string]func(*event.ChunkGenerate){
		"blocks: ":         func(e *event.ChunkGenerate) { e.Sections = [][]byte{numbers(65535)} },
		"section 0: ":      func(e *event.ChunkGenerate) { e.Sections = [][]byte{{1}} },
		"biomes: ":         func(e *event.ChunkGenerate) { e.Biomes = [][]byte{numbers(65535)} },
		"a block entity":   func(e *event.ChunkGenerate) { e.Tiles = []any{nbt.NewCompound()} },
		"an update at":     func(e *event.ChunkGenerate) { e.FluidTicks = []geom.BlockPos{{X: 5}} },
		"an entity that":   func(e *event.ChunkGenerate) { e.Entities = []any{"cow"} },
		"at 0 0 0":         func(e *event.ChunkGenerate) { e.Tiles = []any{nil} },
		"bytes for 4096 p": func(e *event.ChunkGenerate) { e.Sections = [][]byte{nil} },
	} {
		answer = spoil
		if _, _, err := m.Generate(t.Context(), dim, at); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if n, _ := m.(interface{ Parallel() int }); n == nil || n.Parallel() < 1 {
		t.Error("a worker would wait for the plugin")
	}
}

func TestNewLand(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		far := r.here(5000, 1, 3)
		id, err := core.WorldMake(far, r.typeOf("cow"), nbt.NewCompound().Put("varied", int32(2)).Put("Age", int32(-5)))
		if err != nil {
			t.Fatal(err)
		}
		saved, err := core.LandTake(id)
		c, _ := saved.(*nbt.Compound)
		if name, _ := c.String("id"); err != nil || name != "minecraft:cow" || number(c, "Age") != -5 {
			t.Errorf("a cow in new land is saved as %v, %v", c, err)
		}
		_, err = core.LandTake(id)
		r.wantErr("a cow that went into its chunk", err, ErrGone)
		cow := r.spawnCow(r.here(3, 1, 3))
		_, err = core.LandTake(cow)
		r.wantErr("a cow of the world", err, ErrArgument)
	})
	x := plot{corner: geom.BlockPos{X: -1, Y: 60, Z: -1}, side: 3, top: 70, states: []byte{0, 1, 0, 2, 0xff, 0xff, 0, 4}}
	for _, c := range []struct {
		at   geom.BlockPos
		want registry.State
		ok   bool
	}{
		{geom.BlockPos{X: -1, Y: 60, Z: -1}, 1, true}, {geom.BlockPos{X: -1, Y: 60}, 4, true}, {geom.BlockPos{Y: 69}, 0, true},
		{geom.BlockPos{X: 1, Y: 60, Z: -1}, nowhere, false}, {geom.BlockPos{Y: 70}, 0, false}, {geom.BlockPos{Y: 59}, 0, false}, {geom.BlockPos{X: 2, Y: 60}, 0, false},
	} {
		if s, ok := x.Get(c.at); s != c.want || ok != c.ok {
			t.Errorf("at %v is %d, %v", c.at, s, ok)
		}
	}
}

// deaf never answers.
type deaf struct{ event.Bus }

func (deaf) Wants(event.Kind) bool { return true }
func (deaf) FireAsync(ctx context.Context, _ event.Event) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestAGeneratorThatHangs(t *testing.T) {
	r := newRig(t)
	alone := func(port.Shaper) (port.Generator, error) { return nil, nil }
	m := &maker{api: &API{bus: deaf{}, data: r.data}, under: alone, patience: 20 * time.Millisecond}
	if _, _, err := m.Generate(t.Context(), r.levels[0].Dim, geom.ChunkPos{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
}

func TestGeneratorsOfTheSettings(t *testing.T) {
	r := newRig(t)
	r.host.generators = map[string]string{"Plots:big": "", "Caves": "normal"}
	r.do(func() {
		if under, err := r.api.Generator("minecraft:plots", "plots", "Caves"); under != "normal" || err != nil {
			t.Errorf("got %q, %v", under, err)
		}
		if _, err := r.api.Generator("minecraft:plots", "plots", "Missing"); err == nil {
			t.Error("found a generator that is not there")
		}
	})
}

var _ port.Generator = (*maker)(nil)
