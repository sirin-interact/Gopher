package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// rooted is a villager that stays where it is.
func (b *lab) rooted(x, z float64) (*entity.Entity, *Mob, *Villager) {
	e, m, v := b.villager(x, z)
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
	return e, m, v
}

// fedVillager is one with some food in its bag.
func (b *lab) fedVillager(x, z float64, food string, n int32) (*entity.Entity, *Mob, *Villager) {
	e, m, v := b.rooted(x, z)
	b.gives(e, food, n)
	return e, m, v
}

// gives puts something into the bag of a being.
func (b *lab) gives(e *entity.Entity, name string, n int32) {
	b.t.Helper()
	if left := packs(b.Bag(e), b.stack(name, n)); left.Count > 0 {
		b.t.Fatalf("%d %s do not fit", left.Count, name)
	}
}

// holds counts the items of a kind in the bag of a being.
func (b *lab) holds(e *entity.Entity, name string) (n int32) {
	bag, want := b.Bag(e), b.stack(name, 1)
	for i := range bag.Len() {
		if st := bag.Get(i); item.Same(st, want) {
			n += st.Count
		}
	}
	return n
}

// told counts what beings have shown around them.
func (b *lab) told(event string) (n int) {
	for _, m := range b.audience.watchers {
		if m, ok := m.(*out.EntityStatus); ok && m.Code == b.data.EntityEvents[event] {
			n++
		}
	}
	return n
}

func (b *lab) children() (list []*entity.Entity) {
	return slices.DeleteFunc(b.of("villager"), func(e *entity.Entity) bool { return !e.Logic.(*Mob).Baby() })
}

const birthAtLast = 2 * (courtFor + courtMore)

func TestVillagersHaveChildren(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		for _, z := range []int32{6, 9, 12} {
			b.villageBed(6, 64, z)
		}
		e, m, x := b.fedVillager(2.5, 2.5, "bread", 5)
		o, n, y := b.fedVillager(4.5, 2.5, "carrot", 14)
		b.until("love", 200, func() bool { return b.told("IN_LOVE_HEARTS") >= 2 })
		took := b.until("a child", birthAtLast, func() bool { return len(b.children()) > 0 })
		if took < courtFor-20 || took > courtFor+courtMore+20 {
			t.Errorf("they need %d ticks", took)
		}
		if b.told("LOVE_HEARTS") < 4 {
			t.Error("they show no hearts")
		}
		child := b.children()[0]
		z := villagerOf(child)
		equal(t, "the bread that is left", b.holds(e, "bread"), 2)
		equal(t, "the carrots that are left", b.holds(o, "carrot"), 2)
		equal(t, "what the first one has eaten", x.larder.eaten, 0)
		equal(t, "what the other one has eaten", y.larder.eaten, 0)
		if m.Growth < recovery-1 || n.Growth < recovery-1 || child.Logic.(*Mob).Growth > -childhood+1 {
			t.Errorf("the parents wait %d and %d ticks, the child is %d", m.Growth, n.Growth, child.Logic.(*Mob).Growth)
		}
		equal(t, "the reason of the child", must(child.Extra.String(savedReason)), string(Bred))
		equal(t, "the child picks things up", must(child.Extra.Bool(mayGather)), true)
		place, taken := b.Places(b.level).At(z.Mind.Home.Pos)
		if z.Mind.Home.Dim != b.level.Dim.Key || !taken || place.Taken != 1 || z.Mind.Home == x.Mind.Home || z.Mind.Home == y.Mind.Home {
			t.Errorf("the child has the bed %v, its parents %v and %v", z.Mind.Home, x.Mind.Home, y.Mind.Home)
		}
		b.gives(e, "bread", 8)
		b.gives(o, "bread", 8)
		b.pass(birthAtLast)
		equal(t, "children before the parents have rested", len(b.children()), 1)
	})
}

