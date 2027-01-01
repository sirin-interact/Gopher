//go:build (linux || darwin) && !arenaheap

package pluginhost

import (
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

const manyStates = 30_000

// lands are worlds that a real host reads in the memory of this process.
type lands struct {
	*jvm
	arena  *offheap.Arena[world.Class, world.Ref]
	listed *world.Directory
	states *world.States
	rest   Options
}

func startLands(t testing.TB, biomeSize int) *lands {
	t.Helper()
	const limit = 64 << 20
	l := &lands{}
	var err error
	if l.arena, err = offheap.NewShared[world.Class, world.Ref](limit, world.DirectorySize(limit), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.arena.Close(); err != nil {
			t.Error(err)
		}
	})
	if l.listed, err = world.NewDirectory(l.arena.Front(), l.arena); err != nil {
		t.Fatal(err)
	}
	d := &registry.Data{BiomeSize: biomeSize, Fluids: []registry.FluidState{{}}, Blocks: []registry.Block{{Class: "Block"}}, States: make([]registry.StateInfo, manyStates)}
	d.States[0].Flags = registry.Air
	if l.states, err = world.NewStates(d); err != nil {
		t.Fatal(err)
	}
	j, o := peerOptions(t, &core{})
	o.Worlds, o.WorldsSize = l.arena.File()
	j.boot.Flags = append(j.boot.Flags, "--enable-native-access=ALL-UNNAMED")
	l.jvm, l.rest = j, o
	j.create(o)
	l.load()
	t.Cleanup(j.stop)
	return l
}

func (l *lands) load() {
	l.t.Helper()
	if err := l.Load(l.t.Context(), l.boot); err != nil {
		l.t.Fatalf("%v\n%s", err, l.out)
	}
}

func (l *lands) world(number, minY, sections int32) *world.World {
	l.t.Helper()
	d := &world.Dimension{Key: "minecraft:test", MinY: minY, Sections: sections, SkyLight: true}
	if err := d.Bind(l.arena, l.states); err != nil {
		l.t.Fatal(err)
	}
	w := world.New(d)
	w.Publish(l.listed, number)
	return w
}

func (l *lands) add(w *world.World, c *world.Column) {
	l.t.Helper()
	if err := w.Add(c); err != nil {
		l.t.Fatal(err)
	}
}

func (l *lands) check(err error) {
	if err != nil {
		l.t.Helper()
		l.t.Error(err)
	}
}

// described is what the peer has to say about a section.
func described(c *world.Column, i int) string {
	length := func(p world.Packed) int {
		if p.Bits == 0 {
			return 1
		}
		return p.Cells()
	}
	lit := 1
	if c.Sec[i].LightKind(world.Sky) == world.LightArray || c.Sec[i].LightKind(world.Glow) == world.LightArray {
		lit = world.Volume
	}
	hash := uint64(0)
	add := func(v int32) { hash = (hash ^ uint64(int64(v))) * 0x100000001B3 }
	for n := range int32(world.Volume) {
		x, y, z := n&15, c.Dim.MinY+int32(i-1)<<4+n>>8, n>>4&15
		add(int32(c.Get(x, y, z)))
		add(int32(c.Biome(x, y, z)))
		add(int32(c.LightAt(world.Sky, x, y, z))<<4 | int32(c.LightAt(world.Glow, x, y, z)))
	}
	return fmt.Sprintf("%d %d %d %x", length(c.Blocks(i)), length(c.Biomes(i)), lit, hash)
}

