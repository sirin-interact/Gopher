package chunks

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestAroundVisitsEachChunkOnceFromTheMiddle(t *testing.T) {
	for radius := int32(-1); radius < 6; radius++ {
		seen := map[geom.ChunkPos]int{}
		ring := int32(0)
		around(at(-2, 7), radius, func(p geom.ChunkPos, rank int) {
			seen[p]++
			d := max(p.X+2, -2-p.X, p.Z-7, 7-p.Z)
			if d < ring || rank != int((p.X+2)*(p.X+2)+(p.Z-7)*(p.Z-7)) {
				t.Fatalf("%v came after ring %d with rank %d", p, ring, rank)
			}
			ring = d
			if seen[p] > 1 || !within(p, at(-2, 7), radius) {
				t.Fatalf("%v is wrong for radius %d", p, radius)
			}
		})
		if side := int(2*radius + 1); len(seen) != max(side, 0)*max(side, 0) {
			t.Fatalf("radius %d has %d chunks", radius, len(seen))
		}
	}
}

func TestOutsideVisitsWhatOnlyTheFirstPlaceHas(t *testing.T) {
	r := seeded(5, 5)
	corners := []geom.ChunkPos{at(0, 0), at(-7, 3), at(math.MaxInt32, math.MinInt32), at(math.MinInt32+2, math.MaxInt32-1)}
	for range 20000 {
		from := corners[r.IntN(len(corners))]
		old := at(from.X+r.Int32N(17)-8, from.Z+r.Int32N(17)-8)
		if r.IntN(10) == 0 {
			old = corners[r.IntN(len(corners))]
		}
		radius, except := r.Int32N(6)-1, r.Int32N(6)-1
		want := map[geom.ChunkPos]bool{}
		around(from, radius, func(p geom.ChunkPos, _ int) {
			if !within(p, old, except) {
				want[p] = true
			}
		})
		outside(from, radius, old, except, func(p geom.ChunkPos) {
			if !want[p] {
				t.Fatalf("%v is visited twice or wrong: %v with %d, but not %v with %d", p, from, radius, old, except)
			}
			delete(want, p)
		})
		if len(want) > 0 {
			t.Fatalf("%v with %d, but not %v with %d: %d are missing", from, radius, old, except, len(want))
		}
	}
}

func TestOpenLoadsTheSpawnAndTellsPlugins(t *testing.T) {
	f := newFixture(t)
	f.info.GameTime = 77
	must(t, f.Open(t.Context(), &f.info))
	if want := (geom.BlockPos{Y: -60}); f.info.Spawn != want {
		t.Fatalf("a new world has its spawn at %v", f.info.Spawn)
	}
	if !f.allIn(at(0, 0), spawnRadius) {
		t.Fatal("the spawn is not loaded")
	}
	want := []string{"added minecraft:overworld", "added minecraft:the_nether", "load 0 0 true"}
	if !slices.Equal(f.heard.lines[:3], want) {
		t.Fatalf("heard %v", f.heard.lines[:3])
	}
	last := f.heard.lines[len(f.heard.lines)-2:]
	if !slices.Equal(last, []string{"loaded minecraft:overworld", "loaded minecraft:the_nether"}) {
		t.Fatalf("heard %v last", last)
	}
	f.tick()
	if f.info.GameTime != 78 || f.World(f.level(1)).Time != 78 {
		t.Fatalf("the time is %d", f.info.GameTime)
	}
	f.heard.lines = nil
	f.Announce()
	if len(f.heard.lines) != 4 || f.heard.lines[0] != want[0] {
		t.Fatalf("heard %v", f.heard.lines)
	}
}

func TestSpawnIsChosenOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		raw  *nbt.Compound
		y    int32
	}{
		{"new", nbt.NewCompound().PutBool("initialized", false), -60},
		{"known", nbt.NewCompound().PutBool("initialized", true), 64},
		{"old", nbt.NewCompound(), 64},
	} {
		f := newFixture(t, func(f *fixture) { f.info.Raw = c.raw })
		must(t, f.Open(t.Context(), &f.info))
		if f.info.Spawn.Y != c.y {
			t.Errorf("%s level: the spawn is at %v", c.name, f.info.Spawn)
		}
		if again, _ := f.info.Raw.Bool("initialized"); c.name == "new" && !again {
			t.Error("the spawn would be chosen again")
		}
	}
}

func TestTheSpawnCanLieInAnotherDimension(t *testing.T) {
	f := newFixture(t, func(f *fixture) {
		f.info.Raw = nbt.NewCompound().PutBool("initialized", true).Put("spawn", nbt.NewCompound().Put("dimension", "minecraft:the_nether"))
		f.info.Spawn = geom.BlockPos{X: 320, Y: 64}
	})
	must(t, f.Open(t.Context(), &f.info))
	if c := f.level(1).Blocks.Column(at(20, 0)); c == nil {
		t.Error("the spawn in the Nether is not loaded")
	}
	if c := f.level(0).Blocks.Column(at(20, 0)); c != nil {
		t.Error("land of the overworld is loaded instead")
	}
}

