package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
