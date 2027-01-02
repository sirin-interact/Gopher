package plugapi

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/weather"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func TestBlocks(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		stone, p := r.state("minecraft:stone"), geom.BlockPos{X: 3, Y: 5, Z: 3}
		if s, err := core.BlockGet(0, geom.BlockPos{X: 3, Y: -1, Z: 3}); s != stone || err != nil {
			t.Errorf("ground: %d, %v", s, err)
		}
		for _, y := range []int32{-1000, 1000} {
			if s, err := core.BlockGet(0, geom.BlockPos{X: 3, Y: y, Z: 3}); s != 0 || err != nil {
				t.Errorf("outside of the world: %d, %v", s, err)
			}
			if _, err := core.BlockSet(0, geom.BlockPos{X: 3, Y: y, Z: 3}, stone, true); err != nil {
				t.Errorf("a change outside of the world: %v", err)
			}
		}
		if _, err := core.BlockSet(0, p, stone, true); err != nil {
			t.Error(err)
		}
		if s, _ := core.BlockGet(0, p); s != stone {
			t.Errorf("the block is %d", s)
		}
		_, err := core.BlockSet(0, p, registry.State(len(r.data.States)), true)
		r.wantErr("an unknown state", err, ErrArgument)
		_, err = core.BlockSet(5, p, stone, true)
		r.wantErr("an unknown world", err, ErrGone)
		_, err = core.BlockGet(0, geom.BlockPos{X: math.MaxInt32})
		r.wantErr("a chunk far away", err, ErrArgument)

		if n, err := core.BlockSetMany(0, []BlockSet{{X: 1, Y: 1, Z: 1, S: stone}, {X: 2, Y: 1, Z: 1, S: stone}, {X: 3, Y: 5, Z: 3, S: stone}, {X: 1, Y: 9999, Z: 1, S: stone}}, false); n != 2 || err != nil {
			t.Errorf("many blocks: %d, %v", n, err)
		}
		r.blocks.saved[p] = nbt.NewCompound().Put("id", "minecraft:sign")
		if v, err := core.BlockView(0, p); err != nil || v.S != stone || v.Data.(*nbt.Compound).Len() != 1 {
			t.Errorf("view: %+v, %v", v, err)
		}
		writer := entity.UUID{1}
		r.blocks.Lend(nil, p, writer)
		if v, _ := core.BlockView(0, p); !nbt.Equal(v.Data, r.blocks.saved[p].Clone().Put("allowed_editor", writer.String())) || r.blocks.saved[p].Has("allowed_editor") {
			t.Errorf("who may write on a sign: %v", v.Data)
		}
		if err := core.BlockSetEntity(0, p, nbt.NewCompound()); err != nil || r.blocks.writers[p] != (entity.UUID{}) {
			t.Errorf("%v, %v may still write", err, r.blocks.writers[p])
		}
		r.wantErr("data without a block entity", core.BlockSetEntity(0, geom.BlockPos{X: 1, Y: 1, Z: 1}, nbt.NewCompound()), ErrState)
		if drops, err := core.BlockDrops(0, p, item.Stack{}, true, nobody); len(drops) != 1 || err != nil {
			t.Errorf("drops: %v, %v", drops, err)
		}
		if ok, err := core.BlockBreakNaturally(0, p, item.Stack{}, true); !ok || err != nil {
			t.Errorf("break: %v, %v", ok, err)
		}
		if err := core.BlockSetBiome(0, p, 1); err != nil {
			t.Error(err)
		}
		if v, _ := core.BlockView(0, p); v.Biome != 1 {
			t.Errorf("biome %d", v.Biome)
		}
		r.wantErr("an unknown biome", core.BlockSetBiome(0, p, 7), ErrArgument)
	})
}

func TestBiomesOfSections(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cells := bytes.Repeat([]byte{0xFF, 0xFF}, 64)
		const x, y, z = 2, 1, 3 // the cell of the blocks 8 to 11, 4 to 7 and 12 to 15
		binary.LittleEndian.PutUint16(cells[2*(y<<4|z<<2|x):], 1)
		if err := core.BlockSetBiomes(0, 0, 0, 0, cells); err != nil {
			t.Fatal(err)
		}
		for p, want := range map[geom.BlockPos]int32{{X: 8, Y: 4, Z: 12}: 1, {X: 11, Y: 7, Z: 15}: 1, {X: 7, Y: 4, Z: 12}: 0, {X: 8, Y: 8, Z: 12}: 0, {X: 8, Y: 4, Z: 11}: 0} {
			if v, _ := core.BlockView(0, p); v.Biome != want {
				t.Errorf("biome %d at %v", v.Biome, p)
			}
		}
		if err := core.BlockSetBiomes(0, 0, 0, 0, []byte{1, 0}); err != nil {
			t.Error(err)
		}
		if v, _ := core.BlockView(0, geom.BlockPos{X: 3, Y: 3, Z: 3}); v.Biome != 1 {
			t.Errorf("biome %d in a whole section", v.Biome)
		}
		r.wantErr("an unknown biome", core.BlockSetBiomes(0, 0, 0, 0, []byte{7, 0}), ErrArgument)
		r.wantErr("half a biome", core.BlockSetBiomes(0, 0, 0, 0, []byte{1}), ErrArgument)
	})
}

func TestSections(t *testing.T) {
	r := newRig(t)
	stone := uint16(r.state("minecraft:stone"))
	r.do(func() {
		core := r.api.Core()
		for y, want := range map[int32]uint16{-1: stone, 0: 0, 90: 0, -90: 0} {
			if b, err := core.BlockSection(0, 0, y, 0); err != nil || len(b) != 2 || binary.LittleEndian.Uint16(b) != want {
				t.Errorf("section %d: %d bytes %v, %v", y, len(b), b[:2], err)
			}
		}
		if _, err := core.BlockSet(0, geom.BlockPos{X: 1, Y: 2, Z: 3}, registry.State(stone), false); err != nil {
			t.Fatal(err)
		}
		b, err := core.BlockSection(0, 0, 0, 0)
		if err != nil || len(b) != 2*world.Volume || binary.LittleEndian.Uint16(b[2*(2<<8|3<<4|1):]) != stone {
			t.Errorf("a section with one block: %d bytes, %v", len(b), err)
		}
	})
}

