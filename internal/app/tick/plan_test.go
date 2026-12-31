package tick

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// randomCosts makes every measured duration random and a few of them longer than all others together,
// so regions are split and claimed differently in every run.
func randomCosts(e *testEngine) {
	var now atomic.Int64
	e.clock.Now = func() time.Duration {
		u := rand.Float64()
		return time.Duration(now.Add(int64(min(1000/(u*u), 1e9))))
	}
}

// steps runs ticks and expects that some regions were split whenever there is more than one worker.
func (e *testEngine) steps(t *testing.T, ticks int) {
	t.Helper()
	split := 0
	for range ticks {
		e.step()
		split += (len(e.plan.tasks) - len(e.plan.jobs)) / (regionChunks - 1)
	}
	if workers := e.pool.Workers(); (split > 0) != (workers > 1) {
		t.Errorf("%d workers: %d regions were split in %d ticks", workers, split, ticks)
	}
}

type mover struct{ pos geom.BlockPos }

// movers pushes blocks around. A move changes two blocks and is only valid while both are as the compute phase saw them.
type movers struct {
	*grid
	byChunk [][]mover
	local   atomic.Int64
	open    int
}

func newMovers(side int32, count int) *movers {
	m := &movers{grid: newGrid(side), byChunk: make([][]mover, side*side)}
	rng := rand.New(rand.NewPCG(7, 7))
	for range count {
		p := geom.BlockPos{X: rng.Int32N(side * 16), Y: rng.Int32N(gridHeight), Z: rng.Int32N(side * 16)}
		if *m.at(p) == 0 {
			m.Set(p, registry.State(100+rng.IntN(3)))
			m.home(p)
		}
	}
	return m
}

func (m *movers) index(c geom.ChunkPos) int32 { return c.Z*m.side + c.X }

func (m *movers) home(p geom.BlockPos) {
	i := m.index(p.Chunk())
	m.byChunk[i] = append(m.byChunk[i], mover{p})
}

func (m *movers) Name() string { return "movers" }

func (m *movers) Regions(t *Tick, dst []RegionKey) []RegionKey {
	dst = m.regions(t, dst)
	rand.Shuffle(len(dst), func(i, j int) { dst[i], dst[j] = dst[j], dst[i] })
	return append(dst, dst[0], RegionKey{Dim: 3}, RegionKey{Dim: -1})
}

var directions = [6]geom.BlockPos{{X: 1}, {X: -1}, {Z: 1}, {Z: -1}, {Y: 1}, {Y: -1}}

func (m *movers) Compute(t *Tick, _ int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
	for _, c := range chunks {
		list := m.byChunk[m.index(c)]
		for i := range list {
			from := list[i].pos
			h := uint32(from.X*73856093) ^ uint32(from.Y*19349663) ^ uint32(from.Z*83492791) ^ uint32(t.Number*2654435)
			d := directions[(h^h>>13)%6]
			to := geom.BlockPos{X: from.X + d.X, Y: from.Y + d.Y, Z: from.Z + d.Z}
			if s, ok := m.Get(to); !ok || s != 0 {
				continue
			}
			local := to.X>>blockShift == r.X && to.Z>>blockShift == r.Z
			dst = append(dst, Intent{Kind: Custom, Local: local, Do: func(*Tick) {
				if local {
					m.local.Add(1)
				} else {
					m.open++
				}
				if s, _ := m.Get(from); s != 0 {
					if s, _ := m.Get(to); s == 0 {
						old, _ := m.Set(from, 0)
						m.Set(to, old)
						list[i].pos = to
					}
				}
			}})
		}
	}
	return dst
}

func (m *movers) rehome(*Tick) {
	var moved []geom.BlockPos
	for i, list := range m.byChunk {
		m.byChunk[i] = slices.DeleteFunc(list, func(v mover) bool {
			away := m.index(v.pos.Chunk()) != int32(i)
			if away {
				moved = append(moved, v.pos)
			}
			return away
		})
	}
	for _, p := range moved {
		m.home(p)
	}
}

func (g *grid) fingerprint() (blocks int, hash uint64) {
	h := fnv.New64a()
	for i := range g.chunks {
		row := make([]byte, 0, 2*len(g.chunks[i]))
		for _, v := range g.chunks[i] {
			if v != 0 {
				blocks++
			}
			row = append(row, byte(v), byte(v>>8))
		}
		h.Write(row)
	}
	return blocks, h.Sum64()
}

