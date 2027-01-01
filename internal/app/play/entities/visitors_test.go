package entities

import (
	"math"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// newVisitorLab is a wide meadow of a real version, 112 blocks to each side, with a player in the middle.
func newVisitorLab(t *testing.T, version string, sky *testSky) (*lab, *Player) {
	b := newPackLab(t, version, sky)
	for name, nature := range map[string]func() nature{"phantom": nil, "wandering_trader": func() nature { return &visitorTrader{} }, "trader_llama": nil} {
		if b.kinds[b.Types.ID(key.MC(name))] == nil {
			b.teach(name, &species{costs: path.Plain, nature: nature})
		}
	}
	return b, b.visitorWorld()
}

// visitorTrader only knows how long it stays.
type visitorTrader struct{ leaves int32 }

func (x *visitorTrader) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.leaves = number(c, "DespawnDelay", 0)
}
func (x *visitorTrader) save(_ *Entities, c *nbt.Compound) { c.Put("DespawnDelay", x.leaves) }
func (*visitorTrader) show(*Entities, *entity.Entity)      {}
func (*visitorTrader) rereads(*Entities, nature)           {}

// visitorWorld puts a new world in the place of the one before.
func (b *lab) visitorWorld() *Player {
	t := b.t
	t.Helper()
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", Type: b.data.ID("minecraft:dimension_type", "minecraft:overworld"), MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	grass, err := b.data.ParseState("grass_block")
	if err != nil {
		t.Fatal(err)
	}
	var ground [world.Volume]uint16
	for i := world.Volume - 256; i < world.Volume; i++ {
		ground[i] = uint16(grass)
	}
	w := world.New(dim)
	for x := int32(-7); x < 7; x++ {
		for z := int32(-7); z < 7; z++ {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			if err := c.Fill(8, &ground); err != nil {
				t.Fatal(err)
			}
			c.BuildHeights()
			if err := w.Add(c); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.light(48)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	return p
}

// visitorChecks looks who comes after some changes, each in a world of its own. Only those with a name in come let somebody come.
func (b *lab) visitorChecks(p *Player, changes map[string]func(*lab, *Player), tries func(*Player) bool, come ...string) {
	b.t.Helper()
	env, kinds, difficulty := b.env, slices.Clone(b.kinds), b.rules.difficulty
	for what, change := range changes {
		change(b, p)
		equal(b.t, b.data.Version.Name+": they come "+what, tries(p), slices.Contains(come, what))
		b.Leave(p)
		b.env, b.kinds, b.rules.difficulty = env, slices.Clone(kinds), difficulty
		clear(b.rules.off)
		p = b.visitorWorld()
	}
}

// visitorBiome gives the place right above the ground another biome.
func (b *lab) visitorBiome(biome string) {
	id := b.data.ID(biomes, key.MC(biome))
	for c := range b.level.Blocks.(*world.World).All() {
		for i := range int32(256) {
			if !c.SetBiome(i&15, 64, i>>4, id) {
				b.t.Fatalf("no biome %s", biome)
			}
		}
	}
}

// visitorGuests notes who wants to come, and why.
type visitorGuests struct {
	Quiet
	came  []*entity.Entity
	why   map[Reason]int
	check func(*entity.Entity) bool // may be nil
}

func (g *visitorGuests) Spawning(e *entity.Entity, _ *tick.Level, why Reason) bool {
	g.came = append(g.came, e)
	g.why[why]++
	return g.check == nil || g.check(e)
}

func (b *lab) visitorsAsk(check func(*entity.Entity) bool) *visitorGuests {
	g := &visitorGuests{why: map[Reason]int{}, check: check}
	b.env.Listener = g
	return g
}

func (b *lab) visitorsLeave() {
	for _, e := range slices.Collect(b.level.Ents.(*entity.Index).All()) {
		if !isPlayer(e) {
			b.exit(e, entity.Discarded)
		}
	}
	b.sweep(nil)
}

// visitorTries lets one kind of visitors try to come so many times, and returns who came each time that somebody did.
func (b *lab) visitorTries(tries int, come func(*room)) (groups [][]*entity.Entity) {
	r := b.rooms[b.level.Index]
	b.look(r)
	for range tries {
		g := b.visitorsAsk(nil)
		if come(r); len(g.came) > 0 {
			groups = append(groups, g.came)
		}
		b.visitorsLeave()
	}
	return groups
}

func TestPhantomsCome(t *testing.T) {
	const tries = 2000
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{darkness: night})
		b.setPlace(p.Entity, geom.Vec3{X: 5.5, Y: 70, Z: -7.5}, geom.Rot{})
		for _, c := range []struct {
			difficulty uint8
			rested     int64
			share      float64
		}{{easy, 1 << 50, .25}, {normal, 1 << 50, .5}, {hard, 1 << 50, .75}, {hard, 96000, .1875}, {hard, 144000, .375}, {hard, 72000, 0}, {hard, 0, 0}} {
			b.rules.difficulty = c.difficulty
			b.env.Rested = func(*Player) int64 { return c.rested }
			groups := b.visitorTries(tries, b.phantomsCome)
			if got := float64(len(groups)) / tries; math.Abs(got-c.share) > .05 {
				t.Errorf("%s: with difficulty %d after %d ticks %.3f of the tries succeed, want %.3f", v, c.difficulty, c.rested, got, c.share)
			}
			sizes := map[int]bool{}
			low, high := 1000., 0.
			for _, g := range groups {
				sizes[len(g)] = true
				for _, e := range g {
					at := e.Body.Pos
					equal(t, "together", at, g[0].Body.Pos)
					low, high = min(low, at.Y-70), max(high, at.Y-70)
					if b.data.Entities[e.Type].Key != "minecraft:phantom" || max(math.Abs(at.X-5.5), math.Abs(at.Z+7.5)) > 10 {
						t.Fatalf("%s: %s at %v", v, b.data.Entities[e.Type].Key, at)
					}
				}
			}
			if len(groups) > 0 && (len(sizes) != int(c.difficulty)+1 || sizes[0] || sizes[int(c.difficulty)+2] || low != 20 || high != 34) {
				t.Errorf("%s: groups %v from %v to %v blocks above with difficulty %d", v, sizes, low, high, c.difficulty)
			}
		}
	}
}

