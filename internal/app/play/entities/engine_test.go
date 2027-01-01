package entities

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

type testLog struct{ t testing.TB }

func (l testLog) Infof(f string, a ...any)  { l.t.Logf(f, a...) }
func (l testLog) Warnf(f string, a ...any)  { l.t.Logf(f, a...) }
func (l testLog) Errorf(f string, a ...any) { l.t.Errorf(f, a...) }

// newRealLab is a lab whose blocks are in the world model, with loaded chunks up to radius around the middle.
func newRealLab(t testing.TB, radius int32) (*lab, world.Slots) {
	t.Helper()
	b := newLab(t, nil)
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := -radius; x < radius; x++ {
		for z := -radius; z < radius; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.landArrives()
	return b, arena
}

// landArrives finds the places in all chunks of the level.
func (b *lab) landArrives() {
	for c := range b.level.Blocks.(*world.World).All() {
		b.LandArrives(b.level, c)
	}
}

func (b *lab) place(x0, y0, z0, x1, y1, z1 int32, name string) {
	b.t.Helper()
	s, err := b.data.ParseState(name)
	if err != nil {
		b.t.Fatal(err)
	}
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				if _, ok := b.level.Blocks.Set(geom.BlockPos{X: x, Y: y, Z: z}, s); !ok {
					b.t.Fatalf("no block at %d %d %d", x, y, z)
				}
			}
		}
	}
}

// landscape has a bit of everything that moves things in a special way.
func (b *lab) landscape(radius int32) {
	side := radius*16 - 1
	b.place(-side-1, 60, -side-1, side, 62, side, "stone")
	r := rand.New(rand.NewPCG(7, 7))
	names := []string{"ice", "slime_block", "oak_slab", "oak_fence", "soul_sand", "oak_stairs[facing=west]", "chest", "cobweb"}
	for range 40 * radius * radius {
		x, z := r.Int32N(2*side)-side, r.Int32N(2*side)-side
		b.place(x, 63, z, x, 63, z, names[r.IntN(len(names))])
	}
	for range 3 * radius {
		x, z := r.Int32N(2*side-8)-side, r.Int32N(2*side-8)-side
		b.place(x, 62, z, x+6, 62, z+6, "water")
	}
}

func (b *lab) scatterThings(items, orbs int, side float64) {
	r := rand.New(rand.NewPCG(9, 9))
	at := func() geom.Vec3 {
		return geom.Vec3{X: (r.Float64()*2 - 1) * side, Y: 64 + r.Float64()*6, Z: (r.Float64()*2 - 1) * side}
	}
	speed := func() geom.Vec3 {
		return geom.Vec3{X: r.Float64()*0.6 - 0.3, Y: r.Float64() * 0.4, Z: r.Float64()*0.6 - 0.3}
	}
	for i := range items {
		name := []string{"stone", "egg", "netherite_ingot"}[i%3]
		b.DropItem(b.level, at(), speed(), b.stack(name, 1+r.Int32N(9)), 0)
	}
	for range orbs {
		b.enter(b.newOrb(at(), orbSizes[6+r.IntN(5)]), b.level)
	}
}

// scatterBeings adds some of everything that behaves, flies or rolls, and lets monsters appear by themselves.
func (b *lab) scatterBeings(n int) {
	r := rand.New(rand.NewPCG(5, 5))
	at := func() geom.Vec3 { return geom.Vec3{X: r.Float64()*100 - 50, Y: 64, Z: r.Float64()*100 - 50} }
	b.place(-60, 63, 40, 60, 63, 40, "rail[shape=east_west]")
	for i := range n {
		name := []string{"cow", "pig", "sheep", "chicken", "villager", "zombie", "skeleton", "creeper", "spider", "slime", "enderman"}[i%11]
		e := b.Spawn(b.level, b.Types.ID(key.MC(name)), at(), Summoned)
		if m := e.Logic.(*Mob); m.kind.breeds && i%3 == 0 {
			b.Breed(e)
		}
		if i%10 == 0 {
			b.Shoot(b.level, Shot{Kind: b.known.arrow, At: plus(at(), geom.Vec3{Y: 3}), Way: geom.Vec3{X: r.Float64() - 0.5, Y: 0.3, Z: r.Float64() - 0.5}, Force: 2})
			b.Launch(b.level, b.Types.ID("minecraft:minecart"), geom.Vec3{X: r.Float64()*100 - 50, Y: 63.0625, Z: 40.5}, 0)
			b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), at(), 0)
		}
	}
	h, err := b.readHabitat([]byte(newBiome))
	if err != nil {
		b.t.Fatal(err)
	}
	b.habitats = []habitat{h, h}
	b.env.Sky = &testSky{darkness: night}
	b.light(64)
}