func TestOpenFailsWhenNobodyCanMakeTheSpawn(t *testing.T) {
	reason := errors.New("the terrain needs an accepted EULA")
	f := newFixture(t, func(f *fixture) { f.generator, f.refusal = nil, reason })
	if err := f.Open(t.Context(), &f.info); !errors.Is(err, reason) {
		t.Fatalf("got %v", err)
	}
	must(t, f.Close())
	if !f.disk.closed || f.log.count(reason.Error()) != 2 {
		t.Fatalf("closed %v, log %v", f.disk.closed, f.log.lines)
	}
}

func TestOpenStopsWhenTheServerStops(t *testing.T) {
	f := newFixture(t)
	f.disk.gate = make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := f.Open(ctx, &f.info); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	close(f.disk.gate)
	must(t, f.Close())
}

func TestForcedChunksOfVanilla(t *testing.T) {
	saved, err := nbt.Parse(`{tickets:[{type:"minecraft:forced",level:31,chunk_pos:[I;40,-9]},{type:"minecraft:portal",level:30,ticks_left:40L,chunk_pos:[I;80,80]},{type:"minecraft:odd",chunk_pos:[I;60,60]}]}`)
	must(t, err)
	f := open(t, func(f *fixture) {
		_, err := f.saved.Open(t.Context())
		must(t, err)
		must(t, f.saved.PutSaved(f.info.Dimensions[0], key.MC("chunk_tickets"), saved.(*nbt.Compound)))
		must(t, f.saved.Close())
	})
	f.until("the forced chunk runs", func() bool { return f.Active(f.level(0), at(40, -9)) })
	if f.in(at(60, 60)) || f.Active(f.level(0), at(41, -9)) {
		t.Fatal("too much is loaded")
	}
	f.until("the land behind the portal runs", func() bool { return f.Active(f.level(0), at(81, 79)) })
	if saved := nbt.Format(f.SaveForced(f.level(0))); !strings.Contains(saved, `"minecraft:portal"`) || !strings.Contains(saved, `"minecraft:odd"`) {
		t.Errorf("saved %s", saved)
	}
	f.ticks(40)
	if f.Active(f.level(0), at(80, 80)) || !f.Active(f.level(0), at(40, -9)) {
		t.Error("the land behind the portal still runs, or the forced chunk does not")
	}
	if saved := nbt.Format(f.SaveForced(f.level(0))); strings.Contains(saved, "portal") {
		t.Errorf("saved %s", saved)
	}
}

func TestLandBehindPortalsRunsForAWhile(t *testing.T) {
	f := open(t)
	l := f.level(1)
	f.Passed(l, at(9, 9))
	f.until("the land runs", func() bool { return f.Active(l, at(9, 9)) && f.Active(l, at(10, 8)) })
	if f.Active(l, at(11, 9)) {
		t.Error("too much of it runs")
	}
	f.ticks(200)
	f.Passed(l, at(9, 9))
	f.ticks(passedFor - 1)
	if !f.Active(l, at(9, 9)) {
		t.Error("the second one does not make it last longer")
	}
	f.ticks(1)
	if f.Active(l, at(9, 9)) {
		t.Error("it never ends")
	}
}

func TestTicketsLoadAndUnload(t *testing.T) {
	f := open(t)
	l := f.level(0)
	p := f.Ticket(l, at(0, 0), 3, 1)
	f.until("49 chunks", func() bool { return f.allIn(at(0, 0), 3) })
	f.tick()
	for x := int32(-4); x <= 4; x++ {
		if got, want := f.Active(l, at(x, 0)), max(x, -x) <= 1; got != want {
			t.Errorf("chunk %d active: %v", x, got)
		}
	}
	if got := f.Regions(l, nil); len(got) != 4 {
		t.Errorf("regions %v", got)
	}
	f.put(geom.BlockPos{X: -40, Y: 0, Z: -40}, stone)
	p.Move(at(2, 0))
	f.until("the new chunks", func() bool { return f.allIn(at(2, 0), 3) })
	if !f.in(at(-3, 0)) {
		t.Fatal("a chunk went at once")
	}
	f.ticks(unloadDelay + 1)
	if f.in(at(-3, 0)) || f.in(at(-2, 2)) || !f.allIn(at(2, 0), 3) {
		t.Fatal("the wrong chunks are left")
	}
	if n := f.heard.count("unload"); n < 14 {
		t.Errorf("%d chunks were unloaded", n)
	}
	f.until("the chunk is written", func() bool { return f.disk.image(l.Dim.Key, at(-3, -3)) != nil })
	if s := stateIn(f.disk.image(l.Dim.Key, at(-3, -3)), -40, 0, -40); s != stone {
		t.Fatalf("saved block %d", s)
	}
	p.Move(at(0, 0))
	f.until("the chunks come back", func() bool { return f.allIn(at(0, 0), 3) })
	if s, _ := l.Blocks.Get(geom.BlockPos{X: -40, Y: 0, Z: -40}); s != stone {
		t.Fatalf("loaded block %d", s)
	}
	if f.heard.count("load -3 -3 false") != 1 {
		t.Errorf("heard %v", f.heard.lines)
	}
	p.Release()
	f.until("everything goes", func() bool { return len(f.levels[0].chunks) == 0 })
	if got := f.Regions(l, nil); len(got) != 0 || len(f.levels[0].loaded) != 0 || f.levels[0].world.Len() != 0 {
		t.Errorf("left: regions %v, %d loaded", got, f.levels[0].world.Len())
	}
	f.until("all is written", func() bool { return f.writes.bytes.Load() == 0 })
	f.arena.Reclaim()
	if s := f.arena.Stats(); s.Used != 0 {
		t.Errorf("%d bytes leaked", s.Used)
	}
}