// TestHostReadsWorlds compares every form of a section with what the host makes of it, in versions with biomes for each block and for 4 by
// 4 by 4 of them.
func TestHostReadsWorlds(t *testing.T) {
	for _, biomeSize := range []int{64, world.Volume} {
		t.Run(fmt.Sprint(biomeSize, " biomes"), func(t *testing.T) {
			t.Parallel()
			l := startLands(t, biomeSize)
			dice := rand.New(rand.NewPCG(1, uint64(biomeSize)))
			worlds := []*world.World{l.world(0, -64, 24), l.world(3, 0, 8)}
			var cells [world.Volume]uint16
			fill := func(span int) []uint16 {
				first := dice.IntN(manyStates - span + 1)
				for n := range cells {
					cells[n] = uint16(first + dice.IntN(span))
				}
				return cells[:]
			}
			spans := []int{1, 2, 4, 5, 16, 17, 256, 257, 4000}
			for w, x := range []int32{-70000, -1, 0, 5, 16, 1 << 20} {
				w := worlds[w%2]
				c := w.Dim.NewColumn(geom.ChunkPos{X: x, Z: -x / 3})
				for i := 1; i < len(c.Sec)-1; i++ {
					fill(spans[dice.IntN(len(spans))])
					l.check(c.Fill(i, &cells))
					l.check(c.FillBiomes(i, fill(spans[dice.IntN(len(spans))])[:biomeSize]))
					for _, kind := range []world.Light{world.Sky, world.Glow} {
						levels := *world.Uniform(dice.IntN(2) == 0)
						if dice.IntN(2) == 0 {
							for n := range levels {
								levels[n] = uint8(dice.Uint32())
							}
						}
						l.check(c.SetLevels(kind, i, &levels))
					}
				}
				l.add(w, c)
			}
			compare := func() {
				t.Helper()
				for n, w := range worlds {
					for c := range w.All() {
						for i := 1; i < len(c.Sec)-1; i++ {
							y := c.Dim.MinY>>4 + int32(i) - 1
							if got, want := l.ask("worlds section %d %d %d %d", 3*n, c.Pos.X, y, c.Pos.Z), described(c, i); got != want {
								t.Fatalf("section %d of %v in world %d: %s, want %s", y, c.Pos, 3*n, got, want)
							}
						}
						for _, y := range []int32{c.Dim.MinY>>4 - 1, c.Dim.MinY>>4 + c.Dim.Sections, 1 << 30, -1 << 31} {
							if got := l.ask("worlds section %d %d %d %d", 3*n, c.Pos.X, y, c.Pos.Z); got != "unknown" {
								t.Fatalf("section %d is %s", y, got)
							}
						}
					}
				}
			}
			compare()
			for range 3 {
				for _, w := range worlds {
					for c := range w.All() {
						for range 3000 {
							at := geom.BlockPos{X: c.Pos.X<<4 | dice.Int32N(16), Y: c.Dim.MinY + dice.Int32N(c.Dim.Height()), Z: c.Pos.Z<<4 | dice.Int32N(16)}
							w.Set(at, registry.State(dice.IntN(manyStates)))
							c.SetBiome(at.X, at.Y, at.Z, registry.ID(dice.IntN(manyStates)))
						}
					}
				}
				l.arena.Reclaim()
				compare()
			}
			for _, place := range []string{"0 1 0 1", "1 0 0 0", "3 0 0 1", "-1 0 0 0", "2147483647 2147483647 0 -2147483648"} {
				if got := l.ask("worlds section %s", place); got != "unknown" {
					t.Fatalf("nothing is at %s, but %s", place, got)
				}
			}
			worlds[0].Remove(geom.ChunkPos{})
			if l.ask("worlds has 0 0 0") != "false" || l.ask("worlds has 0 -70000 23333") != "true" {
				t.Fatal("a chunk that has gone is there, or the other way round")
			}
			if got := l.ask("worlds write"); got != "closed" {
				t.Fatal(got)
			}
		})
	}
}

