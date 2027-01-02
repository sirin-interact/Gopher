package blocks

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func farm(t *testing.T) *scene {
	s := newScene(t)
	s.random = true
	s.rules["minecraft:random_tick_speed"] = 30 // ten times as fast as usual
	s.fill(p3(-12, 0, -12), p3(12, 0, 12), "dirt")
	return s
}

func TestFarm(t *testing.T) {
	s := farm(t)
	s.fill(p3(-4, 0, -4), p3(4, 0, 4), "farmland")
	s.raw(p3(0, 0, 0), "water")
	for x := int32(-4); x <= 4; x += 2 {
		s.fill(p3(x, 1, -4), p3(x, 1, 4), "wheat")
	}
	s.raw(p3(0, 1, 0), "air")
	ripe := func() (n int) {
		for x := int32(-4); x <= 4; x += 2 {
			for z := int32(-4); z <= 4; z++ {
				if s.name(p3(x, 1, z)) == "wheat" && fullyGrown(s.l, p3(x, 1, z), s.l.get(p3(x, 1, z))) {
					n++
				}
			}
		}
		return n
	}
	s.until(60000, "a ripe field", func() bool { return ripe() >= 40 })
	s.expect(p3(4, 0, 4), "farmland[moisture=7]")
	s.expect(p3(1, 0, 1), "farmland[moisture=7]")
}

func TestDrySoilTurnsToDirt(t *testing.T) {
	s := farm(t)
	at := p3(0, 0, 0)
	s.put(at, "farmland[moisture=2]")
	s.until(60000, "dirt", func() bool { return s.name(at) == "dirt" })
	s.put(at, "farmland")
	s.put(p3(0, 1, 0), "stone")
	s.run(1)
	s.expect(at, "dirt")
	s.put(p3(0, 1, 0), "air")
	s.put(at, "farmland")
	cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
	s.b.Land(s.l.Level, at, cow, 0.4)
	s.expect(at, "farmland")
	s.b.Land(s.l.Level, at, cow, 2)
	s.expect(at, "dirt")
}

// TestFeetObeyTheSpawnProtection: since 26.3 who may not touch a block does not trample it, but beyond the border he does.
func TestFeetObeyTheSpawnProtection(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			who           string
			guest, beyond bool
		}{{"player", false, false}, {"player", true, false}, {"player", true, true}, {"cow", false, false}} {
			for _, soil := range []string{"farmland", "turtle_egg[eggs=4]"} {
				s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 1, 0)
				s.raw(p3(0, 0, 0), "sand")
				s.raw(at, soil)
				e := s.crowd.add(c.who, geom.Vec3{X: .5, Y: 2, Z: .5})
				if c.guest {
					s.crowd.guests = append(s.crowd.guests, e)
				}
				if c.beyond {
					s.l.ends = entity.Border{West: 100, North: 100, East: 200, South: 200}
				}
				for range 50 {
					s.b.Land(s.l.Level, at, e, 4)
					s.b.Step(s.l.Level, at, e)
				}
				want := c.guest && !c.beyond && d.Version.Protocol >= 777
				if got := s.l.get(at) == s.state(soil); got != want {
					t.Errorf("%s below a %s, guest %v, beyond the border %v, is left: %v", soil, c.who, c.guest, c.beyond, got)
				}
			}
		}
	})
}

func TestCropsNeedLightAndSoil(t *testing.T) {
	s := farm(t)
	at := p3(0, 1, 0)
	s.sky.dark = 11
	s.put(p3(5, 1, 5), "oak_sapling")
	s.put(p3(0, 0, 0), "farmland[moisture=7]")
	s.put(at, "wheat")
	s.run(2000)
	if s.b.table.Get(s.l.get(at), block.Age) == 0 {
		t.Error("wheat does not grow at night")
	}
	s.expect(p3(5, 1, 5), "oak_sapling[stage=0]")
	s.put(p3(0, 0, 0), "stone")
	s.expect(at, "air")
	// Without the sky there is not enough light to begin with.
	cave := sceneOf(t, s.data, "minecraft:the_nether")
	cave.fill(p3(-2, 0, -2), p3(2, 0, 2), "farmland")
	cave.put(at, "wheat")
	cave.put(p3(1, 1, 0), "stone")
	cave.expect(at, "air")
}

func TestMelonsBearFruit(t *testing.T) {
	s := farm(t)
	s.put(p3(0, 0, 0), "farmland[moisture=7]")
	s.fill(p3(3, 0, -3), p3(3, 0, 3), "ice")
	s.raw(p3(3, 0, 0), "water")
	at := p3(0, 1, 0)
	s.put(at, "melon_stem")
	s.until(400000, "a melon", func() bool { return s.name(at) == "attached_melon_stem" })
	side := s.b.table.Facing(s.l.get(at))
	s.expect(block.Next(at, side), "melon")
	s.put(block.Next(at, side), "air")
	s.expect(at, "melon_stem[age=7]")
}