func TestReturningInTimeKeepsTheChunk(t *testing.T) {
	f := open(t)
	p := f.Ticket(f.level(0), at(0, 0), 0, -1)
	f.until("loaded", func() bool { return f.in(at(0, 0)) })
	for range 4 {
		p.Release()
		f.ticks(unloadDelay - 5)
		p.Resize(0, -1)
		f.ticks(3)
	}
	p.Release()
	f.ticks(unloadDelay - 1)
	if !f.in(at(0, 0)) || len(f.disk.order()) != 1 {
		t.Fatalf("read %v", f.disk.order())
	}
	f.ticks(2)
	if f.in(at(0, 0)) {
		t.Fatal("still loaded")
	}
}

func TestViewers(t *testing.T) {
	f := open(t)
	over, nether := f.level(0), f.level(1)
	v := f.Viewers(func(l *tick.Level) int { return 1 + int(l.Index) })
	v.View(7, over, at(0, 0), 3, 0, true)
	v.View(8, over, at(1, 0), 3, 0, true)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) && f.allIn(at(1, 0), 3) })
	if f.Active(over, at(-2, 0)) || !f.Active(over, at(-1, 0)) || !f.Active(over, at(2, 0)) {
		t.Fatal("wrong chunks run")
	}
	v.View(7, over, at(2, 0), 3, 0, true)
	v.View(8, nether, at(0, 0), 2, 0, true)
	v.View(9, over, at(50, 50), 1, 0, true)
	v.Forget(9)
	v.Forget(10)
	f.until("the nether", func() bool { return f.Active(nether, at(2, 2)) && f.loading == 0 })
	f.ticks(unloadDelay + 2)
	if !f.allIn(at(2, 0), 3) || f.in(at(-2, 0)) || f.in(at(50, 50)) || !f.Active(nether, at(2, 2)) || f.Active(nether, at(3, 0)) {
		t.Fatal("wrong chunks are left")
	}
	v.View(7, over, at(2, 0), 1, 0, true)
	f.ticks(unloadDelay + 2)
	if !f.allIn(at(2, 0), 3) || f.in(at(6, 0)) || !f.Active(over, at(2, 0)) {
		t.Fatal("wrong chunks after a smaller view")
	}
	v.View(7, over, at(2, 0), 4, 3, true)
	f.until("more chunks", func() bool { return f.allIn(at(2, 0), 4) && f.Active(over, at(5, 0)) })
	if f.Active(over, at(6, 0)) {
		t.Fatal("too many chunks run")
	}
}

// TestBlocksRunOneChunkFarther: around what runs there is a ring in which only blocks do, and one more that is only loaded.
func TestBlocksRunOneChunkFarther(t *testing.T) {
	f := open(t)
	l := f.level(0)
	rings := func(what string, c geom.ChunkPos, runs int32) {
		t.Helper()
		f.until(what, func() bool { return f.allIn(c, runs+2) && f.loading == 0 })
		for d := range runs + 4 {
			for _, p := range []geom.ChunkPos{{X: c.X + d, Z: c.Z}, {X: c.X - d, Z: c.Z - d}, {X: c.X, Z: c.Z + d}} {
				if active, works, in := f.Active(l, p), f.Works(l, p), f.in(p); active != (d <= runs) || works != (d <= runs+1) || in != (d <= runs+2) {
					t.Errorf("%s, %d chunks away: everything runs %v, blocks run %v, loaded %v", what, d, active, works, in)
				}
				if c := l.Blocks.Column(p); c != nil && c.Awake != (d <= runs) {
					t.Errorf("%s, %d chunks away: awake %v", what, d, c.Awake)
				}
			}
		}
	}
	f.Force(l, at(40, 0), true)
	rings("forced chunk", at(40, 0), 0)
	v := f.Viewers(func(*tick.Level) int { return 3 })
	v.View(1, l, at(100, 0), 3, 0, true)
	rings("equal distances", at(100, 0), 3)
	v.View(1, l, at(101, 0), 2, 0, true)
	f.ticks(unloadDelay + 2)
	rings("player who sees less", at(101, 0), 3)
	v.View(1, l, at(101, 0), 3, 1, true)
	f.ticks(unloadDelay + 2)
	if !f.Works(l, at(103, 0)) || f.Active(l, at(103, 0)) || f.Works(l, at(104, 0)) || !f.in(at(104, 0)) {
		t.Error("a player with a simulation distance of its own")
	}
	v.View(1, l, at(101, 0), 2, 4, true)
	rings("player with one of its own who sees less", at(101, 0), 4)
	f.Rest(l, true)
	if f.Works(l, at(101, 0)) {
		t.Error("blocks run while the level rests")
	}
}

