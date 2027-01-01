package entities

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// gossiper is a villager that sells a bread for ten emeralds.
func (b *lab) gossiper(x, z float64) (*entity.Entity, *Villager) {
	e, m := b.put("villager", x, 64, z)
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 5)
	b.SetOffers(e, []item.Offer{{First: b.stack("emerald", 10), Result: b.stack("bread", 1), MaxUses: 99, PriceFactor: 0.2}})
	return e, m.Nature.(*Villager)
}

func inGossipLabs(t *testing.T, f func(t *testing.T, b *lab, now *int64)) {
	inEveryPack(t, testSky{day: 9000}, func(t *testing.T, b *lab) {
		now := int64(100)
		b.env.Clock = func(*tick.Level) int64 { return now }
		f(t, b, &now)
	})
}

// beats hurts somebody, however short ago the last blow was.
func (b *lab) beats(e, by *entity.Entity, amount float32) {
	LivingOf(e).pause = 0
	b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: by}, amount)
}

func TestBlowsMakeDearer(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		b.env.Shops = &testShop{}
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		z, _ := b.put("spider", 0.5, 64, 4.5)
		e, x := b.gossiper(0.5, 0.5)
		b.quiet()
		b.beats(e, z, 1)
		equal(t, "of a monster, and of others", [2]int32{b.Reputation(e, z.UUID), b.Reputation(z, z.UUID)}, [2]int32{-25, 0})
		equal(t, "angry at a monster", b.shown("VILLAGER_ANGRY"), 0)
		b.beats(e, p.Entity, 1)
		equal(t, "of a player", b.Reputation(e, p.UUID), int32(-25))
		equal(t, "angry at a player", b.shown("VILLAGER_ANGRY"), 1)
		b.quiet()
		LivingOf(e).pause = 0
		b.Strike(p, e)
		equal(t, "angry at a fist", b.shown("VILLAGER_ANGRY"), 1)
		x.find(p.UUID, hasHurt).value = 25
		b.Hurt(e, b.Damage("minecraft:cactus"), 1)
		equal(t, "of a cactus", len(x.rumors), 2)
		for range 9 {
			b.beats(e, p.Entity, 0.1)
		}
		equal(t, "after ten blows", b.Reputation(e, p.UUID), int32(-200))
		x.rumors = nil
		b.beats(e, p.Entity, 1)
		x.notes(p.UUID, hasTraded, 8)
		b.Interact(p, e, Touch{})
		equal(t, "price", x.Trader.Offers[0].Discount, int32(4))
	})
}

