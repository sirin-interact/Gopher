package entities

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

func TestPatchesFindWhatIsAround(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 8))
	for round := range 300 {
		wide := int32(1) << (2 + r.IntN(8))
		chunk := func() geom.ChunkPos { return geom.ChunkPos{X: r.Int32N(2*wide) - wide, Z: r.Int32N(2*wide) - wide} }
		var homes []geom.ChunkPos
		for range r.IntN(100) {
			homes = append(homes, chunk())
		}
		slices.SortFunc(homes, byPatch)
		var l patches
		for _, h := range homes {
			l = l.add(h)
		}
		for range 50 {
			low := chunk()
			high := geom.ChunkPos{X: low.X + r.Int32N(40), Z: low.Z + r.Int32N(40)}
			if r.IntN(10) == 0 {
				low, high = geom.ChunkPos{X: math.MinInt32, Z: math.MinInt32}, geom.ChunkPos{X: math.MaxInt32, Z: math.MaxInt32}
			}
			found := make([]bool, len(homes))
			for from, to := range l.near(low, high) {
				for i := from; i < to; i++ {
					if found[i] {
						t.Fatalf("round %d: %v comes twice between %v and %v", round, homes[i], low, high)
					}
					found[i] = true
				}
			}
			for i, h := range homes {
				x, z := h.X>>patchShift, h.Z>>patchShift
				want := x >= low.X>>patchShift && x <= high.X>>patchShift && z >= low.Z>>patchShift && z <= high.Z>>patchShift
				if found[i] != want {
					t.Fatalf("round %d: %v between %v and %v: %v, want %v", round, h, low, high, found[i], want)
				}
			}
		}
	}
}

// TestHumansAround has players who walk, come and go.
func TestHumansAround(t *testing.T) {
	r, room := rand.New(rand.NewPCG(9, 9)), &room{}
	at := func() geom.Vec3 {
		if r.IntN(3) == 0 {
			return geom.Vec3{X: r.Float64() * 30, Z: r.Float64() * 30}
		}
		return geom.Vec3{X: r.Float64()*6000 - 3000, Z: r.Float64()*6000 - 3000}
	}
	for round := range 400 {
		for range r.IntN(20) {
			if p := (&Player{Entity: &entity.Entity{Body: entity.Body{Pos: at()}}}); len(room.players) < 300 {
				p.Health = float32(r.IntN(10))
				if r.IntN(10) == 0 {
					p.Mode = Spectator
				}
				room.players = append(room.players, p)
			}
		}
		for range r.IntN(20) {
			if n := len(room.players); n > 0 {
				i := r.IntN(n)
				room.players = slices.Delete(room.players, i, i+1)
			}
		}
		for _, p := range room.players {
			p.Body.Pos.X += r.Float64()*4 - 2
			if r.IntN(50) == 0 {
				p.Body.Pos = at()
			}
		}
		room.humans = room.humans[:0]
		for i, p := range room.players {
			if p.Mode != Spectator && !p.Dead() {
				room.humans = append(room.humans, human{p.Body.Pos, i})
			}
		}
		room.where.follow(room.players)
		if len(room.where.list) != len(room.players) {
			t.Fatalf("round %d: %d of %d players", round, len(room.where.list), len(room.players))
		}
		for range 20 {
			x, z, reach := r.Float64()*6000-3000, r.Float64()*6000-3000, r.Float64()*300
			if r.IntN(3) == 0 {
				x, z = 0, 0
			}
			want := []human{}
			for _, g := range room.humans {
				if max(math.Abs(g.at.X-x), math.Abs(g.at.Z-z)) <= reach {
					want = append(want, g)
				}
			}
			if got := room.humansAround([]human{}, x, z, reach); !slices.Equal(got, want) {
				t.Fatalf("round %d: %v, want %v", round, got, want)
			}
		}
	}
}

// TestNearestPlayerFarAway asks for players between the distances up to which beings look for them.
func TestNearestPlayerFarAway(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for i := range 20 {
		b.join(fmt.Sprint("Guest", i), 3000+float64(i), 64, 0.5)
	}
	e, _ := b.put("cow", 0.5, 64, 0.5)
	w := &b.workers[0]
	for _, far := range []float64{10, 63, 65, 100, 159, 161, 500, 1400, 1600} {
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -far, Y: 64, Z: 0.5}})
		b.look(b.rooms[0])
		w.enter(b.Entities, b.rooms[0])
		w.gather(tick.RegionKey{})
		who, d := (&thought{w: w, e: e}).nearest()
		equal(t, fmt.Sprint("the nearest one at ", far), who, p)
		near(t, fmt.Sprint("distance of ", far), math.Sqrt(d), far+0.5)
	}
	b.Leave(p)
	b.look(b.rooms[0])
	w.enter(b.Entities, b.rooms[0])
	w.gather(tick.RegionKey{})
	who, _ := (&thought{w: w, e: e}).nearest()
	equal(t, "the nearest one left", who.Name, "Guest0")
}