func TestTwoTicketsShareChunks(t *testing.T) {
	f := open(t)
	l := f.level(0)
	a, b := f.Ticket(l, at(0, 0), 3, 1), f.Ticket(l, at(1, 0), 3, 1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) && f.allIn(at(1, 0), 3) })
	a.Release()
	f.ticks(unloadDelay + 2)
	if !f.allIn(at(1, 0), 3) || f.in(at(-3, 0)) || !f.Active(l, at(0, 0)) || f.Active(l, at(-1, 0)) {
		t.Fatal("the second ticket lost chunks or the first kept some")
	}
	b.Resize(4, 0)
	f.until("grown", func() bool { return f.allIn(at(1, 0), 4) })
	if f.Active(l, at(0, 0)) || !f.Active(l, at(1, 0)) {
		t.Fatal("the active chunks did not follow")
	}
	if n := len(f.disk.order()); n != 81+7 {
		t.Fatalf("%d reads", n)
	}
}

func TestClosestChunksComeFirst(t *testing.T) {
	f := open(t)
	f.oneByOne()
	f.disk.set(func() { f.disk.gate = make(chan struct{}) })
	p := f.Ticket(f.level(0), at(0, 0), 4, -1)
	f.until("the first read", func() bool { return len(f.disk.order()) == 1 })
	p.Move(at(30, 0))
	p.Resize(5, -1)
	f.ticks(2)
	gate := f.disk.gate
	f.disk.set(func() { f.disk.gate = nil })
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(30, 0), 5) })
	order := f.disk.order()
	if len(order) != 122 || order[0] != at(0, 0) {
		t.Fatalf("%d reads, first %v", len(order), order[0])
	}
	rank := 0
	for _, p := range order[1:] {
		d := int((p.X-30)*(p.X-30) + p.Z*p.Z)
		if d < rank {
			t.Fatalf("%v came late", p)
		}
		rank = d
	}
}

func TestMovingReranksWhatIsWaiting(t *testing.T) {
	f := open(t)
	f.oneByOne()
	gate := make(chan struct{})
	f.disk.set(func() { f.disk.gate = gate })
	p := f.Ticket(f.level(0), at(0, 0), 4, -1)
	f.until("the first read", func() bool { return len(f.disk.order()) == 1 })
	p.Move(at(3, 0))
	f.disk.set(func() { f.disk.gate = nil })
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(3, 0), 4) })
	if order := f.disk.order(); order[1] != at(3, 0) {
		t.Fatalf("the chunk with the player came after %v", order[1])
	}
}

