package entities

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	oldBiome = `{"spawners": {"monster": [
		{"type": "minecraft:zombie", "weight": 90, "minCount": 4, "maxCount": 4}, {"type": "minecraft:spider", "weight": 100, "minCount": 4, "maxCount": 4},
		{"type": "minecraft:witch", "weight": 5, "minCount": 1, "maxCount": 1}, {"type": "minecraft:horse", "weight": 20, "minCount": 1, "maxCount": 1}],
		"creature": [{"type": "minecraft:cow", "weight": 8, "minCount": 4, "maxCount": 4}], "ambient": [{"type": "minecraft:horse", "weight": 10, "minCount": 8, "maxCount": 8}]},
		"spawn_costs": {"minecraft:zombie": {"energy_budget": 0.15, "charge": 0.7}}}`
	newBiome = `{"attributes": {"minecraft:gameplay/natural_mob_spawns": {"argument": {"spawn_costs": {}, "spawns_by_category": {
		"monster": [{"type": "minecraft:slime", "count": {"type": "minecraft:uniform", "min_inclusive": 1, "max_inclusive": 3}, "weight": 10}],
		"creature": [{"type": "minecraft:sheep", "count": 4, "weight": 12}]}}, "modifier": "overlay"}}}`
)

func TestReadHabitats(t *testing.T) {
	b := newLab(t, nil)
	b.mindless("horse")
	h, err := b.readHabitat([]byte(oldBiome))
	if err != nil {
		t.Fatal(err)
	}
	id := func(name string) registry.ID { return b.Types.ID(key.MC(name)) }
	monsters := h.spawns[0]
	if len(monsters) != 3 || monsters[0] != (spawn{id("zombie"), 90, 4, 4}) || monsters[2].kind != registry.None || h.totals[0] != 210 {
		t.Errorf("monsters %+v of %d", monsters, h.totals[0])
	}
	if h.costs[id("zombie")] != (spawnCost{0.7, 0.15}) {
		t.Errorf("costs %v", h.costs)
	}
	if h, err = b.readHabitat([]byte(newBiome)); err != nil {
		t.Fatal(err)
	}
	if len(h.spawns[0]) != 1 || h.spawns[0][0] != (spawn{id("slime"), 10, 1, 3}) || h.spawns[1][0] != (spawn{id("sheep"), 12, 4, 4}) {
		t.Errorf("spawns %+v", h.spawns)
	}
	for _, broken := range []string{`{`, `{"spawners": {"monster": [{"type": 3}]}}`, `{"attributes": {"minecraft:gameplay/natural_mob_spawns": 4}}`} {
		if _, err := b.readHabitat([]byte(broken)); err == nil {
			t.Errorf("%s is no biome", broken)
		}
	}
}

// newWild is a lab with a real world, where everything of a biome file appears by itself.
func newWild(t testing.TB, biome string, sky *testSky) *lab {
	b, _ := newRealLab(t, 12)
	b.env.Sky = sky
	b.mindless("horse") // it stands among the monsters of the biome
	h, err := b.readHabitat([]byte(biome))
	if err != nil {
		t.Fatal(err)
	}
	b.habitats = []habitat{h, h}
	return b
}

// light gives all loaded chunks the light of an open plain with the ground at a height.
func (b *lab) light(ground int32) {
	w := b.level.Blocks.(*world.World)
	for c := range w.All() {
		for i := range c.Sec {
			if bottom := c.Dim.MinY + int32(i-1)*16; bottom >= ground-ground%16 {
				if err := c.SetLevels(world.Sky, i, world.Uniform(true)); err != nil {
					b.t.Fatal(err)
				}
			}
		}
		c.LightValid = true
	}
}

// spawn runs the system for natural spawning alone.
func (b *lab) appearFor(ticks int) { b.appearFrom(0, ticks) }

func (b *lab) appearFrom(start, ticks int) {
	x := spawning{b.Entities}
	for n := range ticks {
		tk := &tick.Tick{Number: uint64(start + n)}
		b.askLures(tk)
		var intents []tick.Intent
		for _, k := range x.Regions(tk, nil) {
			var chunks [16]geom.ChunkPos
			for i := range int32(16) {
				chunks[i] = geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}
			}
			intents = x.Compute(tk, 0, k, chunks[:], intents)
		}
		for i := range intents {
			b.noteSpawn(tk, b.level, &intents[i])
		}
		b.settleSpawns(tk)
	}
}

// comersOf returns who wants to come because of a chunk in a tick.
func (b *lab) comersOf(now uint64, p geom.ChunkPos) []tick.Intent {
	x, tk := spawning{b.Entities}, &tick.Tick{Number: now}
	for _, k := range x.Regions(tk, nil) {
		for i := range int32(16) {
			if c := (geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}); inTurn(k, c, now) == p {
				return x.Compute(tk, 0, k, []geom.ChunkPos{c}, nil)
			}
		}
	}
	return nil
}

