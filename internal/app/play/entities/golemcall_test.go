package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// inHamlets runs a test in every version, by day and with a clock.
func inHamlets(t *testing.T, test func(t *testing.T, b *lab, now func() int64)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b := newPackLab(t, v, &testSky{day: 500})
			b.farmLand(3)
			now := func() int64 { return 50_000 + int64(b.clock) }
			b.env.Clock = func(*tick.Level) int64 { return now() }
			test(t, b, now)
		})
	}
}

// guarded is a villager that has slept a while ago and stays where it is.
func (b *lab) guarded(x, z float64, ago int64) (*entity.Entity, *Villager) {
	e, m, v := b.villager(x, z)
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
	v.Mind.Slept = b.now(b.level, e) - ago
	return e, v
}

func (b *lab) threat(name string, x, z float64) {
	_, m := b.put(name, x, 64, z)
	m.Still = true
}

func TestVillagersInPanicCallGolems(t *testing.T) {
	inHamlets(t, func(t *testing.T, b *lab, now func() int64) {
		var all []*Villager
		for i := range 3 {
			_, x := b.guarded(float64(i)+0.5, 0.5, 100)
			all = append(all, x)
		}
		b.threat("husk", 1.5, 6.5)
		var came []int64
		for len(came) < 3 && b.clock < 2000 {
			b.pass(1)
			for _, e := range b.of("iron_golem") {
				came = append(came, now())
				equal(t, "built by a player", e.Logic.(*Mob).Nature.(*IronGolem).Built, false)
				if at := e.Body.Pos; at.Y != 64 || at.X < -7 || at.X > 11 || at.Z < -8 || at.Z > 9 {
					t.Errorf("a golem appears at %v", at)
				}
				for _, x := range all {
					equal(t, "ticks that a villager remembers it", x.Mind.Golem, golemKnown)
				}
				b.exit(e, entity.Discarded)
			}
		}
		if len(came) != 3 || (came[0]-1)%golemAsks != 0 || came[1] != came[0]+golemKnown || came[2] != came[1]+golemKnown {
			t.Errorf("golems come at %v", came)
		}
	})
}

// guardedBy lets the villagers have time to see an iron golem before the husk comes.
func (b *lab) guardedBy(x, z float64) {
	b.exit(b.of("husk")[0], entity.Discarded)
	b.threat("iron_golem", x, z)
	b.pass(golemLooks)
	b.threat("husk", 1.5, 6.5)
}

func TestWhoCallsNoGolem(t *testing.T) {
	for _, c := range []struct {
		name  string
		comes bool
		set   func(b *lab)
	}{
		{"three", true, nil},
		{"four", true, func(b *lab) { b.guarded(3.5, 0.5, 100) }},
		{"one", false, func(b *lab) {
			for _, e := range b.of("villager")[:2] {
				b.exit(e, entity.Discarded)
			}
		}},
		{"two", false, func(b *lab) { b.exit(b.of("villager")[0], entity.Discarded) }},
		{"one is too far away", false, func(b *lab) { b.exit(b.of("villager")[0], entity.Discarded); b.guarded(18.5, 0.5, 100) }},
		{"one has not slept for a day", false, func(b *lab) { b.exit(b.of("villager")[0], entity.Discarded); b.guarded(0.5, 0.5, golemRested) }},
		{"one has never slept", false, func(b *lab) { b.of("villager")[0].Logic.(*Mob).Nature.(*Villager).Mind.Slept = 0 }},
		{"nothing to be afraid of", false, func(b *lab) { b.exit(b.of("husk")[0], entity.Discarded) }},
		{"a blow", true, func(b *lab) {
			b.exit(b.of("husk")[0], entity.Discarded)
			b.pass(int(golemAsks - (50_000+int64(b.clock))%golemAsks - 10))
			b.Hurt(b.of("villager")[0], b.Damage("minecraft:cactus"), 1)
		}},
		{"no room", false, func(b *lab) { b.place(-10, 66, -10, 12, 66, 12, "glass") }},
		{"a wall in between", false, func(b *lab) { b.place(-10, 64, 3, 10, 66, 3, "glass") }},
		{"too far away to be afraid", false, func(b *lab) { b.exit(b.of("husk")[0], entity.Discarded); b.threat("husk", 1.5, 8.7) }},
		{"a pillager further away", true, func(b *lab) { b.exit(b.of("husk")[0], entity.Discarded); b.threat("pillager", 1.5, 14.5) }},
		{"a zombified piglin", false, func(b *lab) { b.exit(b.of("husk")[0], entity.Discarded); b.threat("zombified_piglin", 1.5, 6.5) }},
		{"a golem in the village", false, func(b *lab) { b.guardedBy(14.5, 10.5) }},
		{"a golem far away", true, func(b *lab) { b.guardedBy(22.5, 0.5) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			inHamlets(t, func(t *testing.T, b *lab, _ func() int64) {
				b.pass(1)
				for i := range 3 {
					b.guarded(float64(i)+0.5, 0.5, 100)
				}
				before := len(b.of("iron_golem"))
				b.threat("husk", 1.5, 6.5)
				if c.set != nil {
					c.set(b)
					before = len(b.of("iron_golem"))
				}
				b.pass(golemAsks)
				equal(t, "a golem comes", len(b.of("iron_golem")) > before, c.comes)
			})
		})
	}
}