// horde surrounds a place with zombies.
func (b *lab) horde(n int, at geom.Vec3) {
	r := rand.New(rand.NewPCG(8, 8))
	for range n {
		b.Spawn(b.level, b.Types.ID("minecraft:zombie"), plus(at, geom.Vec3{X: r.Float64()*16 - 8, Z: r.Float64()*16 - 8}), Summoned).Logic.(*Mob).Stays = true
	}
}

func (b *lab) hash() string {
	var list []*entity.Entity
	for e := range b.level.Ents.(*entity.Index).All() {
		list = append(list, e)
	}
	slices.SortFunc(list, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
	h := fnv.New64a()
	for _, e := range list {
		body := e.Body
		body.Hold = nil // an address
		fmt.Fprint(h, e.ID, e.Type, e.Age, body, e.Body.Hold, e.Meta[0])
		switch l := e.Logic.(type) {
		case *Item:
			fmt.Fprint(h, l.Stack, l.age, l.fire, l.Delay)
		case *Orb:
			fmt.Fprint(h, l.Value, l.Count, l.age, l.target)
		case *Player:
			fmt.Fprint(h, l.XP, l.Food, l.Health, l.Inventory.Get(0), l.Inventory.Get(1))
		case *Mob:
			fmt.Fprint(h, l.Health, l.Growth, l.Love, l.Fire, l.Fallen, l.Air, l.mind, e.Vehicle, e.Riders)
			if x, ok := l.Nature.(*Villager); ok {
				fmt.Fprint(h, x.Job, x.Mind, x.day, x.search)
			}
			for _, st := range l.Gear {
				if st.Count > 0 {
					fmt.Fprint(h, nbt.Format(b.env.Items.Encode(st)))
				}
			}
		case *Projectile:
			fmt.Fprint(h, l.stuck, l.life, l.shooter, l.dice)
		case *Cart:
			fmt.Fprint(h, l.Damage, e.Riders)
		}
	}
	return fmt.Sprintf("%d entities, %x", len(list), h.Sum64())
}

type sceneListener struct {
	Quiet
	hear func(Frequent, *entity.Entity) bool
}

func (l sceneListener) Wants() Frequent                           { return Moves | Breaths | Hops | Bumps }
func (l sceneListener) Moving(e *entity.Entity, _, _ *Place) bool { return l.hear(Moves, e) }
func (l sceneListener) Breathing(e *entity.Entity, _ *int32) bool { return l.hear(Breaths, e) }
func (l sceneListener) Hopping(e *entity.Entity) bool             { return l.hear(Hops, e) }
func (l sceneListener) Bumping(e *entity.Entity, _ geom.BlockPos, _ geom.Vec3) {
	l.hear(BlockBumps, e)
}
func (l sceneListener) Meeting(e, _ *entity.Entity, takes, pushes *bool) {
	if !l.hear(EntityBumps, e) {
		*takes, *pushes = false, false
	}
}

// TestSameOnAnyNumberOfWorkers compares every entity and the order in which listeners hear of them.
func TestSameOnAnyNumberOfWorkers(t *testing.T) {
	t.Run("awake", func(t *testing.T) { sameOnAnyNumberOfWorkers(t, Doze{}, false) })
	t.Run("dozing", func(t *testing.T) { sameOnAnyNumberOfWorkers(t, Doze{Beyond: 6, Every: 10, For: 5, Most: 6}, false) })
	t.Run("listeners", func(t *testing.T) { sameOnAnyNumberOfWorkers(t, Doze{}, true) })
}

func sameOnAnyNumberOfWorkers(t *testing.T, doze Doze, listens bool) {
	const ticks = 60
	results := map[int]string{}
	t.Run("group", func(t *testing.T) {
		counts := []int{1, 2, 4, 8}
		got := make([]string, len(counts))
		t.Cleanup(func() {
			for i, n := range counts {
				results[n] = got[i]
			}
		})
		for i, n := range counts {
			t.Run(fmt.Sprint(n), func(t *testing.T) {
				t.Parallel()
				got[i] = runScene(t, n, ticks, doze, listens)
			})
		}
	})
	for n, r := range results {
		if r != results[1] {
			t.Errorf("%d workers: %s, one worker: %s", n, r, results[1])
		}
	}
	t.Log(results[1])
}

func runScene(t *testing.T, workers, ticks int, doze Doze, listens bool) (hash string) {
	b, slots := newRealLab(t, 4)
	b.landscape(4)
	pool := work.NewPool(workers)
	defer pool.Close()
	e := tick.New(tick.Options{
		Clock: tick.Clock{Now: clock.Now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
		Online: func() int { return 0 }, Log: testLog{t},
	})
	e.AddLevel(b.level)
	b.Install(e, workers)
	set := Usual()
	for h := range set.Dozes {
		set.Dozes[h] = doze
	}
	set.Tireless, set.Fearful = true, true
	b.rooms[0].settle(b.Entities, set)
	for i := range 4 {
		p, _ := b.join(fmt.Sprint("Player", i), float64(i*9-15), 66, float64(i*7-12))
		b.SetMode(p, Survival)
	}
	b.scatterThings(400, 200, 24)
	for i := range int32(24) { // for the villagers, too few for all of them
		b.place(5*(i%6)-14, 63, 7*(i/6)-12, 5*(i%6)-14, 63, 7*(i/6)-12, []string{"white_bed[part=head]", "composter"}[i%2])
	}
	b.scatterBeings(300)
	b.horde(200, geom.Vec3{X: -6, Y: 64, Z: 4})
	b.env.Sky.(*testSky).day = 2500 // when villagers look for work
	done, heard := 0, 0
	calls := fnv.New64a()
	if listens {
		b.env.Listener = sceneListener{hear: func(kind Frequent, who *entity.Entity) bool {
			if e.InParallel() || !e.OnTick() {
				t.Error("listener called outside commit")
			}
			heard++
			fmt.Fprintln(calls, done, kind, who.ID)
			return who.ID%5 != 0 // exercise cancellations, too
		}}
	}
	e.AddEnd(system{"count", func(*tick.Tick) {
		if done++; done == ticks {
			hash = b.hash()
			e.Stop("done")
		}
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if listens {
		if heard == 0 {
			t.Error("no callbacks")
		}
		hash += fmt.Sprintf(", %d callbacks %x", heard, calls.Sum64())
	}
	if beds, blocks := b.Places(b.level).Count(geom.BlockPos{Y: 63}, 64, b.claimed[homeClaim], true), b.Places(b.level).Count(geom.BlockPos{Y: 63}, 64, b.claimed[siteClaim], true); beds == 0 || blocks == 0 {
		t.Errorf("%d beds and %d blocks to work at are taken", beds, blocks)
	}
	if n := b.level.Ents.(*entity.Index).Len(); n < 300 || n >= 1300 {
		t.Errorf("%d entities are left, that is no good scene", n)
	}
	return hash
}

func TestFindSpawn(t *testing.T) {
	b, _ := newRealLab(t, 1)
	spawn := geom.BlockPos{X: 3, Y: 70, Z: 3}
	b.place(-16, 60, -16, 15, 62, 15, "stone")
	b.place(0, 63, 0, 6, 63, 6, "water")
	b.place(5, 63, 5, 5, 64, 5, "stone")
	for range 20 {
		if at := b.FindSpawn(b.level, spawn); at != (geom.Vec3{X: 5.5, Y: 65, Z: 5.5}) {
			t.Fatalf("spawns at %v, not on the only dry block", at)
		}
	}
	b.place(5, 63, 5, 5, 64, 5, "water")
	if at := b.FindSpawn(b.level, spawn); at != (geom.Vec3{X: 3.5, Y: 64, Z: 3.5}) {
		t.Errorf("without any dry block it spawns at %v", at)
	}
	b.place(3, 64, 3, 3, 72, 3, "stone")
	if at := b.FindSpawn(b.level, spawn); at.Y != 73 {
		t.Errorf("inside of a tower it spawns at %v", at)
	}
	b.FindSpawn(b.level, geom.BlockPos{X: 1 << 30, Y: 70, Z: 1 << 30})
}

func TestThingsDoNotAllocate(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.place(-32, 60, -32, 31, 63, 31, "stone")
	b.scatterThings(60, 0, 25)
	m := motion{b.Entities}
	tk := &tick.Tick{Levels: []*tick.Level{b.level}}
	var regions []tick.RegionKey
	var intents []tick.Intent
	var chunks []geom.ChunkPos
	for x := range int32(4) {
		for z := range int32(4) {
			chunks = append(chunks, geom.ChunkPos{X: x - 2, Z: z - 2})
		}
	}
	round := func() {
		regions = m.Regions(tk, regions[:0])
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for i := range intents {
			if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
				b.commitMove(tk, b.level, in)
			}
		}
	}
	for range 40 {
		round()
	}
	if n := testing.AllocsPerRun(100, round); n != 0 {
		t.Errorf("%v allocations per tick", n)
	}
}

func TestMobsDoNotAllocate(t *testing.T) {
	b, _ := newRealLab(t, 4)
	b.landscape(4)
	b.join("Anna", 0.5, 64, 0.5)
	b.scatterBeings(200)
	b.habitats = nil
	m := motion{b.Entities}
	tk := &tick.Tick{Levels: []*tick.Level{b.level}}
	b.pass(400)
	var chunks []geom.ChunkPos
	for x := range int32(8) {
		for z := range int32(8) {
			chunks = append(chunks, geom.ChunkPos{X: x - 4, Z: z - 4})
		}
	}
	var intents []tick.Intent
	round := func() {
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for i := range intents {
			if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
				b.commitMove(tk, b.level, in)
			}
		}
		for e := range b.level.Ents.(*entity.Index).All() {
			if m, ok := e.Logic.(*Mob); ok {
				m.deeds = m.deeds[:0]
			}
		}
	}
	for range 200 {
		round()
	}
	if n := testing.AllocsPerRun(300, round); n != 0 {
		t.Errorf("%v allocations per tick", n)
	}
}

func TestPlayersDoNotAllocate(t *testing.T) {
	b, _ := newRealLab(t, 1)
	b.place(-16, 60, -16, 15, 63, 15, "stone")
	for i := range 5 {
		b.join(fmt.Sprint(i), float64(i), 64, 0.5)
	}
	tk := &tick.Tick{}
	for range 5 {
		b.turnPlayers(tk)
	}
	p := b.Players()[0]
	x := 0.0
	n := testing.AllocsPerRun(200, func() {
		b.turnPlayers(tk)
		x = 0.3 - x
		b.Walk(p, geom.Vec3{X: x, Y: 64, Z: 0.5}, true)
		b.Look(p.Entity, geom.Rot{Yaw: float32(x)})
	})
	if n != 0 {
		t.Errorf("%v allocations per tick", n)
	}
}

func benchThings(b *testing.B, resting int) {
	l, _ := newRealLab(b, 8)
	l.place(-128, 60, -128, 127, 63, 127, "stone")
	r := rand.New(rand.NewPCG(1, 1))
	const n = 5000
	for range n {
		at := geom.Vec3{X: r.Float64()*250 - 125, Y: 64 + r.Float64()*20, Z: r.Float64()*250 - 125}
		l.DropItem(l.level, at, geom.Vec3{X: 0.2, Z: 0.2}, l.stack("stone", 60), 0)
	}
	m := motion{l.Entities}
	tk := &tick.Tick{Levels: []*tick.Level{l.level}}
	var chunks []geom.ChunkPos
	for x := range int32(16) {
		for z := range int32(16) {
			chunks = append(chunks, geom.ChunkPos{X: x - 8, Z: z - 8})
		}
	}
	var intents []tick.Intent
	round := func() {
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for i := range intents {
			if in := &intents[i]; in.Kind == tick.MoveEntity && !l.applyMove(tk, l.level, in) {
				l.commitMove(tk, l.level, in)
			}
		}
	}
	for range resting {
		round()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		round()
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/n, "ns/item")
}

func BenchmarkRestingItems(b *testing.B) { benchThings(b, 200) }

func BenchmarkPlayers(b *testing.B) {
	l, _ := newRealLab(b, 3)
	l.place(-48, 60, -48, 47, 63, 47, "stone")
	r := rand.New(rand.NewPCG(1, 1))
	const n = 1000
	for i := range n {
		l.join(fmt.Sprint(i), r.Float64()*90-45, 64, r.Float64()*90-45)
	}
	tk := &tick.Tick{}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		l.turnPlayers(tk)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/n, "ns/player")
}

// BenchmarkLobby is what a player costs who stands in a crowd of others, alone or with as many cows around.
func BenchmarkLobby(b *testing.B) {
	for _, cows := range []int{0, 500} {
		b.Run(fmt.Sprint(cows, " cows"), func(b *testing.B) {
			l, _ := newRealLab(b, 3)
			l.place(-48, 60, -48, 47, 63, 47, "stone")
			r := rand.New(rand.NewPCG(1, 1))
			const n = 500
			for i := range n {
				l.join(fmt.Sprint(i), r.Float64()*30-15, 64, r.Float64()*30-15)
			}
			for range cows {
				l.Spawn(l.level, l.Types.ID("minecraft:cow"), geom.Vec3{X: r.Float64()*30 - 15, Y: 70, Z: r.Float64()*30 - 15}, Summoned)
			}
			tk := &tick.Tick{}
			b.ResetTimer()
			for range b.N {
				for _, p := range l.Players() {
					l.SetHealth(p.Entity, 20) // somebody is always cramped
				}
				l.turnPlayers(tk)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/n, "ns/player")
		})
	}
}

func BenchmarkWalk(b *testing.B) {
	l, _ := newRealLab(b, 1)
	p, _ := l.join("Anna", 0.5, 64, 0.5)
	b.ReportAllocs()
	for i := range b.N {
		l.Walk(p, geom.Vec3{X: float64(i&7) * 0.1, Y: 64, Z: 0.5}, true)
	}
}