// TestHostReadsWhileTheCoreWrites has rules for what is in a section, which every single write keeps.
func TestHostReadsWhileTheCoreWrites(t *testing.T) {
	l := startLands(t, world.Volume)
	w := l.world(0, -32, 6)
	p := geom.ChunkPos{X: 2, Z: -9}
	c, other := w.Dim.NewColumn(p), w.Dim.NewColumn(geom.ChunkPos{X: 3})
	const section, y = 3, 0
	dice := rand.New(rand.NewPCG(4, 4))
	wild := func(i, span int) uint16 { return uint16(dice.IntN(span)*13 + i%13) }
	var cells [world.Volume]uint16
	counted := 0
	next := func(span int) *[world.Volume]uint16 {
		first, repeat := dice.IntN(manyStates-2000), 1+dice.IntN(min(span, 2000))
		for i := range cells {
			switch {
			case i == 5, i == 4090:
				cells[i] = uint16(counted)
			case i >= 16 && i < 2048:
				cells[i] = uint16(first + (i-16)%repeat)
			case i >= 2048 && i < 4080:
				cells[i] = wild(i, span)
			default:
				cells[i] = uint16(first)
			}
		}
		return &cells
	}
	l.check(c.Fill(section, next(3)))
	l.check(c.FillBiomes(section, slices.Repeat([]uint16{5}, world.Volume)))
	l.add(w, c)

	millis := 4000
	if testing.Short() {
		millis = 1000
	}
	var writer sync.WaitGroup
	stop := make(chan struct{})
	writes := 0
	writer.Go(func() {
		at := func(i int) geom.BlockPos {
			return geom.BlockPos{X: p.X<<4 + int32(i&15), Y: y<<4 + int32(i>>8), Z: p.Z<<4 + int32(i>>4&15)}
		}
		for n := 0; ; n++ {
			select {
			case <-stop:
				writes = n
				return
			default:
			}
			span := []int{1, 2, 15, 200, 300, 2000}[dice.IntN(6)]
			switch dice.IntN(6) {
			case 0:
				c.Replace(section, next(span))
			case 1:
				level := uint8(dice.IntN(16))
				levels := new(world.Levels)
				for i := range levels {
					levels[i] = level | level<<4
				}
				kind := world.Light(dice.IntN(2))
				if e, err := c.BeginLight(kind, section); err == nil {
					*c.Levels(kind, section) = *levels
					if dice.IntN(3) == 0 {
						c.CancelLight(e)
					} else {
						c.EndLight(e)
					}
				}
			case 2:
				if n%40 == 0 {
					for i := range world.Volume {
						v := at(i)
						c.SetBiome(v.X, v.Y, v.Z, 5)
					}
				}
				c.Compact()
			}
			for range dice.IntN(40) {
				i := 2048 + dice.IntN(4080-2048)
				switch dice.IntN(4) {
				case 0:
					v := at(i)
					c.SetBiome(v.X, v.Y, v.Z, registry.ID(5+13*dice.IntN(span)))
				case 1:
					counted = (counted + 1) % manyStates
					w.Set(at(5), registry.State(counted))
					w.Set(at(4090), registry.State(counted))
				default:
					w.Set(at(i), registry.State(wild(i, span)))
				}
			}
			// A chunk that nobody sees takes the slots that are free now.
			if err := other.Fill(1+dice.IntN(5), next(span)); err != nil {
				t.Error(err)
			}
			l.arena.Reclaim()
			if dice.IntN(4) == 0 {
				time.Sleep(time.Duration(dice.IntN(30)) * time.Microsecond)
			}
		}
	})
	got := l.ask("worlds watch %d %d %d 4 %d", p.X, y, p.Z, millis)
	close(stop)
	writer.Wait()
	t.Logf("%s looks during %d rounds of writing", got, writes)
	if !strings.HasPrefix(got, "ok ") || writes < 100 {
		t.Fatal(got)
	}
	if got, want := l.ask("worlds section 0 %d %d %d", p.X, y, p.Z), described(c, section); got != want {
		t.Fatalf("at the end: %s, want %s", got, want)
	}
}