func TestLightAndBiomes(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		c := r.levels[0].Blocks.Column(geom.ChunkPos{})
		if err := c.SetLevels(world.Sky, 2, world.Uniform(true)); err != nil {
			t.Fatal(err)
		}
		for y, want := range map[int32]byte{0: 0xF0, 90: 0xF0, -90: 0} {
			if b, err := core.BlockLight(0, 0, y, 0); err != nil || len(b) != 1 || b[0] != want {
				t.Errorf("light of section %d: %v, %v", y, b[:1], err)
			}
			if b, err := core.BlockBiomes(0, 0, y, 0); err != nil || len(b) != 2 || b[0] != 0 {
				t.Errorf("biomes of section %d: %d bytes %v, %v", y, len(b), b[:2], err)
			}
		}
		var glow world.Levels
		p := geom.BlockPos{X: 5, Y: 6, Z: 7}
		glow.Set(6<<8|7<<4|5, 9)
		glow.Set(6<<8|7<<4|4, 3)
		if err := c.SetLevels(world.Glow, 2, &glow); err != nil {
			t.Fatal(err)
		}
		b, err := core.BlockLight(0, 0, 0, 0)
		if err != nil || len(b) != world.Volume || b[6<<8|7<<4|5] != 0xF9 || b[6<<8|7<<4|4] != 0xF3 || b[0] != 0xF0 {
			t.Fatalf("light of a section with a lamp: %d bytes, %v", len(b), err)
		}
		if v, _ := core.BlockView(0, p); v.Light != b[6<<8|7<<4|5] {
			t.Errorf("one block has the light %#x, the section %#x", v.Light, b[6<<8|7<<4|5])
		}
		if err := core.BlockSetBiome(0, p, 1); err != nil {
			t.Fatal(err)
		}
		b, err = core.BlockBiomes(0, 0, 0, 0)
		if err != nil || len(b) != 2*64 && len(b) != 2*world.Volume {
			t.Fatalf("biomes: %d bytes, %v", len(b), err)
		}
		at := 6<<8 | 7<<4 | 5
		if len(b) == 2*64 {
			at = 6>>2<<4 | 7>>2<<2 | 5>>2
		}
		if n := binary.LittleEndian.Uint16(b[2*at:]); n != 1 {
			t.Errorf("biome %d", n)
		}
	})
}

func TestTilesAndTracking(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.until("the chunks", func() bool { return count[*publishtest.Chunk](c) > 0 })
	r.do(func() {
		core := r.api.Core()
		col := r.levels[0].Blocks.Column(geom.ChunkPos{})
		for _, p := range []geom.BlockPos{{X: 3, Y: 9, Z: 1}, {X: 1, Y: 2, Z: 3}, {X: 0, Y: 2, Z: 3}} {
			col.PutEntity(&world.BlockEntity{Pos: p})
		}
		list, err := core.WorldTiles(0, 0, 0)
		if want := []geom.BlockPos{{Y: 2, Z: 3}, {X: 1, Y: 2, Z: 3}, {X: 3, Y: 9, Z: 1}}; !slices.Equal(list, want) || err != nil {
			t.Errorf("block entities at %v, %v", list, err)
		}
		if list, err := core.WorldTiles(0, 1, 1); len(list) != 0 || err != nil {
			t.Errorf("block entities elsewhere: %v, %v", list, err)
		}
		if list, err := core.WorldTrackedBy(0, 0, 0); !slices.Equal(list, []int32{c.id}) || err != nil {
			t.Errorf("the chunk is with %v, %v", list, err)
		}
		for _, x := range [][3]int32{{0, 40, 0}, {1, 0, 0}} {
			if list, err := core.WorldTrackedBy(x[0], x[1], x[2]); len(list) != 0 || err != nil {
				t.Errorf("chunk %v is with %v, %v", x, list, err)
			}
		}
		_, err = core.WorldTrackedBy(7, 0, 0)
		r.wantErr("no world", err, ErrGone)
	})
}

func TestServerSettings(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		for field, v := range map[string]any{"maxPlayers": int32(7), "idleTimeout": int32(3), "whitelist": int8(1), "motd": "§aNew", "enforceWhitelist": int8(1), "gameMode": int32(2), "pauseWhenEmpty": int32(60),
			"respawnWorld": int32(1)} {
			if err := core.ServerSet(field, v); err != nil {
				t.Errorf("%s: %v", field, err)
			}
			if got, _ := core.ServerGet(field); got != v {
				t.Errorf("%s is %v, want %v", field, got, v)
			}
		}
		if s := r.sessions.Settings(); s.Max != 7 || s.IdleTimeout != 3*time.Minute || !s.Whitelist || s.MOTD != text.Plain("§aNew") {
			t.Errorf("settings %+v", s)
		}
		for field, v := range map[string]any{"maxPlayers": int32(-1), "idleTimeout": int64(math.MaxInt64), "whitelist": "yes", "motd": int8(1), "enforceWhitelist": "no", "gameMode": int32(4), "pauseWhenEmpty": "soon", "awake": "yes",
			"respawnWorld": int32(9)} {
			r.wantErr(field, core.ServerSet(field, v), ErrArgument)
		}
		r.wantErr("the port", core.ServerSet("port", int32(1)), ErrUnsupported)
	})
}

// TestSectionCopies plays the cache of the plugin host: it patches its copy only when the counter is exactly one higher.
func TestSectionCopies(t *testing.T) {
	r := newRig(t)
	stone, p := r.state("minecraft:stone"), geom.BlockPos{X: 3, Y: 5, Z: 3}
	at := sectionKey{0, 0, 0, 0}
	r.do(func() {
		core := r.api.Core()
		before := r.touched[at]
		if got, _ := core.BlockSet(0, p, stone, true); got != before+1 || r.touched[at] != got {
			t.Errorf("one change: %d after %d, the counter is %d", got, before, r.touched[at])
		}
		before = r.touched[at]
		if got, _ := core.BlockSet(0, p, stone, true); got == before+1 {
			t.Error("a copy is patched although nothing was written")
		}
		// A handler changes another block of the section and the same one again.
		depth := 0
		r.host.On(event.KindBlockPhysics, func(event.Event) {
			if depth++; depth == 1 {
				if _, err := core.BlockSet(0, geom.BlockPos{X: 4, Y: 5, Z: 3}, stone, false); err != nil {
					t.Error(err)
				}
				if _, err := core.BlockSet(0, p, stone, false); err != nil {
					t.Error(err)
				}
			}
		})
		before = r.touched[at]
		if got, _ := core.BlockSet(0, p, 0, true); got == before+1 && got == r.touched[at] {
			t.Error("a copy is patched although a handler changed the section as well")
		}
	})
}