func TestMovingBlocksSurviveAnyWorkerCount(t *testing.T) {
	side, count, ticks := int32(32), 200_000, 40
	if raceEnabled || testing.Short() {
		side, count, ticks = 16, 40_000, 12
	}
	var want uint64
	for _, workers := range []int{1, 2, 4, 8, 8} {
		m := newMovers(side, count)
		before, _ := m.fingerprint()
		e := newEngine(t, workers)
		randomCosts(e)
		e.AddLevel(&Level{Blocks: m})
		e.AddParallel(Entities, m)
		e.AddEnd(serialFunc{"rehome", m.rehome})
		e.steps(t, ticks)
		after, hash := m.fingerprint()
		if after != before {
			t.Errorf("%d workers: %d blocks became %d", workers, before, after)
		}
		if want == 0 {
			want = hash
		}
		if hash != want {
			t.Errorf("%d workers: world %016x, want %016x", workers, hash, want)
		}
		if m.local.Load() == 0 || m.open == 0 {
			t.Errorf("%d workers: %d moves applied in parallel, %d committed; both paths must be used", workers, m.local.Load(), m.open)
		}
		t.Logf("%d workers: %d blocks, hash %016x, %d moves in parallel, %d committed", workers, after, hash, m.local.Load(), m.open)
	}
}

// crowded is a world in which systems of all kinds disagree about the same few blocks and entities.
func crowded(t *testing.T, workers int) uint64 {
	const side, entities, ticks = 16, 600, 30
	e := newEngine(t, workers)
	randomCosts(e)
	st := &store{list: map[entity.ID]*entity.Entity{}}
	g := newGrid(side)
	e.AddLevel(&Level{Blocks: newGrid(4)})
	e.AddLevel(&Level{Blocks: g, Ents: st})
	rng := rand.New(rand.NewPCG(1, 2))
	for id := range entity.ID(entities) {
		st.list[id+1] = &entity.Entity{ID: id + 1, Body: entity.Body{Pos: geom.Vec3{X: rng.Float64() * side * 16, Z: rng.Float64() * side * 16}}}
	}
	mix := func(vs ...int64) uint64 {
		h := uint64(0x9E3779B97F4A7C15)
		for _, v := range vs {
			h = (h ^ uint64(v)) * 0xBF58476D1CE4E5B9
			h ^= h >> 29
		}
		return h
	}
	regions := func(tk *Tick, dst []RegionKey) []RegionKey {
		from := len(dst)
		dst = g.regions(tk, dst)
		for i := from; i < len(dst); i++ {
			dst[i].Dim = 1
		}
		rand.Shuffle(len(dst)-from, func(i, j int) { dst[from+i], dst[from+j] = dst[from+j], dst[from+i] })
		return dst
	}
	at := func(p geom.Vec3) geom.BlockPos { return geom.BlockPos{X: int32(p.X), Z: int32(p.Z)} }
	for sys, stage := range []Stage{Entities, RandomTicks} {
		e.AddParallel(stage, parallelFunc{"spread", regions, func(tk *Tick, _ int, _ RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
			for _, c := range chunks {
				for n := range int64(12) {
					h := mix(int64(tk.Number), int64(c.X), int64(c.Z), n, int64(sys))
					p := geom.BlockPos{X: c.X<<4 + int32(h%20) - 2, Y: int32(h >> 8 % 2), Z: c.Z<<4 + int32(h>>16%20) - 2}
					now, _ := g.Get(p)
					dst = append(dst, Intent{Kind: SetBlock, Local: true, Pos: p, Expect: now, State: registry.State(h >> 40 & 0xff)})
				}
			}
			return dst
		}})
	}
	byChunk := map[geom.ChunkPos][]entity.ID{}
	e.AddSerial(serialFunc{"index", func(*Tick) {
		clear(byChunk)
		for id := range entity.ID(entities) {
			c := chunkOf(st.list[id+1].Body.Pos)
			byChunk[c] = append(byChunk[c], id+1)
		}
	}})
	e.AddParallel(Entities, parallelFunc{"walk", regions, func(tk *Tick, _ int, _ RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
		for _, c := range chunks {
			for _, id := range byChunk[c] {
				ent := st.ByID(id)
				ground, _ := g.Get(at(ent.Body.Pos))
				h := mix(int64(tk.Number), int64(id), int64(ground))
				ent.Next = ent.Body
				ent.Next.Pos.X = min(max(ent.Body.Pos.X+float64(h%9)-4, 0), side*16-1)
				ent.Next.Pos.Z = min(max(ent.Body.Pos.Z+float64(h>>8%9)-4, 0), side*16-1)
				dst = append(dst,
					Intent{Kind: MoveEntity, Local: h>>16&1 == 0, Entity: id},
					Intent{Kind: Custom, Do: func(*Tick) {
						p := at(st.ByID(id).Body.Pos)
						old, _ := g.Get(p)
						g.Set(p, old*31+registry.State(id)&0xff)
					}})
			}
		}
		return dst
	}})
	e.steps(t, ticks)
	rule := e.rules[SetBlock] // from here on workers do not apply blocks
	rule.Events = []event.Kind{1}
	e.SetRule(SetBlock, rule)
	e.testPlugins.On(1, func(event.Event) {})
	e.steps(t, ticks)
	_, hash := g.fingerprint()
	for id := range entity.ID(entities) {
		p := st.list[id+1].Body.Pos
		hash = mix(int64(hash), int64(math.Float64bits(p.X)), int64(math.Float64bits(p.Z)))
	}
	for _, id := range st.moved {
		hash = mix(int64(hash), int64(id))
	}
	return hash
}