// TestHostVisitsChunksThatComeAndGo also ends and starts the host in between, which maps the same memory again.
func TestHostVisitsChunksThatComeAndGo(t *testing.T) {
	l := startLands(t, 64)
	w := l.world(0, -32, 6)
	at := func(i int) geom.ChunkPos { return geom.ChunkPos{X: int32(i%5) * 16, Z: int32(i/5) * 16} }
	dice := rand.New(rand.NewPCG(8, 8))
	for round := range 3 {
		stop := make(chan struct{})
		var writer sync.WaitGroup
		changes := 0
		writer.Go(func() {
			var cells [world.Volume]uint16
			for ; ; changes++ {
				select {
				case <-stop:
					return
				default:
				}
				if i := dice.IntN(40); !w.Remove(at(i)) {
					c, kinds := w.Dim.NewColumn(at(i)), []int{1, 12, 200, 2000}[dice.IntN(4)]
					for n := range cells {
						cells[n] = uint16(i + n%kinds)
					}
					for s := 1; s < len(c.Sec)-1; s++ {
						l.check(c.Fill(s, &cells))
						cells := [64]uint16{}
						for n := range cells {
							cells[n] = uint16(i + n%min(kinds, 3))
						}
						l.check(c.FillBiomes(s, cells[:]))
					}
					l.add(w, c)
				}
				if changes%2 == 0 {
					l.arena.Reclaim()
				}
			}
		})
		got := l.ask("worlds visit 4 1000")
		close(stop)
		writer.Wait()
		t.Logf("round %d: %s looks, missing and found, during %d changes", round, got, changes)
		if !strings.HasPrefix(got, "ok ") {
			t.Fatal(got)
		}
		if round < 2 {
			l.stop()
			l.jvm.create(l.rest)
			l.load()
		}
	}
}

// For a core dump of the host the system would fill every hole in the memory of the worlds, and the server would keep that.
func TestWorldsStayOutOfCoreDumps(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux tells what it dumps")
	}
	if got := startLands(t, 64).ask("worlds dumped"); got != "no" {
		t.Errorf("the worlds are in a core dump of the host: %s", got)
	}
}

// TestBudgetsOfWorlds measures reads of a packed section without an op.
func TestBudgetsOfWorlds(t *testing.T) {
	if testing.Short() {
		t.Skip("measures for some seconds")
	}
	l := startLands(t, 64)
	w := l.world(0, 0, 8)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	dice := rand.New(rand.NewPCG(1, 1))
	kinds := []int{1, 12, 200, 2000}
	for i, n := range kinds {
		var cells [world.Volume]uint16
		for k := range cells {
			cells[k] = uint16(dice.IntN(n))
		}
		l.check(c.Fill(i+1, &cells))
		l.check(c.FillBiomes(i+1, cells[:64]))
		levels := new(world.Levels)
		for k := range levels {
			levels[k] = uint8(dice.IntN(256))
		}
		l.check(c.SetLevels(world.Sky, i+1, levels))
	}
	l.add(w, c)
	nanos := func(what string, count, y int) time.Duration {
		v, err := strconv.ParseFloat(l.ask("worlds time %s %d 0 0 %d 0", what, count, y), 64)
		if err != nil {
			t.Fatal(err)
		}
		return time.Duration(math.Ceil(v))
	}
	for y, n := range kinds {
		checkTime(t, fmt.Sprintf("block read, one of %d kinds", n), nanos("state", 2_000_000, y), 15*time.Nanosecond)
		checkTime(t, fmt.Sprintf("copying a section with %d kinds", n), nanos("states", 5000, y), 5*time.Microsecond)
	}
	checkTime(t, "light of a block", nanos("light", 2_000_000, 1), 15*time.Nanosecond)
	checkTime(t, "biome of a block", nanos("biome", 2_000_000, 1), 15*time.Nanosecond)
	checkTime(t, "whether a chunk is loaded", nanos("find", 2_000_000, 1), 15*time.Nanosecond)
}