// A plugin already has the blocks in its copy when the core refuses them.
func TestNoCopiesOfRefusedBlocks(t *testing.T) {
	arena := ok(offheap.New[world.Class, world.Ref](64<<20, nil))
	r := newRigOn(t, arena, nil)
	r.do(func() {
		core := r.api.Core()
		for i := range int32(16) { // as many as the smallest palette holds
			_ = ok(core.BlockSet(0, geom.BlockPos{X: i}, registry.State(i), false))
		}
		for class := range world.Classes {
			for arena.Alloc(class) != 0 {
			}
		}
		at := sectionKey{0, 0, 0, 0}
		for _, test := range []struct {
			blocks int
			state  uint16
			fits   bool
		}{{2, 3, true}, {2, 16, false}, {64, 16, false}, {65, 16, false}} {
			var mask [world.Volume / 8]byte
			var states []byte
			for i := range test.blocks {
				mask[(256+i)/8] |= 1 << (i % 8)
				states = binary.LittleEndian.AppendUint16(states, test.state)
			}
			before := r.touched[at]
			got := uint32(ok(core.BlockEdit(0, []Cells{{Mask: mask[:], States: states}}))[0])
			now := ok(core.BlockGet(0, geom.BlockPos{Y: 1}))
			if fits := uint16(now) == test.state; fits != test.fits || (got == before+1) != test.fits || got != r.touched[at] {
				t.Errorf("%d blocks of state %d: there is %d, and the counter went from %d to %d, not %d", test.blocks, test.state, now, before, r.touched[at], got)
			}
		}
	})
}

// TestPluginsGiveUpOnSlowLand: the watchdog would end all plugins when one of them waited for ever.
func TestPluginsGiveUpOnSlowLand(t *testing.T) {
	r := newRig(t)
	slow, at := make(chan struct{}), geom.BlockPos{X: (unmade + 10) << 4}
	r.do(func() {
		r.archive.slow = slow
		r.api.game.Chunks = keeper{r.chunks, func() time.Duration { return 20 * time.Millisecond }}
		if _, err := r.api.Core().BlockGet(0, at); !errors.Is(err, ErrUnloaded) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
	})
	close(slow)
	r.do(func() {
		r.api.game.Chunks = ChunksOf(r.chunks)
		if _, err := r.api.Core().BlockGet(0, at); err != nil {
			t.Error(err)
		}
	})
}

// TestPluginsWaitLongerAtTheStart: worlds of plugins stay closed when their first chunk is given up.
func TestPluginsWaitLongerAtTheStart(t *testing.T) {
	if got := ChunksOf(new(chunks.Service)).(keeper).limit(); got != startLimit {
		t.Errorf("before the first tick plugins wait for %v", got)
	}
	r := newRig(t)
	r.do(func() {
		if got := r.api.game.Chunks.(keeper).limit(); got != landLimit {
			t.Errorf("later they wait for %v", got)
		}
	})
}

// The plugin host keeps what world.loaded has answered until this counter changes.
func TestChunksCountWhenTheyComeAndGo(t *testing.T) {
	r := newRig(t)
	r.host.track("unload", event.KindChunkUnload)
	far := geom.ChunkPos{X: 33, Z: 5}
	counter := sectionKey{0, far.X, presenceSection, far.Z}
	var came uint32
	r.do(func() {
		core := r.api.Core()
		before := r.touched[counter]
		if ok, err := core.WorldChunk(0, far.X, far.Z, true); !ok || err != nil {
			t.Fatalf("load: %v, %v", ok, err)
		}
		if came = r.touched[counter]; came == before {
			t.Error("the chunk came and its counter stands still")
		}
		core.WorldChunk(0, far.X, far.Z, false)
	})
	r.heard("the unload", func() bool { return slices.Contains(r.host.log, "unload") })
	r.do(func() {
		if ok, _ := r.api.Core().WorldLoaded(0, far.X, far.Z); ok || r.touched[counter] == came {
			t.Errorf("the chunk is loaded: %v, and its counter went from %d to %d", ok, came, r.touched[counter])
		}
	})
}

// A chunk that plugins do not want to have saved comes back as it was before, so the copies of its blocks are old.
// TestWarmthOfPlaces: plugins get the temperature with the height, as on Paper, and so can tell whether it snows.
func TestWarmthOfPlaces(t *testing.T) {
	r := newRig(t)
	r.api.data.Reg[biomeRegistry].Values = []*nbt.Compound{nbt.NewCompound().PutBool("has_precipitation", true).Put("temperature", float32(0.25))}
	forest := weather.Climate{Wet: true, Warmth: 0.25}
	for _, p := range []geom.BlockPos{{X: 3, Y: 20, Z: 5}, {X: 3, Y: 47, Z: 5}, {X: 3, Y: 300, Z: 5}, {X: 3, Y: -400, Z: 5}} {
		if got, err := r.api.Core().BlockWarmth(0, p); err != nil || got != forest.At(p.X, p.Y, p.Z, 63) {
			t.Errorf("at %v it is %v, %v", p, got, err)
		}
	}
	if low, high := forest.At(3, 20, 5, 63), forest.At(3, 300, 5, 63); low != 0.25 || high > 0 {
		t.Errorf("below it is %v and above %v", low, high)
	}
}

func TestBlocksCountWhenTheirChunkIsDiscarded(t *testing.T) {
	r := newRig(t)
	keep := true
	r.host.On(event.KindChunkUnload, func(e event.Event) { e.(*event.ChunkUnload).Save = keep })
	at := geom.BlockPos{X: 33 * 16, Y: 1, Z: 5 * 16}
	section := sectionKey{0, at.X >> 4, at.Y >> 4, at.Z >> 4}
	for _, keep = range []bool{true, false} {
		var last uint32
		r.do(func() {
			core := r.api.Core()
			if _, err := core.BlockSet(0, at, r.state("minecraft:glass"), false); err != nil {
				t.Fatal(err)
			}
			last = r.touched[section]
			core.WorldChunk(0, section.x, section.z, false)
		})
		r.heard("the unload", func() bool {
			loaded, _ := r.api.Core().WorldLoaded(0, section.x, section.z)
			return !loaded
		})
		r.do(func() {
			if now := r.touched[section]; (now == last) != keep {
				t.Errorf("with saving %v the counter goes from %d to %d", keep, last, now)
			}
		})
	}
}