// TestPhantomsForThoseWhoAreGone has a listener that sends all players away as soon as the first one gets a phantom.
func TestPhantomsForThoseWhoAreGone(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{darkness: night})
	b.rules.difficulty = hard
	b.env.Rested = func(*Player) int64 { return 1 << 50 }
	r, groups := b.rooms[0], 0
	leave := func() {
		for _, p := range slices.Clone(r.players) {
			b.Leave(p)
		}
	}
	b.look(r)
	for range 50 {
		leave()
		b.join("Anna", 0.5, 64, 0.5)
		b.join("Bela", 0.5, 64, 0.5)
		g := b.visitorsAsk(func(*entity.Entity) bool { leave(); return true })
		if b.phantomsCome(r); len(g.came) > 0 {
			groups++
			equal(t, "phantoms", g.why[Naturally], len(g.came))
			for _, e := range g.came {
				equal(t, "place", e.Body.Pos, g.came[0].Body.Pos)
			}
		}
		b.visitorsLeave()
	}
	equal(t, "groups", groups > 20, true)
}

func TestPhantomsStayAway(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{darkness: night})
		b.rules.difficulty = hard
		b.env.Rested = func(*Player) int64 { return 1 << 50 }
		tries := func(*Player) bool { return len(b.visitorTries(50, b.phantomsCome)) > 0 }
		b.env.Sea = func(*tick.Level) int32 { return 65 }
		equal(t, v+": where the sea is higher", tries(p), false)
		b.env.Sea = nil
		b.visitorChecks(p, map[string]func(*lab, *Player){
			"":                           func(*lab, *Player) {},
			"on a rainy day":             func(b *lab, _ *Player) { b.env.Sky = &testSky{raining: true, darkness: sunset - 1} },
			"at dusk":                    func(b *lab, _ *Player) { b.env.Sky = &testSky{darkness: sunset} },
			"where they may not":         func(b *lab, _ *Player) { b.rules.off["minecraft:spawn_phantoms"] = true },
			"where nothing may":          func(b *lab, _ *Player) { b.rules.off["minecraft:spawn_mobs"] = true },
			"where no monsters may":      func(b *lab, _ *Player) { b.rules.off["minecraft:spawn_monsters"] = true },
			"in a peaceful world":        func(b *lab, _ *Player) { b.rules.difficulty = peaceful },
			"without a mind":             func(b *lab, _ *Player) { b.mindless("phantom") },
			"when nobody counts":         func(b *lab, _ *Player) { b.env.Rested = nil },
			"from spectators":            func(b *lab, p *Player) { b.SetMode(p, Spectator) },
			"from those a plugin hides":  func(_ *lab, p *Player) { p.Unnoticed = true },
			"from the dead":              func(_ *lab, p *Player) { p.Health = 0 },
			"from players under the sea": func(b *lab, p *Player) { b.setPlace(p.Entity, geom.Vec3{X: .5, Y: 62, Z: .5}, geom.Rot{}) },
			"to the shore":               func(b *lab, p *Player) { b.setPlace(p.Entity, geom.Vec3{X: .5, Y: 63, Z: .5}, geom.Rot{}) },
			"from players in a cave":     func(b *lab, _ *Player) { b.visitorRoof(64) },
			"where it is full":           func(b *lab, _ *Player) { b.place(-12, 84, -12, 12, 99, 12, "stone") },
			"under water":                func(b *lab, _ *Player) { b.place(-12, 84, -12, 12, 99, 12, "water") },
			"where nothing moves": func(b *lab, _ *Player) {
				for c := range b.level.Blocks.(*world.World).All() {
					c.Status = world.Partial
				}
			},
		}, tries, "", "at dusk", "to the shore")
	}
}