// TestWhoSeesAKill has the places at which the official server was watched.
func TestWhoSeesAKill(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		p, _ := b.join("Anna", -1.5, 64, 3.5)
		z, _ := b.put("spider", 0.5, 64, 4.5)
		b.blocks.Fill(3, 64, -1, 3, 67, 1, "stone")
		for name, c := range map[string]struct {
			x, z float64
			sees bool
		}{
			"10 blocks away": {0, -10, true}, "15.9 blocks away": {0, 15.9, true}, "16.5 blocks away": {2, 16.4, false}, "17 blocks away": {-12, 12, false}, "behind a wall": {6, 0, false},
		} {
			for by, want := range map[*entity.Entity]int32{p.Entity: -125, z: -125} {
				e, _ := b.gossiper(0.5, 0.5)
				o, _ := b.gossiper(c.x+0.5, c.z+0.5)
				b.beats(e, by, 1000)
				if !c.sees {
					want = 0
				}
				equal(t, name, [2]int32{b.Reputation(o, by.UUID), b.Reputation(e, by.UUID)}, [2]int32{want, 0})
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestGossipFades has what the official server makes of these values in a day.
func TestGossipFades(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		_, x := b.gossiper(0.5, 0.5)
		about := func(i int) entity.UUID { return entity.UUID{byte(i + 1)} }
		known := [...]struct {
			rumor
			left int32
		}{
			{rumor{kind: hasTraded, value: 3}, 0}, {rumor{kind: hasTraded, value: 4}, 2}, {rumor{kind: hasHelped, value: 2}, 0}, {rumor{kind: hasHelped, value: 3}, 2},
			{rumor{kind: hasHurt, value: 21}, 0}, {rumor{kind: hasHurt, value: 22}, 2}, {rumor{kind: hasHurt, value: 200}, 180}, {rumor{kind: hasKilled, value: 11}, 0},
			{rumor{kind: hasKilled, value: 12}, 2}, {rumor{kind: hasCured, value: 20}, 20},
		}
		for i, r := range known {
			x.notes(about(i), r.kind, r.value)
		}
		b.pass(1)
		equal(t, "begins to count", x.faded, int64(100))
		*now += dayLength - 1
		b.pass(1)
		equal(t, "before a day is over", len(x.rumors), len(known))
		*now += 3 * dayLength // it fades once all the same
		b.pass(2)
		for i, r := range known {
			left := int32(0)
			if o := x.find(about(i), r.kind); o != nil {
				left = o.value
			}
			equal(t, fmt.Sprintf("%d of %s", r.value, rumors[r.kind].name), left, r.left)
		}
		equal(t, "counts anew", x.faded, *now)
		*now += dayLength
		b.pass(1)
		equal(t, "after another day", [2]int32{x.reputation(about(6)), x.reputation(about(8))}, [2]int32{-160, 0})
	})
}

// TestWhatVillagersTell has the values that the official server tells on, and those that are too small.
func TestWhatVillagersTell(t *testing.T) {
	var from gossip
	for i, r := range [...]rumor{
		{kind: hasTraded, value: 21}, {kind: hasTraded, value: 22}, {kind: hasHelped, value: 6}, {kind: hasHelped, value: 7}, {kind: hasHelped, value: 25}, {kind: hasHurt, value: 21},
		{kind: hasHurt, value: 22}, {kind: hasKilled, value: 11}, {kind: hasKilled, value: 12}, {kind: hasKilled, value: 100}, {kind: hasCured, value: 20},
	} {
		from.notes(entity.UUID{byte(i)}, r.kind, r.value)
	}
	r := rand.New(rand.NewPCG(1, 2))
	var x gossip
	for range 1000 {
		x.hears(&from, r)
	}
	got := map[byte]int32{}
	for _, k := range x.rumors {
		got[k.about[0]] = k.value
	}
	if want := map[byte]int32{1: 2, 3: 2, 4: 20, 6: 2, 8: 2, 9: 90}; !maps.Equal(got, want) {
		t.Errorf("they tell %v, want %v", got, want)
	}
	x = gossip{}
	x.notes(entity.UUID{9}, hasKilled, 95)
	x.notes(entity.UUID{4}, hasHelped, 5)
	for range 1000 {
		x.hears(&from, r)
	}
	equal(t, "the larger value counts, not the sum", [2]int32{x.reputation(entity.UUID{9}), x.reputation(entity.UUID{4})}, [2]int32{-475, 20})
}

// TestTenDrawsInATalk compares how often each of 32 rumors is told in 2000 talks with ten draws, in which the weight of a rumor is its chance.
func TestTenDrawsInATalk(t *testing.T) {
	const talks = 2000
	var from gossip
	sum := 0.
	for i := range 32 {
		kind, value := hasHurt, int32(30+5*i)
		if i%4 == 0 {
			kind, value = hasKilled, int32(20+i)
		}
		from.notes(entity.UUID{byte(i)}, kind, value)
		sum += float64(from.rumors[i].weight())
	}
	r := rand.New(rand.NewPCG(3, 4))
	var told [32]float64
	for range talks {
		var x gossip
		x.hears(&from, r)
		for _, k := range x.rumors {
			told[k.about[0]]++
		}
	}
	chi := 0.
	for i := range told {
		p := 1 - math.Pow(1-float64(from.rumors[i].weight())/sum, rumorsAtOne)
		chi += (told[i] - talks*p) * (told[i] - talks*p) / (talks * p * (1 - p))
	}
	if chi > 62.5 { // one in a thousand with 32 degrees of freedom
		t.Errorf("chi square is %.1f", chi)
	}
}

// TestVillagersMeet has two of them walk to each other again and again. One of the two hears something, and then neither for a while.
func TestVillagersMeet(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		b.place(-2, 64, -4, 9, 66, 5, "glass") // or they stroll out of sight
		b.place(-1, 64, -3, 8, 66, 4, "air")
		e, x := b.gossiper(0.5, 0.5)
		o, y := b.gossiper(6.5, 0.5)
		one, two := entity.UUID{1}, entity.UUID{2}
		x.notes(one, hasHurt, 200)
		y.notes(two, hasHurt, 200)
		heard := func() [2]int32 { return [2]int32{y.reputation(one), x.reputation(two)} }
		apart := func() float64 { return between(e.Body.Pos, o.Body.Pos) }

		b.until("the first talk", 2000, func() bool { return heard() != [2]int32{} })
		first := heard()
		if first != [2]int32{-180, 0} && first != [2]int32{0, -180} {
			t.Errorf("they heard %v", first)
		}
		if d := apart(); d > talkNear+0.5 || x.talk.with != o.ID || y.talk.with != e.ID || x.talked != y.talked {
			t.Errorf("they talk %v apart, with %d and %d, at %d and %d", math.Sqrt(d), x.talk.with, y.talk.with, x.talked, y.talked)
		}
		b.until("they stand together", 40, func() bool {
			at := e.Body.Pos
			b.pass(3)
			return e.Body.Pos == at
		})
		met, told := 0, x.talked
		x.rumors, y.rumors = nil, nil
		x.notes(one, hasHurt, 200)
		y.notes(two, hasHurt, 200)
		for was := x.talk.until; b.clock < uint64(told-5000+talkPause); b.pass(1) {
			if x.talk.until != was {
				met, was = met+1, x.talk.until
			}
		}
		equal(t, "too soon", heard(), [2]int32{})
		if met < 1 {
			t.Errorf("they met %d times in between", met)
		}
		b.until("another talk", 2000, func() bool { return heard() != [2]int32{} })
	})
}