func TestChunks(t *testing.T) {
	r := newRig(t)
	r.host.track("load", event.KindChunkLoad)
	r.host.track("unload", event.KindChunkUnload)
	far := geom.ChunkPos{X: 30, Z: 2}
	r.do(func() {
		core := r.api.Core()
		if ok, _ := core.WorldLoaded(0, far.X, far.Z); ok {
			t.Error("the chunk is loaded")
		}
		if ok, err := core.WorldChunk(0, far.X, far.Z, true); !ok || err != nil {
			t.Errorf("load: %v, %v", ok, err)
		}
		if list, _ := core.WorldGet(0, "loadedChunks"); !slices.Contains(list.([]int64), int64(2)<<32|30) || slices.Contains(list.([]int64), int64(2)<<32|31) {
			t.Errorf("loaded chunks %v", list)
		}
		if ok, err := core.WorldTickets(0, far.X, far.Z, "Chunky", true); !ok || err != nil {
			t.Errorf("ticket: %v, %v", ok, err)
		}
		if ok, _ := core.WorldTickets(0, far.X, far.Z, "Chunky", true); ok {
			t.Error("the same ticket twice")
		}
		if ok, _ := core.WorldChunk(0, far.X, far.Z, false); ok {
			t.Error("a chunk with a ticket goes")
		}
		if ok, _ := core.WorldTickets(0, far.X, far.Z, "Chunky", false); !ok {
			t.Error("the ticket stays")
		}
		if ok, _ := core.WorldTickets(0, far.X, far.Z, "Chunky", false); ok {
			t.Error("a ticket that is gone was given back")
		}
		if ok, _ := core.WorldChunk(0, far.X, far.Z, false); !ok {
			t.Error("the chunk stays")
		}
		if ok, _ := core.WorldLoaded(0, far.X, far.Z); !ok {
			t.Error("the chunk went inside of an op")
		}
		if !slices.Equal(r.host.log[len(r.host.log)-1:], []string{"load"}) {
			t.Errorf("log %q", r.host.log)
		}
	})
	r.heard("the unload", func() bool { return slices.Contains(r.host.log, "unload") })
	r.do(func() {
		core := r.api.Core()
		if ok, _ := core.WorldLoaded(0, far.X, far.Z); ok {
			t.Error("the chunk is still loaded")
		}
		if _, err := core.BlockGet(0, geom.BlockPos{X: far.X << 4, Z: far.Z << 4}); err != nil {
			t.Error(err)
		}
		if ok, _ := core.WorldLoaded(0, far.X, far.Z); !ok {
			t.Error("reading does not load the chunk")
		}
		forced := []int64{int64(far.X), int64(40)<<32 | 40}
		if err := core.WorldSet(0, "forcedChunks", forced); err != nil {
			t.Error(err)
		}
		if got, _ := core.WorldGet(0, "forcedChunks"); len(got.([]int64)) != 2 || !r.held(geom.ChunkPos{X: far.X}) {
			t.Errorf("forced chunks %v", got)
		}
		for field, want := range map[string]int8{"forced:40,40": 1, "forced:-40,40": 0, "forced:2147483647,0": 0} {
			if v, err := core.WorldGet(0, field); v != want || err != nil {
				t.Errorf("%s: %v, %v", field, v, err)
			}
		}
		for _, x := range []struct {
			field string
			on    int8
			held  bool
		}{{"forced:-9,41", 1, true}, {"forced:-9,41", 1, true}, {"forced:-9,41", 0, false}, {"forced:-9,41", 0, false}, {"forced:2147483647,0", 1, false}} {
			if err := core.WorldSet(0, x.field, x.on); err != nil || r.held(geom.ChunkPos{X: -9, Z: 41}) != x.held {
				t.Errorf("%s = %d: %v", x.field, x.on, err)
			}
			if got, _ := core.WorldGet(0, "forcedChunks"); (len(got.([]int64)) == 3) != x.held {
				t.Errorf("%s = %d leaves %v", x.field, x.on, got)
			}
		}
		if err := core.WorldSet(0, "forcedChunks", forced[:1]); err != nil || r.held(geom.ChunkPos{X: 40, Z: 40}) || !r.held(geom.ChunkPos{X: far.X}) {
			t.Errorf("the wrong chunks are held: %v", err)
		}
		if err := core.WorldChunkAsync(0, 20, 20, true, 5); err != nil {
			t.Error(err)
		}
		if err := core.WorldChunkAsync(0, unmade, 0, false, 6); err != nil {
			t.Error(err)
		}
		for token, at := range map[int64][3]int32{7: {8, 0, 0}, 8: {0, math.MaxInt32, 0}, 9: {0, math.MinInt32, math.MinInt32}} {
			if err := core.WorldChunkAsync(at[0], at[1], at[2], true, token); err != nil {
				t.Error(err)
			}
		}
		_, err := core.WorldChunk(0, math.MinInt32, 0, true)
		r.wantErr("a chunk far away", err, ErrArgument)
		_, err = core.WorldTickets(0, math.MaxInt32, 0, "Chunky", true)
		r.wantErr("a ticket far away", err, ErrArgument)
		if len(r.host.done) != 0 {
			t.Error("an asynchronous load answers inside of the op")
		}
	})
	r.heard("the chunks", func() bool { return len(r.host.done) == 5 })
	r.do(func() {
		if !r.host.done[5] || r.host.done[6] || r.host.done[7] || r.host.done[8] || r.host.done[9] {
			t.Errorf("outcomes %v", r.host.done)
		}
		core := r.api.Core()
		for field, want := range map[string]int8{"generated:0,0": 1, "generated:40,3": 1, "generated:60,3": 0, "generated:2147483647,0": 0} {
			if v, err := core.WorldGet(0, field); v != want || err != nil {
				t.Errorf("%s: %v, %v", field, v, err)
			}
		}
		if ok, _ := core.WorldLoaded(0, 40, 3); ok {
			t.Error("asking for a chunk loads it")
		}
		values := nbt.NewCompound().Put("a:b", int8(1))
		if err := core.WorldSetChunkData(0, 0, 0, values); err != nil {
			t.Error(err)
		}
		if v, err := core.WorldChunkData(0, 0, 0); err != nil || v != any(values) {
			t.Errorf("chunk data %v, %v", v, err)
		}
	})
}

