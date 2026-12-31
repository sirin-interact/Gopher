package entities

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// zooPark is a zoo in the world model: regions of hills with trees and ponds, one lake two sections deep and one pool of lava each.
type zooPark struct {
	zoo
	regions geom.ChunkPos // to the east and south
	slots   world.Slots
	flooded bool // nothing but one large lake
}

const (
	parkGround = 48
	parkLake   = 16
)

func newZooPark(t testing.TB, version string, regions geom.ChunkPos, flooded bool) *zooPark {
	t.Helper()
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: filepath.Join(dir, version+".gvpd")})
	must(err)
	items, err := item.NewCatalog(d)
	must(err)
	enchantments, err := enchant.Load(items)
	must(err)
	book, err := recipe.Load(items, enchantments)
	must(err)
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: d.Packets})
	must(err)
	z := &zooPark{regions: regions, flooded: flooded}
	z.lab = newLabWith(t, d, func(e *Env) {
		e.Component, e.Items, e.Loot, e.Shops = c.Component, items, loot.New(book), &testShop{}
		e.Sky = &testSky{darkness: night}
		e.Clock = func(*tick.Level) int64 { return z.now }
		e.Warn = func(err error) { t.Error(err) }
	})
	arena, err := offheap.New[world.Class, world.Ref](256<<20, nil)
	must(err)
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(d)
	must(err)
	dim := &world.Dimension{Key: "minecraft:overworld", Type: d.ID("minecraft:dimension_type", "minecraft:overworld"), MinY: -64, Sections: 24, SkyLight: true}
	must(dim.Bind(arena, states))
	w, r := world.New(dim), rand.New(rand.NewPCG(3, 3))
	for x := range regions.X * 4 {
		for y := range regions.Z * 4 {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: y})
			z.shape(c, r)
			c.BuildHeights()
			must(w.Add(c))
		}
	}
	z.level, z.slots = &tick.Level{Dim: dim, Blocks: w}, arena
	z.AddLevel(z.level)
	z.light(64)
	return z
}

// what tells lakes, pools of lava and land apart.
func (z *zooPark) what(p geom.ChunkPos) string {
	switch {
	case z.flooded || p.X&3 == 1 && p.Z&3 == 1:
		return "water"
	case p.X&3 == 3 && p.Z&3 == 3:
		return "lava"
	}
	return "stone"
}

func (z *zooPark) shape(c *world.Column, r *rand.Rand) {
	block := func(name string) uint16 {
		s, err := z.data.ParseState(name)
		if err != nil {
			z.t.Fatal(err)
		}
		return uint16(s)
	}
	fill := func(bottom int32, cells *[world.Volume]uint16) {
		if err := c.Fill(int(bottom+64)/16+1, cells); err != nil {
			z.t.Fatal(err)
		}
	}
	full := func(name string) (cells [world.Volume]uint16) {
		s := block(name)
		for i := range cells {
			cells[i] = s
		}
		return cells
	}
	stone, below := full("stone"), full(z.what(c.Pos))
	for y := int32(-64); y < parkGround; y += 16 {
		if y >= parkLake && (z.what(c.Pos) == "water" || y == parkGround-16) {
			fill(y, &below)
		} else {
			fill(y, &stone)
		}
	}
	if z.what(c.Pos) != "stone" {
		return
	}
	var top [world.Volume]uint16
	grass, water, leaves := block("grass_block"), block("water"), block("oak_leaves")
	for i := range 256 {
		for y := range 1 + (int(c.Pos.X)*16+i&15)/9%3 + (int(c.Pos.Z)*16+i>>4)/11%2 {
			top[y<<8|i] = grass
		}
	}
	for range 3 {
		at := r.IntN(256)
		for y := range 7 {
			top[y<<8|at] = leaves
		}
	}
	for range 2 {
		top[r.IntN(256)] = water
	}
	fill(parkGround, &top)
}

// spot returns a place in the element of a type, in one of the chunks around p.
func (z *zooPark) spot(r *rand.Rand, kind registry.ID, p geom.ChunkPos) geom.Vec3 {
	corner, y := geom.ChunkPos{X: p.X &^ 3, Z: p.Z &^ 3}, 0.0
	switch {
	case z.flooded || z.swimmer(kind):
		if !z.flooded {
			p = geom.ChunkPos{X: corner.X + 1, Z: corner.Z + 1}
		}
		y = parkLake + 1 + r.Float64()*28
	case z.data.Entities[kind].Placement == "in_lava":
		p, y = geom.ChunkPos{X: corner.X + 3, Z: corner.Z + 3}, parkGround-0.5
	default:
		for z.what(p) != "stone" {
			p = geom.ChunkPos{X: corner.X + r.Int32N(4), Z: corner.Z + r.Int32N(4)}
		}
	}
	x, s := p.X<<4+1+r.Int32N(14), p.Z<<4+1+r.Int32N(14)
	if y == 0 {
		y = float64(z.level.Blocks.Column(p).Height(world.MotionBlocking, x, s))
	}
	return geom.Vec3{X: float64(x) + 0.5, Y: y, Z: float64(s) + 0.5}
}