// TestEitherOfTwoHears lets two villagers talk many times.
func TestEitherOfTwoHears(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		e, x := b.gossiper(0.5, 0.5)
		o, y := b.gossiper(2, 0.5)
		x.notes(entity.UUID{1}, hasHurt, 200)
		y.notes(entity.UUID{2}, hasHurt, 200)
		first := 0
		for range 40 {
			x.rumors, y.rumors = x.rumors[:1], y.rumors[:1]
			*now += talkPause
			tells(b.Entities, e, e.Logic.(*Mob), &deed{other: o.ID})
			tells(b.Entities, o, o.Logic.(*Mob), &deed{other: e.ID}) // in the same tick
			equal(t, "rumors in a talk", len(x.rumors)+len(y.rumors), 3)
			first += len(x.rumors) - 1
		}
		if first < 8 || first > 32 {
			t.Errorf("one of the two hears something in %d of 40 talks", first)
		}
	})
}

func TestWhoMeetsNobody(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		b.env.Shops = &testShop{}
		*now = 5000
		sky := b.env.Sky.(*testSky)
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.place(0, 64, 20, 8, 64, 20, "composter")
		about := entity.UUID{1}
		for _, c := range []struct {
			name  string
			meets bool
			day   int64
			set   func(e, o *entity.Entity, x, y *Villager)
		}{
			{"at noon without a job", true, 6000, nil},
			{"when villagers meet", true, 9500, nil},
			{"at work", false, 6000, func(_, _ *entity.Entity, x, y *Villager) {
				x.Mind.Site, y.Mind.Site = Spot{b.level.Dim.Key, geom.BlockPos{X: 0, Y: 64, Z: 20}}, Spot{b.level.Dim.Key, geom.BlockPos{X: 8, Y: 64, Z: 20}}
			}},
			{"at night", false, 13000, nil},
			{"in a raid", false, 9500, func(e, _ *entity.Entity, _, _ *Villager) { b.Alarm(e, WaveFights, 1000) }},
			{"during a trade", false, 9500, func(e, _ *entity.Entity, _, _ *Villager) { b.Interact(p, e, Touch{}) }},
			{"behind a wall", false, 9500, func(_, _ *entity.Entity, _, _ *Villager) { b.place(3, 64, -20, 3, 67, 20, "stone") }},
			{"too far away", false, 9500, func(_, o *entity.Entity, _, _ *Villager) { o.Body.Pos.X = 0.5 + talkReach + 1.5 }},
		} {
			sky.day = c.day
			e, x := b.gossiper(0.5, 0.5)
			o, y := b.gossiper(5.5, 0.5)
			for _, m := range []*entity.Entity{e, o} {
				m.Logic.(*Mob).Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
			}
			x.notes(about, hasHurt, 200)
			b.pass(dutyEvery + 1)
			if c.set != nil {
				c.set(e, o, x, y)
			}
			x.talk, y.talk = talk{}, talk{}
			met := false
			for range 300 {
				b.pass(1)
				met = met || x.talk.with != 0 || y.talk.with != 0
			}
			equal(t, c.name, met, c.meets)
			equal(t, "hears of 5 blocks away", y.reputation(about), int32(0))
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestDozingVillagersTalk has two in cells beside each other, with nobody around who could watch them.
func TestDozingVillagersTalk(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		for tireless, want := range map[bool]int32{true: 180, false: 0} {
			r := b.rooms[0]
			r.set.Dozes[Villagers], r.set.Tireless, r.doze = Doze{Beyond: 16}, tireless, 16+widestDozer
			_, x := b.gossiper(30.5, 0.5)
			_, y := b.gossiper(32.5, 0.5)
			x.notes(entity.UUID{1}, hasHurt, 200)
			y.notes(entity.UUID{2}, hasHurt, 200)
			*now += 5000
			b.pass(3 * talkEvery)
			equal(t, "what one hears of the other", -x.reputation(entity.UUID{2})-y.reputation(entity.UUID{1}), want)
			for _, e := range b.of("villager") {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestGossipIsSaved(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		e, x := b.gossiper(0.5, 0.5)
		empty, _ := b.Save(e).List("Gossips")
		equal(t, "without any", empty != nil && len(empty.Items) == 0, true)
		x.notes(entity.UUID{3: 1, 7: 2, 11: 3, 15: 4}, hasHelped, 25)
		x.faded = 77
		c := b.Save(e)
		list, _ := c.List("Gossips")
		first := list.Items[0].(*nbt.Compound)
		kind, _ := first.String("Type")
		about, _ := first.Get("Target")
		value, _ := first.Get("Value")
		equal(t, "type", kind, "minor_positive")
		equal(t, "target", [4]int32(about.([]int32)), [4]int32{1, 2, 3, 4})
		equal(t, "value", value, any(int32(25)))
		faded, _ := c.Get("LastGossipDecay")
		equal(t, "decay", faded, any(int64(77)))
		c.Delete("UUID")
		again, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		y := again.Logic.(*Mob).Nature.(*Villager)
		equal(t, "loaded", [2]int64{int64(y.reputation(x.rumors[0].about)), y.faded}, [2]int64{25, 77})

		z, m := b.put("zombie_villager", 4.5, 64, 0.5)
		equal(t, "zombies without any", b.Save(z).Has("Gossips"), false)
		m.Nature.(*deadVillager).notes(entity.UUID{1}, hasTraded, 5)
		c = b.Save(z)
		equal(t, "zombies", [2]bool{c.Has("Gossips"), c.Has("LastGossipDecay")}, [2]bool{true, false})
	})
}

// TestPaintedVillagersRememberOnce changes what clients see of a villager that has heard something.
func TestPaintedVillagersRememberOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, m := b.put("villager", 0.5, 64, 0.5)
		x := m.Nature.(*Villager)
		x.notes(entity.UUID{1}, hasHurt, 10)
		for range 3 {
			b.Paint(e, b.known.villager, [3]int32{int32(x.Type), int32(x.Job), 2})
		}
		equal(t, "rumors and reputation", [2]int32{int32(len(x.rumors)), x.reputation(entity.UUID{1})}, [2]int32{1, -10})
	})
}

func TestMobsLoadTheirListsOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		sniffer, m := b.put("sniffer", 4.5, 64, 0.5)
		x := m.Nature.(*Sniffer)
		x.dug = []Spot{{sniffer.Dim, geom.BlockPos{X: 1, Y: 64}}}
		warden, m := b.put("warden", 8.5, 64, 0.5)
		y := m.Nature.(*Warden)
		y.adds(entity.UUID{2}, 10)
		y.unread = []*nbt.Compound{nbt.NewCompound()}
		for range 3 {
			x.load(b.Entities, sniffer, b.Save(sniffer))
			y.load(b.Entities, warden, b.Save(warden))
		}
		equal(t, "places of the sniffer", len(x.dug), 1)
		equal(t, "whom the warden knows", [3]int32{int32(len(y.Grudges)), y.Grudges[0].points, int32(len(y.unread))}, [3]int32{1, 10, 1})
	})
}

// villageBlocks counts how often somebody asks for a block.
type villageBlocks struct {
	world.Blocks
	asked atomic.Int32
}

func (c *villageBlocks) Get(p geom.BlockPos) (registry.State, bool) {
	c.asked.Add(1)
	return c.Blocks.Get(p)
}

// TestGolemsIgnoreGossipAboutTheAbsent has a golem in a hall of villagers who have traded with players that are far away.
func TestGolemsIgnoreGossipAboutTheAbsent(t *testing.T) {
	asked := func(rumors bool) int32 {
		b := newPackLab(t, "26.4.1", &testSky{day: 2500})
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		_, m := b.put("iron_golem", 0.5, 64, 0.5)
		m.kind.goals = nil
		for i := range 40 {
			_, m, x := b.villager(float64(i%8)-3.5, float64(i/8)+2.5)
			if m.Still = true; rumors {
				x.notes(p.UUID, hasTraded, 2)
			}
		}
		b.pass(5)
		c := &villageBlocks{Blocks: b.level.Blocks}
		b.level.Blocks = c
		b.pass(20)
		return c.asked.Load()
	}
	if with, without := asked(true), asked(false); with > without {
		t.Errorf("%d blocks looked at with rumors, %d without", with, without)
	}
}
