package entities

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// drowsy lets everything rest that is farther than 32 blocks from a player.
func drowsy(change func(*Settings)) func(*Env) {
	return decided(func(set *Settings) {
		for h := range set.Dozes {
			set.Dozes[h] = Doze{Beyond: 32}
		}
		set.Tireless, set.Fearful = true, true
		if change != nil {
			change(set)
		}
	})
}

// strolls reports whether a being has moved within some ticks.
func (b *lab) strolls(e *entity.Entity, ticks int) bool {
	at := e.Body.Pos
	for range ticks {
		if b.pass(1); e.Body.Pos != at {
			return true
		}
	}
	return false
}

func TestDozing(t *testing.T) {
	b := newMeadow(t, drowsy(nil))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	near, m := b.put("cow", 30.5, 64, 0.5)
	far, n := b.put("cow", 34.5, 64, 0.5)
	m.Stays, n.Stays = true, true
	b.pass(20)
	if !b.strolls(near, 2000) {
		t.Error("a cow near a player stands still")
	}
	if b.strolls(far, 2000) {
		t.Error("a cow far away goes for a walk")
	}
	old := far.Age
	b.pass(7)
	equal(t, "older by", far.Age-old, int32(7))
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
	if !b.strolls(far, 2000) {
		t.Error("a cow does not wake up when a player comes")
	}
}

func TestDozingDoesNotRepeatTheLastBreath(t *testing.T) {
	b := newMeadow(t, drowsy(nil))
	b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("cow", 34.5, 64, 0.5)
	m.Stays = true
	b.pass(20)
	if (e.Age+int32(e.ID))%napGap == 0 {
		b.pass(1)
	}
	// The breeding cooldown still runs on a tick when the cow skips everything else.
	m.Growth, m.inhaled, m.hopped = 100, m.Air-1, true
	listener := &motionListener{}
	b.env.Listener, b.Entities.hears = listener, Breaths|Hops
	b.pass(1)
	equal(t, "cooldown", m.Growth, int32(99))
	equal(t, "no stale events", listener.heard, "")
	equal(t, "no jump pending", m.hopped, false)
	equal(t, "no change of air", m.Air, fullAir)
}

func TestRaidersDoNotDoze(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		drowsy(nil)(&b.env)
		b.Reconfigure()
		b.join("Anna", -45.5, 64, 0.5)
		raider, m := b.put("pillager", 45.5, 64, 0.5)
		m.Stays = true
		b.pass(60)
		RaiderOf(raider).Goal = &geom.BlockPos{X: 0, Y: 64, Z: 0}
		if b.strolls(raider, 400) {
			t.Errorf("%s: a pillager without a raid goes for a walk", v)
		}
		b.Enlist(raider, 1, 1)
		if b.pass(200); raider.Body.Pos.X > 35 {
			t.Errorf("%s: a raider gets no farther than %.1f", v, raider.Body.Pos.X)
		}
	}
}

func TestDozersFeelWhatHappens(t *testing.T) {
	b := newMeadow(t, drowsy(func(set *Settings) { set.Dozes[Animals].Beyond = 16 }))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 40.5, 64, 40.5)
	m.Stays = true
	b.pass(60)
	b.place(38, 63, 38, 42, 63, 42, "air")
	b.pass(60)
	if cow.Body.Pos.Y > 63 {
		t.Errorf("the cow is at %v although its ground is gone", cow.Body.Pos)
	}

	pig, m := b.put("pig", -40.5, 64, 40.5)
	m.Stays = true
	b.pass(60)
	b.Hurt(pig, Source{Type: b.Damage("minecraft:mob_attack").Type, By: p.Entity}, 1)
	if !b.strolls(pig, 60) {
		t.Error("a pig that was hurt does not run away")
	}

	young, m := b.put("chicken", 40.5, 64, -40.5)
	m.Stays = true
	b.SetGrowth(young, -100)
	b.pass(110)
	equal(t, "growth", m.Growth, 0)
	b.SetGrowth(young, 50)
	b.pass(60)
	equal(t, "pause of the parent", m.Growth, 0)
}