func TestWorkerCountDoesNotChangeTheWorld(t *testing.T) {
	want := crowded(t, 1)
	for _, workers := range []int{1, 2, 4, 8, 8} {
		if got := crowded(t, workers); got != want {
			t.Errorf("%d workers: world %016x, want %016x", workers, got, want)
		}
	}
}

type orderEntry struct {
	stage Stage
	dim   int16
	z, x  int32
	sys   int
	n     int32
	seq   int
}

func (a orderEntry) compare(b orderEntry) int {
	return cmp.Or(cmp.Compare(a.stage, b.stage), cmp.Compare(a.dim, b.dim), cmp.Compare(a.z, b.z), cmp.Compare(a.x, b.x),
		cmp.Compare(a.sys, b.sys), cmp.Compare(a.n, b.n), cmp.Compare(a.seq, b.seq))
}

func TestCommitOrder(t *testing.T) {
	for _, workers := range []int{1, 8} {
		e := newEngine(t, workers)
		randomCosts(e)
		e.AddLevel(&Level{Blocks: newGrid(4)})
		e.AddLevel(&Level{Blocks: newGrid(4)})
		var got []orderEntry
		for i, stage := range []Stage{BlockEntities, RandomTicks, Entities, RandomTicks} {
			e.AddParallel(stage, parallelFunc{
				name: "system",
				regions: func(_ *Tick, dst []RegionKey) []RegionKey {
					for _, k := range rand.Perm(50) {
						dst = append(dst, RegionKey{Dim: int16(k % 2), X: int32(k/2%5 - 2), Z: int32(k/10 - 2)})
					}
					return dst
				},
				compute: func(_ *Tick, _ int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
					for _, c := range chunks {
						if c.X>>RegionShift != r.X || c.Z>>RegionShift != r.Z {
							t.Errorf("chunk %v given for region %v", c, r)
						}
						for seq := range 3 {
							entry := orderEntry{stage, r.Dim, r.Z, r.X, i, (c.Z&3)<<2 | c.X&3, seq}
							dst = append(dst, Intent{Kind: Custom, Do: func(*Tick) { got = append(got, entry) }})
						}
					}
					return dst
				},
			})
		}
		for range 10 {
			got = got[:0]
			e.step()
			if want := 4 * 50 * regionChunks * 3; len(got) != want {
				t.Fatalf("%d workers: %d intents committed, want %d", workers, len(got), want)
			}
			if !slices.IsSortedFunc(got, orderEntry.compare) {
				t.Fatalf("%d workers: intents committed out of order", workers)
			}
		}
	}
}

func oneRegion(_ *Tick, dst []RegionKey) []RegionKey { return append(dst, RegionKey{}) }

// emit adds a system that wishes the same intents every tick, once per region.
func emit(e *testEngine, intents ...Intent) {
	e.AddParallel(RandomTicks, parallelFunc{"emit", oneRegion, func(_ *Tick, _ int, _ RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
		if chunks[0] == (geom.ChunkPos{}) {
			dst = append(dst, intents...)
		}
		return dst
	}})
}