// TestLongestDayOfAGolem has three villagers in panic at the last tick in which they want a golem, and one tick later.
func TestLongestDayOfAGolem(t *testing.T) {
	for _, ago := range []int64{golemRested - 1, golemRested} {
		inHamlets(t, func(t *testing.T, b *lab, _ func() int64) {
			for i := range 3 {
				b.guarded(float64(i)+0.5, 0.5, 100)
			}
			b.pass(golemAsks / 2)
			call := (b.now(b.level, b.of("villager")[0])/golemAsks + 1) * golemAsks
			for _, e := range b.of("villager") {
				villagerOf(e).Mind.Slept = call - ago
			}
			b.threat("husk", 1.5, 6.5)
			b.pass(3 * golemAsks / 2)
			equal(t, "a golem comes", len(b.of("iron_golem")) > 0, ago < golemRested)
		})
	}
}

// TestIronFarm has three villagers with beds in a room of glass, who see a zombie most of the time. Golems come from the first night on.
func TestIronFarm(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			sky := &testSky{day: 1000}
			b := newPackLab(t, v, sky)
			b.farmLand(3)
			b.env.Clock = func(*tick.Level) int64 { return 50_000 + int64(b.clock) }
			b.place(-2, 64, -3, 4, 66, 4, "glass")
			b.place(-1, 64, -2, 3, 65, 3, "air")
			for i := range int32(3) {
				b.villageBed(i*2-1, 64, 3)
				b.villager(float64(i)*2-0.5, 0.5)
			}
			b.place(0, 64, -6, 2, 66, -4, "glass")
			b.place(1, 64, -5, 1, 65, -5, "air")
			b.place(1, 65, -4, 1, 65, -3, "air") // they look out here
			zombie, m := b.put("husk", 1.5, 64, -4.5)
			m.Still = true
			var came [3]int
			last := 0
			for tick := range 3 * 24000 {
				if n := tick % 600; n == 0 || n == 400 {
					b.Move(zombie, Place{Level: b.level, Pos: geom.Vec3{X: 1.5, Y: map[int]float64{0: 64, 400: 90}[n], Z: -4.5}})
				}
				sky.day++
				b.pass(1)
				for _, e := range b.of("iron_golem") {
					if came[tick/24000]++; sky.day < restFrom || tick < last+golemKnown {
						t.Errorf("a golem comes at %d, the last one came at %d", tick, last)
					}
					last = tick
					b.exit(e, entity.Discarded)
				}
			}
			if came[0] == 0 || min(came[1], came[2]) < 5 {
				t.Errorf("so many golems come each day: %v", came)
			}
		})
	}
}

func TestVillagersWhoTalkCallGolems(t *testing.T) {
	inHamlets(t, func(t *testing.T, b *lab, _ func() int64) {
		for i := range 4 {
			b.guarded(float64(i)*0.8+0.5, 0.5, 100)
		}
		b.pass(2 * talkEvery)
		equal(t, "golems of four", len(b.of("iron_golem")), 0)
		for _, e := range b.of("villager") {
			e.Logic.(*Mob).Nature.(*Villager).talked = 0
		}
		b.guarded(0.5, 1.5, 100)
		b.pass(2 * talkEvery)
		equal(t, "golems of five", len(b.of("iron_golem")), 1)
	})
}

// TestTiredTalkersCallNoGolem lets only two talk who have never slept, among five who would like a golem.
func TestTiredTalkersCallNoGolem(t *testing.T) {
	inHamlets(t, func(t *testing.T, b *lab, now func() int64) {
		for i := range 5 {
			_, x := b.guarded(float64(i)*0.8+0.5, 0.5, 100)
			x.talked = now() + 10*talkEvery
		}
		_, x := b.guarded(1.5, 1.5, 0)
		_, y := b.guarded(2.5, 1.5, 0)
		x.Mind.Slept, y.Mind.Slept = 0, 0
		b.pass(2 * talkEvery)
		equal(t, "it has talked", x.talked != 0, true)
		equal(t, "golems", len(b.of("iron_golem")), 0)
	})
}