// overfull is how far beyond a limit an attempt may go that has begun below it: it ends with its fourth being.
const overfull = mostInGroup - 1

// crowds returns how much of the limit for monsters is used up in the level, and around a player.
func (b *lab) crowds(p *Player) (all, around int64) {
	shares, _ := b.Shares(b.level)
	return shares[0].Have, b.SharesOf(p)[0].Have
}

func TestBeingsAppearEverywhere(t *testing.T) {
	b := newWild(t, oldBiome, &testSky{darkness: night})
	b.place(-192, -62, -192, 191, -62, 191, "stone") // so low that a chunk finds the ground at once
	b.light(-64)
	p, _ := b.join("Anna", 8.5, -61, 8.5)
	const fills = 160
	var sides [8]int
	all, most := 0, int64(0)
	for i := range fills {
		b.appearFrom(i*2*spawnTurns, 2*spawnTurns)
		monsters := slices.Concat(b.of("zombie"), b.of("spider"))
		n, _ := b.crowds(p)
		all, most = all+len(monsters), max(most, n)
		for _, e := range monsters {
			angle := math.Atan2(e.Body.Pos.Z-8.5, e.Body.Pos.X-8.5) + math.Pi
			sides[int(angle*4/math.Pi)&7]++
			b.exit(e, entity.Discarded)
		}
		for _, e := range append(b.of("skeleton"), b.of("chicken")...) { // some ride, and others are ridden
			b.exit(e, entity.Discarded)
		}
	}
	for _, n := range sides {
		if share := float64(n) / float64(all) * 8; share < 0.8 || share > 1.2 {
			t.Errorf("%d monsters by direction", sides)
			break
		}
	}
	if all < 65*fills || most != 70 {
		t.Errorf("%d monsters at most and %d in %d fillings with a limit of 70", most, all, fills)
	}
}

func TestLimitsGoWithTheLandAroundPlayers(t *testing.T) {
	for _, c := range []struct {
		name  string
		reach int32
		runs  int32
		away  float64 // the other player
		want  int64
	}{
		{"one place", spawnReach, 12, 0, 70}, // 289 chunks
		{"3 chunks apart", spawnReach, 12, 48, 70 * 17 * 20 / 289},
		{"a short range", 4, 12, 0, 70},
		{"a short simulation distance", 5, 5, 0, 70},
	} {
		b, _ := newRealLab(t, 12)
		b.rooms[0].set.Shared, b.rooms[0].set.SpawnReach = true, c.reach
		b.join("Anna", 8.5, 64, 8.5)
		b.join("Bela", 8.5+c.away, 64, 8.5)
		b.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return max(abs(p.X), abs(p.Z)) <= c.runs }
		b.appearFor(1)
		equal(t, c.name, b.rooms[0].limit(int(b.data.Entities[b.Types.ID("minecraft:zombie")].Category)), c.want)
	}
}

func TestNaturalSpawning(t *testing.T) {
	sky := &testSky{darkness: night}
	b := newWild(t, oldBiome, sky)
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.place(-192, 63, -192, -1, 63, 191, "grass_block")
	b.light(64)
	b.join("Anna", 0.5, 64, 0.5)
	b.appearFor(4000)
	equal(t, "chunks of the zone", b.rooms[0].zone.chunks, 289)
	zombies, spiders, cows := b.of("zombie"), b.of("spider"), b.of("cow")
	if n, _ := b.crowds(b.Players()[0]); n < 55 || n > 70+overfull || len(zombies) == 0 || len(spiders) <= len(zombies) {
		t.Errorf("%d zombies and %d spiders", len(zombies), len(spiders))
	}
	if len(cows) < 4 || len(cows) >= 10+mostInGroup {
		t.Errorf("%d cows in the night", len(cows))
	}
	for _, e := range append(zombies, spiders...) {
		if d := math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5); d < leastFar || d > eyesight+1 || e.Body.Pos.Y != 64 {
			t.Errorf("one appeared at %v", e.Body.Pos)
		}
	}
	for i, x := range zombies {
		for _, y := range zombies[:i] {
			// The charge and the budget of the biome keep them about three blocks apart.
			if d := math.Sqrt(between(x.Body.Pos, y.Body.Pos)); d < 0.7*0.7/0.15-0.01 {
				t.Errorf("two zombies appeared %.1f blocks apart", d)
			}
		}
	}
	for _, e := range append(append(b.of("zombie"), b.of("spider")...), b.of("cow")...) {
		b.exit(e, entity.Discarded)
	}
	sky.darkness = 0
	b.appearFor(4000)
	equal(t, "monsters by day", len(b.of("zombie"))+len(b.of("spider")), 0)
	cows = b.of("cow")
	if len(cows) < 4 || len(cows) > 10+overfull {
		t.Errorf("%d cows", len(cows))
	}
	for _, e := range cows {
		if e.Body.Pos.X >= 0 {
			t.Errorf("a cow appeared on stone at %v", e.Body.Pos)
		}
	}
	sky.darkness = night
	b.rules.off["minecraft:spawn_monsters"] = true
	b.appearFor(400)
	equal(t, "monsters where they are forbidden", len(b.of("spider")), 0)
	delete(b.rules.off, "minecraft:spawn_monsters")
	b.rules.off["minecraft:spawn_mobs"] = true
	b.appearFor(400)
	equal(t, "monsters where nothing may appear", len(b.of("spider")), 0)
	delete(b.rules.off, "minecraft:spawn_mobs")
	b.rules.difficulty = peaceful
	b.appearFor(400)
	equal(t, "monsters in a peaceful world", len(b.of("spider")), 0)
	b.kinds[b.Types.ID("minecraft:spider")].gentle = true
	b.appearFor(400)
	equal(t, "only gentle ones in a peaceful world", [2]bool{len(b.of("spider")) > 0, len(b.of("zombie")) > 0}, [2]bool{true, false})
}

