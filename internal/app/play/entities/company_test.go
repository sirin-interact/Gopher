package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestTemptedAtOnce: on the official servers a pig that comes into the world sets out for food in its third or fourth tick.
func TestTemptedAtOnce(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	b.hold(p, "carrot", 1)
	b.pass(20)
	for range 10 {
		e, _ := b.put("pig", 0.5, 64, 0.5)
		if n := b.until("a pig sets out", 20, func() bool { return flatSquare(e.Body.Vel) > 0.0004 }); n < 3 || n > 4 {
			t.Errorf("a pig sets out after %d ticks", n)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestTheUnseenTemptNobody: of the ten blocks from which a pig notices food only two are left when nobody can be seen.
func TestTheUnseenTemptNobody(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 5.5, 64, 0.5)
	b.hold(p, "carrot", 1)
	b.AddEffect(p.Entity, Effect{ID: b.data.ID(effectTypes, "minecraft:invisibility"), Ticks: Endless}, "", nil)
	b.pass(20)
	e, m := b.put("pig", 0.5, 64, 0.5)
	tempted := func() bool { return m.mind.feeder == p.ID }
	for range 100 {
		if b.pass(1); tempted() {
			t.Fatalf("a pig follows somebody it cannot see from %.1f blocks away", flat(e, p.Entity))
		}
	}
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 4, Y: 64, Z: 0.5}})
	b.until("it notices who stands next to it", 10, tempted)
}

// TestSneakersTemptFromCloser: on the official servers pigs came to a player who sneaks from 7.4 blocks away, but not from 8.6.
func TestSneakersTemptFromCloser(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "carrot", 1)
	for _, c := range []struct {
		sneaks bool
		away   float64
		comes  bool
	}{{false, 9.6, true}, {true, 7.4, true}, {true, 8.6, false}} {
		p.SetFlag(b.known.flags, flagSneaking, c.sneaks)
		e, m := b.put("pig", 0.5+c.away, 64, 0.5)
		if b.pass(4); (m.mind.feeder == p.ID) != c.comes {
			t.Errorf("sneaks: %v, a pig %.1f blocks away comes: %v", c.sneaks, c.away, !c.comes)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestYoungOnesFollowAtOnce: the first way fails because they are still in the air, and the next look is ten ticks later.
func TestYoungOnesFollowAtOnce(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{})
	for _, name := range []string{"cow", "fox"} {
		grown, m := b.put(name, 6.5, 64, 0.5)
		m.Still = true
		b.pass(20)
		for range 10 {
			e, m := b.put(name, 0.5, 64, 0.5)
			b.SetGrowth(e, -9000)
			follows := func() bool { return len(m.mind.way) > 0 && between(m.mind.goal, grown.Body.Pos) < 0.01 }
			if n := b.until("a young "+name+" sets out", 30, follows); n < 10 || n > 11 {
				t.Errorf("a young %s sets out after %d ticks", name, n)
			}
			b.exit(e, entity.Discarded)
		}
	}
}

// keepsOnly takes all goals away from a being but for some.
func keepsOnly(m *Mob, names ...string) {
	kind := *m.kind
	kind.goals, kind.hunts = slices.DeleteFunc(slices.Clone(kind.goals), func(g goal) bool { return !slices.Contains(names, g.name) }), nil
	m.kind = &kind
}

// TestNothingKeepsYoungOnesFromFollowing: on the official servers a calf that was hit gets 5.3 blocks closer to its mother in 40 ticks,
// and one on its way to food turns to her every ten ticks and has come 2.5 of 3.6 blocks far after 30.
func TestNothingKeepsYoungOnesFromFollowing(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 20.5)
	mother, m := b.put("cow", 8.5, 64, 0.5)
	m.Still = true
	b.pass(20)
	young := func() *entity.Entity {
		e, m := b.put("cow", 0.5, 64, 0.5)
		keepsOnly(m, "panic", "tempt", "follow_parent")
		b.SetGrowth(e, -childhood)
		return e
	}
	far := 0
	for range 10 {
		e := young()
		b.pass(5)
		b.Hurt(e, b.Damage("minecraft:player_attack"), 1)
		b.pass(60)
		far += int(switched(flat(e, mother) > 5.5))
		b.exit(e, entity.Discarded)
	}
	if far > 4 {
		t.Errorf("%d of 10 calves that were hit are not with their mother", far)
	}
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -5.5, Y: 64, Z: 0.5}})
	b.hold(p, "wheat", 1)
	b.pass(2)
	e := young()
	if b.pass(30); e.Body.Pos.X < -2.6 {
		t.Errorf("a calf between food and its mother has gone %.1f blocks", 0.5-e.Body.Pos.X)
	}
}

