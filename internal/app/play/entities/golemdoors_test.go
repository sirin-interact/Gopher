package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestCopperGolemAtADoor has when a golem of the official server opens and shuts a door on its way.
func TestCopperGolemAtADoor(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	c := b.testChests()
	b.place(4, 64, -48, 4, 66, 47, "stone")
	b.place(4, 64, 0, 4, 64, 0, "oak_door[facing=west,half=lower]")
	b.place(4, 65, 0, 4, 65, 0, "oak_door[facing=west,half=upper]")
	b.chest(c, "copper_chest", 8, 64, 0)
	open := func() bool {
		state, _ := b.level.Blocks.Get(geom.BlockPos{X: 4, Y: 64})
		v, _ := b.data.BlockOf(state).Value(state, "open")
		return v == "true"
	}
	for watch := range int32(copperGolemWatch) {
		e, m := b.put("copper_golem", 0.5, 64, 0.5)
		x := m.Nature.(*CopperGolem)
		x.watch, x.wait = watch, 100 // left from an earlier way
		m.kind.goals[slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.name == "water_avoiding_random_stroll" })].begin = func(*thought) bool { return false }
		b.pass(5)
		x.wait = 0
		near := 0
		b.until("it opens the door", 200, func() bool {
			if e.Body.Pos.X > 3 {
				near++
			}
			return open()
		})
		if near != 21 {
			t.Errorf("was close to the door for %d ticks", near)
		}
		b.until("it shuts the door", 100, func() bool { return !open() })
		if far := e.Body.Pos.X - 4; far < 1.6 || far > 1.9 {
			t.Errorf("%v blocks behind it", far)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestCopperGolemAtTwoDoors has doors right behind each other, and with one block between them. It opens the second one before it is far enough
// from the first to shut it.
func TestCopperGolemAtTwoDoors(t *testing.T) {
	for _, second := range []int32{5, 6} {
		for _, way := range []int32{-1, 1} {
			b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
			c := b.testChests()
			for _, x := range []int32{4 * way, second * way} {
				b.place(x, 64, -48, x, 66, 47, "stone")
				b.place(x, 64, 0, x, 64, 0, "oak_door[facing=west,half=lower]")
				b.place(x, 65, 0, x, 65, 0, "oak_door[facing=west,half=upper]")
			}
			b.chest(c, "copper_chest", 12*way, 64, 0)
			_, m := b.put("copper_golem", 0.5, 64, 0.5)
			b.pass(5)
			m.Nature.(*CopperGolem).wait = 0
			b.until("it is at the chest", 300, func() bool { return len(c.opened) > 0 })
			for _, x := range []int32{4 * way, second * way} {
				state, _ := b.level.Blocks.Get(geom.BlockPos{X: x, Y: 64})
				v, _ := b.data.BlockOf(state).Value(state, "open")
				equal(t, "open behind it", v, "false")
			}
		}
	}
}