func TestSyncLoad(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.oneByOne()
	hurried := func() bool {
		f.loads.mu.Lock()
		defer f.loads.mu.Unlock()
		return slices.ContainsFunc(f.loads.queue, func(r *request) bool { return r.rank == now }) || slices.Contains(f.disk.order(), at(0, 0))
	}
	var reads atomic.Int32
	f.disk.pace(func() time.Duration {
		for first := reads.Add(1) == 1; first && !hurried(); { // however late this test gets its turn
			time.Sleep(time.Millisecond)
		}
		return time.Millisecond
	})
	f.Ticket(l, at(100, 100), 8, -1)
	nested := false
	f.heard.onLoad = func(l *tick.Level, p geom.ChunkPos) {
		if p == at(0, 0) {
			c, err := f.Load(t.Context(), l, at(5, 5), true)
			nested = err == nil && c.Pos == at(5, 5)
		}
	}
	c, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	if i := slices.Index(f.disk.order(), at(0, 0)); i > 2 {
		t.Errorf("waited behind %d other chunks", i)
	}
	if c.Pos != at(0, 0) || l.Blocks.Column(at(0, 0)) != c || !nested {
		t.Fatalf("got chunk %v, nested %v", c.Pos, nested)
	}
	if again, err := f.Load(t.Context(), l, at(0, 0), true); err != nil || again != c {
		t.Fatalf("second call: %v", err)
	}
	if f.heard.count("load 0 0") != 1 || f.heard.count("load 5 5") != 1 {
		t.Fatalf("heard %v", f.heard.lines)
	}
	if _, err := f.Load(t.Context(), l, at(1, 0), false); !errors.Is(err, ErrAbsent) {
		t.Fatalf("got %v for a chunk that does not exist", err)
	}
	if _, ok := f.levels[0].chunks[at(1, 0)]; ok {
		t.Fatal("the failed call left something behind")
	}
	f.ticks(unloadDelay + 1)
	if f.in(at(0, 0)) {
		t.Fatal("nobody holds the chunk any more")
	}
	f.until("written", func() bool { return f.disk.image(l.Dim.Key, at(0, 0)) != nil })
	if _, err := f.Load(t.Context(), l, at(0, 0), false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
	defer cancel()
	f.disk.pace(func() time.Duration { return 50 * time.Millisecond })
	if _, err := f.Load(ctx, l, at(-50, 0), true); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	f.until("the late chunk is dealt with", func() bool { return f.levels[0].chunks[at(-50, 0)] == nil })
}

func TestRequest(t *testing.T) {
	f := open(t)
	l := f.level(0)
	answers := map[string]error{}
	ask := func(name string, p geom.ChunkPos, create bool) {
		f.Request(l, p, create, func(err error) {
			if _, twice := answers[name]; twice {
				t.Errorf("%s was answered twice", name)
			}
			if err == nil && !f.in(p) {
				t.Errorf("%s was answered before the chunk was there", name)
			}
			answers[name] = err
		})
	}
	ask("absent", at(0, 0), false)
	ask("alone", at(9, 9), false)
	ask("made", at(0, 0), true)
	f.until("answers", func() bool { return len(answers) == 3 })
	if err := answers["made"]; err != nil {
		t.Errorf("made: %v", err)
	}
	if err := answers["alone"]; !errors.Is(err, ErrAbsent) {
		t.Errorf("alone: %v", err)
	}
	ask("there", at(0, 0), false)
	if err, ok := answers["there"]; !ok || err != nil {
		t.Errorf("there: %v", err)
	}
	f.ticks(unloadDelay + 1)
	if len(f.levels[0].chunks) != 0 && f.in(at(0, 0)) {
		t.Error("the chunk stays without a holder")
	}
}

// TestAskingForMoreWhileAbsent covers a ticket that comes after the job has seen that nobody wants the chunk made.
func TestAskingForMoreWhileAbsent(t *testing.T) {
	f := open(t)
	l := f.level(0)
	var absent error
	f.Request(l, at(0, 0), false, func(err error) { absent = err })
	r := f.levels[0].chunks[at(0, 0)].request
	<-f.loads.hurry(r)
	f.Ticket(l, at(0, 0), 0, -1)
	f.until("generated", func() bool { return f.in(at(0, 0)) })
	if !errors.Is(absent, ErrAbsent) {
		t.Fatalf("got %v", absent)
	}
}

func TestUnloadHandlers(t *testing.T) {
	f := open(t)
	l := f.level(0)
	load := func(p geom.ChunkPos) {
		_, err := f.Load(t.Context(), l, p, true)
		must(t, err)
	}
	unload := func(p geom.ChunkPos) {
		if !f.Unload(l, p) {
			t.Fatalf("%v is held", p)
		}
		if !f.in(p) {
			t.Fatal("a chunk went in the middle of the tick")
		}
		f.tick()
	}
	block := geom.BlockPos{X: 3, Y: 3, Z: 3}

	load(at(0, 0))
	f.heard.onUnload = func(_ *tick.Level, _ geom.ChunkPos, save bool) bool {
		f.put(block, dirt)
		return true
	}
	unload(at(0, 0))
	if f.in(at(0, 0)) {
		t.Fatal("still loaded")
	}
	f.heard.onUnload = nil
	load(at(0, 0))
	if s, _ := l.Blocks.Get(block); s != dirt {
		t.Fatalf("the last change of a handler is lost, block %d", s)
	}

	f.put(block, stone)
	f.heard.onUnload = func(*tick.Level, geom.ChunkPos, bool) bool { return false }
	unload(at(0, 0))
	f.heard.onUnload = nil
	load(at(0, 0))
	if s, _ := l.Blocks.Get(block); s != dirt {
		t.Fatalf("a chunk was saved against the will of a plugin, block %d", s)
	}

	var keep *Ticket
	f.heard.onUnload = func(l *tick.Level, p geom.ChunkPos, save bool) bool {
		keep = f.Ticket(l, p, 0, -1)
		return save
	}
	unload(at(0, 0))
	if !f.in(at(0, 0)) || f.Unload(l, at(0, 0)) {
		t.Fatal("a held chunk went")
	}
	if !f.Unload(l, at(77, 77)) {
		t.Fatal("a chunk that is not there is unloaded already")
	}
	f.heard.onUnload = nil
	keep.Release()
	unload(at(0, 0))
	if f.in(at(0, 0)) {
		t.Fatal("still loaded")
	}
}

func TestReturnWhileTheLastImageIsWritten(t *testing.T) {
	f := open(t)
	l := f.level(0)
	block := geom.BlockPos{X: 1, Y: 1, Z: 1}
	for round := range 5 {
		_, err := f.Load(t.Context(), l, at(0, 0), true)
		must(t, err)
		f.put(block, []registry.State{stone, dirt}[round%2])
		f.disk.pace(func() time.Duration { return 20 * time.Millisecond })
		f.Unload(l, at(0, 0))
		f.tick()
		if f.in(at(0, 0)) {
			t.Fatal("still loaded")
		}
		if round < 3 {
			_, err = f.Load(t.Context(), l, at(0, 0), false)
			must(t, err)
		} else {
			hold := f.Ticket(l, at(0, 0), 0, -1)
			f.until("back", func() bool { return f.in(at(0, 0)) })
			hold.Release()
		}
		if s, _ := l.Blocks.Get(block); s != []registry.State{stone, dirt}[round%2] {
			t.Fatalf("round %d: block %d", round, s)
		}
		f.disk.pace(nil)
	}
}

// TestReturnBehindALongQueue asks for a chunk whose last image is behind those of many others.
func TestReturnBehindALongQueue(t *testing.T) {
	const files, perFile, most = 12, 10, 80
	f := open(t)
	l := f.level(0)
	places := []geom.ChunkPos{}
	for i := range int32(files * perFile) {
		places = append(places, at(i%files*32, i/files))
	}
	leave := func(y int32) {
		f.until("room", func() bool { return f.writes.bytes.Load() == 0 })
		for _, p := range places {
			_, err := f.Load(t.Context(), l, p, true)
			must(t, err)
			f.put(geom.BlockPos{X: p.X * 16, Y: y, Z: p.Z * 16}, stone)
			f.Unload(l, p)
		}
		f.disk.pace(func() time.Duration { return 5 * time.Millisecond })
		f.until("gone", func() bool { return !slices.ContainsFunc(places, f.in) })
	}
	last := places[len(places)-1]

	leave(0)
	before := f.disk.written()
	_, err := f.Load(t.Context(), l, last, false)
	must(t, err)
	if n := f.disk.rank(last) - before; n > most {
		t.Errorf("the server waited for %d images", n)
	}
	f.disk.pace(nil)

	leave(1)
	before = f.disk.written()
	f.Ticket(l, last, 0, -1)
	f.until("back", func() bool { return f.in(last) })
	if n := f.disk.rank(last) - before; n > most {
		t.Errorf("a player waited for %d images", n)
	}
}

func TestEntitiesTravelWithTheChunk(t *testing.T) {
	f := open(t)
	l := f.level(0)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	must(t, f.save())
	n := f.disk.written()
	herd := l.Ents.(*mobStore)
	cow := nbt.NewCompound().Put("id", "minecraft:cow")
	herd.chunks[at(0, 0)] = []*nbt.Compound{cow}
	f.Unload(l, at(0, 0))
	f.tick()
	if len(herd.chunks) != 0 {
		t.Fatal("entities stayed")
	}
	_, err = f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	if len(herd.chunks[at(0, 0)]) != 1 || f.disk.written() != n+1 {
		t.Fatalf("entities %v, %d writes", herd.chunks, f.disk.written()-n)
	}
	delete(herd.chunks, at(0, 0))
	f.Unload(l, at(0, 0))
	f.tick()
	_, err = f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	if len(herd.chunks[at(0, 0)]) != 0 {
		t.Fatal("an entity that had left came back")
	}
	f.until("written", func() bool { return f.writes.bytes.Load() == 0 })
	n = f.disk.written()
	f.Unload(l, at(0, 0))
	f.ticks(3)
	if f.disk.written() != n {
		t.Fatal("an unchanged chunk was written")
	}
}

func TestPartialChunksAreLeftAlone(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.disk.partial[at(1, 0)] = true
	f.Ticket(l, at(0, 0), 2, 1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 2) })
	f.ticks(2)
	if l.Blocks.Column(at(1, 0)).Status != world.Partial || f.heard.count("load 1 0") != 0 {
		t.Fatal("the chunk was replaced or announced")
	}
	if f.Active(l, at(1, 0)) || f.Active(l, at(0, 0)) || !f.Active(l, at(-1, 0)) {
		t.Fatal("chunks next to an unfinished one must not run")
	}
	f.put(geom.BlockPos{X: 20, Y: 0, Z: 0}, stone)
	must(t, f.save())
	if f.disk.image(l.Dim.Key, at(1, 0)) != nil {
		t.Fatal("an unfinished chunk was saved over")
	}
}

