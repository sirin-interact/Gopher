package plugapi

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const farChunk = 40 // that nobody has loaded

func TestSectionsOfChunks(t *testing.T) {
	r := newRig(t)
	at := geom.BlockPos{X: 3, Y: 5, Z: 3}
	r.do(func() {
		core := r.api.Core()
		column := r.levels[0].Blocks.Column(at.Chunk())
		light, err := core.BlockLight(0, 0, at.Y>>4, 0)
		if err != nil || len(light) != 1 && len(light) != world.Volume {
			t.Fatalf("%d bytes of light, %v", len(light), err)
		}
		cell := 0
		if len(light) > 1 {
			cell = int(at.Y&15)<<8 | int(at.Z&15)<<4 | int(at.X&15)
		}
		if want := column.LightAt(world.Sky, at.X, at.Y, at.Z)<<4 | column.LightAt(world.Glow, at.X, at.Y, at.Z); light[cell] != want {
			t.Errorf("light %#x, want %#x", light[cell], want)
		}
		if light, _ = core.BlockLight(0, 0, 1000, 0); len(light) != 1 || light[0] != 0xF0 {
			t.Errorf("light above the world: %x", light)
		}
		if light, _ = core.BlockLight(0, 0, -1000, 0); len(light) != 1 || light[0] != 0 {
			t.Errorf("light below the world: %x", light)
		}

		if b, err := core.BlockBiomes(0, 0, 0, 0); err != nil || len(b) != stateBytes || binary.LittleEndian.Uint16(b) != 0 {
			t.Errorf("biomes %x, %v", b, err)
		}
		if err := core.BlockSetBiome(0, at, 1); err != nil {
			t.Fatal(err)
		}
		if b, err := core.BlockBiomes(0, 0, at.Y>>4, 0); err != nil || len(b) != stateBytes*r.data.BiomeSize {
			t.Errorf("%d bytes of biomes, %v", len(b), err)
		}
		if _, err := core.BlockBiomes(0, 0, 1000, 0); err != nil {
			t.Error(err)
		}

		second := geom.BlockPos{X: 4, Y: 2, Z: 3}
		for _, p := range []geom.BlockPos{at, second} {
			column.PutEntity(&world.BlockEntity{Pos: p, Extra: nbt.NewCompound()})
		}
		if list, err := core.WorldTiles(0, 0, 0); err != nil || !slices.Equal(list, []geom.BlockPos{second, at}) {
			t.Errorf("block entities at %v, %v", list, err)
		}
		column.RemoveEntity(at)
		column.RemoveEntity(second)
		_, err = core.WorldTiles(9, 0, 0)
		r.wantErr("a world that does not exist", err, ErrGone)
	})
	// Other threads read chunks that are not loaded without bringing them into the world.
	if _, err := r.api.Async().BlockLight(0, farChunk, 0, farChunk); err == nil {
		t.Error("the light of a chunk that is not loaded came at once")
	}
	away := detached{ops{api: r.api}}
	if light, err := away.BlockLight(0, farChunk, 0, farChunk); err != nil || len(light) == 0 {
		t.Errorf("light of a chunk on the disk: %x, %v", light, err)
	}
	if b, err := away.BlockBiomes(0, farChunk, 0, farChunk); err != nil || len(b) == 0 {
		t.Errorf("biomes of a chunk on the disk: %x, %v", b, err)
	}
	if list, err := away.WorldTiles(0, farChunk, farChunk); err != nil || len(list) != 0 {
		t.Errorf("block entities of a chunk on the disk: %v, %v", list, err)
	}
	r.do(func() {
		if r.levels[0].Blocks.Column(geom.ChunkPos{X: farChunk, Z: farChunk}) != nil {
			t.Error("the chunk was loaded")
		}
	})
}

func TestWhoHasAChunk(t *testing.T) {
	r := newRig(t)
	a := r.join("Alice")
	r.until("the chunk", func() (has bool) {
		r.do(func() {
			list, err := r.api.Core().WorldTrackedBy(0, 0, 0)
			has = err == nil && slices.Equal(list, []int32{a.id})
		})
		return has
	})
	r.do(func() {
		if list, err := r.api.Core().WorldTrackedBy(0, farChunk, farChunk); err != nil || len(list) != 0 {
			t.Errorf("a chunk far away belongs to %v, %v", list, err)
		}
		if list, err := r.api.Core().WorldTrackedBy(1, 0, 0); err != nil || len(list) != 0 {
			t.Errorf("a chunk of another world belongs to %v, %v", list, err)
		}
	})
}

func TestOpenStations(t *testing.T) {
	r := newRig(t)
	a := r.join("Alice")
	r.do(func() {
		core, screen := r.api.Core(), r.screen(a)
		for name := range stations {
			menu := r.data.ID(menuRegistry, name)
			if menu == registry.None {
				continue
			}
			id, err := core.ViewOpenBlock(a.id, int32(menu), Loc{})
			if w := screen.Window(); err != nil || id != w.ID() || w.Kind != name {
				t.Errorf("%s opens %q as %d, %v", name, w.Kind, id, err)
			}
			if v, err := core.ViewInfo(a.id); err != nil || v.Menu != int32(menu) {
				t.Errorf("%s: plugins see %+v, %v", name, v, err)
			}
		}
		_, err := core.ViewOpenBlock(a.id, int32(r.data.ID(menuRegistry, "minecraft:generic_9x3")), Loc{})
		r.wantErr("a chest without a place", err, ErrUnsupported)
		_, err = core.ViewOpenBlock(a.id, -7, Loc{})
		r.wantErr("a menu that does not exist", err, ErrUnsupported)
		_, err = core.ViewOpenBlock(999, 0, Loc{})
		r.wantErr("somebody who is not here", err, ErrGone)
		r.host.On(event.KindInventoryOpen, func(e event.Event) { e.(*event.InventoryOpen).Cancelled = true })
		if id, err := core.ViewOpenBlock(a.id, int32(r.data.ID(menuRegistry, "minecraft:crafting")), Loc{}); id != noView || err != nil {
			t.Errorf("a refused window: %d, %v", id, err)
		}
	})
}

func TestServerSettings(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		for field, v := range map[string]any{"motd": "Good morning", "whitelist": int8(1), "maxPlayers": int32(3), "idleTimeout": int32(5)} {
			if err := core.ServerSet(field, v); err != nil {
				t.Errorf("%s: %v", field, err)
			}
		}
		state, err := core.ServerState()
		if err != nil {
			t.Fatal(err)
		}
		c := state.(*nbt.Compound)
		most, _ := c.Int32("maxPlayers")
		idle, _ := c.Int32("idleTimeout")
		listed, _ := c.Bool("whitelist")
		if motd, _ := c.String("motd"); motd != "Good morning" || most != 3 || idle != 5 || !listed {
			t.Errorf("the state is %v", nbt.Format(c))
		}
		if r.sessions.Settings().MOTD != text.Plain("Good morning") {
			t.Error("the server list does not know the new message")
		}
		r.wantErr("a negative number", core.ServerSet("maxPlayers", int32(-1)), ErrArgument)
		r.wantErr("a text for a number", core.ServerSet("maxPlayers", "many"), ErrArgument)
		r.wantErr("something fixed", core.ServerSet("port", int32(1)), ErrUnsupported)
	})
}