func TestTallPlants(t *testing.T) {
	s := farm(t)
	s.put(p3(0, 0, 1), "water")
	s.put(p3(0, 1, 0), "sugar_cane")
	s.put(p3(5, -1, 5), "stone")
	s.put(p3(5, 0, 5), "sand")
	s.put(p3(5, 1, 5), "cactus")
	s.put(p3(9, 1, 9), "bamboo_sapling")
	s.until(200000, "cane, cactus and bamboo", func() bool {
		if s.name(p3(5, 2, 5)) == "cactus_flower" { // one in ten cacti ends with it
			s.raw(p3(5, 2, 5), "air")
		}
		return s.name(p3(0, 3, 0)) == "sugar_cane" && s.name(p3(5, 2, 5)) == "cactus" && s.name(p3(9, 10, 9)) == "bamboo"
	})
	s.expect(p3(0, 4, 0), "air")
	s.expect(p3(9, 1, 9), "bamboo")
	s.put(p3(0, 1, 0), "air")
	s.run(3)
	s.expect(p3(0, 3, 0), "air")
	s.put(p3(6, 1, 5), "stone")
	s.run(3)
	s.expect(p3(5, 1, 5), "air")
	s.expect(p3(5, 2, 5), "air")
	s.put(p3(9, 1, 9), "air")
	s.run(20)
	s.expect(p3(9, 10, 9), "air")
}

func TestKelpAndSeagrass(t *testing.T) {
	s := farm(t)
	s.fill(p3(0, 1, 0), p3(0, 10, 0), "water")
	s.put(p3(0, 1, 0), "kelp")
	s.until(60000, "kelp", func() bool { return s.name(p3(0, 4, 0)) == "kelp" })
	s.expect(p3(0, 1, 0), "kelp_plant")
	s.l.destroy(p3(0, 2, 0), true)
	s.run(5)
	s.expect(p3(0, 1, 0), "kelp")
	s.expect(p3(0, 4, 0), "water")
}

// TestAgingPlantsTellTheirNeighbours: what has lost its place falls when the block above gets older, and observers see it.
func TestAgingPlantsTellTheirNeighbours(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for plant, random := range map[string]func(*level, pos, state){"sugar_cane": randomCane, "cactus": randomCactus} {
			for high := int32(1); high <= 3; high++ {
				s := sceneOf(t, d, "minecraft:overworld")
				foot := p3(0, 1, 0)
				s.raw(p3(0, -1, 0), "stone")
				s.raw(p3(0, 0, 0), "sand")
				for y := range high {
					s.raw(block.Far(foot, geom.Up, y), plant)
				}
				s.raw(p3(1, 1, 0), "stone") // nobody has told the plant, and cane has no water at all
				top := block.Far(foot, geom.Up, high-1)
				random(s.l, top, s.l.get(top))
				s.run(5)
				if got, want := s.name(foot) == "air", high == 2; got != want {
					t.Errorf("the foot of %d %s falls: %v", high, plant, got)
				}
			}
		}
		for plant, grow := range map[string]func(*level, pos, state){"sugar_cane": randomCane, "oak_sapling": func(l *level, p pos, s state) { l.growSapling(p, s, nil) }} {
			s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 1, 0)
			s.fill(p3(0, 0, 0), p3(0, 0, 1), "dirt")
			s.raw(p3(1, 0, 0), "water")
			s.raw(at, plant)
			s.raw(p3(0, 1, 1), "observer[facing=north]")
			grow(s.l, at, s.l.get(at))
			s.run(3)
			if got := s.text(p3(0, 1, 1)); s.name(at) != plant || !strings.Contains(got, "powered=true") {
				t.Errorf("an observer beside an older %s: %s", plant, got)
			}
		}
	})
}

func TestGrassSpreadsAndDies(t *testing.T) {
	s := farm(t)
	s.put(p3(0, 0, 0), "grass_block")
	s.put(p3(3, 1, 0), "stone")
	s.until(60000, "grass around", func() bool { return s.name(p3(2, 0, 0)) == "grass_block" && s.name(p3(0, 0, 3)) == "grass_block" })
	s.run(500)
	s.expect(p3(3, 0, 0), "dirt")
	s.put(p3(0, 1, 0), "stone")
	s.until(60000, "dead grass", func() bool { return s.name(p3(0, 0, 0)) == "dirt" })
}