func TestAPanicInTheBackgroundDoesNotLeaveAnyoneWaiting(t *testing.T) {
	f := open(t)
	f.mayPanic.Store(2)
	f.levels[0].generator = nil
	if _, err := f.Load(t.Context(), f.level(0), at(0, 0), true); !errors.Is(err, errAborted) {
		t.Fatalf("got %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.Peek(t.Context(), f.level(0), at(0, 0), true)
		done <- err
	}()
	f.until("the reader", func() bool { f.engine.Serve(); return len(done) == 1 })
	if err := <-done; !errors.Is(err, errAborted) {
		t.Fatalf("got %v", err)
	}
	f.until("both reports", func() bool { return f.panics.Load() == 2 })
	must(t, f.Close())
}

func TestNoMemoryLeft(t *testing.T) {
	f := open(t)
	good := f.levels[0].generator
	f.levels[0].generator = &switchable{Generator: good, err: world.ErrFull}
	f.Ticket(f.level(0), at(0, 0), 1, -1)
	f.until("failures", func() bool { return f.failed.len() == 9 })
	if n := f.log.count("The memory for chunks is nearly full"); n != 1 || len(f.log.lines) != 1 {
		t.Fatalf("log %v", f.log.lines)
	}
	f.levels[0].generator = good
	f.until("the retry", func() bool { return f.allIn(at(0, 0), 1) })
}

func TestWithoutPlugins(t *testing.T) {
	f := newFixture(t)
	o := f.opt
	o.Listener, o.Memory = nil, nil
	s, err := New(o)
	must(t, err)
	f.Service = s
	f.live = true
	must(t, f.Open(t.Context(), &f.info))
	f.Announce()
	f.Unload(f.level(0), at(0, 0))
	f.tick()
	if f.in(at(0, 0)) || f.pressed {
		t.Fatalf("loaded %v, pressed %v", f.in(at(0, 0)), f.pressed)
	}
	must(t, f.save())
	must(t, f.Close())
}

func TestUnreadableChunksAreReportedOnceAndTriedAgain(t *testing.T) {
	f := open(t)
	f.disk.set(func() { f.disk.broken[at(0, 1)] = errors.New("bad sector") })
	f.Ticket(f.level(0), at(0, 0), 1, 0)
	f.until("the others", func() bool { return f.levels[0].world.Len() >= 8+49 })
	f.ticks(2*retryAfter + 10)
	if f.in(at(0, 1)) || f.Active(f.level(0), at(0, 0)) {
		t.Fatal("the broken chunk was replaced")
	}
	if n := f.log.count("Chunk 0 1 of minecraft:overworld is missing: read the chunk: bad sector"); n != 1 {
		t.Fatalf("log %v", f.log.lines)
	}
	if _, err := f.Load(t.Context(), f.level(0), at(0, 1), true); err == nil {
		t.Fatal("a broken chunk was loaded")
	}
	f.disk.set(func() { delete(f.disk.broken, at(0, 1)) })
	f.until("it is read again", func() bool { return f.Active(f.level(0), at(0, 0)) })
}

func TestGeneratorFailuresDoNotFloodTheLog(t *testing.T) {
	f := open(t)
	good := f.generator
	bad := &switchable{Generator: good, err: errors.New("no such preset")}
	f.levels[0].generator = bad
	f.Ticket(f.level(0), at(0, 0), 5, -1)
	f.until("failures", func() bool { return f.failed.len() == 121 })
	if n := f.log.count("no such preset"); n != 1 {
		t.Fatalf("log %v", f.log.lines)
	}
	f.levels[0].generator = good
	f.until("the retry", func() bool { return f.allIn(at(0, 0), 5) })
}

func TestMemoryLimitPausesLoading(t *testing.T) {
	f := open(t)
	l := f.level(0)
	p := f.Ticket(l, at(0, 0), 2, -1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 2) })
	p.Move(at(50, 0))
	f.until("the second place", func() bool { return f.allIn(at(50, 0), 2) })
	if !f.in(at(0, 0)) {
		t.Fatal("chunks went too early")
	}
	f.used.Store(95)
	f.until("chunks without a ticket go at once", func() bool { return !f.in(at(0, 0)) })
	p.Move(at(100, 0))
	f.ticks(20)
	if f.in(at(100, 0)) || f.log.count("95 of 100") != 0 {
		t.Fatal("loading went on")
	}
	if f.log.count("The memory for chunks is nearly full") != 1 {
		t.Fatalf("log %v", f.log.lines)
	}
	if _, err := f.Load(t.Context(), l, at(100, 0), true); err != nil {
		t.Fatalf("a chunk the server waits for: %v", err)
	}
	f.used.Store(10)
	f.until("loading goes on", func() bool { return f.allIn(at(100, 0), 2) })
}