func TestNobodyStartsAboveTheGround(t *testing.T) {
	b := newWild(t, oldBiome, &testSky{darkness: night})
	b.place(-192, -62, -192, 191, -62, 191, "glass")
	b.place(48, -61, -192, 191, -61, 191, "stone")
	b.light(-64)
	b.join("Anna", 8.5, -61, 8.5)
	from := func(p geom.ChunkPos) (came int) {
		for n := range uint64(8000) {
			came += len(b.comersOf(n, p))
		}
		return came
	}
	equal(t, "groups that begin a block lower and come over", from(geom.ChunkPos{X: 2}), 0)
	equal(t, "some begin on the ground itself", from(geom.ChunkPos{X: 3}) > 0, true)
}

// flatNight is an open plain at midnight, so low that a chunk finds the ground at once, with a player in the middle.
func flatNight(t *testing.T) *lab {
	b := newWild(t, oldBiome, &testSky{darkness: night})
	b.place(-192, -62, -192, 191, -62, 191, "stone")
	b.light(-64)
	b.join("Anna", 8.5, -61, 8.5)
	return b
}

func TestGroupsStayInTheLandThatRuns(t *testing.T) {
	b := flatNight(t)
	const runs = 4
	b.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return max(abs(p.X), abs(p.Z)) <= runs }
	edge := 0
	for i := range 100 {
		b.appearFrom(i*spawnTurns, spawnTurns)
		for _, e := range slices.Concat(b.of("zombie"), b.of("spider")) {
			switch p := entity.ChunkAt(e.Body.Pos); max(abs(p.X), abs(p.Z)) {
			case runs:
				edge++
			case runs + 1, runs + 2:
				t.Fatalf("one appeared in the chunk %v, which stands still", p)
			}
			b.exit(e, entity.Discarded)
		}
	}
	equal(t, "some appear at the edge", edge > 0, true)
}

func TestSpawningGoesOnAtOnce(t *testing.T) {
	b := flatNight(t)
	monsters := func() []*entity.Entity { return slices.Concat(b.of("zombie"), b.of("spider")) }
	b.appearFor(400)
	equal(t, "the land is full", len(monsters()) >= 65, true)
	b.rules.off["minecraft:spawn_mobs"] = true
	for _, e := range monsters() {
		b.exit(e, entity.Discarded)
	}
	b.appearFrom(400, 2)
	equal(t, "monsters while nothing may appear", len(monsters()), 0)
	delete(b.rules.off, "minecraft:spawn_mobs")
	b.appearFrom(402, 1)
	equal(t, "monsters in the next tick", len(monsters()) > 0, true)
}

func TestHarmfulBlocksKeepBeingsAway(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for block, safe := range map[string][]string{
			"wither_rose": {"wither_skeleton"}, "powder_snow": {"stray", "polar_bear"}, "sweet_berry_bush[age=3]": nil,
			"cobweb": {"zombie", "stray", "wither_skeleton", "polar_bear", "cow"},
		} {
			for _, name := range []string{"zombie", "stray", "wither_skeleton", "polar_bear", "cow"} {
				for up := range int32(2) {
					b.blocks.Fill(4, 64, 4, 4, 65, 4, "air")
					b.blocks.Put(4, 64+up, 4, block)
					equal(t, fmt.Sprintf("%s with %s %d above the ground", name, block, up), b.roomy(b.rooms[0], b.Types.ID(key.MC(name)), geom.BlockPos{X: 4, Y: 64, Z: 4}), slices.Contains(safe, name))
				}
			}
		}
	})
}

