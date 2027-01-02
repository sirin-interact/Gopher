package blocks

import (
	"hash/fnv"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

type noSlots struct{ world.Slots }

func (noSlots) Reclaim() {}

type engineLog struct{ logs }

func (engineLog) Infof(string, ...any) {}

// engine makes a real engine that runs the scene.
func (s *scene) engine(workers int) *tick.Engine {
	pool := work.NewPool(workers)
	s.t.Cleanup(pool.Close)
	e := tick.New(tick.Options{Clock: tick.Clock{Now: clock.Now, Pause: func() { spin.Pause(30) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: noSlots{}, Online: func() int { return 1 }, Log: engineLog{logs{s.t, new([]string)}}})
	e.AddLevel(s.l.Level)
	e.AddSerial(system{"time", func(*tick.Tick) { s.l.world.Time++ }})
	s.b.Install(e, pool.Workers())
	return e
}

func (s *scene) hash() uint64 {
	h := fnv.New64a()
	var cells [world.Volume]uint16
	for z := int32(-size); z < size; z++ {
		for x := int32(-size); x < size; x++ {
			c := s.l.world.Column(geom.ChunkPos{X: x, Z: z})
			for i := 1; i <= int(s.l.Dim.Sections); i++ {
				c.Blocks(i).Unpack(cells[:])
				for _, v := range cells {
					h.Write([]byte{byte(v), byte(v >> 8)})
				}
			}
		}
	}
	return h.Sum64()
}

// busy fills a scene with everything that moves by itself.
func (s *scene) busy() *scene {
	s.floor()
	s.fill(p3(-40, 0, -40), p3(-10, 0, 40), "grass_block")
	s.fill(p3(-30, 0, -30), p3(-20, 0, 30), "dirt")
	s.fill(p3(-38, 0, -38), p3(-32, 0, 38), "farmland")
	s.fill(p3(-38, 1, -38), p3(-32, 1, 38), "wheat")
	s.fill(p3(-35, 0, -38), p3(-35, 0, 38), "water")
	s.fill(p3(-35, 1, -38), p3(-35, 1, 38), "air")
	s.fill(p3(10, 1, 10), p3(16, 7, 16), "oak_planks")
	s.put(p3(9, 1, 12), "fire")
	s.put(p3(20, 5, -20), "water")
	s.put(p3(30, 5, -20), "lava")
	for x := int32(0); x < 8; x++ {
		s.put(p3(x, 1, -10), "copper_block")
		s.put(p3(x, 1, 30), "brown_mushroom")
	}
	s.put(p3(0, 1, 0), "repeater[facing=west,delay=2]")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.put(p3(1, 1, 1), "redstone_wire")
	s.put(p3(0, 1, 1), "repeater[facing=east,delay=2]")
	s.put(p3(-1, 1, 1), "redstone_wire")
	s.put(p3(-1, 1, 0), "redstone_wire")
	s.put(p3(2, 1, 0), "sticky_piston[facing=up]")
	s.put(p3(2, 2, 0), "slime_block")
	s.put(p3(0, 3, 10), "chest")
	s.put(p3(0, 2, 10), "hopper[facing=east]")
	s.put(p3(1, 2, 10), "chest")
	s.stock(p3(0, 3, 10), 0, "stone", 64)
	return s
}

// compute runs the random ticks of one tick on several goroutines, each with a share of the chunks chosen by dice.
func (s *scene) compute(t *tick.Tick, workers int, r *rand.Rand) {
	for len(s.b.picks) < workers {
		s.b.picks = append(s.b.picks, picks{})
	}
	x := randomTicks{s.b}
	keys := s.regions(t)
	r.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	shares := make([][]func(w int), workers)
	for _, key := range keys {
		var chunks []geom.ChunkPos
		for c := range s.l.world.All() {
			if c.Pos.X>>tick.RegionShift == key.X && c.Pos.Z>>tick.RegionShift == key.Z {
				chunks = append(chunks, c.Pos)
			}
		}
		for _, half := range [][]geom.ChunkPos{chunks[len(chunks)/2:], chunks[:len(chunks)/2]} {
			w := r.IntN(workers)
			shares[w] = append(shares[w], func(w int) { x.Compute(t, w, key, half, nil) })
		}
	}
	var done sync.WaitGroup
	for w, share := range shares {
		done.Go(func() {
			for _, f := range share {
				f(w)
			}
		})
	}
	done.Wait()
}

// The world must not depend on how many workers there are, and which of them does what.
func TestSameWorldForAnyNumberOfWorkers(t *testing.T) {
	var want uint64
	for i, workers := range []int{1, 2, 4, 8} {
		s := newScene(t).busy()
		before := s.hash()
		s.random = true
		s.rules["minecraft:random_tick_speed"] = 30
		s.spread = func(t *tick.Tick) { s.compute(t, workers, dice(uint64(workers))) }
		s.put(p3(-1, 1, -1), "redstone_block")
		s.run(3)
		s.put(p3(-1, 1, -1), "air")
		s.run(600)
		got := s.hash()
		if got == before {
			t.Fatal("nothing happened")
		}
		if i == 0 {
			want = got
		} else if got != want {
			t.Errorf("%d workers make another world", workers)
		}
		if n := s.count(p3(1, 2, 10)); n != 64 {
			t.Errorf("%d items arrived", n)
		}
	}
}

type counter struct {
	left int
	stop func(string)
}

func (*counter) Name() string { return "counter" }

func (c *counter) Run(*tick.Tick) {
	if c.left--; c.left == 0 {
		c.stop("done")
	}
}

func TestOnTheEngine(t *testing.T) {
	s := newScene(t).busy()
	e := s.engine(4)
	e.AddEnd(&counter{40, e.Stop})
	e.Post(func() { s.put(p3(5, 1, 5), "redstone_block"); s.put(p3(6, 1, 5), "piston[facing=east]") })
	if err := e.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.expect(p3(7, 1, 5), "piston_head")
	if n := s.count(p3(1, 2, 10)); n < 2 || n > 5 {
		t.Errorf("%d items arrived in two seconds", n)
	}
	if stats := e.Stats(); stats.Ticks != 40 {
		t.Errorf("%d ticks", stats.Ticks)
	}
}

func TestQuietWorldDoesNotAllocate(t *testing.T) {
	s := newScene(t).floor()
	s.random = true
	s.put(p3(0, 1, 0), "repeater[facing=west,delay=2]")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.put(p3(1, 1, 1), "redstone_wire")
	s.put(p3(0, 1, 1), "repeater[facing=east,delay=2]")
	s.put(p3(-1, 1, 1), "redstone_wire")
	s.put(p3(-1, 1, 0), "redstone_wire")
	s.put(p3(-1, 1, -1), "redstone_block")
	s.run(3)
	s.put(p3(-1, 1, -1), "air")
	s.fill(p3(-40, 0, 10), p3(40, 0, 40), "grass_block")
	s.fill(p3(-40, 1, 10), p3(40, 1, 40), "oak_leaves[distance=1]")
	s.put(p3(10, 1, -10), "water")
	s.run(300)
	tk := &tick.Tick{Number: 1}
	n := testing.AllocsPerRun(200, func() {
		s.l.world.Time++
		s.b.runBlockTicks(tk)
		s.b.runFluidTicks(tk)
		s.b.runBlockEvents(tk)
		s.b.runBlockEntities(tk)
	})
	if n > 0.1 {
		t.Errorf("a running clock allocates %v times per tick", n)
	}
	r := randomTicks{s.b}
	keys := r.Regions(tk, nil)
	chunks := []geom.ChunkPos{{}, {X: 1}, {X: -1}, {Z: 1}}
	n = testing.AllocsPerRun(200, func() {
		keys = r.Regions(tk, keys[:0])
		r.Compute(tk, 0, tick.RegionKey{}, chunks, nil)
		s.b.runRandomTicks(tk)
	})
	if n > 0 {
		t.Errorf("random ticks allocate %v times", n)
	}
}

func TestSetWithNeighboursDoesNotAllocate(t *testing.T) {
	s := newScene(t).floor()
	stone, air := s.state("stone"), block.Air
	s.l.set(p3(0, 1, 0), stone, notify)
	n := testing.AllocsPerRun(500, func() {
		s.l.set(p3(0, 1, 0), air, notify)
		s.l.set(p3(0, 1, 0), stone, notify)
	})
	if n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkSetWithNeighbours(b *testing.B) {
	s := newScene(b).floor()
	stone := s.state("stone")
	for b.Loop() {
		s.l.set(p3(0, 1, 0), stone, notify)
		s.l.set(p3(0, 1, 0), block.Air, notify)
	}
}

func BenchmarkWireSwitches(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(1); x <= 15; x++ {
		s.put(p3(x, 1, 0), "redstone_wire")
	}
	on := s.state("redstone_block")
	for b.Loop() {
		s.l.set(p3(0, 1, 0), on, notify)
		s.l.set(p3(0, 1, 0), block.Air, notify)
	}
}

func BenchmarkRandomTicksPerChunk(b *testing.B) {
	s := newScene(b)
	s.fill(p3(-48, 0, -48), p3(47, 0, 47), "grass_block")
	r := randomTicks{s.b}
	tk := &tick.Tick{}
	r.Regions(tk, nil)
	chunks := []geom.ChunkPos{{}, {X: 1}, {X: -1}, {Z: 1}}
	for b.Loop() {
		tk.Number++
		r.Compute(tk, 0, tick.RegionKey{}, chunks, nil)
		s.b.picks[0].list, s.b.picks[0].chunks = s.b.picks[0].list[:0], s.b.picks[0].chunks[:0]
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/4, "ns/chunk")
}

func BenchmarkTnt(b *testing.B) {
	s := newScene(b, func(e *Env) { e.Spoils = nil })
	for b.Loop() {
		b.StopTimer()
		s.fill(p3(-10, -10, -10), p3(10, 10, 10), "dirt")
		b.StartTimer()
		s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, Power: 4})
	}
}

func BenchmarkHoppers(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(-40); x < 40; x += 2 {
		for z := int32(-40); z < 40; z += 2 {
			s.put(p3(x, 1, z), "hopper")
		}
	}
	tk := &tick.Tick{}
	n := len(s.l.tickers)
	for b.Loop() {
		s.l.world.Time++
		s.b.runBlockEntities(tk)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/hopper")
}