// TestGrassNeedsLightFromAbove: below each of these blocks grass stays and comes to dirt, or does neither. Seen on the official servers.
func TestGrassNeedsLightFromAbove(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for above, lives := range map[string]bool{
			"air": true, "glass": true, "oak_slab[type=top]": true, "oak_fence": true, "snow[layers=1]": true, "oak_slab[type=bottom]": false, "oak_stairs[half=bottom]": false,
			"oak_stairs[half=top]": true, "snow[layers=2]": false, "farmland": false, "stone": false, "water": false, "lava": false,
		} {
			s, at, beside := sceneOf(t, d, "minecraft:overworld"), p3(0, 5, 0), p3(1, 5, 0)
			for _, grass := range []string{"grass_block", "mycelium"} {
				s.raw(at, grass)
				s.raw(block.Next(at, geom.Up), above)
				randomGrass(s.l, at, s.l.get(at))
				if got := s.name(at) == grass; got != lives {
					t.Errorf("%s lives below %s: %v", grass, above, got)
				}
				s.raw(at, "dirt")
				s.raw(beside, grass)
				for range 400 {
					randomGrass(s.l, beside, s.l.get(beside))
				}
				if got := s.name(at) == grass; got != lives {
					t.Errorf("%s comes to dirt below %s: %v", grass, above, got)
				}
			}
		}
	})
}

func TestNyliumNeedsLightFromAbove(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sceneOf(t, d, "minecraft:the_nether"), p3(0, 5, 0)
		for above, lives := range map[string]bool{
			"air": true, "glass": true, "water": true, "lava": true, "oak_slab[type=top]": true, "oak_fence": true, "oak_slab[type=bottom,waterlogged=true]": false,
			"oak_slab[type=bottom]": false, "oak_stairs[half=bottom]": false, "stone": false,
		} {
			s.raw(at, "crimson_nylium")
			s.raw(block.Next(at, geom.Up), above)
			randomNylium(s.l, at, s.l.get(at))
			if got := s.name(at) == "crimson_nylium"; got != lives {
				t.Errorf("nylium lives below %s: %v", above, got)
			}
		}
	})
}

func TestLeavesDecay(t *testing.T) {
	s := farm(t)
	s.put(p3(0, 1, 0), "oak_log")
	for x := int32(1); x <= 8; x++ {
		s.put(p3(x, 1, 0), "oak_leaves")
	}
	s.run(10)
	for x := int32(1); x <= 8; x++ {
		if d := s.b.table.Get(s.l.get(p3(x, 1, 0)), block.Distance); d != int(min(x, 7)) {
			t.Errorf("leaves %d blocks from the log have distance %d", x, d)
		}
	}
	s.until(60000, "the far leaves gone", func() bool { return s.name(p3(7, 1, 0)) == "air" && s.name(p3(8, 1, 0)) == "air" })
	s.expect(p3(6, 1, 0), "oak_leaves")
	s.put(p3(0, 1, 0), "air")
	s.until(60000, "all leaves gone", func() bool { return s.name(p3(1, 1, 0)) == "air" })
}

// TestDropsOfWhatIsGone: a listener that hears of them breaks the block once more, if it is still there.
func TestDropsOfWhatIsGone(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 2)
	c := s.l.world.Column(at.Chunk())
	for i := range c.Sec {
		if err := c.SetLevels(world.Glow, i, world.Uniform(true)); err != nil {
			t.Fatal(err)
		}
	}
	for name, goes := range map[string]func(*level, pos, state){"snow": randomSnow, "oak_leaves[distance=7]": randomLeaves} {
		s.put(at, name)
		s.crowd.popped = 0
		s.crowd.hear = func() {
			s.crowd.hear = nil
			s.b.BreakAt(s.l.Level, at, true, nil)
		}
		if goes(s.l, at, s.l.get(at)); s.crowd.popped != 1 || s.name(at) != "air" {
			t.Errorf("%s leaves %d items and %s", name, s.crowd.popped, s.name(at))
		}
	}
}

// snowy makes the first chunk so cold that water freezes there.
func (s *scene) snowy() { s.climate(geom.ChunkPos{}, "minecraft:snowy_plains") }

// climate gives a chunk another biome.
func (s *scene) climate(at geom.ChunkPos, name key.Key) {
	c, biome := s.l.world.Column(at), s.data.ID("minecraft:worldgen/biome", name)
	for x := range int32(16) {
		for z := range int32(16) {
			for y := int32(-16); y < 80; y++ {
				c.SetBiome(at.X<<4|x, y, at.Z<<4|z, biome)
			}
		}
	}
}

func TestIceAndSnow(t *testing.T) {
	s := farm(t)
	s.snowy()
	s.put(p3(5, 0, 5), "water")
	s.sky.rain = true
	s.until(60000, "ice and snow", func() bool { return s.name(p3(5, 0, 5)) == "ice" && s.name(p3(2, 1, 2)) == "snow" })
	s.expect(p3(-3, 1, -3), "air")
	s.put(p3(2, 0, 2), "air")
	s.expect(p3(2, 1, 2), "air")
}

