package offheap_test

import (
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

const (
	stateCount = 600
	sections   = 6
	side       = 6
)

func blockData() *registry.Data {
	d := &registry.Data{
		BiomeSize: world.Volume,
		Fluids:    []registry.FluidState{{}, {Amount: 8}},
		Blocks:    []registry.Block{{Class: "Block"}},
		States:    make([]registry.StateInfo, stateCount),
	}
	for i := range d.States {
		d.States[i] = [...]registry.StateInfo{
			{Flags: registry.Solid, Dampening: 15}, {Fluid: 1, Dampening: 1}, {Light: 14}, {Flags: registry.TicksRandomly},
		}[i%4]
	}
	d.States[0] = registry.StateInfo{Flags: registry.Air}
	return d
}

type realm struct {
	arena  *offheap.Arena[world.Class, world.Ref]
	listed *world.Directory  // nil when nobody else reads
	seen   *worldtest.Reader // of what is listed there
	states *world.States
	rules  *light.Rules
	worlds int32
}

func newRealm(t *testing.T, limit int64) *realm {
	t.Helper()
	r := &realm{}
	var err error
	if r.arena, err = offheap.New[world.Class, world.Ref](limit, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { must(t, r.arena.Close()) })
	r.fill(t)
	return r
}

// newListedRealm has worlds that another process can read, which r.seen does.
func newListedRealm(t *testing.T, limit int64) *realm {
	t.Helper()
	r := &realm{}
	r.arena, r.listed, r.seen = listedArena(t, limit)
	t.Cleanup(func() { must(t, r.arena.Close()) })
	r.fill(t)
	return r
}

func (r *realm) fill(t *testing.T) {
	t.Helper()
	var err error
	r.states, err = world.NewStates(blockData())
	must(t, err)
	r.rules, err = light.NewRules(blockData())
	must(t, err)
}

func (r *realm) world(t *testing.T) *world.World {
	t.Helper()
	d := &world.Dimension{Key: "minecraft:test", MinY: -32, Sections: sections, SkyLight: true}
	must(t, d.Bind(r.arena, r.states))
	w := world.New(d)
	if r.listed != nil {
		r.worlds++
		w.Publish(r.listed, r.worlds)
	}
	return w
}

// look compares what another process sees with what is there. Memory for the list itself may be missing.
func (r *realm) look(t *testing.T, w *world.World, number int32, unlisted int) {
	t.Helper()
	if r.seen == nil {
		return
	}
	every := 1
	if race.Enabled {
		every = 7 // it takes long, and every other build looks at everything
	}
	var s worldtest.Section
	var blocks, biomes [world.Volume]uint16
	n := -1
	for c := range w.All() {
		if n++; n%every != 0 {
			continue
		}
		lowest, rows, ok := r.seen.Listed(number, c.Pos)
		if !ok {
			unlisted--
			continue
		}
		if lowest != w.Dim.MinY>>4-1 || rows != len(c.Sec) {
			t.Fatalf("%v has %d rows from %d", c.Pos, rows, lowest)
		}
		for i := range c.Sec {
			if !r.seen.Read(&s, number, c.Pos, lowest+int32(i)) || s.Retries != 0 {
				t.Fatalf("section %d of %v cannot be read, after %d tries", i, c.Pos, s.Retries)
			}
			c.Blocks(i).Unpack(blocks[:])
			c.Biomes(i).Unpack(biomes[:])
			if s.Blocks != blocks || s.Biomes != biomes {
				t.Fatalf("another process sees other blocks in section %d of %v", i, c.Pos)
			}
			if s.Sky != *c.Levels(world.Sky, i) || s.Glow != *c.Levels(world.Glow, i) {
				t.Fatalf("another process sees other light in section %d of %v", i, c.Pos)
			}
		}
	}
	if unlisted < 0 {
		t.Fatalf("%d chunks more than expected are not listed", -unlisted)
	}
}

func (r *realm) isEmpty(t *testing.T) {
	t.Helper()
	r.arena.Reclaim()
	if s := r.arena.Stats(); s.Used != 0 {
		t.Fatalf("%d bytes leaked", s.Used)
	}
}

func must(t *testing.T, err error) {
	if err != nil {
		t.Helper()
		t.Fatal(err)
	}
}

// chunk is the expected content of a column.
type chunk struct {
	blocks, biomes [sections][world.Volume]uint16
}

type source interface {
	Blocks(int) world.Packed
	Biomes(int) world.Packed
}

func (c *chunk) check(t *testing.T, from source) {
	t.Helper()
	var got [world.Volume]uint16
	for i := range sections {
		if from.Blocks(i + 1).Unpack(got[:]); got != c.blocks[i] {
			t.Fatalf("blocks of section %d differ", i)
		}
		if from.Biomes(i + 1).Unpack(got[:]); got != c.biomes[i] {
			t.Fatalf("biomes of section %d differ", i)
		}
	}
}

func (c *chunk) edit(t *testing.T, w *world.World, p geom.ChunkPos, r *rand.Rand) {
	i, span := r.IntN(sections), []int{3, 14, 200, stateCount}[r.IntN(4)]
	for range r.IntN(1200) {
		n, v := r.IntN(world.Volume), uint16(r.IntN(span))
		at := geom.BlockPos{X: p.X<<4 + int32(n&15), Y: int32(i*16 - 32 + n>>8), Z: p.Z<<4 + int32(n>>4&15)}
		if old, ok := w.Set(at, registry.State(v)); !ok || uint16(old) != c.blocks[i][n] {
			t.Errorf("set at %v returned %d %v", at, old, ok)
			return
		}
		c.blocks[i][n] = v
		if n&3 == 0 {
			v %= 20
			if !w.Column(p).SetBiome(at.X, at.Y, at.Z, registry.ID(v)) {
				t.Errorf("no biome at %v", at)
				return
			}
			c.biomes[i][n] = v
		}
	}
}

// relight computes all missing light on several goroutines.
func relight(w *world.World, workers []*light.Worker, g *light.Islands) {
	islands := g.Group(w.Changed())
	var wg sync.WaitGroup
	for n, k := range workers {
		wg.Go(func() {
			for i := n; i < len(islands); i += len(workers) {
				k.Update(w, islands[i])
			}
		})
	}
	wg.Wait()
	w.ClearChanges()
}

// restored builds a column from an image, as loading a saved chunk does.
func restored(t *testing.T, d *world.Dimension, im *world.Image) *world.Column {
	t.Helper()
	c := d.NewColumn(im.Pos)
	var cells [world.Volume]uint16
	for i := range im.Sections() {
		if i > 0 && i < im.Sections()-1 {
			im.Blocks(i).Unpack(cells[:])
			must(t, c.Fill(i, &cells))
			im.Biomes(i).Unpack(cells[:])
			must(t, c.FillBiomes(i, cells[:]))
		}
		for _, l := range []world.Light{world.Sky, world.Glow} {
			must(t, c.SetLevels(l, i, im.Levels(l, i)))
		}
	}
	c.BuildHeights()
	c.LightValid = im.LightValid
	return c
}

// TestMemoryOfAChunk keeps the memory of a land as in the game as small as it is, outside and inside of the heap.
func TestMemoryOfAChunk(t *testing.T) {
	const outside, inside = 7000, 5500
	if race.Enabled {
		t.Skip("the race detector needs memory of its own")
	}
	used, heap := memoryOfAChunk(t)
	for range 4 { // what else the program does can only add to it
		if heap <= inside {
			break
		}
		_, again := memoryOfAChunk(t)
		heap = min(heap, again)
	}
	if t.Logf("%d bytes outside of the heap, %d inside", used, heap); used > outside || heap > inside {
		t.Errorf("a chunk needs %d bytes outside of the heap and %d inside, more than %d and %d", used, heap, outside, inside)
	}
}

func memoryOfAChunk(t *testing.T) (outside uint64, inside int64) {
	const chunks = 100
	r := newRealm(t, 64<<20)
	w := r.world(t)
	dice := rand.New(rand.NewPCG(1, 2))
	heap := func() int64 {
		runtime.GC()
		runtime.GC() // or pools keep something
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := heap()
	for x := range int32(chunks) {
		c := w.Dim.NewColumn(geom.ChunkPos{X: x})
		for i := 1; i <= sections; i++ {
			var cells [world.Volume]uint16
			if i <= sections/2 { // four ores in stone
				for n := range cells {
					if cells[n] = 1; dice.IntN(50) == 0 {
						cells[n] = uint16(2 + dice.IntN(4))
					}
				}
			}
			must(t, c.Fill(i, &cells))
		}
		c.BuildHeights()
		must(t, w.Add(c))
	}
	inside = (heap() - before) / chunks
	runtime.KeepAlive(w)
	return uint64(r.arena.Stats().Used) / chunks, inside
}

// TestWorldInArena runs ticks of parallel edits, light, unloading and loading, and compares the world with a model after each.
func TestWorldInArena(t *testing.T) {
	t.Run("alone", func(t *testing.T) { testWorldInArena(t, newRealm(t, 64<<20)) })
	t.Run("listed", func(t *testing.T) { testWorldInArena(t, newListedRealm(t, 64<<20)) })
}

func testWorldInArena(t *testing.T, r *realm) {
	w := r.world(t)
	model := map[geom.ChunkPos]*chunk{}
	var workers []*light.Worker
	for range 4 {
		workers = append(workers, light.NewWorker(r.rules))
	}
	for x := range int32(side) {
		for z := range int32(side) {
			c := w.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			workers[0].Fill(c)
			must(t, w.Add(c))
			model[c.Pos] = new(chunk)
		}
	}
	g := new(light.Islands)
	random := rand.New(rand.NewPCG(1, 1))
	for tick := range uint64(25) {
		var wg sync.WaitGroup
		for n := range len(workers) {
			wg.Go(func() {
				own := rand.New(rand.NewPCG(tick, uint64(n)))
				for x := range int32(side) {
					for z := range int32(side) {
						if int(x*side+z)%len(workers) == n && own.IntN(3) == 0 {
							p := geom.ChunkPos{X: x, Z: z}
							model[p].edit(t, w, p, own)
						}
					}
				}
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
		r.look(t, w, 1, 0)
		relight(w, workers, g)
		r.look(t, w, 1, 0)
		for range 3 {
			p := geom.ChunkPos{X: random.Int32N(side), Z: random.Int32N(side)}
			c := w.Column(p)
			model[p].check(t, c)
			c.Compact()
			r.look(t, w, 1, 0)
			heights := slices.Clone(c.HeightWords(world.MotionBlocking))
			im := world.NewImage(c, nil)
			w.Remove(p)
			r.arena.Reclaim()
			if r.seen != nil {
				if _, _, ok := r.seen.Listed(1, p); ok {
					t.Fatalf("%v is still listed", p)
				}
			}
			model[p].check(t, im)
			back := restored(t, w.Dim, im)
			if !slices.Equal(back.HeightWords(world.MotionBlocking), heights) {
				t.Fatalf("height map of %v differs", p)
			}
			must(t, w.Add(back))
		}
		relight(w, workers, g)
		r.arena.Reclaim()
	}

	again := r.world(t)
	for c := range w.All() {
		model[c.Pos].check(t, c)
		n := restored(t, again.Dim, world.NewImage(c, nil))
		workers[1].Fill(n)
		must(t, again.Add(n))
	}
	relight(again, workers, g)
	r.look(t, w, 1, 0)
	r.look(t, again, 2, 0)
	for p := range model {
		a, b := w.Column(p), again.Column(p)
		for i := range sections + 2 {
			if *a.Levels(world.Sky, i) != *b.Levels(world.Sky, i) || *a.Levels(world.Glow, i) != *b.Levels(world.Glow, i) {
				t.Fatalf("light of section %d of %v differs from a full recompute", i, p)
			}
		}
		w.Remove(p)
		again.Remove(p)
	}
	r.isEmpty(t)
}

// TestWorldInFullArena fills all memory, frees a part of it and goes on.
func TestWorldInFullArena(t *testing.T) {
	t.Run("alone", func(t *testing.T) { testWorldInFullArena(t, newRealm(t, 16<<20)) })
	t.Run("listed", func(t *testing.T) { testWorldInFullArena(t, newListedRealm(t, 16<<20)) })
}

func testWorldInFullArena(t *testing.T, r *realm) {
	w := r.world(t)
	k, g := light.NewWorker(r.rules), new(light.Islands)
	random := rand.New(rand.NewPCG(2, 2))
	model := map[geom.ChunkPos]*chunk{}
	full := 0
	for n := range int32(400) {
		c, want := w.Dim.NewColumn(geom.ChunkPos{X: n}), new(chunk)
		ok := true
		for i := 1; ok && i <= sections; i++ {
			for j := range want.blocks[i-1] {
				want.blocks[i-1][j] = uint16(random.IntN([]int{1, 10, 100, stateCount}[(i+int(n))%4]))
			}
			ok = c.Fill(i, &want.blocks[i-1]) == nil
		}
		k.Fill(c)
		if ok = ok && c.LightValid; !ok {
			full++
			c.Release()
			for p := range model {
				if p.X%2 == n%2 {
					model[p].check(t, w.Column(p))
					w.Remove(p)
					delete(model, p)
				}
			}
			r.arena.Reclaim()
			continue
		}
		must(t, w.Add(c))
		model[c.Pos] = want
		k.Update(w, g.Group(w.Changed())[0])
		w.ClearChanges()
		if n%20 == 0 {
			r.look(t, w, 1, w.Len()/4)
		}
	}
	r.look(t, w, 1, w.Len()/4)
	if full == 0 {
		t.Fatal("the arena never was full")
	}
	for p, want := range model {
		want.check(t, w.Column(p))
		w.Remove(p)
	}
	r.isEmpty(t)
}