func TestVillagersRememberGolems(t *testing.T) {
	inHamlets(t, func(t *testing.T, b *lab, _ func() int64) {
		e, x := b.guarded(0.5, 0.5, 100)
		equal(t, "is saved at first", farmMemory(b.Save(e), seenGolem) != nil, false)
		b.threat("iron_golem", 3.5, 0.5)
		b.pass(golemLooks)
		c := farmMemory(b.Save(e), seenGolem)
		left := must(c.Int64("ttl"))
		equal(t, "is saved", left == int64(x.Mind.Golem) && left > golemKnown-golemLooks && must(c.Bool("value")), true)
		other, err := b.Load(nbt.NewCompound().Put("id", "minecraft:villager").Put("Pos", nbt.NewList(nbt.Double, 0.5, 64.0, 0.5)).
			Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound().Put(seenGolem, c))))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "is loaded", other.Logic.(*Mob).Nature.(*Villager).Mind.Golem, x.Mind.Golem)
	})
}

// TestGroundOfGolems has what the official servers do on floors and below roofs of these blocks. Every try is on the same ground.
func TestGroundOfGolems(t *testing.T) {
	inHamlets(t, func(t *testing.T, b *lab, _ func() int64) {
		kind := b.Types.ID("minecraft:iron_golem")
		place := func(y int32) (geom.Vec3, bool) {
			return b.golemPlace(b.rooms[0], geom.BlockPos{X: 0, Y: y, Z: 0}, kind)
		}
		fill := func(low, high int32, name string) { b.place(-10, low, -10, 10, high, 10, name) }
		for _, name := range []string{
			"stone", "magma_block", "smooth_stone_slab[type=top]", "smooth_stone_slab[type=double]", "barrier", "oak_stairs[half=top]", "oak_trapdoor[half=top]", "shulker_box", "packed_ice", "blue_ice",
			"redstone_block", "slime_block", "copper_grate", "snow_block", "jack_o_lantern", "redstone_lamp", "grass_block",
		} {
			fill(63, 63, name)
			if at, ok := place(64); !ok || at.Y != 64 {
				t.Errorf("nothing appears on %s, but %v", name, at)
			}
		}
		for _, name := range []string{
			"smooth_stone_slab", "glass", "tinted_glass", "white_stained_glass_pane", "oak_leaves", "ice", "soul_sand", "dirt_path", "farmland", "mud", "tnt", "glowstone", "beacon", "conduit", "hopper", "composter",
			"cauldron", "chest", "enchanting_table", "sea_lantern", "powder_snow", "honey_block", "cobblestone_wall", "scaffolding", "lectern", "frosted_ice", "brittle_ice",
		} {
			if _, err := b.data.ParseState(name); err != nil && name == "brittle_ice" {
				continue // not in this version
			}
			fill(63, 63, name)
			if at, ok := place(64); ok {
				t.Errorf("something appears on %s at %v", name, at)
			}
		}
		fill(63, 63, "stone")
		for _, name := range []string{"white_carpet", "smooth_stone_slab", "torch", "rail", "cobweb", "oak_fence", "snow", "lava"} {
			fill(64, 64, name)
			if at, ok := place(64); ok {
				t.Errorf("something appears in %s at %v", name, at)
			}
		}
		fill(64, 64, "water")
		if at, ok := place(64); !ok || at.Y != 64 {
			t.Error("nothing appears in shallow water")
		}
		fill(65, 65, "water")
		if _, ok := place(64); ok {
			t.Error("something appears in deep water")
		}
		fill(64, 65, "air")
		for _, c := range []struct {
			roof int32
			name string
			want float64 // 0 for nothing
		}{{65, "glass", 0}, {66, "glass", 0}, {67, "glass", 64}, {66, "stone", 67}, {69, "stone", 70}, {70, "stone", 64}, {71, "stone", 64}} {
			fill(c.roof, c.roof, c.name)
			if at, ok := place(64); ok != (c.want != 0) || ok && at.Y != c.want {
				t.Errorf("below a roof of %s at %d something appears at %v %v", c.name, c.roof, at, ok)
			}
			fill(c.roof, c.roof, "air")
		}
		for _, c := range []struct {
			y  int32
			ok bool
		}{{70, true}, {71, false}} {
			if _, ok := place(c.y); ok != c.ok {
				t.Errorf("a villager at %d finds a place: %v", c.y, ok)
			}
		}
		for x := float64(-10); x <= 10; x++ {
			for z := float64(-10); z <= 10; z++ {
				b.put("cow", x+0.5, 64, z+0.5)
			}
		}
		if _, ok := place(64); ok {
			t.Error("something appears where others stand")
		}
	})
}