func TestCopperGetsOlder(t *testing.T) {
	s := farm(t)
	if s.b.agedness[s.b.table.Block(s.state("copper_block"))] != 1 || s.b.agedness[s.b.table.Block(s.state("oxidized_copper"))] != 4 {
		t.Fatal("the ages of copper are not known")
	}
	at := p3(0, 1, 0)
	s.put(at, "copper_block")
	s.until(400000, "exposed copper", func() bool { return s.name(at) == "exposed_copper" })
	p := s.player()
	p.stand(1.5, 1, 1.5, 0, 0)
	p.hold("iron_axe", 1)
	p.click(at, geom.Up)
	s.expect(at, "copper_block")
}

func TestCoralDies(t *testing.T) {
	s := farm(t)
	s.put(p3(0, 1, 0), "tube_coral[waterlogged=false]")
	s.run(110)
	s.expect(p3(0, 1, 0), "dead_tube_coral")
	s.put(p3(3, 1, 0), "tube_coral[waterlogged=true]")
	s.run(110)
	s.expect(p3(3, 1, 0), "tube_coral")
}

func TestBoneMeal(t *testing.T) {
	s := farm(t)
	p := s.player()
	p.stand(1.5, 1, 1.5, 0, 0)
	s.put(p3(0, 0, 0), "farmland")
	s.put(p3(0, 1, 0), "wheat")
	p.hold("bone_meal", 64)
	for range 10 {
		p.click(p3(0, 1, 0), geom.Up)
	}
	s.expect(p3(0, 1, 0), "wheat[age=7]")
	used := 64 - p.hands[0].Count
	if used < 2 || used > 4 {
		t.Errorf("%d pieces were used", used)
	}
	s.fill(p3(-8, 0, -8), p3(8, 0, 8), "grass_block")
	s.raw(p3(0, 1, 0), "air")
	p.click(p3(2, 0, 2), geom.Up)
	sprouts := 0
	for x := int32(-8); x <= 8; x++ {
		for z := int32(-8); z <= 8; z++ {
			if !s.l.air(p3(x, 1, z)) {
				sprouts++
			}
		}
	}
	if sprouts < 10 {
		t.Errorf("%d plants sprouted", sprouts)
	}
}

func TestDripstone(t *testing.T) {
	s := newScene(t)
	s.put(p3(0, 10, 0), "stone")
	for y := int32(9); y >= 7; y-- {
		s.put(p3(0, y, 0), "pointed_dripstone[vertical_direction=down]")
	}
	s.expect(p3(0, 9, 0), "pointed_dripstone[thickness=base]")
	s.expect(p3(0, 8, 0), "pointed_dripstone[thickness=frustum]")
	s.expect(p3(0, 7, 0), "pointed_dripstone[thickness=tip]")
	s.fill(p3(-2, 0, -2), p3(2, 0, 2), "stone")
	s.put(p3(0, 10, 0), "air")
	s.run(60)
	s.expect(p3(0, 9, 0), "air")
	s.expect(p3(0, 7, 0), "air")
}

func TestWorkersSkipOnlyWhatDoesNothing(t *testing.T) {
	// The same world with and without the shortcut of the workers has to end the same way.
	run := func(skip bool, over sky) string {
		s := farm(t)
		*s.sky = over
		if !skip {
			for i := range s.b.kinds {
				s.b.kinds[i].idle = nil
			}
		}
		s.put(p3(0, 0, 0), "grass_block")
		s.fill(p3(4, 0, 4), p3(6, 0, 6), "farmland")
		s.fill(p3(4, 1, 4), p3(6, 1, 6), "wheat[age=6]")
		s.fill(p3(-6, 1, -6), p3(-4, 1, -4), "oak_leaves[distance=7]")
		s.run(600)
		var all string
		for x := int32(-12); x <= 12; x++ {
			for z := int32(-12); z <= 12; z++ {
				all += s.name(p3(x, 0, z)) + s.name(p3(x, 1, z))
			}
		}
		return all
	}
	worlds := map[string]string{}
	for name, over := range map[string]sky{"day": {}, "dusk": {dark: 15 - plantLight}, "evening": {dark: 16 - plantLight}, "night": {dark: 11}} {
		if worlds[name] = run(true, over); worlds[name] != run(false, over) {
			t.Errorf("the shortcut changes the world, %s", name)
		}
	}
	if grown := strings.Count(worlds["dusk"], "grass_block"); grown < 2 || strings.Count(worlds["evening"], "grass_block") != 1 {
		t.Errorf("%d blocks of grass with just enough light, and %d with too little", grown, strings.Count(worlds["evening"], "grass_block"))
	}
}

// stubborn counts what would change, and lets nothing change.
type stubborn struct {
	Quiet
	asked int
}