// TestNobodyIsMissedBetweenBiomes compares what appears with what would if every category was tried everywhere.
func TestNobodyIsMissedBetweenBiomes(t *testing.T) {
	b := flatNight(t)
	other, err := b.readHabitat([]byte(`{"spawners": {"ambient": [{"type": "minecraft:spider", "weight": 1, "minCount": 1, "maxCount": 4}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	b.habitats = []habitat{{}, b.habitats[0], other}
	r := rand.New(rand.NewPCG(6, 6))
	for c := range b.level.Blocks.(*world.World).All() {
		if r.IntN(25) == 0 { // the others are empty
			c.SetBiome(r.Int32N(16), -61, r.Int32N(16), registry.ID(1+r.IntN(2)))
			for i := range int32(16 * 16) {
				c.SetBiome(i&15, -61, i>>4, registry.ID(1+r.IntN(2)))
			}
		}
	}
	b.workers = make([]worker, 1)
	x, r0 := spawning{b.Entities}, b.rooms[0]
	same := func(a, b tick.Intent) bool { return a.Pos == b.Pos && a.State == b.State && a.Vec == b.Vec }
	found, kinds, skipped := 0, map[registry.State]int{}, 0
	for n := range 800 {
		tk := &tick.Tick{Number: uint64(n)}
		for _, k := range x.Regions(tk, nil) {
			chunks, usual := parkChunks(k), slices.Clone(r0.habited)
			got := x.Compute(tk, 0, k, chunks[:], nil)
			for group := range r0.habited {
				r0.habited[group] = ^uint64(0)
			}
			want := x.Compute(tk, 0, k, chunks[:], nil)
			if copy(r0.habited, usual); !slices.EqualFunc(got, want, same) {
				t.Fatalf("tick %d, region %v: %v, want %v", n, k, got, want)
			}
			for _, in := range got {
				kinds[in.State]++
			}
			b.workers[0].enter(b.Entities, r0)
			b.workers[0].biomes.known = false
			for _, p := range chunks {
				if b.workers[0].native(k, p, 1) == 0 {
					skipped++
				}
			}
			found += len(got)
		}
	}
	if len(kinds) < 2 || found < 100 || skipped < 100 {
		t.Errorf("%d beings of %d kinds wanted to appear, and %d times a chunk was left out", found, len(kinds), skipped)
	}
}

// TestHeadcount compares the census with a simple one.
func TestHeadcount(t *testing.T) {
	b := flatNight(t)
	r, c := rand.New(rand.NewPCG(2, 2)), &b.rooms[0].census
	for i := range 30 {
		b.join(fmt.Sprint(i), r.Float64()*300-150, -61, r.Float64()*300-150)
	}
	for i := range 900 {
		b.put([]string{"zombie", "spider", "cow"}[i%3], r.Float64()*380-190, -61, r.Float64()*380-190)
	}
	for e := range b.rooms[0].ents.All() {
		if m, ok := e.Logic.(*Mob); ok {
			m.wild, m.Stays = true, r.IntN(5) == 0
		}
	}
	for _, shared := range []bool{false, true} {
		b.rooms[0].set.Shared = shared
		b.rooms[0].zone.move(b.rooms[0])
		b.count(b.rooms[0])
		total, charges := make([]int32, len(c.total)), 0
		at := make([][]int32, len(c.homes))
		for i := range at {
			at[i] = make([]int32, len(c.total))
		}
		for e := range b.rooms[0].ents.All() {
			if !b.rooms[0].counts(e) {
				continue
			}
			group := b.data.Entities[e.Type].Category
			total[group]++
			if b.Types.Info(e.Type).Key == "minecraft:zombie" {
				charges++
			}
			for i := range c.homes {
				if c.holds(&c.homes[i], entity.ChunkAt(e.Body.Pos)) {
					at[i][group]++
				}
			}
		}
		if equal(t, "all of them", fmt.Sprint(c.total), fmt.Sprint(total)); total[0] == 0 || charges == 0 {
			t.Error("there are no monsters")
		}
		equal(t, "those who keep others away", len(c.charges), charges)
		for i := range at {
			equal(t, fmt.Sprint("around ", c.homes[i].home), fmt.Sprint(c.at[i]), fmt.Sprint(at[i]))
		}
		if !slices.IsSortedFunc(c.homes, func(a, b flock) int { return cmp.Or(byPatch(a.home, b.home)) }) {
			t.Error("the homes are not in order")
		}
	}
}

// TestWorkersCountTogether has so many chunks with beings that the workers share them, and an engine that decides who counts where.
func TestWorkersCountTogether(t *testing.T) {
	scene := func(workers int) string {
		b, slots := newRealLab(t, 12)
		h, err := b.readHabitat([]byte(oldBiome))
		if err != nil {
			t.Fatal(err)
		}
		b.habitats, b.env.Sky = []habitat{h, h}, &testSky{darkness: night}
		b.place(-192, -62, -192, 191, -62, 191, "stone")
		b.light(-64)
		for i := range 12 {
			b.join(fmt.Sprint("Guest", i), float64(i%4*96-144), -61, float64(i/4*128-128))
		}
		for i := range 24 * 24 {
			b.put([]string{"zombie", "cow"}[i%2], float64(i%24*16-184), -61, float64(i/24*16-184))
		}
		for e := range b.rooms[0].ents.All() {
			if m, ok := e.Logic.(*Mob); ok {
				m.wild, e.Still = true, true
			}
		}
		pool := work.NewPool(workers)
		defer pool.Close()
		e := tick.New(tick.Options{Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots, Online: func() int { return 1 }, Log: testLog{t}, Quiet: true})
		e.AddLevel(b.level)
		b.Install(e, workers)
		c, ticks := &b.rooms[0].census, 0
		e.AddEnd(system{"stop", func(*tick.Tick) {
			if ticks++; ticks == 2*countEvery {
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(c.parts) < 2 || c.total[0] == 0 || len(c.charges) == 0 {
			t.Errorf("%d workers: %v in %d parts, of whom %d keep others away", workers, c.total, len(c.parts), len(c.charges))
		}
		return fmt.Sprint(c.total, c.at, c.charges, b.hash())
	}
	alone := scene(1)
	for _, workers := range []int{2, 8} {
		if got := scene(workers); got != alone {
			t.Errorf("%d workers count %.200s, one counts %.200s", workers, got, alone)
		}
	}
}