func TestCapsBelongToPlayers(t *testing.T) {
	sky := &testSky{darkness: night}
	b := newWild(t, oldBiome, sky)
	b.place(-192, 63, -192, 191, 63, 191, "stone")
	b.light(64)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.join("Bela", 3.5, 64, 0.5)
	b.appearFor(1600)
	if n, _ := b.crowds(p); n != 70 {
		t.Errorf("two players in one place have %d monsters", n)
	}
	for _, e := range append(b.of("zombie"), b.of("spider")...) {
		b.exit(e, entity.Discarded)
	}
	q := b.Players()[1]
	b.Move(b.Players()[0].Entity, Place{Level: b.level, Pos: geom.Vec3{X: -170, Y: 64, Z: 0.5}})
	b.Move(q.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 170, Y: 64, Z: 0.5}})
	b.appearFor(2400)
	all, n := b.crowds(p)
	if _, m := b.crowds(q); n != 70 || m != 70 || all != 140 {
		t.Errorf("%d and %d monsters around two players far from each other, and %d in all", n, m, all)
	}
	b.Leave(q)
	b.Leave(b.Players()[0])
	b.appearFor(4)
	equal(t, "chunks without players", [2]int{int(b.rooms[0].zone.chunks), len(b.rooms[0].zone.areas)}, [2]int{})
}

func TestCensusCountsForEverybodyAround(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	chunk := func() geom.ChunkPos { return geom.ChunkPos{X: r.Int32N(80) - 40, Z: r.Int32N(80) - 40} }
	for round := range 50 {
		shared, reach := round%2 == 0, 1+r.Int32N(12)
		c := census{shared: shared, reach: spawnReach, wide: max(reach, spawnReach), total: make([]int32, 2)}
		for range r.IntN(40) {
			home := chunk()
			at := geom.Vec3{X: float64(home.X<<4) + 16*r.Float64(), Z: float64(home.Z<<4) + 16*r.Float64()}
			c.homes = append(c.homes, flock{home: home, box: geom.AABB{Min: at, Max: at}, runs: reach})
			c.at = append(c.at, make([]int32, 2))
		}
		slices.SortFunc(c.homes, func(a, b flock) int { return byPatch(a.home, b.home) })
		for _, f := range c.homes {
			c.patches = c.patches.add(f.home)
		}
		want := make([]int32, len(c.homes))
		for range 200 {
			p := chunk()
			many := 1 + r.Int32N(5)
			c.add(p, 0, 1)
			c.add(p, 1, many)
			for i, f := range c.homes {
				near := math.Hypot(float64(p.X*16+8)-f.box.Min.X, float64(p.Z*16+8)-f.box.Min.Z) < 128
				if !shared {
					near = abs(p.X-f.home.X) <= reach && abs(p.Z-f.home.Z) <= reach
				}
				if near {
					want[i] += many
				}
			}
		}
		for i := range want {
			equal(t, fmt.Sprint("beings around ", c.homes[i].home), c.at[i][1], want[i])
		}
	}
}

func TestSlimeChunks(t *testing.T) {
	r := newJavaRandom(42)
	equal(t, "first numbers of java.util.Random with the seed 42", fmt.Sprint(r.below(10), r.below(10), r.below(10), r.below(100)), "0 3 8 84")
	n := 0
	for x := range int32(200) {
		for z := range int32(200) {
			if slimy(12345, slimeSalt, x-100, z-100) {
				n++
			}
		}
	}
	if n < 3600 || n > 4400 {
		t.Errorf("%d of 40000 chunks have slimes, want a tenth", n)
	}
	b := newMeadow(t, nil)
	b.SetWorldSeed(b.level, 12345) // a world of a plugin has a seed of its own
	for x := range int32(50) {
		if p := (geom.ChunkPos{X: x}); b.Slimes(b.level, p) != slimyAt(p) {
			t.Fatalf("the slimes of chunk %d follow another seed", x)
		}
	}
}

// near returns how many homes are close to each chunk of the zone.
func (z *zone) near() map[geom.ChunkPos]int32 {
	all := map[geom.ChunkPos]int32{}
	for i, k := range z.blocks {
		for n := range int32(64) {
			if p := (geom.ChunkPos{X: k.X<<2 + n&7, Z: k.Z<<2 + n>>3}); z.list[i].near[spotIn(p)] != 0 {
				all[p] = z.list[i].near[spotIn(p)]
			}
		}
	}
	return all
}