func (x *stubborn) Becoming(Place, state, Reason, pos) bool {
	x.asked++
	return false
}

// TestIdleBlocksDoNothing: workers skip these blocks on rough land just where a random tick can change nothing.
func TestIdleBlocksDoNothing(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		x := &stubborn{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = x })
		r, low, high := dice(5), s.l.Dim.MinY, s.l.Dim.MinY+s.l.Dim.Height()-1
		ground := []string{"dirt", "dirt", "dirt", "stone", "grass_block", "mycelium", "crimson_nylium", "farmland[moisture=7]", "ice", "snow[layers=1]"}
		cover := []string{"air", "air", "glass", "stone", "water", "water[level=3]", "lava", "snow[layers=1]", "snow[layers=2]", "snow_block", "farmland", "oak_slab[type=bottom]", "oak_slab[type=top]", "oak_slab[type=top,waterlogged=true]"}
		idle, busy := map[string]int{}, map[string]int{}
		for round := range 6 {
			// Two chunks at the border of the loaded ones, from the floor of the world to its ceiling.
			from := p3(16*size-16, low, 0)
			for i := range 16 * 32 {
				x, z := from.X+int32(i&15), from.Z+int32(i>>4)
				for y := low; y <= high; y++ {
					list := ground
					if r.IntN(5) < round {
						list = cover
					}
					s.raw(p3(x, y, z), list[r.IntN(len(list))])
				}
			}
			for _, at := range []pos{from, block.Add(from, 0, 0, 16)} {
				for i := range s.l.world.Column(at.Chunk()).Sec {
					var lamps world.Levels
					for n := range world.Volume {
						lamps.Set(n, uint8(r.IntN(16)))
					}
					if err := s.l.world.Column(at.Chunk()).SetLevels(world.Glow, i, &lamps); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, s.sky.dark = range []uint8{15 - plantLight, 16 - plantLight} {
				for range 4000 {
					at := p3(from.X+r.Int32N(16), low+r.Int32N(high-low+1), from.Z+r.Int32N(32))
					state := s.l.get(at)
					k := s.l.kind(state)
					if k.random == nil || k.idle == nil {
						continue
					}
					x.asked = 0
					for tries := 0; x.asked == 0 && tries < 200; tries++ {
						k.random(s.l, at, state)
					}
					count := busy
					if k.idle(s.l, at, state) {
						count = idle
					}
					if count[s.name(at)]++; k.idle(s.l, at, state) != (x.asked == 0) {
						t.Fatalf("round %d, dark %d: %s at %v asks for %d changes", round, s.sky.dark, s.name(at), at, x.asked)
					}
				}
			}
		}
		for _, name := range []string{"grass_block", "mycelium", "crimson_nylium", "farmland", "ice", "snow"} {
			if idle[name] < 50 || busy[name] < 50 {
				t.Errorf("%s: %d idle places and %d others", name, idle[name], busy[name])
			}
		}
	})
}

// TestFairWeatherChangesNothing lets the weather work where the workers do not look for it. Where they do, it changes something.
func TestFairWeatherChangesNothing(t *testing.T) {
	for _, noFrost := range []bool{false, true} {
		for _, rain := range []bool{false, true} {
			s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.NoFrost = noFrost }) }).floor()
			s.snowy()
			s.climate(geom.ChunkPos{X: -1}, "minecraft:plains")
			s.sky.rain = rain
			s.fill(p3(-8, 0, 0), p3(8, 0, 8), "water")
			s.fill(p3(-8, 0, 9), p3(8, 0, 9), "cauldron")
			fair, foul, before := 0, 0, s.hash()
			for x := int32(-16); x < 16; x++ {
				for z := int32(0); z < 16; z++ {
					top := p3(x, s.l.world.Column(p3(x, 0, z).Chunk()).Height(world.MotionBlocking, x, z), z)
					if !s.l.fairWeather(top) {
						foul++
						under := block.Next(top, geom.Down)
						was, below := s.l.get(top), s.l.get(under)
						for tries := 0; s.l.get(top) == was && s.l.get(under) == below; tries++ {
							if s.l.weather(top); tries > 1000 {
								t.Fatalf("foul weather does nothing to %s, rain %v", s.name(under), rain)
							}
						}
						s.l.world.Set(top, was)
						s.l.world.Set(under, below)
						continue
					}
					fair++
					for range 50 {
						s.l.weather(top)
					}
				}
			}
			if s.hash() != before {
				t.Errorf("fair weather changes the world, rain %v, no frost %v", rain, noFrost)
			}
			// The shore freezes, rain fills cauldrons, and snow lies on the stone in the cold.
			if want := map[[2]bool]int{{false, false}: 25, {false, true}: 0, {true, false}: 208, {true, true}: 17}[[2]bool{rain, noFrost}]; foul != want {
				t.Errorf("%d fair and %d foul places, rain %v, no frost %v, want %d", fair, foul, rain, noFrost, want)
			}
		}
	}
}