// TestFoodKeepsFoalsFromFollowing: on the official servers a mare does not turn a foal away from food, as a cow does a calf, but one that
// was hit goes on to her.
func TestFoodKeepsFoalsFromFollowing(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", -5.5, 64, 0.5)
		b.hold(p, "golden_carrot", 1)
		for _, name := range []string{"horse", "donkey"} {
			mare, m := b.put(name, 6.5, 64, 0.5)
			m.Still = true
			e, m := b.put(name, 0.5, 64, 0.5)
			b.SetGrowth(e, -childhood)
			for range 30 {
				if b.pass(1); e.Body.Vel.X > 0 {
					t.Fatalf("a young %s turns away from food", name)
				}
			}
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 30.5}})
			b.Hurt(e, b.Damage("minecraft:player_attack"), 1)
			b.until("it goes to the mare", 40, func() bool { return m.mind.pace == 1 && between(m.mind.goal, mare.Body.Pos) < 0.01 })
			b.exit(e, entity.Discarded)
			b.exit(mare, entity.Discarded)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -5.5, Y: 64, Z: 0.5}})
		}
	})
}

// TestOneBlowOnePanic: on the official servers all of these run for 100 to 120 ticks after a blow, from a tick of their own on.
func TestOneBlowOnePanic(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"goat", "armadillo", "sniffer", "camel", "frog", "allay"} {
			if b.Types.ID(key.Key("minecraft:"+name)) < 0 {
				continue
			}
			e, m := b.put(name, 0.5, 64, 0.5)
			b.pass(3)
			b.Hurt(e, b.Damage("minecraft:hot_floor"), 1)
			b.until(name+" takes fright", brainLooks, func() bool { return m.mind.brain.fears > 0 })
			if n := b.until(name+" calms down", 200, func() bool { return m.mind.brain.fears == 0 }); n < brainFear-1 || n > brainFear+brainFearMore {
				t.Errorf("a %s runs for %d ticks", name, n)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFrogsAndAxolotlsNoticeMatesLate: on the official servers they set out for each other after 4 to 20 ticks, unlike cows.
func TestFrogsAndAxolotlsNoticeMatesLate(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 40)
		for name, food := range map[string]string{"frog": "slime_ball", "axolotl": "tropical_fish_bucket"} {
			late, hungry := 0, 0
			for range 12 {
				e, m := b.put(name, 0.5, 64, 0.5)
				o, x := b.put(name, 5.5, 64, 0.5)
				m.Love, x.Love = 600, 600
				n := b.until(name+" has a mate", brainLooks, func() bool { return m.mind.mate != 0 || x.mind.mate != 0 })
				late += int(switched(n > 4))
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
				b.goes(p, -4.5, 64, 0.5)
				b.hold(p, food, 1)
				e, m = b.put(name, 0.5, 64, 0.5)
				n = b.until(name+" has seen the food", brainLooks+2, func() bool { return m.mind.feeder != 0 })
				hungry += int(switched(n > 4))
				b.exit(e, entity.Discarded)
				b.goes(p, 0.5, 64, 40)
			}
			if late == 0 || hungry == 0 {
				t.Errorf("%d of 12 %ss notice a mate late, %d food", late, name, hungry)
			}
		}
	})
}