func TestZoneFollowsPlayers(t *testing.T) {
	b := newWild(t, oldBiome, &testSky{})
	r := b.rooms[0]
	for i := range 6 {
		b.join(fmt.Sprint(i), float64(i)*20, 64, float64(i%3)*40)
	}
	for step := range 200 {
		for i, p := range b.Players() {
			at := p.Body.Pos
			at.X += float64((step*7+i*5)%9-4) * 6
			at.Z += float64((step*3+i*11)%9-4) * 6
			b.Move(p.Entity, Place{Level: b.level, Pos: at})
		}
		r.zone.move(r)
		want, areas := map[geom.ChunkPos]int32{}, map[tick.RegionKey]bool{}
		homes := map[geom.ChunkPos]bool{}
		for _, p := range b.Players() {
			home := entity.ChunkAt(p.Body.Pos)
			if homes[home] {
				continue
			}
			homes[home] = true
			for i := range int32(17 * 17) {
				c := geom.ChunkPos{X: home.X + i%17 - 8, Z: home.Z + i/17 - 8}
				want[c]++
				areas[tick.RegionKey{X: c.X >> 3 << 1, Z: c.Z >> 3 << 1}] = true
			}
		}
		if got := r.zone.near(); !maps.Equal(got, want) || int(r.zone.chunks) != len(want) {
			t.Fatalf("step %d: %d chunks, %d of them near players, want %d", step, r.zone.chunks, len(got), len(want))
		}
		if got := slices.Collect(maps.Keys(areas)); len(got) != len(r.zone.blocks) || slices.ContainsFunc(got, func(k tick.RegionKey) bool { return !slices.Contains(r.zone.blocks, k) }) {
			t.Fatalf("step %d: areas %v, want %v", step, r.zone.blocks, got)
		}
		turns := map[geom.ChunkPos]int{}
		for now := range uint64(spawnTurns) {
			for _, k := range r.zone.blocks {
				for i := range int32(16) {
					turns[inTurn(k, geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}, uint64(step)+now)]++
				}
			}
		}
		for c := range want {
			if turns[c] != 1 {
				t.Fatalf("step %d: chunk %v has %d turns in %d ticks", step, c, turns[c], spawnTurns)
			}
		}
	}
}