func TestWorldFields(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		for field, v := range map[string]any{
			"difficulty": int32(2), "hardcore": int8(1), "pvp": int8(1), "autoSave": int8(1), "rain": int8(1), "thunder": int8(1), "rainTicks": int32(100),
			"thunderTicks": int32(200), "clearTicks": int32(300), "viewDistance": int32(5), "sendViewDistance": int32(2), "simulationDistance": int32(4),
			"spawn": nbt.NewCompound().Put("pos", []int32{1, 2, 3}).Put("yaw", float32(4)).Put("pitch", float32(5)), "data": nbt.NewCompound().Put("a", "b"),
		} {
			if err := core.WorldSet(0, field, v); err != nil {
				t.Errorf("set %s: %v", field, err)
			}
			if got, err := core.WorldGet(0, field); err != nil || nbt.Format(got) != nbt.Format(v) {
				t.Errorf("%s: %v, %v, want %v", field, got, err, v)
			}
		}
		usual := map[string]any{}
		for field, v := range map[string]any{"viewDistance": int32(4), "simulationDistance": int32(6), "autoSave": int8(0), "animals": int8(0), "voidEnabled": int8(0),
			"sendViewDistance": int32(2), "voidDepth": 12.5, "voidDamage": float32(9), "spawnLimit:monster": int32(33), "spawnPace:monster": int32(7), "spawnLimit:creature": int32(0)} {
			before, err := core.WorldGet(1, field)
			if err != nil {
				t.Errorf("%s: %v", field, err)
			}
			if usual[field] = before; nbt.Equal(before, v) {
				t.Errorf("%s is %v from the start", field, v)
			}
			if err := core.WorldSet(0, field, v); err != nil {
				t.Errorf("set %s: %v", field, err)
			}
			if got, _ := core.WorldGet(0, field); !nbt.Equal(got, v) {
				t.Errorf("%s is %v, not %v", field, got, v)
			}
			if other, _ := core.WorldGet(1, field); !nbt.Equal(other, before) {
				t.Errorf("%s of the other world is %v now, not %v", field, other, before)
			}
		}
		for _, field := range []string{"spawnLimit:monster", "spawnPace:monster", "spawnLimit:creature"} {
			if err := core.WorldSet(0, field, int32(-1)); err != nil {
				t.Error(err)
			}
			if got, _ := core.WorldGet(0, field); !nbt.Equal(got, usual[field]) {
				t.Errorf("%s is %v again, not %v", field, got, usual[field])
			}
		}
		if v, err := core.WorldGet(0, "spawnLimit:misc"); err != nil || v.(*nbt.Compound).Len() != 0 {
			t.Errorf("limit of what never appears: %v, %v", v, err)
		}
		if v, err := core.WorldGet(0, "usualRule:minecraft:nonsense"); err != nil || v.(*nbt.Compound).Len() != 0 {
			t.Errorf("the usual value of no rule is %v, %v", v, err)
		}
		r.ether.dark = 11
		for field, v := range map[string]any{"gameTime": int64(77), "folder": "world", "type": "flat", "darkness": int32(11)} {
			if got, err := core.WorldGet(0, field); err != nil || got != v {
				t.Errorf("%s: %v, %v", field, got, err)
			}
			r.wantErr("set "+field, core.WorldSet(0, field, v), ErrUnsupported)
		}
		r.wantErr("a difficulty of 9", core.WorldSet(0, "difficulty", int32(9)), ErrArgument)
		r.wantErr("a spawn without a place", core.WorldSet(0, "spawn", nbt.NewCompound()), ErrArgument)
		_, err := core.WorldGet(0, "nonsense")
		r.wantErr("an unknown field", err, ErrUnsupported)
		if v, _ := core.WorldGet(1, "data"); v.(*nbt.Compound).Len() != 0 {
			t.Error("two worlds share their data")
		}
		if err := core.WorldSet(1, "data", nbt.NewCompound().Put("c", "d")); err != nil {
			t.Error(err)
		}
		if v, _ := core.WorldGet(0, "data"); !v.(*nbt.Compound).Has("a") {
			t.Error("the data of the other world is gone")
		}
		if at, err := core.WorldSpawnPoint(0); err != nil || at != (Loc{X: 1, Y: 2, Z: 3, Yaw: 4, Pitch: 5}) {
			t.Errorf("spawn %+v, %v", at, err)
		}
	})
}

func TestCountReports(t *testing.T) {
	r := newRig(t)
	r.join("Alex")
	r.do(func() {
		core := r.api.Core()
		src, ok := core.(interface {
			ReportWorldCounts(func(int32, int32, int32))
		})
		if !ok {
			t.Fatal("the tick thread cannot report world counts")
		}
		got := make(map[int32]WorldCounts)
		send := func(w, entities, chunks int32) { got[w] = WorldCounts{Entities: entities, Chunks: chunks} }
		check := func(w int32) {
			t.Helper()
			want, err := core.WorldCounts(w)
			if v, sent := got[w]; err != nil || !sent || v != want {
				t.Fatalf("world %d reported %+v, want %+v (%v)", w, v, want, err)
			}
		}
		src.ReportWorldCounts(send)
		defer src.ReportWorldCounts(nil)
		check(0)
		check(1)
		cow := r.spawnCow(r.here(4, 1, 4))
		check(0)
		if err := core.EntityRemove(cow); err != nil {
			t.Fatal(err)
		}
		check(0)
		if ok, err := core.WorldChunk(0, 31, 2, true); !ok || err != nil {
			t.Fatal("no new chunk", err)
		}
		check(0)
		src.ReportWorldCounts(nil)
		clear(got)
		r.spawnCow(r.here(3, 1, 3))
		if len(got) != 0 {
			t.Fatal("a stopped host received a report")
		}
		src.ReportWorldCounts(send)
		check(0)
		check(1)

		created, err := core.WorldCreate(NewWorld{Key: "test:counts", Name: "counts"})
		if err != nil {
			t.Fatal(err)
		}
		check(created.W)
		old, err := r.api.level(created.W)
		if err != nil {
			t.Fatal(err)
		}
		if removed, err := core.WorldUnload(created.W, false); err != nil || !removed {
			t.Fatal("cannot remove the temporary world", err)
		}
		if got[created.W] != (WorldCounts{Entities: -1, Chunks: -1}) {
			t.Fatal("the closed world is still reported")
		}
		reopened, err := core.WorldCreate(NewWorld{Key: "test:counts", Name: "counts"})
		if err != nil {
			t.Fatal(err)
		}
		clear(got)
		r.api.reportCounts(old)
		if len(got) > 0 {
			t.Fatal("a late notification changed a closed world")
		}
		src.ReportWorldCounts(send)
		check(reopened.W)
	})
}