// visitorRoof takes the light of the sky away from a section of all chunks.
func (b *lab) visitorRoof(y int32) {
	for c := range b.level.Blocks.(*world.World).All() {
		if err := c.SetLevels(world.Sky, int(y-c.Dim.MinY)>>4+1, world.Uniform(false)); err != nil {
			b.t.Fatal(err)
		}
	}
}

func TestPatrolsCome(t *testing.T) {
	const tries = 1000
	for _, v := range versions {
		sky := &testSky{day: 120000}
		b, p := newVisitorLab(t, v, sky)
		b.setPlace(p.Entity, geom.Vec3{X: 5.5, Y: 64, Z: -7.5}, geom.Rot{})
		for _, c := range []struct {
			difficulty uint8
			day, lived int64
			size       int
		}{{easy, 120000, 0, 2}, {normal, 120000, 0, 3}, {hard, 120000, 0, 4}, {hard, 1536000, 3600000, 8}} {
			b.rules.difficulty, sky.day = c.difficulty, c.day
			for x := range b.level.Blocks.(*world.World).All() {
				x.Inhabited = c.lived
			}
			groups := b.visitorTries(tries, b.patrolsCome)
			if got := float64(len(groups)) / tries; math.Abs(got-.2) > .06 {
				t.Errorf("%s: %.3f of the tries succeed, want a fifth", v, got)
			}
			low, high, sides := 1000., 0., map[[2]bool]bool{}
			for _, g := range groups {
				equal(t, v+": pillagers", len(g), c.size)
				goal := RaiderOf(g[0]).Goal
				for i, e := range g {
					x, at := RaiderOf(e), e.Body.Pos
					equal(t, "is the captain", x.Leads, i == 0)
					equal(t, "is on patrol", x.Patrols && x.Goal == goal, true)
					if b.data.Entities[e.Type].Key != "minecraft:pillager" || at.Y != 64 {
						t.Fatalf("%s: %s at %v", v, b.data.Entities[e.Type].Key, at)
					}
					dx, dz := math.Abs(at.X-5.5), math.Abs(at.Z+7.5)
					if i == 0 {
						low, high, sides[[2]bool{at.X > 5.5, at.Z > -7.5}] = min(low, dx, dz), max(high, dx, dz), true
						if to := middle(*goal); max(math.Abs(to.X-at.X), math.Abs(to.Z-at.Z)) > patrolsGoal {
							t.Errorf("%s: goes from %v to %v", v, at, to)
						}
					} else if last := g[i-1].Body.Pos; max(math.Abs(last.X-at.X), math.Abs(last.Z-at.Z)) > 4 {
						t.Errorf("%s: one is at %v and the next at %v", v, last, at)
					}
				}
			}
			if low != 24 || high != 47 || len(sides) != 4 {
				t.Errorf("%s: captains appear from %v to %v blocks away on %d of 4 sides", v, low, high, len(sides))
			}
		}
	}
}

