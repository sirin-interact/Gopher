package entities

import (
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
		"the rule":     func(b *lab, _ *entity.Entity) { b.rules.off["minecraft:mob_griefing"] = true },
		"its own will": func(_ *lab, e *entity.Entity) { e.Extra.PutBool(mayGather, false) },
		"a plugin":     func(b *lab, _ *entity.Entity) { b.env.Listener = pickingRefuses{} },
		"sleep": func(b *lab, e *entity.Entity) {
			b.env.Sky.(*testSky).day = 13000
			b.villageBed(2, 64, 2)
			b.until("sleep", 1000, func() bool { return villagerOf(e).slumber.asleep })
		},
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
			{"no wheat", "farmer", "none", bag{"bread": 10, "wheat": 64}, nil, nil},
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

// TestHungryVillagersGetFood lets two of them talk.
func TestHungryVillagersGetFood(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		e, _, _ := b.fedVillager(2.5, 2.5, "bread", 64)
		o, _, _ := b.villager(4.5, 2.5)
		b.folkTalks(o, e)
		b.until("a meal", 400, func() bool { return b.holds(o, "bread") >= 32 })
	})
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