// TestVillagersNeedABedForAChild has beds for the two, and no third one that is of any use.
func TestVillagersNeedABedForAChild(t *testing.T) {
	for name, third := range map[string]func(b *lab){
		"none":          func(*lab) {},
		"below a stone": func(b *lab) { b.villageBed(6, 64, 12); b.place(6, 65, 12, 6, 65, 12, "stone") },
		"below a roof":  func(b *lab) { b.villageBed(6, 64, 12); b.place(6, 66, 12, 6, 66, 12, "stone") },
		"locked in": func(b *lab) {
			b.place(4, 64, 9, 8, 67, 14, "stone")
			b.villageBed(6, 64, 12)
			b.place(6, 65, 11, 6, 66, 12, "air")
		},
		"taken": func(b *lab) {
			b.villageBed(6, 64, 12)
			b.Places(b.level).Follow()
			if !b.Places(b.level).Take(geom.BlockPos{X: 6, Y: 64, Z: 12}, b.claimed[homeClaim]) {
				b.t.Fatal("the bed is not free")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
				sky.day = 1000
				b.villageBed(6, 64, 3)
				b.villageBed(6, 64, 6)
				third(b)
				e, m, x := b.rooted(2.5, 2.5)
				o, n, y := b.rooted(4.5, 2.5)
				b.until("their own beds", 400, func() bool { return x.Mind.Home.Dim != "" && y.Mind.Home.Dim != "" })
				b.quiet()
				b.gives(e, "bread", 3)
				b.gives(o, "bread", 3)
				b.until("the food is gone", 2*birthAtLast, func() bool { return b.holds(e, "bread") == 0 })
				equal(t, "the food of the other one", b.holds(o, "bread"), 0)
				equal(t, "children", len(b.children()), 0)
				equal(t, "ticks until they may try again", max(m.Growth, n.Growth), 0)
				equal(t, "angry parents", b.told("VILLAGER_ANGRY"), 2)
			})
		})
	}
}

func TestVillagersNeedFoodForAChild(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		for _, z := range []int32{6, 9, 12} {
			b.villageBed(6, 64, z)
		}
		for name, give := range map[string]func(e, o *entity.Entity){
			"11 carrots":   func(e, o *entity.Entity) { b.gives(e, "carrot", 11); b.gives(o, "carrot", 11) },
			"food for one": func(e, _ *entity.Entity) { b.gives(e, "bread", 5) },
			"wheat":        func(e, o *entity.Entity) { b.gives(e, "wheat", 20); b.gives(o, "wheat", 20) },
			"a child too soon": func(e, o *entity.Entity) {
				b.gives(e, "bread", 5)
				b.gives(o, "bread", 5)
				e.Logic.(*Mob).Growth = 5000
			},
		} {
			e, _, _ := b.rooted(2.5, 2.5)
			o, _, _ := b.rooted(3.5, 2.5)
			give(e, o)
			b.pass(birthAtLast)
			equal(t, "children: "+name, len(b.children()), 0)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
		_, _, x := b.rooted(2.5, 2.5)
		_, _, y := b.rooted(3.5, 2.5)
		x.larder.eaten, y.larder.eaten = mealNeeds, mealNeeds
		b.until("a child of what they have eaten before", birthAtLast, func() bool { return len(b.children()) == 1 })
	})
}

// TestVillagersLookPastOthers has somebody closer to each of the two who has eaten enough, too, but is no partner.
func TestVillagersLookPastOthers(t *testing.T) {
	for name, others := range map[string]func(b *lab){
		"in a box": func(b *lab) {
			for _, x := range []int32{0, 8} {
				b.place(x-1, 64, 1, x+1, 66, 3, "stone")
				b.place(x, 64, 2, x, 65, 2, "air")
				b.fedVillager(float64(x)+0.5, 2.5, "bread", 5)
			}
		},
		"at work": func(b *lab) {
			o, _, y := b.fedVillager(4.5, 2.5, "bread", 5)
			b.place(4, 64, 1, 4, 64, 1, "composter")
			b.SetJob(o, b.data.ID(professions, farmer), 1)
			y.Mind.Site = b.here(4, 64, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				others(b)
				e, _, x := b.fedVillager(2.5, 2.5, "bread", 5)
				o, _, y := b.fedVillager(6.5, 2.5, "bread", 5)
				b.until("the two are together", 100, func() bool { return x.court.with == o.ID && y.court.with == e.ID })
			})
		})
	}
}

type breedingEars struct {
	Quiet
	asked  int
	breeds bool
}

func (x *breedingEars) Breeding(_, _, _, by *entity.Entity, _ item.Stack, _ *int32) bool {
	x.asked++
	return x.breeds && by == nil
}

func (x *breedingEars) Spawning(*entity.Entity, *tick.Level, Reason) bool { return false }