func TestPatrolsStayAway(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{day: 120000})
		tries := func(*Player) bool { return len(b.visitorTries(100, b.patrolsCome)) > 0 }
		b.visitorChecks(p, map[string]func(*lab, *Player){
			"":                        func(*lab, *Player) {},
			"in a young world":        func(b *lab, _ *Player) { b.env.Sky = &testSky{day: 119999} },
			"by night":                func(b *lab, _ *Player) { b.env.Sky = &testSky{day: 120000, darkness: sunset} },
			"to mushrooms":            func(b *lab, _ *Player) { b.visitorBiome("mushroom_fields") },
			"where they may not":      func(b *lab, _ *Player) { b.rules.off["minecraft:spawn_patrols"] = true },
			"where nothing may":       func(b *lab, _ *Player) { b.rules.off["minecraft:spawn_mobs"] = true },
			"where no monsters may":   func(b *lab, _ *Player) { b.rules.off["minecraft:spawn_monsters"] = true },
			"in a peaceful world":     func(b *lab, _ *Player) { b.rules.difficulty = peaceful },
			"without a mind":          func(b *lab, _ *Player) { b.mindless("pillager") },
			"to spectators":           func(b *lab, p *Player) { b.SetMode(p, Spectator) },
			"to those a plugin hides": func(_ *lab, p *Player) { p.Unnoticed = true },
			"to nobody":               func(b *lab, p *Player) { b.Leave(p) },
			"to the dead":             func(_ *lab, p *Player) { p.Health = 0 },
			"over water":              func(b *lab, _ *Player) { b.place(-112, 63, -112, 111, 63, 111, "water") },
			"where lamps are bright":  func(b *lab, _ *Player) { b.visitorLamps(9) },
			"to the end of the world": func(b *lab, p *Player) {
				b.setPlace(p.Entity, geom.Vec3{X: 111 + 46.5, Y: 64, Z: .5}, geom.Rot{})
			},
		}, tries, "")
	}
}

// visitorLamps gives all chunks the same light of blocks.
func (b *lab) visitorLamps(level uint8) {
	var all world.Levels
	for i := range world.Volume {
		all.Set(i, level)
	}
	for c := range b.level.Blocks.(*world.World).All() {
		for i := range c.Sec {
			if err := c.SetLevels(world.Glow, i, &all); err != nil {
				b.t.Fatal(err)
			}
		}
	}
}

func TestPatrolsKeepAwayFromVillages(t *testing.T) {
	b, p := newVisitorLab(t, "26.4.1", &testSky{day: 120000})
	village := true
	b.env.Village = func(l *tick.Level, at geom.BlockPos, reach int32) bool {
		equal(t, "level", l, b.level)
		equal(t, "place", at, blockAt(p.Body.Pos))
		equal(t, "sections", reach, int32(2))
		return village
	}
	equal(t, "patrols in a village", len(b.visitorTries(100, b.patrolsCome)), 0)
	village = false
	equal(t, "patrols elsewhere", len(b.visitorTries(100, b.patrolsCome)) > 0, true)
}