func TestBlockIntents(t *testing.T) {
	e := newEngine(t, 2)
	g := newGrid(8)
	e.AddLevel(&Level{Blocks: g})
	inside, outside, unloaded := geom.BlockPos{X: 1}, geom.BlockPos{X: 64}, geom.BlockPos{X: -1}
	emit(e,
		Intent{Kind: SetBlock, Local: true, Pos: inside, Expect: 0, State: 1},
		Intent{Kind: SetBlock, Local: true, Pos: inside, Expect: 0, State: 2},
		Intent{Kind: SetBlock, Local: true, Pos: outside, Expect: 0, State: 3},
		Intent{Kind: SetBlock, Local: true, Pos: unloaded, Expect: 0, State: 4},
	)
	e.AddParallel(RandomTicks, parallelFunc{"observer", oneRegion, func(tk *Tick, _ int, _ RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		if s, _ := g.Get(inside); tk.Number == 1 && s != 0 {
			t.Error("the world changed during the compute phase")
		}
		return dst
	}})
	e.step()
	if s, _ := g.Get(inside); s != 1 {
		t.Errorf("inside = %d, want 1: the second intent expected air", s)
	}
	if s, _ := g.Get(outside); s != 3 {
		t.Errorf("outside = %d, want 3", s)
	}
	if n := e.plan.jobs[0].local; n != 2 {
		t.Errorf("%d intents applied by workers, want 2: the others lie in other regions", n)
	}
}

type blockEvent struct{ event.Cancel }

func (*blockEvent) Kind() event.Kind { return 45 }

func TestListenedKindsAreCommitted(t *testing.T) {
	e := newEngine(t, 2)
	g := newGrid(4)
	e.AddLevel(&Level{Blocks: g})
	applied, committed := 0, 0
	e.SetRule(SetBlock, Rule{
		Events: []event.Kind{44, 45},
		Apply:  func(*Tick, *Level, *Intent) bool { applied++; return true },
		Commit: func(_ *Tick, l *Level, in *Intent) {
			committed++
			var ev blockEvent
			e.plugins.Fire(&ev)
			if !ev.Cancelled {
				l.Blocks.Set(in.Pos, in.State)
			}
		},
	})
	emit(e, Intent{Kind: SetBlock, Local: true, State: 1})
	subscribe := true
	e.AddParallel(RandomTicks, parallelFunc{"subscriber", oneRegion, func(_ *Tick, _ int, _ RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		if subscribe {
			subscribe = false
			e.testPlugins.On(45, func(ev event.Event) { ev.(*blockEvent).Cancelled = true })
		}
		return dst
	}})
	e.step()
	if applied != 1 || committed != 0 {
		t.Fatalf("a subscription during the compute phase counted in the same tick: applied %d, committed %d", applied, committed)
	}
	e.step()
	if applied != 1 || committed != 1 {
		t.Fatalf("applied %d, committed %d after the subscription", applied, committed)
	}
	if s, _ := g.Get(geom.BlockPos{}); s != 0 {
		t.Error("a cancelled event let the block change")
	}
}

func TestEntityIntents(t *testing.T) {
	at := func(x float64) entity.Body { return entity.Body{Pos: geom.Vec3{X: x}} }
	st := &store{list: map[entity.ID]*entity.Entity{
		1: {ID: 1, Body: at(1), Next: at(2)},
		2: {ID: 2, Body: at(1), Next: at(-1)},
		3: {ID: 3, Body: at(1), Next: at(2), Removed: entity.Killed},
		4: {ID: 4, Body: at(1), Next: at(17)},
	}}
	e := newEngine(t, 2)
	e.AddLevel(&Level{Blocks: newGrid(4), Ents: st})
	hits := 0
	e.SetRule(Damage, Rule{Commit: func(_ *Tick, _ *Level, in *Intent) { hits++ }})
	emit(e,
		Intent{Kind: MoveEntity, Local: true, Entity: 1},
		Intent{Kind: MoveEntity, Entity: 2},
		Intent{Kind: MoveEntity, Local: true, Entity: 3},
		Intent{Kind: MoveEntity, Local: true, Entity: 4},
		Intent{Kind: MoveEntity, Local: true, Entity: 5},
		Intent{Kind: Damage, Entity: 1, Amount: 1},
		Intent{Kind: Damage, Entity: 3, Amount: 1},
		Intent{Kind: SpawnEntity},
		Intent{Kind: 200},
	)
	e.step()
	for id, want := range map[entity.ID]float64{1: 2, 2: -1, 3: 1, 4: 17} {
		if x := st.list[id].Body.Pos.X; x != want {
			t.Errorf("entity %d at %v, want %v", id, x, want)
		}
	}
	if !slices.Equal(st.moved, []entity.ID{2, 4}) {
		t.Errorf("store told about %v, want 2 and 4, which changed their chunk", st.moved)
	}
	if hits != 1 {
		t.Errorf("%d hits, want 1: entity 3 is dead", hits)
	}
}