func TestPeek(t *testing.T) {
	f := open(t)
	l := f.level(0)
	block := geom.BlockPos{X: 1, Y: 1, Z: 1}
	peek := func(p geom.ChunkPos, create bool) (c *world.Column, err error) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			c, err = f.Peek(t.Context(), l, p, create)
		}()
		must(t, f.engine.Wait(t.Context(), done))
		return c, err
	}
	if _, err := peek(at(0, 0), false); !errors.Is(err, ErrAbsent) {
		t.Fatalf("got %v", err)
	}
	c, err := peek(at(0, 0), true)
	must(t, err)
	if c.Get(0, -61, 0) != grass || !c.LightValid || f.in(at(0, 0)) {
		t.Fatal("wrong copy")
	}
	c.Release()
	_, err = f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	if _, err := peek(at(0, 0), true); !errors.Is(err, ErrLoaded) {
		t.Fatalf("got %v", err)
	}
	f.put(block, stone)
	f.disk.pace(func() time.Duration { return 10 * time.Millisecond })
	f.Unload(l, at(0, 0))
	f.tick()
	c, err = peek(at(0, 0), false)
	must(t, err)
	if c.Get(1, 1, 1) != stone {
		t.Fatal("the copy is older than the last image")
	}
	c.Release()

	ctx, cancel := context.WithCancel(t.Context())
	left := make(chan error)
	go func() {
		_, err := f.Peek(ctx, l, at(3, 3), true)
		left <- err
	}()
	time.Sleep(time.Millisecond)
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := <-left; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	}()
	must(t, f.engine.Wait(t.Context(), done))
}

func TestCloseSyncsAndEndsLoading(t *testing.T) {
	f := open(t)
	f.disk.pace(func() time.Duration { return time.Millisecond })
	f.Ticket(f.level(0), at(0, 0), 8, -1)
	must(t, f.save())
	must(t, f.Close())
	if !f.disk.closed || f.disk.syncs != 2 {
		t.Fatalf("closed %v, %d syncs", f.disk.closed, f.disk.syncs)
	}
	n := len(f.disk.order())
	time.Sleep(5 * time.Millisecond)
	if _, err := f.Load(t.Context(), f.level(0), at(90, 0), true); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v from a closed service", err)
	}
	if len(f.disk.order()) != n {
		t.Fatal("chunks are read after the store was closed")
	}
}