func TestOthersRefuseChildren(t *testing.T) {
	for name, breeds := range map[string]bool{"the breeding": false, "the child": true} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
				sky.day = 1000
				for _, z := range []int32{6, 9, 12} {
					b.villageBed(6, 64, z)
				}
				b.fedVillager(2.5, 2.5, "bread", 3)
				b.fedVillager(4.5, 2.5, "bread", 3)
				ears := &breedingEars{breeds: breeds}
				b.env.Listener = ears
				b.until("the question", birthAtLast, func() bool { return ears.asked > 0 })
				b.pass(20)
				equal(t, "questions", ears.asked, 1)
				equal(t, "children", len(b.children()), 0)
				equal(t, "beds that are taken", b.Places(b.level).Count(geom.BlockPos{Y: 64}, 32, b.claimed[homeClaim], true), 2)
			})
		})
	}
}

// TestChildrenGetTheLastBed lets two parents and a stranger want the same bed.
func TestChildrenGetTheLastBed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(6, 64, 12)
		e, m, x := b.fedVillager(2.5, 2.5, "bread", 3)
		o, _, y := b.fedVillager(3.5, 2.5, "bread", 3)
		stranger, k, z := b.villager(4.5, 2.5)
		x.day.now, y.day.now = Idle, Idle
		x.court, y.court = romance{with: o.ID, asks: true}, romance{with: e.ID}
		bed := middle(geom.BlockPos{X: 6, Y: 64, Z: 12})
		b.Places(b.level).Follow()
		takesClaim(b.Entities, stranger, k, &deed{at: bed, n: float32(homeClaim)})
		bearsChild(b.Entities, e, m, &deed{at: bed, n: 1})
		equal(t, "the stranger has the bed", z.Mind.Home.Pos, blockAt(bed))
		equal(t, "children without a bed", len(b.children()), 0)
		equal(t, "the bread of parents who look for another one", b.holds(e, "bread"), 3)
		equal(t, "they stay together", x.court.with, o.ID)

		b.drops(z, homeClaim)
		bearsChild(b.Entities, e, m, &deed{at: bed, n: 1})
		equal(t, "children", len(b.children()), 1)
		takesClaim(b.Entities, stranger, k, &deed{at: bed, n: float32(homeClaim)})
		equal(t, "a bed for the stranger", z.Mind.Home, Spot{})
	})
}

func TestVillagersStopCourting(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		b.villageBed(6, 64, 12)
		for name, stops := range map[string]func(e, o *entity.Entity){
			"the night":     func(_, _ *entity.Entity) { sky.day = 13000 },
			"one is gone":   func(_, o *entity.Entity) { b.exit(o, entity.Discarded) },
			"one is a baby": func(_, o *entity.Entity) { b.SetGrowth(o, -childhood) },
			"far away":      func(_, o *entity.Entity) { b.Move(o, Place{Level: b.level, Pos: geom.Vec3{X: 40.5, Y: 64, Z: 0.5}}) },
		} {
			sky.day = 1000
			e, _, x := b.fedVillager(2.5, 2.5, "bread", 3)
			o, _, y := b.fedVillager(3.5, 2.5, "bread", 3)
			b.until("two of them are together", 200, func() bool { return x.court.with == o.ID && y.court.with == e.ID })
			stops(e, o)
			b.pass(2 * dutyEvery)
			equal(t, name+": the first one goes on", x.court.with, 0)
			if alive(o) {
				equal(t, name+": the other one goes on", y.court.with, 0)
			}
			equal(t, name+": bread", b.holds(e, "bread"), 3)
			b.exit(e, entity.Discarded)
			if alive(o) {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestChildrenDressLikeTheirParents has parents from elsewhere: a child looks like one of them, or like others of this place.
func TestChildrenDressLikeTheirParents(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, x := b.villager(2.5, 2.5)
		o, _, y := b.villager(4.5, 2.5)
		x.Type, y.Type = b.data.ID(villagerTypes, "minecraft:snow"), b.data.ID(villagerTypes, "minecraft:swamp")
		seen := map[key.Key]int{}
		for range 200 {
			child := b.newMob(e.Type, e.Body.Pos)
			b.finish(child, b.level, Bred)
			here := villagerOf(child).Type
			if !b.bringsUp(b.roomOf(e), child, e, o) {
				t.Fatal("no child")
			}
			switch now := villagerOf(child).Type; now {
			case x.Type, y.Type, here:
				seen[b.data.Reg[villagerTypes].Key(now)]++
			default:
				t.Fatalf("a child of type %d", now)
			}
			b.exit(child, entity.Discarded)
		}
		if len(seen) != 3 {
			t.Errorf("they look like %v", seen)
		}
	})
}