func TestPatrolsOnOtherGround(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{day: 120000})
	b.visitorLamps(8)
	b.place(-112, 64, -112, 111, 64, 111, "white_carpet")
	b.place(-112, 70, -112, 111, 70, 111, "oak_leaves")
	groups := b.visitorTries(100, b.patrolsCome)
	equal(t, "patrols on carpets", len(groups) > 0, true)
	for _, g := range groups {
		near(t, "height", g[0].Body.Pos.Y, 64.0625)
	}
	b.place(-112, 66, -112, 111, 66, 111, "oak_leaves")
	equal(t, "patrols between carpets and leaves", len(b.visitorTries(100, b.patrolsCome)), 0)
	b.place(-112, 66, -112, 111, 66, 111, "air")
	b.place(-112, 64, -112, 111, 64, 111, "rail")
	equal(t, "patrols on rails", len(b.visitorTries(100, b.patrolsCome)), 0)
	b.place(-112, 64, -112, 111, 64, 111, "air")
	b.place(-112, 65, -112, 111, 65, 111, "oak_leaves")
	equal(t, "patrols without room", len(b.visitorTries(100, b.patrolsCome)), 0)
}

func TestPatrolsWithoutACaptain(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{day: 120000})
	r := b.rooms[0]
	b.look(r)
	g := b.visitorsAsk(func(*entity.Entity) bool { return false })
	for range 100 {
		b.patrolsCome(r)
	}
	if n := len(g.came); n == 0 || n > 40 {
		t.Errorf("%d pillagers were refused in 100 tries, want only captains", n)
	}
	equal(t, "pillagers", len(b.of("pillager")), 0)
	b.rules.difficulty = hard
	groups := 0
	for range 100 {
		g = b.visitorsAsk(func(e *entity.Entity) bool { return len(g.came) != 2 })
		if b.patrolsCome(r); len(g.came) > 0 {
			groups++
			equal(t, "asked for", len(g.came), 4)
			equal(t, "those that are left", len(b.of("pillager")), 3)
			equal(t, "for patrols", g.why[Visiting], 4)
		}
		b.visitorsLeave()
	}
	equal(t, "patrols", groups > 0, true)
}

func TestTraderIsPatient(t *testing.T) {
	b, p := newVisitorLab(t, "26.4.1", &testSky{})
	r := b.rooms[0]
	b.mindless("wandering_trader")
	x := &arrivals{arrivalMinute, arrivalEvery, arrivalFirst}
	pass := func(ticks int) {
		for range ticks {
			b.awaitTrader(r, x)
		}
	}
	pass(23999)
	equal(t, "chance on the first day", x.chance, int32(25))
	for _, want := range []int32{50, 75, 75, 75} {
		pass(1)
		equal(t, "chance for the next time", x.chance, want)
		pass(23999)
	}
	pass(1)
	b.rules.off["minecraft:spawn_wandering_traders"] = true
	pass(12000)
	equal(t, "time that is left while traders may not come", x.left, int32(24000))
	delete(b.rules.off, "minecraft:spawn_wandering_traders")
	b.rules.off["minecraft:spawn_mobs"] = true
	x.chance = 25
	pass(24000)
	equal(t, "chance where nothing may come", *x, arrivals{1200, 24000, 25})
	delete(b.rules.off, "minecraft:spawn_mobs")
	for range 200 {
		x.minute, x.left, x.chance = 1, arrivalMinute, 75
		pass(1)
		equal(t, "chance when nobody can come", x.chance, int32(75))
	}
	b.Leave(p)
	x.chance = 100
	pass(24000)
	equal(t, "chance when nobody is there", x.chance, int32(25))
}

func TestTraderComesNowAndThen(t *testing.T) {
	const tries = 12000
	b, _ := newVisitorLab(t, "26.4.1", &testSky{})
	r := b.rooms[0]
	for chance, share := range map[int32]float64{25: .025, 50: .05, 75: .075} {
		came := 0
		for range tries {
			x := arrivals{1, arrivalMinute, chance}
			b.awaitTrader(r, &x)
			if n := len(b.of("wandering_trader")); n > 0 {
				came++
				equal(t, "chance afterwards", x.chance, int32(25))
				b.visitorsLeave()
			}
		}
		if got := float64(came) / tries; math.Abs(got-share) > .012 {
			t.Errorf("with a chance of %d a trader came in %.3f of the tries, want %.3f", chance, got, share)
		}
	}
}

type visitorLlama struct{ owner entity.UUID }

func (*visitorLlama) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*visitorLlama) save(*Entities, *nbt.Compound)                 {}
func (*visitorLlama) show(*Entities, *entity.Entity)                {}
func (*visitorLlama) rereads(*Entities, nature)                     {}
func (x *visitorLlama) belongsTo(trader entity.UUID)                { x.owner = trader }