func TestLostIntentsAreNoticed(t *testing.T) {
	e := newEngine(t, 1)
	e.AddLevel(&Level{Blocks: newGrid(8)})
	e.AddParallel(Entities, parallelFunc{"careless", newGrid(8).regions, func(_ *Tick, _ int, r RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		if r != (RegionKey{}) {
			return nil
		}
		return append(dst, Intent{Kind: SetBlock, Local: true, State: 1})
	}})
	defer func() {
		if v := recover(); v == nil || !strings.Contains(fmt.Sprint(v), "careless") {
			t.Errorf("recovered %v, want the name of the system", v)
		}
	}()
	e.step()
}

func TestExpensiveRegionIsSplit(t *testing.T) {
	e := newEngine(t, 4)
	var now atomic.Int64
	e.clock.Now = func() time.Duration { return time.Duration(now.Load()) }
	e.AddLevel(&Level{Blocks: newGrid(16)})
	calls := make(chan RegionKey, 1000)
	e.AddParallel(Entities, parallelFunc{"crowd", newGrid(16).regions, func(_ *Tick, _ int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
		calls <- r
		return dst
	}})
	count := func() (crowded, all int) {
		for len(calls) > 0 {
			if all++; <-calls == (RegionKey{X: 1, Z: 1}) {
				crowded++
			}
		}
		return
	}
	e.step()
	if crowded, all := count(); crowded != 1 || all != 16 {
		t.Fatalf("first tick: %d calls for the region, %d in all", crowded, all)
	}
	for _, r := range e.plan.regions {
		r.loads[0].cost = 100 * time.Microsecond
	}
	e.plan.regions[RegionKey{X: 1, Z: 1}].loads[0].cost = 10 * time.Millisecond
	e.step()
	if crowded, all := count(); crowded != regionChunks || all != 15+crowded {
		t.Fatalf("a region with 87%% of the cost was computed in %d parts, %d calls in all", crowded, all)
	}
	e.step()
	if crowded, _ := count(); crowded != 1 {
		t.Errorf("a cheap region was split into %d parts", crowded)
	}
}

// inlinePool claims to have several workers but does everything in order on the calling goroutine.
type inlinePool struct{ workers int }

func (p inlinePool) Workers() int             { return p.workers }
func (p inlinePool) Need(d time.Duration) int { return min(1+int(d/(10*time.Microsecond)), p.workers) }
func (p inlinePool) Wake(int)                 {}
func (p inlinePool) Rest()                    {}
func (p inlinePool) Do(items, _ int, f func(worker, item int)) time.Duration {
	for i := range items {
		f(i%p.workers, i)
	}
	return 0
}

func TestCrowdStaysSplit(t *testing.T) {
	e := newEngine(t, 4)
	e.pool = inlinePool{4}
	var now time.Duration
	e.clock.Now = func() time.Duration { return now }
	e.AddLevel(&Level{Blocks: newGrid(16)})
	slowest := time.Duration(0)
	e.AddParallel(Entities, parallelFunc{"crowd", newGrid(16).regions, func(_ *Tick, _ int, _ RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
		start := now
		for _, c := range chunks {
			if c.Z == 0 && c.X < 4 {
				now += 200 * time.Microsecond
			} else {
				now += 6 * time.Microsecond
			}
		}
		slowest = max(slowest, now-start)
		return dst
	}})
	e.step()
	for n := range 10 {
		slowest = 0
		e.step()
		if slowest > 200*time.Microsecond {
			t.Errorf("tick %d: one task took %v, although the crowd stands in four chunks of 200µs", n+2, slowest)
		}
	}
}