func TestCopperDoorsStayWhole(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 2)
	top := p3(0, 2, 2)
	s.raw(at, "copper_door[half=lower]")
	s.raw(top, "copper_door[half=upper]")
	s.until(5000, "an older door", func() bool {
		randomCopper(s.l, top, s.l.get(top))
		if s.name(top) != "copper_door" {
			t.Fatal("the upper half gets older by itself")
		}
		randomCopper(s.l, at, s.l.get(at))
		return s.name(at) != "copper_door"
	})
	s.expect(at, "exposed_copper_door[half=lower]")
	s.expect(top, "exposed_copper_door[half=upper]")
	p := s.player()
	p.sneaking = true
	p.hold("iron_axe", 1)
	p.click(top, geom.North)
	s.expect(at, "copper_door[half=lower]")
	s.expect(top, "copper_door[half=upper]")
	if p.holds() != "1 iron_axe" {
		t.Errorf("%q is left of the axe", p.holds())
	}
	if len(s.crowd.dropped) != 0 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

func TestBoneMealOnBeetroots(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.raw(p3(0, 0, 0), "farmland")
	grown := 0
	for range 400 {
		s.raw(at, "beetroots[age=1]")
		feedCrop(s.l, at, s.l.get(at), nil)
		switch s.text(at) {
		case "beetroots[age=1]":
		case "beetroots[age=2]":
			grown++
		default:
			t.Fatalf("%s after one bone meal", s.text(at))
		}
	}
	if grown < 260 || grown > 340 {
		t.Errorf("bone meal helped %d of 400 times, want 3 of 4", grown)
	}
}

// feeds uses bone meal on the side of a block until it is taken, and reports whether that happened.
func (s *scene) feeds(at pos, tries int) bool {
	p := s.player()
	p.stand(float64(at.X)+.5, float64(at.Y), float64(at.Z)-1.5, 0, 0)
	p.hold("bone_meal", 64)
	for i := 0; i < tries && p.hands[0].Count == 64; i++ {
		p.click(at, geom.North)
	}
	return p.hands[0].Count < 64
}

func TestLoneSaplingsRefuseBoneMeal(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, kind := range []string{"oak_sapling", "spruce_sapling", "dark_oak_sapling", "pale_oak_sapling"} {
			if d.ID("minecraft:block", key.MC(kind)) == registry.None {
				continue
			}
			for plants := 1; plants <= 4; plants++ {
				s := sceneOf(t, d, "minecraft:overworld")
				s.fill(p3(-2, 0, -2), p3(3, 0, 3), "dirt")
				s.fill(p3(-2, 2, -2), p3(3, 2, 3), "stone") // no room for a tree
				for _, at := range []pos{p3(0, 1, 0), p3(1, 1, 0), p3(0, 1, 1), p3(1, 1, 1)}[:plants] {
					s.raw(at, kind)
				}
				want := plants == 4 || d.Version.Protocol < 777 || kind == "oak_sapling" || kind == "spruce_sapling"
				if got := s.feeds(p3(0, 1, 0), 3); got != want {
					t.Errorf("%d of %s take bone meal: %v", plants, kind, got)
				}
			}
		}
	})
}

func TestDryGrassBelowBlocksTakesBoneMeal(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, plant := range []string{"short_dry_grass", "tall_dry_grass", "sweet_berry_bush"} {
			for _, above := range []string{"air", "stone", "glass", "water"} {
				s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 1, 0)
				s.fill(p3(-2, 0, -2), p3(2, 0, 2), "dirt")
				s.raw(at, plant)
				s.raw(block.Next(at, geom.Up), above)
				if got, want := s.feeds(at, 1), above == "air" || d.Version.Protocol != 775; got != want {
					t.Errorf("%s below %s takes bone meal: %v", plant, above, got)
				}
			}
		}
	})
}

// TestSeaPicklesSpreadOnTheirReef: a sixth of the places within two blocks gets some, beside the first one or one block lower.
func TestSeaPicklesSpreadOnTheirReef(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		const rounds, places = 400, 12
		reef := "fire_coral_block"
		if d.ID("minecraft:block", key.MC(reef)) == registry.None {
			t.Skip("no reef in this version")
		}
		for y, most := range map[int32]float64{2: 0, 1: 0, 0: 1. / 6, -1: 1. / 6, -2: 0} {
			s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 5, 0)
			grown := 0
			for range rounds {
				s.fill(p3(-3, 2, -3), p3(3, 8, 3), "water")
				s.fill(p3(-3, 4+y, -3), p3(3, 4+y, 3), reef)
				s.raw(block.Next(at, geom.Down), reef)
				s.raw(at, "sea_pickle[pickles=1,waterlogged=true]")
				feedPickle(s.l, at, s.l.get(at), nil)
				s.expect(at, "sea_pickle[pickles=4,waterlogged=true]")
				for x := int32(-3); x <= 3; x++ {
					for z := int32(-3); z <= 3; z++ {
						if there := p3(x, 5+y, z); there != at && s.name(there) == "sea_pickle" {
							grown++
						}
					}
				}
			}
			if share := float64(grown) / rounds / places; share < most*.8 || share > most*1.2 {
				t.Errorf("%.3f of the places get pickles at height %d, want %.3f", share, y, most)
			}
		}
	})
}

