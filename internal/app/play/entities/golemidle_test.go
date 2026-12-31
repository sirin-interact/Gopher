package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestCopperGolemWanders has the walks of a golem without chests. On the official server one took 2.9 blocks, rests 94 ticks, and it was on the
// move for .30 of the time.
func TestCopperGolemWanders(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	b.testChests()
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	home := Place{Level: b.level, Pos: e.Body.Pos}
	walks, moves, blocks, moved := 0, 0, 0.0, false
	const ticks = 40000
	for range ticks {
		if math.Abs(e.Body.Pos.X)+math.Abs(e.Body.Pos.Z) > 30 && !moved {
			b.Move(e, home)
		}
		was := e.Body.Pos
		b.pass(1)
		step := math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z)
		if step > 0.001 {
			moves, blocks = moves+1, blocks+step
			if !moved {
				walks++
			}
		}
		moved = step > 0.001
	}
	if mean, share, rest := blocks/float64(walks), float64(moves)/ticks, float64(ticks-moves)/float64(walks); mean < 2.5 || mean > 3.3 || share < 0.26 || share > 0.35 || rest < 80 || rest > 110 {
		t.Errorf("walks of %v blocks, rests of %v ticks, on the move for %v of the time", mean, rest, share)
	}

	b.place(-20, 64, -20, 20, 64, 20, "water")
	b.Move(e, home)
	m.mind.way, m.mind.at = nil, 0
	b.pass(600)
	if far := math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5); far > 0.5 {
		t.Errorf("goes %v blocks in water", far)
	}
}

// TestRootedCopperGolemsGiveUpTheirWays has golems with a speed of 0. The others turn towards their way once and never again.
func TestRootedCopperGolemsGiveUpTheirWays(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	m.SetBase(b.known.speed, 0)
	b.pass(3)
	equal(t, "there is a way", b.shoreThought(e).walk(geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, 1, 0), true)
	was := m.mind.since
	b.until("it looks for another one", 2*restCheck+copperGolemCalm+copperGolemCalmMore, func() bool { return m.mind.since != was })

	for _, name := range []string{"iron_golem", "snow_golem", "zombie"} {
		e, m := b.put(name, 20.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		b.pass(3)
		equal(t, "there is a way", b.shoreThought(e).walk(geom.Vec3{X: 25.5, Y: 64, Z: 0.5}, 1, 0), true)
		for range 3 * restCheck {
			b.shoreThought(e).follow()
		}
		equal(t, name+" is still on its way", b.shoreThought(e).walking(), true)
		b.exit(e, entity.Discarded)
	}
}