func TestWorldCounts(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		check := func(w int32) WorldCounts {
			t.Helper()
			counts, err := core.WorldCounts(w)
			if err != nil {
				t.Fatal(err)
			}
			crowd, err := core.WorldEntities(w, nil)
			if err != nil {
				t.Fatal(err)
			}
			chunks, err := core.WorldGet(w, "loadedChunks")
			if err != nil {
				t.Fatal(err)
			}
			if int(counts.Entities) != len(crowd.All) || int(counts.Chunks) != len(chunks.([]int64)) {
				t.Errorf("world %d: got %+v, want %d entities and %d chunks", w, counts, len(crowd.All), len(chunks.([]int64)))
			}
			return counts
		}
		first := check(0)
		cow := r.spawnCow(r.here(3, 1, 3))
		if check(0).Entities != first.Entities+1 {
			t.Error("the cow is missing")
		}
		if err := core.EntityRemove(cow); err != nil {
			t.Fatal(err)
		}
		if check(0).Entities != first.Entities {
			t.Error("the cow is still counted")
		}
		if ok, err := core.WorldChunk(0, 30, 2, true); !ok || err != nil {
			t.Fatalf("loading a chunk: %v, %v", ok, err)
		}
		if check(0).Chunks <= first.Chunks {
			t.Error("the new chunk is missing")
		}
		check(1)
		_, err := core.WorldCounts(707)
		r.wantErr("an unknown world", err, ErrGone)
	})
}

func TestWorldPlayersInArrivalOrder(t *testing.T) {
	r := newRig(t)
	a, b, c := r.join("Steve"), r.join("Alex"), r.join("Eve")
	r.do(func() {
		core := r.api.Core()
		want := func(world int32, ids ...int32) {
			t.Helper()
			list, err := core.WorldPlayers(world)
			if err != nil || !slices.Equal(list, ids) {
				t.Errorf("world %d: got %v, %v, want %v", world, list, err, ids)
			}
		}
		move := func(id, w int32) {
			t.Helper()
			if ok, err := core.EntityTeleport(id, Loc{W: w, X: 1, Y: 5, Z: 1}, "PLUGIN", 0); !ok || err != nil {
				t.Fatalf("teleport: %v, %v", ok, err)
			}
		}
		want(0, a.id, b.id, c.id)
		move(b.id, 1)
		move(a.id, 1)
		want(0, c.id)
		want(1, b.id, a.id)
		move(b.id, 0)
		move(a.id, 0)
		want(0, c.id, b.id, a.id)
		want(1)
		move(c.id, 0)
		want(0, c.id, b.id, a.id)
		online, err := core.ServerOnline()
		if err != nil || len(online) != 3 || online[0].Base.ID != a.id || online[1].Base.ID != b.id || online[2].Base.ID != c.id {
			t.Error("a world transfer changed the server list")
		}
	})
}

// TestWorldPlayersWhoLeave: as on Paper, whoever quits is still online when it leaves its world, but not in the world any more.
func TestWorldPlayersWhoLeave(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	in := func() []int32 { list, _ := r.api.Core().WorldPlayers(0); return list }
	var quits, leaves, gone []int32
	online := 0
	r.host.On(event.KindPlayerQuit, func(event.Event) { quits = in() })
	r.host.On(event.KindEntityLeaves, func(e event.Event) {
		if e.(*event.EntityLeaves).ID != a.id {
			return
		}
		leaves = in()
		list, _ := r.api.Core().ServerOnline()
		online = len(list)
	})
	a.inbox.Closed(nil)
	r.heard("the end", func() bool { return len(r.host.gone) == 1 })
	r.do(func() { gone = in() })
	if both, one := []int32{a.id, b.id}, []int32{b.id}; !slices.Equal(quits, both) || !slices.Equal(leaves, one) || !slices.Equal(gone, one) || online != 2 {
		t.Errorf("in the world when it quits %v, when it leaves %v, afterwards %v, and %d online", quits, leaves, gone, online)
	}
}

func TestWorldRest(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		worlds, _ := core.ServerWorlds()
		want := WorldInfo{Key: "minecraft:overworld", Name: "world", UUID: [16]byte{1}, MinY: -16, MaxY: 48, Seed: 42, Sea: 63}
		if len(worlds) != 2 || worlds[0] != want || worlds[1].Env != 1 || worlds[1].Name != "world_nether" || worlds[1].W != 1 {
			t.Errorf("worlds %+v", worlds)
		}
		if !slices.Equal(r.host.worlds, worlds) {
			t.Errorf("the host heard of %+v", r.host.worlds)
		}
		if list, _ := core.WorldPlayers(0); !slices.Equal(list, []int32{c.id}) {
			t.Errorf("players %v", list)
		}
		if err := core.WorldSetTime(0, -1, 24000); err != nil {
			t.Error(err)
		}
		if v, _ := core.WorldTime(0); v != 24000 {
			t.Errorf("time %d", v)
		}
		r.wantErr("an unknown clock", core.WorldSetTime(0, 5, 1), ErrArgument)
		if ok, err := core.WorldSetRule(0, "minecraft:pvp", "true"); !ok || err != nil {
			t.Errorf("rule: %v, %v", ok, err)
		}
		if v, _ := core.WorldRule(0, "minecraft:pvp"); v != "true" {
			t.Errorf("rule %q", v)
		}
		if ok, _ := core.WorldSetRule(0, "minecraft:respawn_radius", "101"); ok {
			t.Error("a radius beyond the limit")
		}
		_, err := core.WorldRule(0, "minecraft:nonsense")
		r.wantErr("an unknown rule", err, ErrArgument)
		border := Border{X: 1, Z: 2, Size: 50, Target: 60, Millis: 1000, Damage: 0.2, Buffer: 5, Warn: 6, WarnTime: 15}
		if err := core.WorldSetBorder(0, border); err != nil {
			t.Error(err)
		}
		if got, _ := core.WorldBorder(0); got != border {
			t.Errorf("border %+v", got)
		}
		r.wantErr("a border without a size", core.WorldSetBorder(0, Border{Size: math.NaN()}), ErrArgument)
		if y, err := core.WorldHighest(0, 3, 3, 0); y != -1 || err != nil {
			t.Errorf("highest block %d, %v", y, err)
		}
		_, err = core.WorldHighest(0, 3, 3, 9)
		r.wantErr("an unknown map", err, ErrArgument)
		if err := core.WorldSave(0, true); err != nil || r.ether.saves != 1 {
			t.Errorf("saves %d, %v", r.ether.saves, err)
		}
		if ok, err := core.WorldExplode(r.here(3, 3, 3), 4, true, true, c.id); !ok || err != nil {
			t.Errorf("explosion: %v, %v", ok, err)
		}
	})
	if !slices.Equal(r.ether.Rules()[:1], []cmds.Rule{{Name: "minecraft:pvp", Switch: true, Max: 1}}) {
		t.Error("rules")
	}
}