func TestBoneMealOnNetherrack(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for above, turns := range map[string]bool{"air": true, "glass": true, "oak_slab[type=bottom]": true, "oak_stairs[half=bottom]": true, "water": false, "lava": false, "oak_leaves": false, "ice": false, "stone": false} {
			s, at := sceneOf(t, d, "minecraft:the_nether"), p3(0, 1, 0)
			s.raw(at, "netherrack")
			s.raw(p3(1, 1, 0), "crimson_nylium")
			s.raw(block.Next(at, geom.Up), above)
			p := s.player()
			p.stand(0.5, 1, -1.5, 0, 0)
			p.hold("bone_meal", 2)
			p.click(at, geom.North)
			if got := s.name(at) == "crimson_nylium"; got != turns || p.hands[0].Count != map[bool]int32{true: 1, false: 2}[turns] {
				t.Errorf("below %s it becomes nylium: %v, %d of 2 bone meal are left", above, got, p.hands[0].Count)
			}
		}
	})
}

// Nothing breaks because a neighbour is in a chunk that is not loaded.
func TestBlocksAtTheEdgeOfTheWorld(t *testing.T) {
	s := newScene(t)
	const edge = 16*size - 1
	s.fill(p3(edge-3, 0, 0), p3(edge, 0, 45), "stone")
	for z, text := range []string{
		"wall_torch[facing=west]", "ladder[facing=west]", "cobblestone_wall[east=low,west=none]", "oak_stairs[facing=east,shape=inner_left]",
		"vine[east=true]", "lever[face=wall,facing=west]", "redstone_wire[east=side,west=side]", "oak_fence[east=true]", "bell[attachment=single_wall,facing=east]",
	} {
		at := p3(edge, 1, int32(3*z))
		s.raw(at, text)
		s.put(block.Next(at, geom.West), "dirt")
		s.put(block.Next(at, geom.West), "air")
		s.put(block.Next(at, geom.Up), "dirt")
		if s.name(at) == "cobblestone_wall" {
			text = "cobblestone_wall[east=tall,west=none]" // it stays joined, and reaches up to the dirt
		}
		s.expect(at, text)
	}
	s.fill(p3(edge-2, 0, 35), p3(edge, 4, 35), "obsidian")
	s.fill(p3(edge-1, 1, 35), p3(edge, 3, 35), "nether_portal[axis=x]")
	s.raw(p3(edge-2, 2, 35), "stone")
	s.put(p3(edge-2, 2, 35), "obsidian")
	s.expect(p3(edge-1, 2, 35), "nether_portal")
	// What does not depend on the other chunk breaks as always.
	s.raw(p3(edge, 1, 40), "torch")
	s.put(p3(edge, 0, 40), "air")
	s.expect(p3(edge, 1, 40), "air")
}

// Commands put blocks where they could not stand, and portals into a frame one block after the other.
func TestCommandsPlaceWhatCannotStand(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(9, 5, 9), "torch")
	s.expect(p3(9, 5, 9), "torch")
	for x := int32(0); x < 4; x++ {
		for y := int32(1); y < 6; y++ {
			if x == 0 || x == 3 || y == 1 || y == 5 {
				s.put(p3(x, y, 0), "obsidian")
			}
		}
	}
	for x := int32(1); x < 3; x++ {
		for y := int32(2); y < 5; y++ {
			s.put(p3(x, y, 0), "nether_portal[axis=x]")
		}
	}
	for x := int32(1); x < 3; x++ {
		for y := int32(2); y < 5; y++ {
			s.expect(p3(x, y, 0), "nether_portal[axis=x]")
		}
	}
	s.put(p3(1, 5, 0), "air")
	s.expect(p3(2, 2, 0), "air")
}

