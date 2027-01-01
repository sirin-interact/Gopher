//go:build (linux || darwin) && !arenaheap

package plugapi

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// newListedRig comes with what the plugin host would see of the worlds.
func newListedRig(t *testing.T) (*rig, *worldtest.Reader) {
	t.Helper()
	const limit = 64 << 20
	arena := ok(offheap.NewShared[world.Class, world.Ref](limit, world.DirectorySize(limit), nil))
	f, size := arena.File()
	b := ok(unix.Mmap(int(f.Fd()), 0, int(size), unix.PROT_READ, unix.MAP_SHARED))
	t.Cleanup(func() { _ = unix.Munmap(b) })
	listed := ok(world.NewDirectory(arena.Front(), arena))
	return newRigOn(t, arena, listed), ok(worldtest.NewReader(b[:len(arena.Front())], b[len(arena.Front()):]))
}

// sees compares every section of some chunks with what the ops say about it. It returns how many of the chunks are loaded.
func (r *rig) sees(reader *worldtest.Reader, w int32, chunks []geom.ChunkPos) (loaded int) {
	r.Helper()
	core := r.api.Core()
	var s worldtest.Section
	for _, p := range chunks {
		want, err := core.WorldLoaded(w, p.X, p.Z)
		lowest, rows, listed := reader.Listed(w, p)
		if err != nil || listed != want {
			r.Fatalf("chunk %v of world %d is loaded: %v, %v, and listed: %v", p, w, want, err, listed)
		}
		if !listed {
			continue
		}
		loaded++
		for y := lowest + 1; y < lowest+int32(rows)-1; y++ {
			if !reader.Read(&s, w, p, y) {
				r.Fatalf("section %d of %v cannot be read", y, p)
			}
			blocks := slices.Clone(ok(core.BlockSection(w, p.X, y, p.Z))) // the next answer is in the same memory
			biomes := slices.Clone(ok(core.BlockBiomes(w, p.X, y, p.Z)))
			light := ok(core.BlockLight(w, p.X, y, p.Z))
			for i := range world.Volume {
				at := i // in the biomes
				if len(biomes) == 2*64 {
					at = i>>10<<4 | i>>6&3<<2 | i>>2&3
				}
				a := fmt.Sprint(numberIn(blocks, i), numberIn(biomes, at), light[i%len(light)])
				if b := fmt.Sprint(s.Blocks[i], s.Biomes[i], s.Sky.At(i)<<4|s.Glow.At(i)); a != b {
					r.Fatalf("cell %d of section %d of %v in world %d is %s, the other process sees %s", i, y, p, w, a, b)
				}
			}
		}
	}
	return loaded
}

func numberIn(b []byte, i int) uint16 {
	if len(b) == 2 {
		i = 0
	}
	return binary.LittleEndian.Uint16(b[2*i:])
}

func TestAnotherProcessSeesWhatTheOpsSay(t *testing.T) {
	r, reader := newListedRig(t)
	r.host.On(event.KindChunkUnload, func(e event.Event) { e.(*event.ChunkUnload).Save = false })
	dice := rand.New(rand.NewPCG(3, 1))
	chunks := []geom.ChunkPos{{}, {X: 1}, {X: -1, Z: -1}, {X: 33, Z: 5}, {X: 17, Z: 5}, {X: 33, Z: -11}}
	states := []registry.State{r.state("minecraft:air"), r.state("minecraft:stone"), r.state("minecraft:glass")}
	most, least := 0, len(chunks)
	for range 12 {
		r.do(func() {
			core := r.api.Core()
			for range 30 {
				p := chunks[dice.IntN(len(chunks))]
				at := geom.BlockPos{X: p.X<<4 + dice.Int32N(16), Y: dice.Int32N(40) - 10, Z: p.Z<<4 + dice.Int32N(16)}
				var err error
				switch dice.IntN(12) {
				case 0:
					err = core.BlockSetBiome(0, at, dice.Int32N(2))
				case 1:
					err = core.BlockSetBiomes(0, p.X, at.Y>>4, p.Z, []byte{byte(dice.IntN(2)), 0})
				case 2, 3:
					_, err = core.WorldChunk(0, p.X, p.Z, false)
				default:
					_, err = core.BlockSet(0, at, states[dice.IntN(len(states))], dice.IntN(2) == 0)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			n := r.sees(reader, 0, chunks)
			most = max(most, n)
		})
		r.ticks(2)
		r.do(func() { least = min(least, r.sees(reader, 0, chunks)) })
	}
	if most != len(chunks) || least == len(chunks) {
		t.Errorf("between %d and %d chunks were loaded, so nothing came or went", least, most)
	}
}

// TestClosedWorldsCannotBeSeen, even by who still knows their number.
func TestClosedWorldsCannotBeSeen(t *testing.T) {
	r, reader := newListedRig(t)
	here := []geom.ChunkPos{{}, {X: 1}}
	for round := range 3 {
		r.do(func() {
			core := r.api.Core()
			info := ok(core.WorldCreate(NewWorld{Key: fmt.Sprint("minecraft:arena", round), Name: "Arena"}))
			if n := r.sees(reader, info.W, here); n != 0 {
				t.Errorf("a new world has %d chunks", n)
			}
			_ = ok(core.BlockSet(info.W, geom.BlockPos{X: 20, Y: 3, Z: 4}, r.state("minecraft:glass"), false))
			if n := r.sees(reader, info.W, here); n != 1 {
				t.Errorf("%d chunks are loaded", n)
			}
			r.sees(reader, 0, here)
			if !ok(core.WorldUnload(info.W, true)) {
				t.Fatal("the world stays")
			}
			for _, p := range here {
				if _, _, listed := reader.Listed(info.W, p); listed {
					t.Errorf("chunk %v of the closed world can still be found", p)
				}
			}
		})
	}
}
