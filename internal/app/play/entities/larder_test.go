package entities

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (b *lab) farmer(x, z float64) (*entity.Entity, *Mob, *Villager) {
	e, m, v := b.villager(x, z)
	b.SetJob(e, b.data.ID(professions, farmer), 1)
	return e, m, v
}

// lies puts something on the ground that does not move and can be picked up at once.
func (b *lab) lies(name string, n int32, x, z float64) *entity.Entity {
	b.t.Helper()
	return b.DropItem(b.level, geom.Vec3{X: x, Y: 64, Z: z}, geom.Vec3{}, b.stack(name, n), 0)
}

func TestVillagersPickUpFood(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		e, _, _ := b.villager(2.5, 2.5)
		b.lies("bread", 5, 5.5, 2.5)
		b.lies("stone", 5, 2.5, 2.5)
		b.lies("apple", 5, 2.5, 2.5)
		b.until("the bread is in the bag", 400, func() bool { return b.holds(e, "bread") == 5 })
		equal(t, "stones", b.holds(e, "stone"), 0)
		equal(t, "apples", b.holds(e, "apple"), 0)
	})
}

// TestVillagersPickUp asks about everything that they could want.
func TestVillagersPickUp(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		plain, _, x := b.villager(2.5, 2.5)
		_, _, y := b.farmer(4.5, 2.5)
		bag := b.Bag(plain)
		for name, want := range map[string][2]bool{
			"bread": {true, true}, "carrot": {true, true}, "potato": {true, true}, "beetroot": {true, true}, "wheat": {true, true}, "wheat_seeds": {true, true},
			"beetroot_seeds": {true, true}, "torchflower_seeds": {true, true}, "pitcher_pod": {true, true}, "bone_meal": {false, true}, "apple": {}, "pumpkin_seeds": {}, "stone": {},
		} {
			equal(t, name+" for a villager", b.stores(x, bag, b.stack(name, 3)) == 3, want[0])
			equal(t, name+" for a farmer", b.stores(y, bag, b.stack(name, 3)) == 3, want[1])
		}
	})
}

func TestVillagersLeaveFoodAlone(t *testing.T) {
	for name, stops := range map[string]func(b *lab, e *entity.Entity){
		"the rule":       func(b *lab, _ *entity.Entity) { b.rules.off["minecraft:mob_griefing"] = true },
		"its own will":   func(_ *lab, e *entity.Entity) { e.Extra.PutBool(mayGather, false) },
		"a plugin":       func(b *lab, _ *entity.Entity) { b.env.Listener = pickingRefuses{} },
		"it is full":     func(b *lab, e *entity.Entity) { fills(b, e, "beetroot_seeds") },
		"a summoned one": func(_ *lab, e *entity.Entity) { e.Extra.Delete(mayGather); e.Extra.Put(savedReason, string(Summoned)) },
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				e, _, _ := b.villager(2.5, 2.5)
				stops(b, e)
				b.lies("bread", 5, e.Body.Pos.X, e.Body.Pos.Z)
				for range 40 {
					keepsHouseNow(b, e)
				}
				equal(t, "bread in the bag", b.holds(e, "bread"), 0)
			})
		})
	}
}

type pickingRefuses struct{ Quiet }

func (pickingRefuses) Picking(_, _ *entity.Entity, _ int32) bool { return false }

func fills(b *lab, e *entity.Entity, name string) {
	for i := range b.Bag(e).Len() {
		b.Bag(e).Set(i, b.stack(name, 64))
	}
}

// keepsHouseNow passes a tick without a walk.
func keepsHouseNow(b *lab, e *entity.Entity) {
	at := e.Body.Pos
	b.pass(1)
	b.Move(e, Place{Level: b.level, Pos: at})
}

func TestVillagersOfOlderWorldsPickUp(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for why, want := range map[Reason]bool{Naturally: true, Bred: true, Summoned: false} {
			saved := nbt.NewCompound().Put("id", "minecraft:villager").Put("Pos", doubles(geom.Vec3{X: 1, Y: 64, Z: 1})).Put(savedReason, string(why))
			e, err := b.Load(saved)
			if err != nil {
				t.Fatal(err)
			}
			equal(t, string(why), gleans(e), want)
		}
	})
}

