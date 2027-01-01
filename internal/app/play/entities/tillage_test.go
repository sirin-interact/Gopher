package entities

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// testGarden is a composter at one place, and bone meal that always helps.
type testGarden struct {
	bobberFeels
	b     *lab
	at    geom.BlockPos
	full  bool
	takes int
	got   map[string]int
	fed   []geom.BlockPos
	empty int
}

func (g *testGarden) Fertilize(_ *tick.Level, at geom.BlockPos) bool {
	g.fed = append(g.fed, at)
	return true
}
func (g *testGarden) Composter(_ *tick.Level, at geom.BlockPos) (bool, bool) {
	return g.full, at == g.at
}
func (g *testGarden) Compost(_ *tick.Level, _ geom.BlockPos, waste []item.Stack, _ *entity.Entity) int {
	n := min(len(waste), g.takes)
	for _, st := range waste[:n] {
		g.got[string(g.b.data.Items[st.Item].Key)]++
	}
	return n
}
func (g *testGarden) EmptyComposter(*tick.Level, geom.BlockPos) bool {
	g.empty++
	g.full = false
	return true
}

func (b *lab) garden() *testGarden {
	g := &testGarden{b: b, at: geom.BlockPos{Y: 64, Z: 8}, takes: 100, got: map[string]int{}}
	b.SetFeeling(g)
	return g
}

// worker is a farmer whose block is far enough away to leave it alone.
func (b *lab) worker(x, z float64) (*entity.Entity, *Mob, *Villager) {
	b.place(0, 64, 8, 0, 64, 8, "composter")
	e, m, v := b.farmer(x, z)
	v.Mind.Site = b.here(0, 64, 8)
	return e, m, v
}

// acre is a field of 16 places inside a wall.
func (b *lab) acre(crop string) {
	b.place(0, 64, 0, 5, 66, 5, "stone")
	b.place(1, 63, 1, 4, 63, 4, "farmland[moisture=7]")
	b.place(1, 64, 1, 4, 66, 4, "air")
	b.place(1, 64, 1, 4, 64, 4, crop)
}

func (b *lab) countOf(name string) (n int) {
	id := b.data.ID(blocks, key.MC(name))
	for x := int32(-12); x <= 12; x++ {
		for z := int32(-12); z <= 12; z++ {
			if state, _ := b.rooms[0].Blocks.Get(geom.BlockPos{X: x, Y: 64, Z: z}); b.data.States[state].Block == id {
				n++
			}
		}
	}
	return n
}

func TestFarmersHarvestAndPlant(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for crop, x := range map[string]struct{ ripe, seed string }{
			"wheat": {"wheat[age=7]", "wheat_seeds"}, "carrots": {"carrots[age=7]", "carrot"}, "potatoes": {"potatoes[age=7]", "potato"}, "beetroots": {"beetroots[age=3]", "beetroot_seeds"},
		} {
			e, _, _ := b.worker(2.5, 2.5)
			b.gives(e, x.seed, 20)
			b.acre(x.ripe)
			first, _ := b.data.ParseState(crop)
			b.until("young "+crop, 1200, func() bool {
				young := 0
				for i := range int32(16) {
					if state, _ := b.rooms[0].Blocks.Get(geom.BlockPos{X: 1 + i%4, Y: 64, Z: 1 + i/4}); state == first {
						young++
					}
				}
				return young >= 4
			})
			b.exit(e, entity.Discarded)
			b.place(1, 64, 1, 4, 64, 4, "air")
		}
	})
}

func TestFarmersPlantEmptyFields(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for seed, crop := range map[string]string{"wheat_seeds": "wheat", "torchflower_seeds": "torchflower_crop", "pitcher_pod": "pitcher_crop", "carrot": "carrots"} {
			e, _, _ := b.worker(2.5, 2.5)
			b.gives(e, "bread", 1)
			b.gives(e, seed, 3)
			b.acre("air")
			b.until("three "+crop, 2500, func() bool { return b.countOf(crop) == 3 })
			equal(t, seed+" that are left", b.holds(e, seed), 0)
			b.exit(e, entity.Discarded)
			b.place(1, 64, 1, 4, 64, 4, "air")
		}
	})
}