// TestSpawnedMobs looks at what is up to chance.
func TestSpawnedMobs(t *testing.T) {
	b := newMeadow(t, nil)
	b.rules.difficulty = hard
	b.env.Sky = &testSky{day: 3 << 20}
	count := map[string]int{}
	const n = 2000
	for range n {
		e := b.Spawn(b.level, b.Types.ID("minecraft:zombie"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		m := e.Logic.(*Mob)
		if m.Baby() {
			count["baby"]++
			near(t, "speed of a baby", m.Value(b.known.speed), float64(float32(0.23))*1.5)
		}
		if m.Gear[MainHand].Count > 0 {
			count["armed"]++
		}
		if left, _ := e.Extra.Bool("LeftHanded"); left {
			count["left"]++
		}
		b.exit(e, entity.Discarded)
		s := b.Spawn(b.level, b.Types.ID("minecraft:slime"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally).Logic.(*Mob).Nature.(*Slime)
		count[fmt.Sprint("size ", s.Size)]++
	}
	for what, share := range map[string]float64{"baby": 0.05, "armed": 0.05, "left": 0.05, "size 3": 0} {
		if got := float64(count[what]) / n; math.Abs(got-share) > 0.02 {
			t.Errorf("%s: %.3f, want %.3f", what, got, share)
		}
	}
	if count["size 1"] < n/8 || count["size 2"] < n/8 || count["size 4"] < n/4 {
		t.Errorf("slimes %v", count)
	}
	skeleton := b.Spawn(b.level, b.Types.ID("minecraft:skeleton"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
	equal(t, "bow", LivingOf(skeleton).Gear[MainHand], b.stack("bow", 1))
	if b.Spawn(b.level, b.Types.ID("minecraft:item"), geom.Vec3{}, Naturally) != nil || b.Spawn(b.level, registry.None, geom.Vec3{}, Naturally) != nil {
		t.Error("things are spawned as mobs")
	}
}

func TestNearestPlayerOfZone(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	other := func(a, b float64) bool { return a != b && math.Abs(a-b) > 1e-9*b } // arm64 may round the same sum in another way
	for round := range 200 {
		var z zone
		var players []*Player
		for range r.IntN(60) {
			at := geom.Vec3{X: r.Float64()*300 - 150, Y: r.Float64()*100 - 50, Z: r.Float64()*300 - 150}
			if r.IntN(2) == 0 {
				at.X, at.Z = r.Float64()*40, r.Float64()*40
			}
			p := &Player{Entity: &entity.Entity{Body: entity.Body{Pos: at}}}
			if r.IntN(10) == 0 {
				p.Mode = Spectator
			}
			players = append(players, p)
		}
		var by whereabouts
		by.follow(players)
		z.gather(players, &by)
		for range 50 {
			at, want, near := geom.Vec3{X: r.Float64()*600 - 300, Y: r.Float64()*100 - 50, Z: r.Float64()*600 - 300}, math.Inf(1), false
			for _, p := range players {
				if b := p.Body.Pos; p.Mode != Spectator {
					want = min(want, between(b, at))
					near = near || max(math.Abs(b.X-at.X), math.Abs(b.Z-at.Z)) < 50
				}
			}
			if got := z.distance(z.flocks, at, 0); other(got, want) {
				t.Fatalf("round %d: %v from %v, want %v", round, got, at, want)
			}
			if got := z.distance(z.flocks, at, 1000); (got > 1000) != (want > 1000) || got > 1000 && other(got, want) {
				t.Fatalf("round %d: %v from %v, want %v or less than 1000", round, got, at, want)
			}
			close := inReach(nil, z.flocks, at, 50)
			if near && len(close) == 0 {
				t.Fatalf("round %d: nobody is near %v", round, at)
			}
			if got := z.distance(close, at, 0); want <= 50*50 && other(got, want) || want > 50*50 && got <= 50*50 {
				t.Fatalf("round %d: %v from %v with only those within 50 blocks, want %v", round, got, at, want)
			}
		}
	}
}

func TestChunksGrowOldWithPlayers(t *testing.T) {
	b := newWild(t, oldBiome, &testSky{})
	anna, _ := b.join("Anna", 0.5, 64, 0.5)
	at := func(x, z int32) *world.Column { return b.level.Blocks.Column(geom.ChunkPos{X: x, Z: z}) }
	here, edge, beyond := at(0, 0), at(-8, 8), at(9, 0)
	if here == nil || edge == nil || beyond == nil {
		t.Fatal("the field is too small")
	}
	here.Dirty, here.Inhabited = false, worthSaving-3*dwellsEvery
	b.appearFor(2 * dwellsEvery)
	equal(t, "time here", here.Inhabited, worthSaving-dwellsEvery)
	equal(t, "time at the edge", edge.Inhabited, 2*dwellsEvery)
	equal(t, "time beyond", beyond.Inhabited, 0)
	equal(t, "worth saving yet", here.Dirty, false)
	b.appearFor(dwellsEvery)
	equal(t, "worth saving", here.Dirty, true)
	anna.Mode = Spectator
	b.appearFor(dwellsEvery)
	equal(t, "time with a spectator", here.Inhabited, worthSaving)

	where := geom.BlockPos{X: 0, Y: 64, Z: 0}
	young := b.adversity(b.level, where)
	here.Inhabited = 3600000
	old := b.adversity(b.level, where)
	if old <= young {
		t.Errorf("the difficulty is %v after a long time and %v before", old, young)
	}
	b.rooms[0].set.Lived = 0
	if fixed := b.adversity(b.level, where); fixed >= young {
		t.Errorf("the difficulty is %v with a fixed time of nothing, and %v before", fixed, young)
	}
	anna.Mode = Survival
	b.appearFor(dwellsEvery)
	equal(t, "time that does not count", here.Inhabited, 3600000)
}

// TestFarPlayersDoNotMatter compares what appears with what would if every place were compared with every player.
func TestFarPlayersDoNotMatter(t *testing.T) {
	b, _ := newPlain(t)
	b.populate(0, 60)
	b.nightfall()
	h, err := b.readHabitat([]byte(strings.ReplaceAll(oldBiome, `"maxCount": 4`, `"maxCount": 9`)))
	if err != nil || b.largest != 9 {
		t.Fatalf("the largest group has %d members, %v", b.largest, err)
	}
	b.habitats = []habitat{h}
	b.workers = make([]worker, 1)
	x, largest, found, skipped := spawning{b.Entities}, b.largest, 0, 0
	same := func(a, b tick.Intent) bool { return a.Kind == b.Kind && a.Pos == b.Pos && a.State == b.State }
	for n := range 400 {
		tk := &tick.Tick{Number: uint64(n)}
		for _, k := range x.Regions(tk, nil) {
			var chunks [16]geom.ChunkPos
			for i := range int32(16) {
				chunks[i] = geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}
			}
			got := x.Compute(tk, 0, k, chunks[:], nil)
			some := len(b.workers[0].close)
			b.largest = 1 << 20
			want := x.Compute(tk, 0, k, chunks[:], nil)
			b.largest = largest
			if !slices.EqualFunc(got, want, same) {
				t.Fatalf("tick %d, region %v: %v, want %v", n, k, got, want)
			}
			if found += len(got); some < len(b.workers[0].close) {
				skipped++
			}
		}
	}
	if found < 100 || skipped < 100 {
		t.Errorf("%d beings wanted to appear, and players were left out %d times", found, skipped)
	}
}

// TestAnimalsAtMidnight: on grass and mycelium the open sky is enough for them, or a lamp, and elsewhere it has to be light right now.
func TestMonstersComeInThunderstorms(t *testing.T) {
	const tries = 8000
	for _, v := range versions {
		sky := &testSky{}
		b := newPackLab(t, v, sky)
		b.blocks.Column(geom.ChunkPos{}).LightValid = true
		w, d := &b.workers[0], dice(1)
		for _, c := range []struct {
			name string
			sky  testSky
			want float64 // of 8 kinds of light that monsters may want, how many are bright enough
		}{
			{"noon", testSky{day: 6000}, 0}, {"rain at noon", testSky{day: 6000, darkness: 3, raining: true}, 0}, {"thunder without rain", testSky{day: 6000, thunder: true}, 0},
			{"a thunderstorm at noon", testSky{day: 6000, darkness: 5, raining: true, thunder: true}, 3}, {"midnight", testSky{day: 18000, darkness: night}, 4},
			{"a thunderstorm at midnight", testSky{day: 18000, darkness: night, raining: true, thunder: true}, 3},
		} {
			*sky = c.sky
			b.look(b.rooms[0])
			w.enter(b.Entities, b.rooms[0])
			came := 0
			for range tries {
				if w.gloomy(&d, geom.BlockPos{X: 4, Y: 64, Z: 4}) {
					came++
				}
			}
			if want := tries * c.want / 8 * 17 / 32; math.Abs(float64(came)-want) > 5*math.Sqrt(want) { // the open sky alone lets 17 of 32 through
				t.Errorf("%s, %s: %d good tries of %d, want about %.0f", v, c.name, came, tries, want)
			}
		}
	}
}

func TestAnimalsAtMidnight(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
	b.join("Anna", 60.5, 64, 0.5)
	b.pass(1)
	at, w, c := geom.BlockPos{Y: 64}, worker{s: b.Entities, room: b.rooms[0]}, b.level.Blocks.Column(geom.ChunkPos{})
	for _, open := range []bool{true, false} {
		if err := c.SetLevels(world.Sky, int((64-b.level.Dim.MinY)>>4)+1, world.Uniform(open)); err != nil {
			t.Fatal(err)
		}
		for _, x := range []struct {
			ground string
			tag    key.Key
			lawn   bool
		}{
			{"grass_block", "minecraft:animals_spawnable_on", true}, {"mycelium", "minecraft:mooshrooms_spawnable_on", true},
			{"sand", "minecraft:rabbits_spawnable_on", false}, {"sand", "minecraft:camels_spawnable_on", false},
		} {
			b.place(0, 63, 0, 0, 63, 0, x.ground)
			for light := range uint8(16) {
				b.gunnerLamps(light)
				c.LightValid = true
				want := light >= 12 || x.lawn && (open || light > 8)
				equal(t, fmt.Sprintf("open sky %v: %s lets animals of %s come at a light of %d", open, x.ground, x.tag, light), w.greets(at, x.tag), want)
			}
		}
	}
}

// BenchmarkSpawning measures one tick of natural spawning with players all over the land.
func BenchmarkSpawning(b *testing.B) {
	for _, players := range []int{1, 100} {
		b.Run(fmt.Sprint(players, " players"), func(b *testing.B) {
			l, _ := newPlain(b)
			l.populate(0, players)
			l.nightfall()
			l.workers = make([]worker, 1)
			x := spawning{l.Entities}
			var intents []tick.Intent
			b.ReportAllocs()
			for n := range b.N {
				tk := &tick.Tick{Number: uint64(n)}
				for _, k := range x.Regions(tk, nil) {
					var chunks [16]geom.ChunkPos
					for i := range int32(16) {
						chunks[i] = geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}
					}
					intents = x.Compute(tk, 0, k, chunks[:], intents[:0])
				}
			}
		})
	}
}

// TestDimensionsAndTimelinesDecideWhoAppears has the datapack that the official 26.3 and 26.4.1 were asked with.
func TestDimensionsAndTimelinesDecideWhoAppears(t *testing.T) {
	const costs = `"spawn_costs": {"minecraft:%s": {"charge": 1, "energy_budget": 0.5}}`
	monsters := func(kinds ...string) string {
		for i, k := range kinds {
			kinds[i] = `{"type": "minecraft:` + k + `", "count": 1, "weight": 10}`
		}
		return `"spawns_by_category": {"monster": [` + strings.Join(kinds, ",") + `]}`
	}
	overlay := func(said string) string { return `{"modifier": "overlay", "argument": {` + said + `}}` }
	const sheep = `"spawns_by_category": {"creature": [{"type": "minecraft:sheep", "count": 1, "weight": 10}]}`
	for what, c := range map[string]struct {
		plains string
		want   [4]string // at 1000, 15000, 17000 and 19000
		dear   bool      // a creeper has its price
	}{
		"nothing":            {"", [4]string{"zombie", "spider", "zombie", ""}, true},
		"other monsters":     {overlay(monsters("creeper")), [4]string{"creeper", "spider", "creeper", ""}, true},
		"no monsters":        {overlay(monsters()), [4]string{"", "spider", "", ""}, true},
		"only sheep":         {overlay(sheep), [4]string{"zombie", "spider", "zombie", ""}, true},
		"another price":      {overlay(sheep + "," + fmt.Sprintf(costs, "spider")), [4]string{"zombie", "spider", "zombie", ""}, true},
		"all anew":           {"{" + monsters("creeper", "slime") + "}", [4]string{"creeper slime", "spider", "creeper slime", ""}, false},
		"all anew by a word": {`{"modifier": "override", "argument": {` + sheep + `}}`, [4]string{"", "spider", "", ""}, false},
	} {
		sky := &testSky{}
		b := newLab(t, func(e *Env) { e.Sky = sky })
		files := map[string]string{
			"data/minecraft/dimension_type/overworld.json": `{"timelines": ["test:hours"], "attributes": {"` + spawnsAttribute + `": ` + overlay(monsters("zombie")+","+fmt.Sprintf(costs, "creeper")) + `}}`,
			"data/test/timeline/hours.json": `{"period_ticks": 24000, "tracks": {"` + spawnsAttribute + `": {"modifier": "overlay", "keyframes": [
				{"ticks": 0, "value": {}}, {"ticks": 14000, "value": {` + monsters("spider") + `}}, {"ticks": 16000, "value": {` + sheep + `}}, {"ticks": 18000, "value": {` + monsters() + `}}]}}}`,
		}
		if c.plains != "" {
			files["data/minecraft/worldgen/biome/plains.json"] = `{"attributes": {"` + spawnsAttribute + `": ` + c.plains + `}}`
		}
		b.data.Files = func(path string) ([]byte, bool) { text, ok := files[path]; return []byte(text), ok }
		b.findAttributes()
		if err := b.readHabitats(); err != nil {
			t.Fatal(err)
		}
		for i, now := range []int64{1000, 15000, 17000, 24000 + 19000} {
			sky.day = now
			b.look(b.rooms[0])
			h := b.habitat(b.rooms[0], geom.BlockPos{Y: 64})
			var kinds []string
			for _, x := range h.spawns[0] {
				kinds = append(kinds, strings.TrimPrefix(string(b.Types.Info(x.kind).Key), "minecraft:"))
			}
			equal(t, fmt.Sprintf("%s: monsters at %d", what, now), strings.Join(kinds, " "), c.want[i])
			_, dear := h.costs[b.Types.ID("minecraft:creeper")]
			equal(t, what+": creepers have a price", dear, c.dear)
		}
		equal(t, "lists made for the hours", len(b.seasons), 4)
	}
}

// clockSky has a clock for each level, as on Paper.
type clockSky struct {
	*testSky
	ticks map[key.Key]int64
}

func (s clockSky) Clock(l *tick.Level, _ key.Key) int64 { return s.ticks[l.Dim.Key] }

// TestStrengthGoesByTheClockOfTheWorld sets the clocks of two worlds on hard. New monsters are as strong in each as its own clock says. On Paper 191 of 400 zombies of the nether take things when only its clock is
// at day 64, and 35 when only that of the overworld is.
func TestStrengthGoesByTheClockOfTheWorld(t *testing.T) {
	b := newLab(t, nil)
	b.rules.difficulty = hard
	sky := clockSky{&testSky{}, map[key.Key]int64{}}
	b.env.Sky = sky
	over, nether := b.level, b.addLevel("minecraft:the_nether", 1)
	const old, newMoon = 1536000, 1632000
	for _, c := range []struct {
		over, nether  int64
		here, beneath float32
	}{{0, 0, 0.125, 0.125}, {old, 0, 0.875, 0.125}, {0, old, 0.125, 0.875}, {old, old, 0.875, 0.875}, {newMoon, newMoon, 0.5, 0.875}} { // it is always full in the nether
		sky.ticks[over.Dim.Key], sky.ticks[nether.Dim.Key] = c.over, c.nether
		for l, want := range map[*tick.Level]float32{over: c.here, nether: c.beneath} {
			name := fmt.Sprintf("%s with the clocks at %d and %d", l.Dim.Key, c.over, c.nether)
			equal(t, "harshness in "+name, b.Harshness(l, geom.BlockPos{Y: 64}), want)
			const all = 2000
			n := 0
			for range all {
				e := b.newMob(b.Types.ID("minecraft:zombie"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.finish(e, l, Naturally)
				if takes, _ := e.Extra.Bool(mayGather); takes {
					n++
				}
			}
			if part := scavengers * want * all; float32(n) < part*0.75-10 || float32(n) > part*1.25+10 {
				t.Errorf("%d of %d zombies take things in %s, want about %v", n, all, name, part)
			}
		}
	}
}