func TestTraderArrives(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{})
		r := b.rooms[0]
		b.setPlace(p.Entity, geom.Vec3{X: 5.5, Y: 64, Z: -7.5}, geom.Rot{})
		b.teach("trader_llama", &species{costs: path.Plain, nature: func() nature { return &visitorLlama{} }})
		low, high := [2]float64{}, [2]float64{}
		for range 600 {
			g := b.visitorsAsk(nil)
			equal(t, "comes", b.traderArrives(r, p), true)
			equal(t, v+": trader and llamas", len(g.came), 3)
			equal(t, "reasons", g.why[Naturally], 3)
			trader := g.came[0]
			at, saved := trader.Body.Pos, b.Save(trader)
			equal(t, "height", at.Y, 64.)
			low[0], high[0] = min(low[0], at.X-5.5, at.Z+7.5), max(high[0], at.X-5.5, at.Z+7.5)
			stays, _ := saved.Int32("DespawnDelay")
			equal(t, "ticks until it leaves", stays, int32(48000))
			goal, _ := saved.Get("wander_target")
			equal(t, "goal", [3]int32(goal.([]int32)), [3]int32{5, 64, -8})
			home, _ := saved.Get("home_pos")
			equal(t, "home", [3]int32(home.([]int32)), [3]int32{5, 64, -8})
			equal(t, "blocks around it", number(saved, "home_radius", 0), int32(16))
			for _, e := range g.came[1:] {
				equal(t, "type", b.data.Entities[e.Type].Key, key.Key("minecraft:trader_llama"))
				equal(t, "holder", b.HolderOf(e), trader)
				equal(t, "trader of a llama", e.Logic.(*Mob).Nature.(*visitorLlama).owner, trader.UUID)
				d := geom.Vec3{X: e.Body.Pos.X - at.X, Z: e.Body.Pos.Z - at.Z}
				low[1], high[1] = min(low[1], d.X, d.Z), max(high[1], d.X, d.Z)
			}
			b.visitorsLeave()
		}
		equal(t, v+": blocks to a trader", [2]float64{low[0], high[0]}, [2]float64{-48, 47})
		equal(t, v+": blocks to a llama", [2]float64{low[1], high[1]}, [2]float64{-4, 3})
	}
}

func TestTraderLeadsItsLlamas(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{})
		equal(t, "comes", b.traderArrives(b.rooms[0], p), true)
		b.pass(100)
		trader, llamas := b.of("wandering_trader"), b.of("trader_llama")
		equal(t, v+": trader and llamas", [2]int{len(trader), len(llamas)}, [2]int{1, 2})
		for _, e := range llamas {
			equal(t, "holder", b.HolderOf(e), trader[0])
		}
		equal(t, "leads on the ground", b.dropped()["minecraft:lead"], int32(0))
	}
}

func TestTraderGoesToABell(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{})
		r := b.rooms[0]
		b.place(40, 70, 40, 40, 70, 40, "bell") // too far away, 57 blocks
		equal(t, "goal without a bell", b.arrivalGoal(r, p), geom.BlockPos{Y: 64})
		b.place(-48, 64, 0, -48, 64, 0, "bell[facing=east]")
		equal(t, "goal", b.arrivalGoal(r, p), geom.BlockPos{X: -48, Y: 64})
		b.place(0, 30, 17, 0, 30, 17, "bell")
		equal(t, "closer goal", b.arrivalGoal(r, p), geom.BlockPos{Y: 30, Z: 17})
		b.traderArrives(r, p)
		goal, _ := b.Save(b.of("wandering_trader")[0]).Get("wander_target")
		equal(t, "where it goes", [3]int32(goal.([]int32)), [3]int32{0, 30, 17})
	}
}