func TestOldRegionsAndBuffersAreDropped(t *testing.T) {
	e := newEngine(t, 1)
	e.AddLevel(&Level{Blocks: newGrid(4)})
	busy := true
	e.AddParallel(Entities, parallelFunc{"burst", func(_ *Tick, dst []RegionKey) []RegionKey {
		if busy {
			dst = newGrid(64).regions(nil, dst)
		}
		return dst
	}, func(_ *Tick, _ int, _ RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		for range 100 {
			dst = append(dst, Intent{Kind: SetBlock})
		}
		return dst
	}})
	e.step()
	busy = false
	if len(e.plan.regions) != 256 || cap(e.plan.workers[0].intents) < 25600 {
		t.Fatalf("%d regions, %d intents", len(e.plan.regions), cap(e.plan.workers[0].intents))
	}
	for range 3 * forgetEvery {
		e.step()
	}
	if len(e.plan.regions) != 0 || cap(e.plan.workers[0].intents) > keepIntents {
		t.Errorf("kept %d regions and room for %d intents", len(e.plan.regions), cap(e.plan.workers[0].intents))
	}
}

func TestOrderByCost(t *testing.T) {
	costs := make([]time.Duration, 500)
	for i := range costs {
		costs[i] = time.Duration(rand.Int64N(1 << rand.IntN(62)))
	}
	costs[0], costs[1] = 0, 1<<62
	var p plan
	p.orderByCost(len(costs), func(i int) time.Duration { return costs[i] })
	seen := map[int32]bool{}
	for n, i := range p.order {
		seen[i] = true
		if n > 0 && float64(costs[i]) > 1.26*float64(costs[p.order[n-1]])+4 {
			t.Fatalf("%v after %v", costs[i], costs[p.order[n-1]])
		}
	}
	if len(seen) != len(costs) {
		t.Fatalf("%d items listed, want %d", len(seen), len(costs))
	}
}

// crowdFunc is a system that shares the chunks of expensive regions. Each chunk has as many parts as parts says.
type crowdFunc struct {
	parallelFunc
	parts func(RegionKey, geom.ChunkPos) int
	part  func(t *Tick, w int, r RegionKey, c geom.ChunkPos, part int, dst []Intent) []Intent
	asked *atomic.Int64 // calls of ComputePart
}

func (c crowdFunc) Parts(_ *Tick, r RegionKey, chunk geom.ChunkPos) int { return c.parts(r, chunk) }

func (c crowdFunc) ComputePart(t *Tick, w int, r RegionKey, chunk geom.ChunkPos, part int, dst []Intent) []Intent {
	c.asked.Add(1)
	return c.part(t, w, r, chunk, part, dst)
}

// newCrowd makes a system whose chunks have 0 to 5 parts. Compute does the parts of a chunk one after the other.
func newCrowd(regions func(*Tick, []RegionKey) []RegionKey, part func(t *Tick, w int, r RegionKey, c geom.ChunkPos, part int, dst []Intent) []Intent) crowdFunc {
	parts := func(r RegionKey, c geom.ChunkPos) int { return int(uint32(c.X*7+c.Z*13+int32(r.Dim)) % 6) }
	return crowdFunc{
		parallelFunc: parallelFunc{"crowd", regions, func(t *Tick, w int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
			for _, c := range chunks {
				for n := range parts(r, c) {
					dst = part(t, w, r, c, n, dst)
				}
			}
			return dst
		}},
		parts: parts, part: part, asked: new(atomic.Int64),
	}
}