// TestFarmersLeaveFieldsAlone has a ripe field and seeds before a farmer that must not touch them.
func TestFarmersLeaveFieldsAlone(t *testing.T) {
	for name, stops := range map[string]func(b *lab, e *entity.Entity){
		"the rule": func(b *lab, _ *entity.Entity) { b.rules.off["minecraft:mob_griefing"] = true },
		"a plugin": func(b *lab, _ *entity.Entity) { b.env.Listener = changingRefuses{} },
		"a plugin that minds seeds": func(b *lab, _ *entity.Entity) {
			b.env.Listener = changingRefuses{}
			b.place(1, 64, 1, 4, 64, 4, "air")
		},
		"no farmer":        func(b *lab, e *entity.Entity) { b.SetJob(e, b.data.ID(professions, "minecraft:mason"), 1) },
		"not the hour":     func(b *lab, _ *entity.Entity) { b.env.Sky.(*testSky).day = 500 },
		"nothing to plant": func(b *lab, e *entity.Entity) { b.place(1, 64, 1, 4, 64, 4, "air"); b.Bag(e).Set(0, item.Stack{}) },
		"young crops":      func(b *lab, _ *entity.Entity) { b.place(1, 64, 1, 4, 64, 4, "wheat[age=6]") },
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				e, _, _ := b.worker(2.5, 2.5)
				b.gives(e, "wheat_seeds", 20)
				b.acre("wheat[age=7]")
				stops(b, e)
				before := b.field()
				b.pass(500)
				if now := b.field(); now != before {
					t.Errorf("the field has changed from %v to %v", before, now)
				}
			})
		})
	}
}

func (b *lab) field() (list [16]registry.State) {
	for i := range int32(16) {
		list[i], _ = b.rooms[0].Blocks.Get(geom.BlockPos{X: 1 + i%4, Y: 64, Z: 1 + i/4})
	}
	return list
}

// TestFarmersTakeNoForAnAnswer has a plugin that refuses each harvest, and a farmer that must not ask again in every tick.
func TestFarmersTakeNoForAnAnswer(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, _ := b.worker(2.5, 2.5)
		b.gives(e, "wheat_seeds", 20)
		b.acre("wheat[age=7]")
		ears := &changingCounts{asked: map[geom.BlockPos]int{}}
		b.env.Listener = ears
		b.pass(1000)
		if ears.all == 0 || ears.all > 30 {
			t.Errorf("%d questions in 1000 ticks", ears.all)
		}
		if len(ears.asked) < 2 {
			t.Errorf("it asks only about %v", ears.asked)
		}
	})
}

// TestFarmersStopWhenTheRuleChanges forbids the harvest while a farmer is at it.
func TestFarmersStopWhenTheRuleChanges(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, x := b.worker(2.5, 2.5)
		b.gives(e, "wheat_seeds", 20)
		b.acre("wheat[age=7]")
		b.until("a visit", 400, func() bool { return x.field.on })
		b.rules.off["minecraft:mob_griefing"] = true
		b.until("the end of the visit", fieldAtOnce*(fieldWalks+fieldEvery), func() bool { return !x.field.on })
		before := b.field()
		b.pass(500)
		if now := b.field(); x.field.on || now != before {
			t.Errorf("it goes on: %v, and the field has changed from %v to %v", x.field.on, before, now)
		}
	})
}

type changingCounts struct {
	Quiet
	all   int
	asked map[geom.BlockPos]int
}

func (x *changingCounts) Changing(_ *entity.Entity, at geom.BlockPos, _ registry.State) bool {
	x.all++
	x.asked[at]++
	return false
}

type changingRefuses struct{ Quiet }

func (changingRefuses) Changing(*entity.Entity, geom.BlockPos, registry.State) bool { return false }

func TestFarmersUseBoneMeal(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		g := b.garden()
		e, _, _ := b.worker(2.5, 2.5)
		b.gives(e, "bone_meal", 10)
		b.acre("wheat[age=2]")
		b.until("a meal", 400, func() bool { return len(g.fed) > 0 })
		b.pass(2 * mealEvery)
		equal(t, "bone meal for one visit", min(len(g.fed), mealsAtOnce+1), min(len(g.fed), mealsAtOnce))
		equal(t, "bone meal that is left", b.holds(e, "bone_meal"), int32(10-len(g.fed)))
		b.rules.off["minecraft:mob_griefing"] = true
		n := len(g.fed)
		b.until("a meal without mob_griefing", mealRests+mealMore+400, func() bool { return len(g.fed) > n })
	})
}