func TestDozersWakeUp(t *testing.T) {
	b := newMeadow(t, drowsy(func(set *Settings) { set.Dozes[Animals] = Doze{Beyond: 16, Every: 100, For: 40, Most: 2} }))
	b.join("Anna", 0.5, 64, 0.5)
	var herd []*entity.Entity
	for i := range 40 {
		e, m := b.put("cow", 40.5, 64, float64(i)-20)
		m.Stays = true
		herd = append(herd, e)
	}
	most, total, was := 0, 0, map[*entity.Entity]bool{}
	for range 2000 {
		b.pass(1)
		began := 0
		for _, e := range herd {
			awake := e.Logic.(*Mob).awake > b.clock
			if awake && !was[e] {
				began++
			}
			was[e] = awake
		}
		most, total = max(most, began), total+began
	}
	if most == 0 || most > 8 || total < 400 {
		t.Errorf("%d wake up in one tick and %d in 2000", most, total)
	}
}

func TestOldDozersVanish(t *testing.T) {
	b := newMeadow(t, drowsy(nil))
	b.join("Anna", 0.5, 64, 0.5)
	b.put("zombie", 40.5, 64, 0.5)
	b.rooms[0].groups[b.data.Entities[b.Types.ID("minecraft:zombie")].Category].Vanish = 38
	b.pass(8)
	equal(t, "zombies", len(b.of("zombie")), 0)
}

func TestDozingItems(t *testing.T) {
	b := newMeadow(t, drowsy(func(set *Settings) { set.Dozes[Things].Beyond, set.ItemLife = 16, 300 }))
	b.join("Anna", 0.5, 64, 0.5)
	falls := b.drop("stone", 1, 40.5, 70, 0.5)
	b.pass(60)
	near(t, "height of a stone that fell", falls.Body.Pos.Y, 64)
	it := falls.Logic.(*Item)
	equal(t, "asleep", it.lies(&b.workers[0], falls) || (falls.Age+1+int32(falls.ID))%napGap == 0 || (falls.Age+1)%mergeResting == 0, true)
	b.place(38, 63, -2, 42, 63, 2, "air")
	b.pass(60)
	if falls.Body.Pos.Y > 63 {
		t.Errorf("the stone is at %v although its ground is gone", falls.Body.Pos)
	}
	for range 5 { // whatever their numbers are
		one, two := b.drop("stone", 1, 40.5, 64, 20.5), b.drop("stone", 1, 40.7, 64, 20.5)
		b.pass(mergeResting)
		equal(t, "heaps that flowed together", alive(one) != alive(two), true)
		b.Vanish(one)
		b.Vanish(two)
	}
	b.pass(100)
	equal(t, "stone after its time", alive(falls), false)
}

func TestSpectatorsLetSleep(t *testing.T) {
	for _, unseen := range []bool{false, true} {
		b := newMeadow(t, drowsy(func(set *Settings) { set.Unseen = unseen }))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Spectator)
		cow, m := b.put("cow", 10.5, 64, 0.5)
		m.Stays = true
		b.pass(20)
		walks := false
		for range 20 {
			m.mind.idle = 0 // or it stays where it is after a while
			walks = walks || b.strolls(cow, 100)
		}
		equal(t, "the cow walks", walks, !unseen)
	}
}

func TestDozingVillagers(t *testing.T) {
	b := newMeadow(t, drowsy(nil))
	b.join("Anna", 0.5, 64, 0.5)
	v, m := b.put("villager", 45.5, 64, 0.5)
	m.Stays, m.mind.pout = true, 5
	b.pass(60)
	equal(t, "pouts", m.mind.pout, 0)
	z, hunter := b.put("zombie", 51.5, 64, 0.5)
	hunter.Stays, hunter.Still = true, true
	b.until("it is afraid of the zombie", 2*dreadLooks, func() bool { return villagerOf(v).fears.of == z.ID })
	b.until("it is far away from the zombie", 400, func() bool { return between(v.Body.Pos, z.Body.Pos) > zombieDread*zombieDread })
}