func TestTraderStaysAway(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{})
		tries := func(p *Player) bool { return b.traderArrives(b.rooms[0], p) }
		b.visitorChecks(p, map[string]func(*lab, *Player){
			"":               func(*lab, *Player) {},
			"to peace":       func(b *lab, _ *Player) { b.rules.difficulty = peaceful },
			"by night":       func(b *lab, _ *Player) { b.env.Sky = &testSky{darkness: night} },
			"to nothing":     func(b *lab, _ *Player) { b.visitorBiome("the_void") },
			"without a mind": func(b *lab, _ *Player) { b.mindless("wandering_trader") },
			"over water":     func(b *lab, _ *Player) { b.place(-112, 63, -112, 111, 63, 111, "water") },
			"onto trees":     func(b *lab, _ *Player) { b.place(-112, 70, -112, 111, 70, 111, "oak_leaves") },
		}, tries, "", "to peace", "by night")
	}
}

func TestTraderAndThoseWhoMind(t *testing.T) {
	b, p := newVisitorLab(t, "26.4.1", &testSky{})
	r := b.rooms[0]
	is := func(e *entity.Entity, name string) bool { return e.Type == b.Types.ID(key.MC(name)) }
	g := b.visitorsAsk(func(e *entity.Entity) bool { return !is(e, "wandering_trader") })
	equal(t, "comes although it was refused", b.traderArrives(r, p), false)
	equal(t, "asked for", len(g.came), 1)

	g = b.visitorsAsk(func(e *entity.Entity) bool { return len(g.came) != 2 })
	equal(t, "comes", b.traderArrives(r, p), true)
	equal(t, "asked for", len(g.came), 3)
	equal(t, "llamas when one was refused", len(b.of("trader_llama")), 1)
	equal(t, "holder of the other", b.HolderOf(g.came[2]), g.came[0])
	b.visitorsLeave()

	g = b.visitorsAsk(func(e *entity.Entity) bool {
		if is(e, "trader_llama") {
			b.exit(g.came[0], entity.Discarded)
		}
		return true
	})
	b.traderArrives(r, p)
	b.sweep(nil)
	equal(t, "asked for", len(g.came), 2)
	equal(t, "traders", len(b.of("wandering_trader")), 0)
	equal(t, "holder", b.HolderOf(g.came[1]) == nil, true)
	b.visitorsLeave()

	b.mindless("trader_llama")
	g = b.visitorsAsk(nil)
	b.traderArrives(r, p)
	equal(t, "comes alone while llamas have no mind", len(g.came), 1)
}

// TestTraderOnACliff has no llama on hot ground, or so far above or below that its lead would pull or break.
func TestTraderOnACliff(t *testing.T) {
	b, p := newVisitorLab(t, "26.4.1", &testSky{})
	for x := int32(-112); x < 112; x += 4 {
		b.place(x, 64, -112, x+1, 74, 111, "stone")
		b.place(x+2, 63, -112, x+2, 63, 111, "magma_block")
	}
	llamas := 0
	for range 200 {
		g := b.visitorsAsk(nil)
		b.traderArrives(b.rooms[0], p)
		for _, e := range g.came[1:] {
			llamas++
			if d := math.Sqrt(between(e.Body.Pos, g.came[0].Body.Pos)); d > 6 {
				t.Errorf("a llama stands %.1f blocks from its trader", d)
			}
			ground, _ := b.level.Blocks.Get(blockAt(plus(e.Body.Pos, geom.Vec3{Y: -1})))
			equal(t, "a llama stands on magma", b.data.BlockOf(ground).Key == "minecraft:magma_block", false)
		}
		b.visitorsLeave()
	}
	equal(t, "llamas", llamas > 300, true)
}

func TestVisitorsWaitForTheirTime(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{darkness: night})
	b.rules.off["minecraft:spawn_wandering_traders"] = true
	b.rules.difficulty = hard
	asked := 0
	b.env.Rested = func(*Player) int64 { asked++; return 0 }
	b.pass(1)
	b.tickVisitors(nil)
	last := [2]int{}
	short, long := [2]int{1 << 30, 1 << 30}, [2]int{}
	for now := 1; now <= 400000; now++ {
		was := b.visits[0]
		asked = 0
		b.tickVisitors(nil)
		is := b.visits[0]
		for i, again := range [2]bool{is.phantoms > was.phantoms, is.patrol > was.patrol} {
			if again {
				if last[i] > 0 {
					short[i], long[i] = min(short[i], now-last[i]), max(long[i], now-last[i])
				}
				last[i] = now
			}
		}
		if asked > 0 && last[0] != now {
			t.Fatalf("phantoms come %d ticks too early", is.phantoms)
		}
	}
	if short[0] < 1200 || short[0] > 1260 || long[0] > 2400 || long[0] < 2340 {
		t.Errorf("phantoms try after %d to %d ticks", short[0], long[0])
	}
	if short[1] < 12000 || short[1] > 12400 || long[1] > 13199 || long[1] < 12800 {
		t.Errorf("patrols try after %d to %d ticks", short[1], long[1])
	}
}

