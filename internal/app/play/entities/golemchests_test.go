package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestCopperGolemWaitsAfterItsBirth(t *testing.T) {
	for range 5 {
		b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
		c := b.testChests()
		b.chest(c, "copper_chest", 1, 64, 0)
		_, m := b.put("copper_golem", 0.5, 64, 0.5)
		x := m.Nature.(*CopperGolem)
		b.pass(copperGolemNew - 1)
		equal(t, "chests at first", len(c.opened)+int(x.busy), 0)
		b.until("it looks for a chest", copperGolemNewMore+3, func() bool { return x.busy != 0 })
	}
}

// TestCopperGolemArm has from where golems reach a chest at 3 0. It counts along each axis, not around.
func TestCopperGolemArm(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	at := b.chest(c, "copper_chest", 3, 64, 0)
	e, _ := b.put("copper_golem", 0.5, 64, 0.5)
	for _, x := range []struct {
		dx, up, dz float64
		want       bool
	}{{1.45, 0, 1.45, true}, {1.55, 0, 0, false}, {0, 0, 1.55, false}, {1.1, 1, 1.1, true}, {1.25, 1, 0, false}} {
		edit(e, func(b *entity.Body) { b.Pos = geom.Vec3{X: 3.5 + x.dx, Y: 64 + x.up, Z: 0.5 + x.dz} })
		equal(t, "reaches it", b.shoreThought(e).copperGolemAt(at), x.want)
	}
}

// TestCopperGolemQueues has a chest that somebody else uses.
func TestCopperGolemQueues(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	at := b.chest(c, "copper_chest", 12, 64, 0)
	c.users[at] = 12345
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	x := m.Nature.(*CopperGolem)
	x.wait = 0
	b.until("it waits", 400, func() bool { return x.queues })
	b.pass(100)
	if far := 12.5 - e.Body.Pos.X; far < 3.5 || far > 3.7 {
		t.Errorf("waits %v blocks away", far)
	}
	delete(c.users, at)
	was := e.Body.Pos
	b.pass(copperGolemWaits)
	equal(t, "stands", e.Body.Pos, was)
	b.until("it goes on", 4, func() bool { return e.Body.Pos != was })
	b.until("it is at the chest", 100, func() bool { return len(c.opened) > 0 })
}

// TestCopperGolemGoesOnlyAllTheWay has a chest behind glass that is closer than another one.
func TestCopperGolemGoesOnlyAllTheWay(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	b.place(5, 64, -1, 7, 65, 1, "glass")
	b.chest(c, "chest", 6, 64, 0)
	b.chest(c, "chest", -9, 64, 0, b.stack("cobblestone", 60), b.stack("cobblestone", 64), b.stack("cobblestone", 58))
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	x := m.Nature.(*CopperGolem)
	b.pass(1)
	m.Gear[MainHand], x.wait = b.stack("cobblestone", 16), 0
	b.quiet()
	most, looked := e.Body.Pos.X, float32(180)
	b.until("it puts everything away", 400, func() bool {
		most, looked = max(most, e.Body.Pos.X), min(looked, max(between180(e.Body.HeadYaw+90), -between180(e.Body.HeadYaw+90)))
		return m.Gear[MainHand].Count == 0
	})
	if most > 1 {
		t.Errorf("it went to %v first", most)
	}
	if looked < 80 {
		t.Errorf("it looked at the closer chest, up to %v degrees", looked)
	}
	equal(t, "others see how its hand gets empty", count[*out.Equipment](b.audience.watchers), 1)
}

// TestCopperGolemGoesFar has a chest at the end of its reach, and others behind walls that are so many blocks long to each side.
func TestCopperGolemGoesFar(t *testing.T) {
	for _, c := range []struct {
		away, wall int32
		want       bool
	}{{31, 0, true}, {6, 12, true}, {6, 16, false}} {
		b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
		b.chest(b.testChests(), "chest", c.away, 64, 0)
		if c.wall > 0 {
			b.place(3, 64, -c.wall, 3, 66, c.wall, "stone")
		}
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		b.pass(1)
		m.Gear[MainHand], m.Nature.(*CopperGolem).wait = b.stack("cobblestone", 16), 0
		for range 600 {
			b.pass(1)
		}
		if got := m.Gear[MainHand].Count == 0; got != c.want {
			t.Errorf("chest %d blocks away behind a wall of %d: it gets there: %v, is at %v", c.away, c.wall, got, e.Body.Pos)
		}
	}
}