func TestFarmersCompost(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		g := b.garden()
		e, _, x := b.worker(2.5, 2.5)
		b.gives(e, "wheat", 30)
		b.gives(e, "wheat_seeds", 25)
		b.gives(e, "beetroot_seeds", 18)
		b.folkToils(e, x)
		equal(t, "bread", b.holds(e, "bread"), 3)
		equal(t, "wheat", b.holds(e, "wheat"), 21)
		equal(t, "beetroot seeds that went in", g.got["minecraft:beetroot_seeds"], 8)
		equal(t, "wheat seeds that went in", g.got["minecraft:wheat_seeds"], 12)
		equal(t, "beetroot seeds", b.holds(e, "beetroot_seeds"), 10)
		equal(t, "wheat seeds", b.holds(e, "wheat_seeds"), 13)

		g.full, g.takes, g.got = true, 2, map[string]int{}
		b.folkToils(e, x)
		equal(t, "emptied", g.empty, 1)
		equal(t, "wheat seeds while only two go in", b.holds(e, "wheat_seeds"), 11)

		b.gives(e, "bread", 31)
		b.folkToils(e, x)
		equal(t, "bread with 37 in the bag", b.holds(e, "bread"), 37)

		g.full = true
		b.env.Listener = changingRefuses{}
		b.folkToils(e, x)
		equal(t, "emptied against the will of a plugin", g.empty, 1)

		b.env.Listener, g.full = Quiet{}, false
		b.SetJob(e, b.data.ID(professions, "minecraft:mason"), 1)
		n := g.got["minecraft:wheat_seeds"]
		b.folkToils(e, x)
		equal(t, "seeds of a mason", g.got["minecraft:wheat_seeds"], n)
	})
}

// TestSpareSeeds has them in slots that hold fewer than a farmer keeps.
func TestSpareSeeds(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, _ := b.villager(2.5, 2.5)
		b.Bag(e).Set(1, b.stack("wheat_seeds", 10))
		b.Bag(e).Set(4, b.stack("wheat_seeds", 5))
		list, slots := b.spareSeeds(b.Bag(e))
		equal(t, "seeds", len(list), 5)
		for _, i := range slots {
			equal(t, "slot", i, 4)
		}
	})
}

// TestVillageLifeOnAnyNumberOfWorkers has farmers, parents and children around the corner of four regions.
func TestVillageLifeOnAnyNumberOfWorkers(t *testing.T) {
	inVillages(t, func(t *testing.T, _ *lab, _ *testSky, _ *bobberFeels) {
		var results []string
		for _, workers := range []int{1, 4} {
			sky := &testSky{day: 4000}
			b := newPackLab(t, strings.TrimPrefix(t.Name(), "TestVillageLifeOnAnyNumberOfWorkers/"), sky)
			b.farmLand(4)
			b.SetFeeling(&bobberFeels{})
			b.place(-4, 63, -4, 3, 63, 3, "farmland[moisture=7]")
			b.place(-4, 64, -4, 3, 64, 3, "wheat[age=7]")
			for i := range int32(6) {
				b.villageBed(3*i-8, 64, 12)
			}
			var all []*entity.Entity
			for i := range 4 {
				at := float64(2*i) - 3.5
				e, _, _ := b.farmer(at, at)
				o, _, _ := b.fedVillager(at, -at, "bread", 40)
				k, _, _ := b.youngster(-at, 8.5)
				all = append(all, e, o, k)
			}
			b.passTogether(500, workers)
			text := fmt.Sprint(len(b.of("villager")), len(b.of("item")), b.countOf("wheat"))
			for _, e := range all {
				v := villagerOf(e)
				text += fmt.Sprint(e.Body.Pos, b.holds(e, "wheat"), b.holds(e, "bread"), v.larder.eaten, v.games.after != 0, v.court.with != 0)
			}
			results = append(results, text)
		}
		if results[0] != results[1] {
			t.Errorf("one worker: %s\nfour workers: %s", results[0], results[1])
		}
	})
}