func (z *zooPark) anywhere(r *rand.Rand) geom.ChunkPos {
	return geom.ChunkPos{X: r.Int32N(z.regions.X * 4), Z: r.Int32N(z.regions.Z * 4)}
}

func (z *zooPark) settle(kind registry.ID, at geom.Vec3) *entity.Entity {
	z.t.Helper()
	e := z.Spawn(z.level, kind, at, Summoned)
	if e == nil {
		z.t.Fatalf("no %s", z.name(kind))
	}
	e.Logic.(*Mob).Stays = true
	return e
}

func (z *zooPark) invite(n int, at func(i int) geom.Vec3) {
	for i := range n {
		p, _ := z.join(fmt.Sprint("Player", i), 0, 0, 0)
		z.Move(p.Entity, Place{Level: z.level, Pos: at(i)})
	}
}

// overrun lets all kinds appear by themselves everywhere.
func (z *zooPark) overrun() {
	h := habitat{spawns: make([][]spawn, len(z.data.Categories)), totals: make([]int32, len(z.data.Categories))}
	for _, kind := range z.minds() {
		if group := z.data.Entities[kind].Category; !z.kinds[kind].lurks {
			h.spawns[group] = append(h.spawns[group], spawn{kind, 10, 1, 4})
			h.totals[group] += 10
		}
	}
	z.habitats = slices.Repeat([]habitat{h}, len(z.data.Reg[biomes].Keys))
}