// TestVillagersTakeWhatFits has room for 3 more loaves only.
func TestVillagersTakeWhatFits(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, m, _ := b.villager(2.5, 2.5)
		fills(b, e, "beetroot_seeds")
		b.Bag(e).Set(5, b.stack("bread", 61))
		o := b.lies("bread", 10, 2.5, 2.5)
		stocksUp(b.Entities, e, m, &deed{other: o.ID})
		equal(t, "bread in the bag", b.holds(e, "bread"), 64)
		equal(t, "bread on the ground", o.Logic.(*Item).Stack.Count, 7)
	})
}

func TestVillagersShareFood(t *testing.T) {
	type bag map[string]int32
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, m, _ := b.villager(2.5, 2.5)
		o, _, _ := b.villager(4.5, 2.5)
		for _, c := range []struct {
			name      string
			one, two  string // jobs
			has, seen bag
			throws    []item.Stack
		}{
			{"to a hungry one", "none", "none", bag{"bread": 64}, nil, []item.Stack{b.stack("bread", 32), b.stack("bread", 8)}},
			{"to one with enough", "none", "none", bag{"bread": 64}, bag{"carrot": 12}, nil},
			{"of a farmer to one with enough", "farmer", "none", bag{"carrot": 40}, bag{"carrot": 12}, []item.Stack{b.stack("carrot", 20)}},
			{"with little itself", "none", "none", bag{"carrot": 23}, nil, nil},
			{"no more than 24", "none", "none", bag{"bread": 24}, nil, nil},
			{"a little less than half a stack", "none", "none", bag{"carrot": 30}, nil, []item.Stack{b.stack("carrot", 6)}},
			{"wheat of a farmer", "farmer", "none", bag{"bread": 10, "wheat": 64}, nil, []item.Stack{b.stack("wheat", 32)}},
			{"wheat that a farmer needs", "farmer", "none", bag{"wheat": 32}, nil, nil},
			{"wheat of a farmer with more than a stack", "farmer", "farmer", bag{"wheat": 84}, nil, []item.Stack{b.stack("wheat", 32), b.stack("wheat", 8)}},
			{"wheat of others", "fletcher", "none", bag{"wheat": 64}, nil, nil},
			{"wheat for a farmer", "fletcher", "farmer", bag{"wheat": 64}, nil, []item.Stack{b.stack("wheat", 32), b.stack("wheat", 8)}},
			{"seeds for a farmer", "none", "farmer", bag{"beetroot_seeds": 30}, nil, []item.Stack{b.stack("beetroot_seeds", 6)}},
			{"bone meal and bread for a farmer", "fletcher", "farmer", bag{"bone_meal": 30, "bread": 30}, nil, []item.Stack{b.stack("bread", 6), b.stack("bone_meal", 6)}},
			{"flowers", "fletcher", "farmer", bag{"torchflower_seeds": 64}, nil, nil},
			{"no seeds, also among farmers", "farmer", "farmer", bag{"wheat_seeds": 64}, bag{"wheat_seeds": 10}, nil},
		} {
			for i := range b.Bag(e).Len() {
				b.Bag(e).Set(i, item.Stack{})
				b.Bag(o).Set(i, item.Stack{})
			}
			b.SetJob(e, b.data.ID(professions, key.MC(c.one)), 1)
			b.SetJob(o, b.data.ID(professions, key.MC(c.two)), 1)
			for name, n := range c.has {
				b.gives(e, name, n)
			}
			for name, n := range c.seen {
				b.gives(o, name, n)
			}
			var got []item.Stack
			for range 5 {
				before := b.of("item")
				handsOver(b.Entities, e, m, &deed{other: o.ID})
				for _, thrown := range b.of("item")[len(before):] {
					got = append(got, thrown.Logic.(*Item).Stack)
				}
			}
			if len(got) != len(c.throws) {
				t.Errorf("%s: %v, want %v", c.name, got, c.throws)
				continue
			}
			for i := range got {
				if !item.Equal(got[i], c.throws[i]) {
					t.Errorf("%s: %v, want %v", c.name, got, c.throws)
				}
			}
		}
	})
}

// TestVillagersShareWithNobody has one that gives something to somebody who is gone by then, or who vanishes at the first thing that is thrown.
func TestVillagersShareWithNobody(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for _, late := range []bool{false, true} {
			e, m, _ := b.fedVillager(2.5, 2.5, "bread", 64)
			o, _, _ := b.villager(4.5, 2.5)
			b.gives(e, "wheat", 64)
			b.SetJob(o, b.data.ID(professions, farmer), 1)
			if late {
				b.env.Listener = &vanishes{b: b, o: o}
			} else {
				b.exit(o, entity.Discarded)
			}
			handsOver(b.Entities, e, m, &deed{other: o.ID})
			equal(t, "wheat that is left", b.holds(e, "wheat"), int32(64))
			equal(t, "bread that is left", b.holds(e, "bread"), map[bool]int32{false: 64, true: 32}[late])
			b.exit(e, entity.Discarded)
		}
	})
}