func TestQuietTicksDoNotAllocate(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 3, 2)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) })
	f.ticks(unloadDelay + 10)
	l := f.level(0)
	regions := make([]tick.RegionKey, 0, 64)
	if n := testing.AllocsPerRun(100, func() {
		f.tick()
		regions = f.Regions(l, regions[:0])
		if !f.Active(l, at(0, 0)) || f.Active(l, at(9, 9)) {
			t.Error("wrong chunks are active")
		}
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func TestTicketFromAFailedRequest(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.Request(l, at(0, 0), false, func(err error) {
		if errors.Is(err, ErrAbsent) {
			f.Ticket(l, at(0, 0), 0, -1)
		}
	})
	if _, err := f.Load(t.Context(), l, at(0, 0), false); !errors.Is(err, ErrAbsent) {
		t.Fatalf("got %v", err)
	}
	f.until("generated", func() bool { return f.in(at(0, 0)) })
}

func TestManyLoadsOfOneChunk(t *testing.T) {
	f := open(t)
	for range 1000 {
		_, err := f.Load(t.Context(), f.level(0), at(0, 0), true)
		must(t, err)
	}
	if n := f.main.leaving.len(); n > 60 {
		t.Fatalf("%d entries for one chunk", n)
	}
}

func TestSimulationDistanceChanges(t *testing.T) {
	f := open(t)
	l := f.level(0)
	distance := 1
	v := f.Viewers(func(*tick.Level) int { return distance })
	v.View(1, l, at(0, 0), 4, 0, true)
	f.until("loaded", func() bool { return f.Active(l, at(1, 0)) && f.allIn(at(0, 0), 4) })
	distance = 2
	v.View(1, l, at(0, 0), 4, 0, true)
	if !f.Active(l, at(2, 0)) {
		t.Fatal("the simulation distance did not change")
	}
}

func TestTeleportDoesNotWaitForTheOldPlace(t *testing.T) {
	f := open(t)
	l := f.level(0)
	p := f.Ticket(l, at(0, 0), 10, -1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 10) })
	p.Release()
	f.until("gone", func() bool { return len(f.levels[0].chunks) == 0 })
	p.Resize(10, -1)
	for f.delivered() < 441 {
		time.Sleep(time.Millisecond)
	}
	p.Move(at(1000, 0))
	f.heard.onLoad = func(_ *tick.Level, p geom.ChunkPos) {
		if p.X < 900 {
			t.Errorf("chunk %v came although nobody wants it", p)
		}
	}
	f.until("the new place", func() bool { return f.allIn(at(1000, 0), 10) })
	if n := len(f.levels[0].chunks); n != 441 {
		t.Errorf("%d chunks are known", n)
	}
}

func TestAPassingPlayerDoesNotDelayOthers(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.oneByOne()
	gate := make(chan struct{})
	f.disk.set(func() { f.disk.gate = gate })
	f.Ticket(l, at(50, 50), 0, -1)
	f.until("the first read", func() bool { return len(f.disk.order()) == 1 })
	f.Ticket(l, at(0, 0), 4, -1)
	other := f.Ticket(l, at(5, 0), 6, -1)
	other.Move(at(6, 0))
	f.disk.set(func() { f.disk.gate = nil })
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 4) })
	if i := slices.Index(f.disk.order(), at(0, 0)); i > 2 {
		t.Fatalf("the chunk with the player came after %d others", i)
	}
}

func TestRetriesComeLast(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.oneByOne()
	f.disk.set(func() {
		around(at(0, 0), 3, func(p geom.ChunkPos, _ int) { f.disk.broken[p] = errors.New("bad sector") })
	})
	f.Ticket(l, at(0, 0), 3, -1)
	f.until("failures", func() bool { return f.failed.len() == 49 })
	f.ticks(retryAfter - 1)
	gate := make(chan struct{})
	f.disk.set(func() { f.disk.gate, f.disk.reads = gate, nil })
	f.until("the retry", func() bool { return len(f.disk.order()) == 1 })
	f.Ticket(l, at(100, 0), 1, -1)
	f.disk.set(func() { f.disk.gate = nil })
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(100, 0), 1) })
	around(at(100, 0), 1, func(p geom.ChunkPos, _ int) {
		if i := slices.Index(f.disk.order(), p); i > 9 {
			t.Errorf("chunk %v was read after %d others", p, i)
		}
	})
}

// TestMemoryOfOneTickDoesNotPauseLoading frees slots, which count as used until the tick ends. Light does that all the time.
func TestMemoryOfOneTickDoesNotPauseLoading(t *testing.T) {
	f := open(t, func(f *fixture) { f.memory = 16 << 20 })
	f.opt.Memory = func() (int64, int64) { s := f.arena.Stats(); return s.Used, s.Limit / 2 }
	for range 3 {
		f.tick(func() {
			for used, limit := f.opt.Memory(); used < limit*95/100; used, limit = f.opt.Memory() {
				f.arena.Free(f.arena.Alloc(world.SlotLight))
			}
		})
		if f.pressed {
			t.Fatal("loading is paused")
		}
	}
}

// switchable is a generator that can fail.
type switchable struct {
	port.Generator
	mu  sync.Mutex
	err error
}

func (g *switchable) set(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.err = err
}

func (g *switchable) failure() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.err
}

func (g *switchable) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := g.failure(); err != nil {
		return nil, nil, err
	}
	return g.Generator.Generate(ctx, d, p)
}