// run puts the zoo into the real engine and returns how long the ticks took. after is called at the end of each one.
func (z *zooPark) run(workers, ticks int, after func(n int)) (took []time.Duration) {
	z.t.Helper()
	pool := work.NewPool(workers)
	defer pool.Close()
	// The clock of the engine jumps to the next tick as soon as one is done, so that nobody waits.
	var skipped atomic.Int64
	now := func() time.Duration { return clock.Now() + time.Duration(skipped.Load()) }
	e := tick.New(tick.Options{
		Clock: tick.Clock{Now: now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: z.slots, Online: func() int { return 1 }, Log: testLog{z.t},
	})
	e.AddLevel(z.level)
	z.Install(e, workers)
	var start time.Duration
	e.AddInput(system{"start", func(*tick.Tick) { z.now, start = z.now+1, clock.Now() }})
	e.AddEnd(system{"stop", func(*tick.Tick) {
		took = append(took, clock.Now()-start)
		n := len(took)
		skipped.Add(int64(max(tick.Period-took[n-1], 0)))
		a := z.audience
		a.watchers, a.near, a.everyone = a.watchers[:0], a.near[:0], a.everyone[:0]
		after(n)
		if n == ticks {
			e.Stop("done")
		}
	}})
	if err := e.Run(context.Background()); err != nil {
		z.t.Fatal(err)
	}
	return took
}

// heal makes good what all have done to each other, so that a scene lasts.
func (z *zooPark) heal() {
	for _, e := range z.all() {
		if l := LivingOf(e); l != nil && !l.Dead() {
			z.SetHealth(e, float32(l.Value(z.known.maxHealth)))
		}
	}
}

const (
	zooLatest = "26.4.1"
	zooSize   = 5000
	zooGuests = 100
)

var zooScenes = []struct {
	name    string
	n       int
	flooded bool
	who     func(z *zooPark, kind registry.ID) bool // nil for all kinds
	where   string
	logged  bool // too many for the budget, but good to know
}{
	{name: "spread out", n: zooSize},
	{name: "around players", n: zooSize, where: "around"},
	{name: "around players at night", n: zooSize, where: "night"},
	{name: "walkers in a crowd", n: zooSize / 4, who: (*zooPark).walker, where: "crowd"},
	{name: "hunters in a siege", n: zooSize / 4, who: (*zooPark).hunter, where: "siege"},
	{name: "villagers in a crowd", n: zooSize / 4, who: func(z *zooPark, kind registry.ID) bool { return z.name(kind) == "villager" }, where: "crowd"},
	{name: "swimmers", n: zooSize, flooded: true, who: func(z *zooPark, kind registry.ID) bool { return z.swimmer(kind) }},
	{name: "fliers", n: zooSize, who: (*zooPark).flier},
	{name: "walkers in a large crowd", n: zooSize, who: (*zooPark).walker, where: "crowd", logged: true},
}

func (z *zooPark) walker(kind registry.ID) bool {
	return z.kinds[kind].roams == afoot && !z.swimmer(kind) && z.data.Entities[kind].Placement != "in_lava"
}

func (z *zooPark) flier(kind registry.ID) bool {
	return z.kinds[kind].roams == flies || z.kinds[kind].roams == passes
}

func (z *zooPark) hunter(kind registry.ID) bool {
	return z.walker(kind) && len(z.kinds[kind].hunts) > 0
}

// mix puts one mob of each kind somewhere, because what one costs can depend on who else is in the level.
func (z *zooPark) mix(r *rand.Rand) {
	for _, kind := range z.minds() {
		z.settle(kind, z.spot(r, kind, z.anywhere(r)))
	}
}

// populate fills the park with mobs of the kinds that who accepts, and with players.
func (z *zooPark) populate(n int, who func(*zooPark, registry.ID) bool, where string) {
	r := rand.New(rand.NewPCG(4, 4))
	kinds := z.minds()
	if who != nil {
		kinds = slices.DeleteFunc(kinds, func(kind registry.ID) bool { return !who(z, kind) })
	}
	if len(kinds) == 0 {
		z.t.Skip("there are no such mobs yet")
	}
	if where == "crowd" || where == "siege" { // 2x2 chunks of land
		z.invite(1, func(int) geom.Vec3 { return geom.Vec3{X: 48.5, Y: 60, Z: 16.5} })
		if where == "siege" {
			z.place(48, 48, 16, 48, 59, 16, "stone")
		}
		z.mix(r)
		for i := range n {
			z.settle(kinds[i%len(kinds)], geom.Vec3{X: 33 + r.Float64()*30, Y: 52, Z: 1 + r.Float64()*30})
		}
		return
	}
	z.invite(zooGuests, func(int) geom.Vec3 { return z.spot(r, z.known.player, z.anywhere(r)) })
	for i := range n {
		kind, at := kinds[i%len(kinds)], geom.Vec3{}
		if at = z.spot(r, kind, z.anywhere(r)); where != "" {
			for home := z.players[i%zooGuests].Body.Pos; ; {
				near := plus(home, geom.Vec3{X: r.Float64()*32 - 16, Z: r.Float64()*32 - 16})
				if p := entity.ChunkAt(near); z.level.Blocks.Column(p) != nil {
					at = z.spot(r, kind, p)
					break
				}
			}
		}
		z.settle(kind, at)
	}
	if where == "night" {
		z.overrun()
	}
}

// TestZooBudget needs eight idle CPUs, as TestHerdBudget does.
func TestZooBudget(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" {
		t.Skip("GOPHER_PERF is not set")
	}
	const runs, warmup, ticks, budget, slowest = 5, 200, 400, 8 * time.Millisecond, 16 * time.Millisecond
	for _, scene := range zooScenes {
		t.Run(scene.name, func(t *testing.T) {
			var least []time.Duration
			for range runs {
				z := newZooPark(t, zooLatest, geom.ChunkPos{X: herdRegionsX, Z: herdRegionsZ}, scene.flooded)
				z.populate(scene.n, scene.who, scene.where)
				before := len(z.all())
				took := z.run(8, warmup+ticks, func(int) { z.heal() })[warmup:]
				if left := len(z.all()); left < before*9/10 {
					t.Fatalf("only %d of %d are left", left, before)
				}
				if least == nil {
					least = slices.Clone(took)
				}
				for i := range took {
					least[i] = min(least[i], took[i])
				}
			}
			median, slow := report(t, least)
			t.Logf("without the noise: median %v, 99th percentile %v", median, slow)
			if !scene.logged && (median > budget || slow > slowest) {
				t.Errorf("want at most %v and %v", budget, slowest)
			}
		})
	}
}

// BenchmarkKinds measures what one mob of each kind costs one worker in a usual tick. Run it with -benchtime 1x.
func BenchmarkKinds(b *testing.B) {
	z := newZooPark(b, zooLatest, geom.ChunkPos{X: herdRegionsX, Z: herdRegionsZ}, false)
	r := rand.New(rand.NewPCG(4, 4))
	z.invite(zooGuests, func(int) geom.Vec3 { return z.spot(r, z.known.player, z.anywhere(r)) })
	for _, kind := range z.minds() {
		b.Run(z.name(kind), func(b *testing.B) {
			z.mix(r)
			for range zooSize {
				z.settle(kind, z.spot(r, kind, z.anywhere(r)))
			}
			var took []time.Duration
			for range 100 {
				z.now++
				took = append(took, z.compute())
				z.heal()
			}
			left := len(z.all()) - zooGuests
			slices.Sort(took)
			b.ReportMetric(float64(took[len(took)/2].Nanoseconds())/float64(max(left, 1)), "ns/mob")
			b.ReportMetric(0, "ns/op")
			z.clear()
		})
	}
}