// A villager that dozes wakes up for so long that it notices a monster for sure, which takes two looks.
func TestDozingVillagersFearMonsters(t *testing.T) {
	b := newMeadow(t, drowsy(func(set *Settings) { set.Tireless = false }))
	b.join("Anna", 0.5, 64, 0.5)
	for range 60 {
		e, _, x := b.villager(45.5, 0.5)
		b.pass(5)
		z, m := b.put("zombie", 46.5, 64, 0.5) // so close that it does not stroll out of reach
		m.Still = true
		b.until("it is afraid", 3*dreadLooks, func() bool { return x.fears.of == z.ID })
		b.exit(z, entity.Discarded)
		b.exit(e, entity.Discarded)
	}
}

// TestAwakeAsBefore: mobs near players, and all of them when the settings are off, do exactly what they do without the settings.
func TestAwakeAsBefore(t *testing.T) {
	run := func(change func(*Settings)) string {
		b, _ := newRealLab(t, 4)
		b.landscape(4)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		set := Usual()
		change(&set)
		b.rooms[0].settle(b.Entities, set)
		b.scatterThings(50, 50, 40)
		b.scatterBeings(200)
		for range 300 {
			b.pass(1)
			b.SetHealth(p.Entity, 20)
		}
		return b.hash()
	}
	before := run(func(*Settings) {})
	equal(t, "without a distance", run(func(set *Settings) { set.Tireless, set.Fearful, set.Unseen = true, true, true }), before)
	equal(t, "with everything near", run(func(set *Settings) {
		for h := range set.Dozes {
			set.Dozes[h] = Doze{Beyond: 1000, Every: 10, For: 10, Most: 5}
		}
	}), before)
}

// spread puts mobs around a player, one of ten of them close by.
func (b *lab) spread(n int) {
	r := rand.New(rand.NewPCG(5, 5))
	b.join("Anna", 0, 0, 0)
	b.Move(b.Players()[0].Entity, Place{Level: b.level, Pos: geom.Vec3{X: 100.5, Y: 58, Z: 100.5}})
	for i := range n {
		at := geom.Vec3{X: r.Float64()*40 + 80, Y: 55, Z: r.Float64()*40 + 80}
		if i%10 != 0 {
			at.X = r.Float64()*float64(herdRegionsX*64-250) + 200
		}
		kind := []string{"cow", "sheep", "zombie", "pig", "chicken"}[i/10%5]
		e := b.Spawn(b.level, b.Types.ID(key.Full(kind)), at, Summoned)
		e.Logic.(*Mob).Stays = true
	}
}

func BenchmarkDozing(b *testing.B) {
	for _, reach := range []int32{0, 32} {
		b.Run(fmt.Sprint("beyond ", reach, " blocks"), func(b *testing.B) {
			took, _ := herd(b, 1, max(b.N, 400), 400, func(l *lab) {
				set := Usual()
				for h := range set.Dozes {
					set.Dozes[h] = Doze{Beyond: reach, Every: 600, For: 100, Most: 4}
				}
				set.Tireless, set.Fearful = true, true
				l.rooms[0].settle(l.Entities, set)
				l.spread(2000)
			})
			report(b, took)
		})
	}
}

func TestDozingAllocatesNothing(t *testing.T) {
	b, _ := newPlain(t)
	set := Usual()
	for h := range set.Dozes {
		set.Dozes[h] = Doze{Beyond: 32, Every: 600, For: 100, Most: 4}
	}
	b.rooms[0].settle(b.Entities, set)
	b.spread(500)
	b.pass(100)
	tk, m := &tick.Tick{Levels: []*tick.Level{b.level}}, motion{b.Entities}
	var regions []tick.RegionKey
	var intents []tick.Intent
	chunks := make([]geom.ChunkPos, 16)
	once := func() {
		regions = m.Regions(tk, regions[:0])
		intents = intents[:0]
		for _, k := range regions {
			if k.X < 3 {
				continue // where the player is
			}
			for i := range int32(16) {
				chunks[i] = geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}
			}
			intents = m.Compute(tk, 0, k, chunks, intents)
		}
		b.clock++
	}
	once()
	if n := testing.AllocsPerRun(50, once); n > 0 {
		t.Errorf("%v allocations in a tick", n)
	}
}