func TestRayTrace(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		down := geom.Vec3{Y: -2}
		hit, err := core.WorldRayTrace(r.here(3.5, 5, 3.5), down, 10, 0, false, true)
		if err != nil || hit == nil || hit.P != (geom.BlockPos{X: 3, Y: -1, Z: 3}) || hit.Face != uint8(geom.Up) || hit.At != (geom.Vec3{X: 3.5, Z: 3.5}) || hit.ID != nobody {
			t.Errorf("hit %+v, %v", hit, err)
		}
		cow := r.spawnCow(r.here(3.5, 0, 3.5))
		if hit, _ = core.WorldRayTrace(r.here(3.5, 5, 3.5), down, 10, 0, false, true); hit == nil || hit.ID != cow {
			t.Errorf("hit %+v instead of the cow", hit)
		}
		if hit, _ = core.WorldRayTrace(r.here(3.5, 5, 3.5), down, 1, 0, false, true); hit != nil {
			t.Errorf("hit %+v beyond the end", hit)
		}
		_, err = core.WorldRayTrace(r.here(3.5, 5, 3.5), geom.Vec3{}, 1, 0, false, true)
		r.wantErr("no direction", err, ErrArgument)
	})
}

// TestPluginThreads asks from outside of the tick goroutine, like the pump of the bridge does.
func TestPluginThreads(t *testing.T) {
	r := newRig(t)
	r.disk.List = map[[16]byte]string{idFor("Alex"): "Alex"}
	if err := r.disk.Save(r.Context(), idFor("Alex"), nbt.NewCompound().Put("Score", int32(3))); err != nil {
		t.Fatal(err)
	}
	// call runs an op the way the bridge does: at the next safe point, and elsewhere when the op says so.
	var elsewhere atomic.Int32
	call := func(op func(Core) error) error {
		answer := make(chan error, 1)
		r.engine.Reenter(func() { answer <- op(r.api.Async()) })
		err := <-answer
		var retry *Retry
		if errors.As(err, &retry) {
			elsewhere.Add(1)
			return op(retry.With)
		}
		return err
	}
	far := geom.BlockPos{X: 25 << 4, Y: -1}
	stone := r.state("minecraft:stone")
	for _, x := range []struct {
		name string
		op   func(Core) error
		far  bool
	}{
		{"a loaded block", func(c Core) error { s, err := c.BlockGet(0, geom.BlockPos{Y: -1}); return same(err, s, stone) }, false},
		{"a far block", func(c Core) error { s, err := c.BlockGet(0, far); return same(err, s, stone) }, true},
		{"a far view", func(c Core) error { v, err := c.BlockView(0, far); return same(err, v.S, stone) }, true},
		{"a far section", func(c Core) error { b, err := c.BlockSection(0, 25, -1, 0); return same(err, len(b), 2) }, true},
		{"far light", func(c Core) error { b, err := c.BlockLight(0, 25, 0, 0); return same(err, len(b), 1) }, true},
		{"far biomes", func(c Core) error { b, err := c.BlockBiomes(0, 25, 0, 0); return same(err, len(b), 2) }, true},
		{"far chests", func(c Core) error { l, err := c.WorldTiles(0, 25, 0); return same(err, len(l), 0) }, true},
		{"a far height", func(c Core) error { y, err := c.WorldHighest(0, far.X, 0, 0); return same(err, y, -1) }, true},
		{"a loaded height map", func(c Core) error { h, err := c.WorldHeightMap(0, 0, 0, 0); return same(err, len(h), 256) }, false},
		{"a far height map", func(c Core) error {
			h, err := c.WorldHeightMap(0, 25, 0, 0)
			if err != nil || len(h) != 256 {
				return same(err, len(h), 256)
			}
			return same(err, h[0], 16)
		}, true},
		{"a chunk that exists", func(c Core) error { v, err := c.WorldGet(0, "generated:25,0"); return same(err, v, any(int8(1))) }, true},
		{"a chunk that does not", func(c Core) error { v, err := c.WorldGet(0, "generated:75,0"); return same(err, v, any(int8(0))) }, true},
		{"a player who is away", func(c Core) error {
			v, err := c.ServerOffline(idFor("Alex"))
			return same(err, v != nil, true)
		}, true},
		{"somebody unknown", func(c Core) error { v, err := c.ServerOffline(idFor("Nobody")); return same(err, v, nil) }, true},
		{"everybody", func(c Core) error { l, err := c.ServerKnown(); return same(err, len(l), 1) }, true},
		{"a world", func(c Core) error { l, err := c.ServerWorlds(); return same(err, len(l), 2) }, false},
	} {
		before := elsewhere.Load()
		if err := call(x.op); err != nil {
			t.Errorf("%s: %v", x.name, err)
		}
		if away := elsewhere.Load() != before; away != x.far {
			t.Errorf("%s: asked elsewhere: %v", x.name, away)
		}
	}
	r.do(func() {
		if ok, _ := r.api.Core().WorldLoaded(0, 25, 0); ok {
			t.Error("a plugin thread brings a chunk into the world")
		}
		_, err := r.api.Async().BlockInventory(0, far, false)
		r.wantErr("a chest in a chunk that is not loaded", err, ErrUnloaded)
	})
}

func same[T comparable](err error, got, want T) error {
	if err == nil && got != want {
		return errors.New("a wrong answer")
	}
	return err
}

// checkedCells is how the states of an edit were checked before: one after the other, where they go.
func (a *API) checkedCells(e *Cells) error {
	var (
		mask   world.Cells
		wanted [world.Volume]uint16
		err    error
	)
	if err := e.spread(&mask, &wanted); err != nil {
		return err
	}
	mask.Each(func(i int) { err = cmp.Or(err, a.checkState(registry.State(wanted[i]))) })
	return err
}