// zooRoom is a place where many of a kind look around in every tick.
type zooRoom struct {
	name string
	n    int
	sky  testSky
	fill func(z *zooPark, r *rand.Rand, n int) // up to n beings, called before each round
}

var zooRooms = []zooRoom{
	{"villagers among things", 1250, testSky{day: 2500}, func(z *zooPark, r *rand.Rand, n int) {
		z.villagers(r, n)
		for i := z.level.Ents.(*entity.Index).Count(z.known.item); i < 100; i++ {
			z.DropItem(z.level, z.floor(r), geom.Vec3{}, z.stack([]string{"stone", "diamond", "iron_sword"}[i%3], 1), 0)
		}
	}},
	{"villagers alone", 1250, testSky{day: 2500}, func(z *zooPark, r *rand.Rand, n int) { z.villagers(r, n) }},
	{"points around players", 1500, testSky{darkness: night}, func(z *zooPark, r *rand.Rand, n int) {
		for i := z.level.Ents.(*entity.Index).Count(z.known.orb); i < n; i++ {
			z.enter(z.newOrb(z.floor(r), orbSizes[r.IntN(len(orbSizes))]), z.level)
		}
	}},
	{"monsters in the sun", 1250, testSky{day: 6000}, func(z *zooPark, r *rand.Rand, n int) {
		if len(z.all()) < n {
			z.populate(n, func(z *zooPark, kind registry.ID) bool { return z.kinds[kind].burns && z.walker(kind) }, "crowd")
		}
	}},
}

// villagers fills the room with villagers that pick things up, as those born in a village do.
func (z *zooPark) villagers(r *rand.Rand, n int) {
	kind := z.Types.ID("minecraft:villager")
	for i := z.level.Ents.(*entity.Index).Count(kind); i < n; i++ {
		z.settle(kind, z.floor(r)).Extra.PutBool(mayGather, true)
	}
}

// newZooRoom returns a room and what lets a tick pass in it, with some players in the room and most of them elsewhere.
func newZooRoom(t testing.TB, room *zooRoom) (*zooPark, func() time.Duration) {
	z, r := newZooPark(t, zooLatest, geom.ChunkPos{X: herdRegionsX, Z: herdRegionsZ}, false), rand.New(rand.NewPCG(4, 4))
	*z.env.Sky.(*testSky) = room.sky
	z.invite(zooGuests, func(i int) geom.Vec3 {
		if i < 4 {
			return z.floor(r)
		}
		return z.spot(r, z.known.player, z.anywhere(r))
	})
	return z, func() time.Duration {
		room.fill(z, r, room.n)
		z.now++
		took := z.compute()
		z.heal()
		return took
	}
}

// BenchmarkRooms measures what one being costs one worker in such a room. The fastest rounds count, as in BenchmarkMobs.
func BenchmarkRooms(b *testing.B) {
	for i := range zooRooms {
		room := &zooRooms[i]
		b.Run(room.name, func(b *testing.B) {
			_, pass := newZooRoom(b, room)
			for range 100 {
				pass()
			}
			b.ResetTimer()
			var took []time.Duration
			for range b.N {
				took = append(took, pass())
			}
			slices.Sort(took)
			b.ReportMetric(float64(took[len(took)/10].Nanoseconds())/float64(room.n), "ns/being")
			b.ReportMetric(0, "ns/op")
		})
	}
}

// floor returns a place on 2x2 chunks of land.
func (z *zooPark) floor(r *rand.Rand) geom.Vec3 {
	return geom.Vec3{X: 33 + r.Float64()*30, Y: 52, Z: 1 + r.Float64()*30}
}

// compute runs one tick on one worker and returns how long the parallel part of it took.
func (z *zooPark) compute() (took time.Duration) {
	m, tk := motion{z.Entities}, &tick.Tick{Levels: []*tick.Level{z.level}}
	z.tickLeads(tk)
	regions := m.Regions(tk, nil)
	slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	var intents []tick.Intent
	start := clock.Now()
	for _, k := range slices.Compact(regions) {
		chunks := parkChunks(k)
		intents = m.Compute(tk, 0, k, chunks[:], intents)
	}
	took = clock.Now() - start
	for i := range intents {
		z.commit(tk, z.level, &intents[i])
	}
	z.tickPlayers(tk)
	z.tickRiders(tk)
	z.tickEffects(tk)
	z.sweep(tk)
	return took
}

func parkChunks(k tick.RegionKey) (chunks [16]geom.ChunkPos) {
	for i := range int32(16) {
		chunks[i] = geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}
	}
	return chunks
}