func TestTurtleEggsCrackAtTheEndOfTheNight(t *testing.T) {
	const tries = 5000
	// cracks counts how often one of many random ticks cracks an egg.
	cracks := func(s *scene, time int64) (n int) {
		s.raw(p3(0, 0, 0), "sand")
		s.sky.time = time
		for range tries {
			s.raw(p3(0, 1, 0), "turtle_egg")
			if randomEggs(s.l, p3(0, 1, 0), s.l.get(p3(0, 1, 0))); s.l.get(p3(0, 1, 0)) != s.state("turtle_egg") {
				n++
			}
		}
		return n
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		for time, always := range map[int64]bool{12000: false, 21061: false, 21062: true, 21904: true, 21905: false, 24000 + 21062: true} {
			if n := cracks(s, time); always && n != tries || !always && (n == 0 || n > tries/100) {
				t.Errorf("%d of %d eggs crack at %d", n, tries, time)
			}
		}
		if d.ID("minecraft:timeline", "minecraft:day") == registry.None {
			return
		}
		for _, name := range []key.Key{"minecraft:the_nether", "minecraft:the_end"} {
			n, never := cracks(sceneOf(t, d, name), 21700), d.Version.Name == "1.21.11"
			if never != (n == 0) || n > tries/100 {
				t.Errorf("%d of %d eggs crack in %s", n, tries, name)
			}
		}
	})
}

// A dimension type of a data pack may name the day alone, in a list or by a tag.
func TestDaysOfDimensions(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for want, lines := range map[bool][]string{
			true:  {`"#minecraft:in_overworld"`, `"minecraft:day"`, `"day"`, `["minecraft:moon","minecraft:day"]`},
			false: {`"#minecraft:in_nether"`, `"minecraft:moon"`, `["minecraft:moon"]`, `null`},
		} {
			for _, v := range lines {
				if strings.Contains(v, "#") && d.ID("minecraft:timeline", "minecraft:day") == registry.None {
					continue
				}
				s := sceneOf(t, patched(d, map[string]string{"dimension_type/the_nether": `{"timelines":` + v + `}`}), "minecraft:the_nether")
				s.sky.time = 21500
				if open, known := s.l.flowering(p3(0, 1, 0)); open != want || known != want || s.l.creaks(p3(0, 1, 0)) != want {
					t.Errorf("%s: eyeblossoms are open: %t, %t", v, open, known)
				}
			}
		}
	})
}

// Measured: eggs on sand glitter whenever they change, but not by a command with the word strict.
func TestEggsOnSandGlitter(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		code, err := d.LevelEvent("PARTICLES_TURTLE_EGG_PLACEMENT")
		if err != nil {
			t.Skip("no such event")
		}
		for ground, times := range map[string]int{"sand": 3, "red_sand": 3, "suspicious_sand": 3, "stone": 0} {
			s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 2, 0)
			s.put(p3(0, 1, 0), ground)
			s.news.happens = nil
			p := s.player()
			p.stand(2.5, 1, 0.5, 90, 0)
			p.hold("turtle_egg", 1)
			p.click(p3(0, 1, 0), geom.Up)
			s.put(at, "turtle_egg[eggs=3]")
			s.put(at, "turtle_egg[eggs=3]")
			s.put(at, "turtle_egg[eggs=3,hatch=1]")
			s.b.Place(s.l.Level, at, s.written("turtle_egg[eggs=2]"), true)
			s.put(p3(0, 1, 0), "sand")
			if n := len(s.news.happens); n != times {
				t.Errorf("on %s: %d times, want %d", ground, n, times)
			}
			for _, e := range s.news.happens {
				if e.Code != code || e.Data != 15 || e.Pos != at {
					t.Errorf("on %s: %+v", ground, e)
				}
			}
		}
	})
}

// Measured: an egg that is dug away cracks. Everybody sees crumbs of the whole block, and once more when others stay, also the digger.
func TestDugEggsCrack(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, x := range []struct {
			block          string
			creative       bool
			cracks, crumbs int
		}{{"turtle_egg[eggs=3]", false, 1, 2}, {"turtle_egg[eggs=1]", false, 1, 0}, {"turtle_egg[eggs=3]", true, 0, 1}} {
			s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
			s.put(at, x.block)
			if s.b.sounds.TurtleBreak == registry.None {
				t.Skip("no such sound")
			}
			p := s.player()
			p.creative = x.creative
			s.news.sounds, s.news.happens, s.news.deaf = nil, nil, nil
			s.b.breakBy(p, at)
			cracks, crumbs, code := 0, 0, d.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"]
			for i, id := range s.news.sounds {
				if id == s.b.sounds.TurtleBreak && s.news.deaf[i] == 0 {
					cracks++
				}
			}
			for _, e := range s.news.happens {
				if e.Code == code && e.Data == int32(s.state("turtle_egg[eggs=3]")) {
					crumbs++
				}
			}
			if cracks != x.cracks || crumbs != x.crumbs {
				t.Errorf("%s, creative %v: %d cracks and %d crumbs", x.block, x.creative, cracks, crumbs)
			}
		}
	})
}