// vanishes takes somebody out of the world as soon as anything is thrown.
type vanishes struct {
	Quiet
	b *lab
	o *entity.Entity
}

func (v *vanishes) Appearing(*entity.Entity, item.Stack) bool {
	v.b.exit(v.o, entity.Discarded)
	return true
}

// TestHungryVillagersGetFood has two that have told each other everything already, and somebody who stands too far away or behind glass.
func TestHungryVillagersGetFood(t *testing.T) {
	for _, c := range []struct {
		name  string
		x     float64
		glass bool
		gets  bool
	}{{"beside it", 4.5, false, true}, {"further away", 5, false, false}, {"behind glass", 4.5, true, false}} {
		t.Run(c.name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
				sky.day = 1000
				if c.glass {
					b.place(3, 64, 0, 3, 67, 5, "glass")
				}
				e, m, x := b.fedVillager(2.5, 2.5, "bread", 64)
				o, n, y := b.villager(c.x, 2.5)
				b.still(m)
				b.still(n)
				b.pass(1)
				x.talked, y.talked = b.Entities.now(b.level, e), b.Entities.now(b.level, o)
				if c.gets {
					b.until("a meal", 20*talkEvery, func() bool { return b.holds(o, "bread") >= 32 })
					return
				}
				b.pass(5 * talkEvery)
				equal(t, "bread that is left", b.holds(e, "bread"), int32(64))
			})
		})
	}
}

func TestVillagersKeepWhatTheyHaveEaten(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, x := b.fedVillager(2.5, 2.5, "bread", 7)
		x.larder.eaten = 9
		c := b.Save(e)
		equal(t, "saved", number(c, savedMeal, 0), 9)
		again, err := b.Load(c.Clone())
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "loaded", villagerOf(again).larder.eaten, 9)
		equal(t, "bread", b.holds(again, "bread"), 7)
		b.feeling = nil
		b.Kill(e)
		b.pass(30)
		for name := range b.dropped() {
			if strings.HasSuffix(name, "bread") {
				t.Errorf("a dead one leaves %s", name)
			}
		}
	})
}

// TestVillagersGetToFood has bread at many places around one that does nothing else.
func TestVillagersGetToFood(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for i := range 32 {
			far, angle := 2+float64(i%8)/4, float64(i)*math.Pi/16
			e, m, _ := b.villager(20.5, 20.5)
			b.pass(1)
			m.mind.idle = 1000
			b.DropItem(b.level, geom.Vec3{X: 20.5 + far*math.Cos(angle), Y: 64, Z: 20.5 + far*math.Sin(angle)}, geom.Vec3{}, b.stack("bread", 1), 0)
			took := false
			for range 50 {
				b.pass(1)
				took = took || b.holds(e, "bread") > 0
			}
			if !took {
				t.Errorf("%.2f blocks away at %.0f degrees: it stands at %v", far, angle*180/math.Pi, e.Body.Pos)
			}
			b.exit(e, entity.Discarded)
			for _, it := range b.of("item") {
				b.exit(it, entity.Discarded)
			}
		}
	})
}

// TestVillagersGoToWhatTheyMayNotTake has bread that the rule or a villager itself keeps on the ground.
func TestVillagersGoToWhatTheyMayNotTake(t *testing.T) {
	for name, c := range map[string]struct {
		rule, gathers, goes bool
	}{"without the rule": {false, true, true}, "one that gathers nothing": {true, false, false}} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				b.rules.off["minecraft:mob_griefing"] = !c.rule
				e, m, _ := b.villager(20.5, 20.5)
				e.Extra.PutBool(mayGather, c.gathers)
				b.pass(1)
				m.mind.idle = 1000
				at, near := geom.Vec3{X: 23.5, Y: 64, Z: 20.5}, false
				b.DropItem(b.level, at, geom.Vec3{}, b.stack("bread", 1), 0)
				for range 60 {
					b.pass(1)
					near = near || between(e.Body.Pos, at) < 1.2
				}
				equal(t, "goes to it", near, c.goes)
				equal(t, "in its bag", b.holds(e, "bread"), 0)
			})
		})
	}
}