func TestPartsOfChunksCommitInOrder(t *testing.T) {
	for _, workers := range []int{1, 8} {
		e := newEngine(t, workers)
		randomCosts(e)
		e.AddLevel(&Level{Blocks: newGrid(4)})
		e.AddLevel(&Level{Blocks: newGrid(4)})
		var got []orderEntry
		var done [2][40][regionChunks][6]atomic.Int32 // by level, region, chunk and part
		regions := func(_ *Tick, dst []RegionKey) []RegionKey {
			for _, k := range rand.Perm(50) {
				dst = append(dst, RegionKey{Dim: int16(k % 2), X: int32(k/2%5 - 2), Z: int32(k/10 - 2)})
			}
			return dst
		}
		crowd := newCrowd(regions, func(_ *Tick, _ int, r RegionKey, c geom.ChunkPos, part int, dst []Intent) []Intent {
			if c.X>>RegionShift != r.X || c.Z>>RegionShift != r.Z {
				t.Errorf("chunk %v given for region %v", c, r)
			}
			n := (c.Z&3)<<2 | c.X&3
			done[r.Dim][(r.Z+2)*5+r.X+2][n][part].Add(1)
			for seq := range 2 {
				entry := orderEntry{Entities, r.Dim, r.Z, r.X, int(n), int32(part), seq}
				dst = append(dst, Intent{Kind: Custom, Do: func(*Tick) { got = append(got, entry) }})
			}
			return dst
		})
		e.AddParallel(Entities, RestingWorkers(crowd))
		// The costs are random, so it takes some ticks until a chunk is expensive enough by itself.
		for tick := 0; tick < 10 || tick < 500 && workers > 1 && crowd.asked.Load() == 0; tick++ {
			got = got[:0]
			e.step()
			want := 0
			for dim := range done {
				for region := range 25 {
					for n := range regionChunks {
						r := RegionKey{Dim: int16(dim), X: int32(region%5 - 2), Z: int32(region/5 - 2)}
						parts := crowd.parts(r, chunkIn(r, int32(n)))
						want += 2 * parts
						for part := range done[dim][region][n] {
							if ran := done[dim][region][n][part].Swap(0); (ran == 1) != (part < parts) || ran > 1 {
								t.Fatalf("%d workers, tick %d: part %d of %d of chunk %d in region %v ran %d times", workers, tick, part, parts, n, r, ran)
							}
						}
					}
				}
			}
			if len(got) != want {
				t.Fatalf("%d workers: %d intents committed, want %d", workers, len(got), want)
			}
			if !slices.IsSortedFunc(got, orderEntry.compare) {
				t.Fatalf("%d workers: intents committed out of order", workers)
			}
		}
		if shared := crowd.asked.Load(); (shared > 0) != (workers > 1) {
			t.Errorf("%d workers: %d parts of chunks were given out by themselves", workers, shared)
		}
	}
}

// One chunk in which nearly everything happens is shared, and the chunks around it are not.
func TestCrowdedChunkIsShared(t *testing.T) {
	e := newEngine(t, 4)
	e.pool = inlinePool{4}
	var now time.Duration
	e.clock.Now = func() time.Duration { return now }
	e.AddLevel(&Level{Blocks: newGrid(16)})
	slowest, whole := time.Duration(0), 0
	farm := geom.ChunkPos{X: 5, Z: 6}
	crowd := newCrowd(newGrid(16).regions, func(_ *Tick, _ int, _ RegionKey, c geom.ChunkPos, _ int, dst []Intent) []Intent {
		start := now
		if now += 2 * time.Microsecond; c == farm {
			now += 98 * time.Microsecond
		}
		slowest = max(slowest, now-start)
		return dst
	})
	crowd.parts = func(_ RegionKey, c geom.ChunkPos) int {
		if c == farm {
			return 40
		}
		return 1
	}
	compute := crowd.compute
	crowd.compute = func(t *Tick, w int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
		start := now
		dst = compute(t, w, r, chunks, dst)
		if slices.Contains(chunks, farm) {
			whole++
		}
		slowest = max(slowest, now-start)
		return dst
	}
	e.AddParallel(Entities, crowd)
	e.step()
	if whole != 1 || crowd.asked.Load() != 0 {
		t.Fatalf("first tick: the chunk was computed %d times as a whole and in %d parts", whole, crowd.asked.Load())
	}
	for n := range 10 {
		slowest, whole = 0, 0
		crowd.asked.Store(0)
		e.step()
		if slowest > 100*time.Microsecond || whole != 0 || crowd.asked.Load() != 40 {
			t.Errorf("tick %d: one task took %v, the chunk was computed %d times as a whole and in %d parts of 100µs", n+2, slowest, whole, crowd.asked.Load())
		}
	}
	// As soon as the crowd is gone, nothing is shared any more.
	farm = geom.ChunkPos{X: -1}
	e.step()
	crowd.asked.Store(0)
	e.step()
	if crowd.asked.Load() != 0 {
		t.Errorf("%d parts of a cheap chunk were given out by themselves", crowd.asked.Load())
	}
}