func TestVisitorsKnowTheirWorlds(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{})
	nether := b.addLevel("minecraft:the_nether", 1)
	b.tickVisitors(nil)
	equal(t, "levels", len(b.visits), 1)
	b.visits[0].trader.chance = 75
	b.tickVisitors(nil)
	equal(t, "chance", b.visits[0].trader, arrivals{1198, 24000, 75})
	other := *b.level
	other.Index = 2
	b.AddLevel(&other)
	b.tickVisitors(nil)
	equal(t, "another world", b.visits[2].trader, arrivals{1199, 24000, 25})
	copied := b.addLevel("minecraft:the_overworld_again", 3)
	copied.Dim.Type = b.level.Dim.Type
	b.visits = slices.Delete(b.visits, 2, 3)
	for _, one := range []bool{true, false} {
		b.env.Visited = func(l *tick.Level) bool { return !one || l != copied }
		b.tickVisitors(nil)
		equal(t, "visitors of a second world of this kind", len(b.visits) > 3, !one)
		equal(t, "a trader to save there", b.SaveTrader(copied) != nil, !one)
	}
	b.env.Visited = nil
	b.RemoveLevel(copied)
	usual := b.level.Dim.Type
	b.level.Dim.Type = nether.Dim.Type
	equal(t, "a trader to save in an overworld with a type of its own", b.SaveTrader(b.level) != nil, true)
	b.level.Dim.Type = usual
	b.RemoveLevel(nether)
	gone := weak.Make(b.rooms[2])
	b.RemoveLevel(&other)
	b.tickVisitors(nil)
	runtime.GC()
	equal(t, "a world that is gone is still kept", gone.Value() != nil, false)
	equal(t, "allocations of a tick", testing.AllocsPerRun(500, func() { b.tickVisitors(nil) }), 0.)
}

func TestTradersComeOnTimeAfterARestart(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{})
	equal(t, "in a new world", nbt.Format(b.SaveTrader(b.level)), "{spawn_chance:25,spawn_delay:24000}")
	b.LoadTrader(b.level, nbt.NewCompound().Put("spawn_delay", int32(2400)).Put("spawn_chance", int32(50)))
	b.rules.off["minecraft:spawn_mobs"] = true
	for range arrivalMinute {
		b.tickVisitors(nil)
	}
	equal(t, "a minute later", nbt.Format(b.SaveTrader(b.level)), "{spawn_chance:50,spawn_delay:1200}")
	b.LoadTrader(b.level, nil)
	equal(t, "in the next world", b.visits[0].trader, arrivals{arrivalMinute, 24000, 25})
	nether := b.addLevel("minecraft:the_nether", 1)
	b.LoadTrader(nether, nil)
	equal(t, "in the Nether", b.SaveTrader(nether) == nil && len(b.visits) == 1, true)
}

func TestVisitedPlayers(t *testing.T) {
	b, p := newVisitorLab(t, "26.4.1", &testSky{})
	r := b.rooms[0]
	q, _ := b.join("Bela", 3.5, 64, .5)
	dead, _ := b.join("Cleo", 4.5, 64, .5)
	dead.Health = 0
	count := map[*Player]int{}
	for range 1000 {
		count[b.visitorHost(r)]++
	}
	if count[dead] > 0 || count[nil] > 0 || count[p] < 400 || count[q] < 400 {
		t.Errorf("chosen %d and %d times, the dead %d times", count[p], count[q], count[dead])
	}
}