func TestChecksOfBlockEdit(t *testing.T) {
	r := newRig(t)
	random := rand.New(rand.NewPCG(5, 6))
	r.do(func() {
		end, failed := len(r.api.data.States), 0
		for round := range 3000 {
			e := Cells{X: 0, Y: 500, Z: 0} // which is in no world, so that nothing changes
			n := world.Volume
			if random.IntN(8) > 0 {
				e.Mask, n = make([]byte, 512), 0
				for range random.IntN(6) {
					e.Mask[random.IntN(512)] |= 1 << random.IntN(8)
				}
				for _, b := range e.Mask {
					n += bits.OnesCount8(b)
				}
			}
			switch random.IntN(6) {
			case 0:
				n = 1
			case 1:
				n += random.IntN(3) - 1
			case 2:
				e.Mask = e.Mask[:len(e.Mask)/2]
			}
			for range n {
				s := random.IntN(end)
				if random.IntN(3*n) == 0 {
					s = end + random.IntN(9)
				}
				e.States = binary.LittleEndian.AppendUint16(e.States, uint16(s))
			}
			want := r.api.checkedCells(&e)
			_, got := r.api.Core().BlockEdit(0, []Cells{e})
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("round %d: %v, want %v", round, got, want)
			}
			if got != nil {
				failed++
			}
		}
		if failed < 500 || failed > 2500 {
			t.Errorf("%d edits fail", failed)
		}
	})
}

func TestBlockEdit(t *testing.T) {
	r := newRig(t)
	stone := r.state("minecraft:stone")
	r.do(func() {
		core := r.api.Core()
		mask := make([]byte, world.Volume/8)
		mask[0], mask[511] = 5, 0x80
		states := []byte{byte(stone), byte(stone >> 8)}
		first, err := core.BlockEdit(0, []Cells{{X: 0, Y: 0, Z: 0, Mask: mask, States: states}, {X: 0, Y: 1, Z: 0, States: states}, {X: 0, Y: 500, Z: 0, States: states}})
		if err != nil || len(first) != 3 {
			t.Fatalf("%v, %v", first, err)
		}
		for _, p := range []geom.BlockPos{{}, {X: 2}, {X: 15, Y: 15, Z: 15}, {X: 7, Y: 20, Z: 7}} {
			if s, _ := core.BlockGet(0, p); s != stone {
				t.Errorf("%v is %d", p, s)
			}
		}
		if s, _ := core.BlockGet(0, geom.BlockPos{X: 1}); s != 0 {
			t.Errorf("a block that was left out is %d", s)
		}
		next, err := core.BlockEdit(0, []Cells{{X: 0, Y: 0, Z: 0, States: []byte{0, 0}}})
		if err != nil || next[0] != first[0]+1 {
			t.Errorf("the counter went from %d to %v, %v", first[0], next, err)
		}
		if same, err := core.BlockEdit(0, []Cells{{X: 0, Y: 0, Z: 0, States: []byte{0, 0}}}); err != nil || same[0] == next[0]+1 {
			t.Errorf("a copy may count as up to date after an edit that changed nothing: %v, %v", same, err)
		}
		for name, e := range map[string]Cells{
			"a short mask": {Mask: mask[:9], States: states}, "too few states": {Mask: mask, States: []byte{1, 0, 1, 0}}, "no states": {Mask: mask},
			"an unknown state": {Mask: mask, States: []byte{255, 255}}, "a chunk far away": {X: math.MaxInt32, States: states},
		} {
			_, err := core.BlockEdit(0, []Cells{{States: states}, e})
			r.wantErr(name, err, ErrArgument)
		}
		if s, _ := core.BlockGet(0, geom.BlockPos{}); s != 0 {
			t.Error("a refused edit has changed something")
		}
		if err := core.BlockReact(0, []Cells{{Mask: mask, States: states}, {X: 1000, States: states}}, true, true); err != nil || len(r.blocks.reactions) != 3 {
			t.Errorf("%d reactions, %v", len(r.blocks.reactions), err)
		}
		if s, err := core.BlockFit(0, geom.BlockPos{}, stone); s != stone || err != nil {
			t.Errorf("fit: %d, %v", s, err)
		}
	})
}

// TestFluids asks for a spring with lower water beside it.
func TestFluids(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		for x, state := range map[int32]registry.State{3: r.state("minecraft:water"), 4: r.state("minecraft:water") + 2} {
			if _, err := core.BlockSet(0, geom.BlockPos{X: x, Y: 5, Z: 3}, state, false); err != nil {
				t.Fatal(err)
			}
		}
		for field, want := range map[string]struct {
			kind   string
			level  int32
			source bool
			height float64
			east   float64 // in its flow
		}{
			"fluid:3,5,3":   {"minecraft:water", 8, true, 8. / 9, 1},
			"fluid:4,5,3":   {"minecraft:water", 6, false, 6. / 9, 1},
			"fluid:3,6,3":   {"minecraft:empty", 0, false, 0, 0},
			"fluid:3,5,3,0": {"minecraft:empty", 0, false, 0, 0},
		} {
			v, err := core.WorldGet(0, field)
			if err != nil {
				t.Errorf("%s: %v", field, err)
				continue
			}
			c := v.(*nbt.Compound)
			kind, _ := c.String("type")
			level, _ := c.Int32("level")
			source, _ := c.Bool("source")
			height, _ := c.Float64("height")
			flow, _ := c.List("flow")
			east, _ := nbt.AsFloat64(flow.Items[0])
			if kind != want.kind || level != want.level || source != want.source || math.Abs(height-want.height) > 1e-6 || math.Abs(east-want.east) > 1e-6 {
				t.Errorf("%s is %s, want %+v", field, nbt.Format(c), want)
			}
		}
		for _, field := range []string{"fluid:3,5", "fluid:3,5,3,9999", "fluid:"} {
			if v, err := core.WorldGet(0, field); err != nil || v.(*nbt.Compound).Len() != 0 {
				t.Errorf("%s is %v, %v", field, v, err)
			}
		}
	})
}

// TestWhatPistonsDo goes by the body of an entity.
func TestWhatPistonsDo(t *testing.T) {
	body := entity.Body{Size: entity.Size{Width: 1, Height: 1}}
	hung := body
	hung.Hold = &entity.Hold{}
	for what, x := range map[string]struct {
		e    *entity.Entity
		want any
	}{
		"a usual one": {&entity.Entity{Body: body}, nil}, "one without a body": {&entity.Entity{}, "IGNORE"},
		"a painting": {&entity.Entity{Body: hung, Logic: &entities.Hanging{}}, "BREAK"}, "a fixed frame": {&entity.Entity{Body: hung, Logic: &entities.Hanging{Fixed: true}}, "IGNORE"},
		"a knot": {&entity.Entity{Body: hung, Logic: &entities.Knot{}}, "BREAK"}, "a shulker": {&entity.Entity{Body: hung, Logic: &entities.Mob{}}, nil},
	} {
		if got := pushedView(nil, x.e); got != x.want {
			t.Errorf("a piston and %s: %v, want %v", what, got, x.want)
		}
	}
}
