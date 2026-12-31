package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestCreakingFallsAsleep at once when nobody is left whom it could hunt, and with the next look for players when they are far away.
func TestCreakingFallsAsleep(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			what        string
			does        func(e *entity.Entity)
			least, most int // ticks, 0 for never
		}{
			{"looks at it", func(*entity.Entity) {}, 0, 0},
			{"creative mode", func(*entity.Entity) { b.SetMode(p, Creative) }, 1, 2},
			{"spectator", func(*entity.Entity) { b.SetMode(p, Spectator) }, 1, 2},
			{"31 blocks away", func(e *entity.Entity) { b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 31.5}}) }, 0, 0},
			{"33 blocks away", func(e *entity.Entity) { b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 33.5}}) }, 1, creakingLooks + 1},
		} {
			b.SetMode(p, Survival)
			e, _, x := b.creaking(0.5, 8.5, nil)
			b.pass(3)
			equal(t, c.what+", is held before that", x.stiff && x.awake, true)
			c.does(e)
			n := 0
			for ; x.awake && n < 60; n++ {
				b.pass(1)
			}
			if c.most == 0 {
				equal(t, c.what+", stays awake", x.awake, true)
			} else if n < c.least || n > c.most {
				t.Errorf("%s: falls asleep after %d ticks", c.what, n)
			} else {
				equal(t, c.what+", can move", x.stiff, false)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWhereCreakingsAreSeen looks through a wall with a hole in front of the eyes, the middle and the feet of one.
func TestWhereCreakingsAreSeen(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			hole int32
			held bool
		}{{0, false}, {66, true}, {65, true}, {64, true}} {
			b.blocks.Fill(-8, 64, 7, 8, 70, 7, "stone")
			if c.hole > 0 {
				b.blocks.Fill(-8, c.hole, 7, 8, c.hole, 7, "air")
			}
			e, _, x := b.creaking(0.5, 8.5, nil)
			b.pass(2)
			equal(t, fmt.Sprint("is held by a look through a hole at the height ", c.hole), x.held, c.held)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWatchedCreakingsStayWhereTheyAre whatever pushes them.
func TestWatchedCreakingsStayWhereTheyAre(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		cart := b.launch("minecart", 1.2, 64, 0.5)
		for _, watched := range []bool{true, false} {
			e, m, x := b.creaking(0.5, 0.5, nil)
			x.stiff = watched
			for what, push := range map[string]func(){
				"a hit":     func() { b.Knock(e, &m.Living, nil, ShovedByHit, 1, 1, 0) },
				"a cart":    func() { cart.Logic.(*Cart).nudges(cart, e) },
				"a vehicle": func() { b.yields(e, cart, geom.Vec3{X: 0.1}, false) },
			} {
				e.Body.Vel, e.Next = geom.Vec3{}, e.Body
				push()
				moved := e.Body.Vel != (geom.Vec3{}) || e.Next.Vel != (geom.Vec3{})
				equal(t, fmt.Sprintf("%s pushes one, watched: %t", what, watched), moved, !watched)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestCreakingTellsOnlyNews: clients know how one is at first.
func TestCreakingTellsOnlyNews(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, _ := b.put("creaking", 0.5, 64, 0.5)
		b.pass(3)
		for _, field := range []string{"CAN_MOVE", "IS_ACTIVE", "IS_TEARING_DOWN"} {
			equal(t, "tells at first "+field, b.deepShown(e, "Creaking", field), any(nil))
		}
		p, _ := b.join("Anna", 0.5, 64, -8.5)
		b.until("it is held", 40, func() bool { return b.deepShown(e, "Creaking", "CAN_MOVE") == any(false) })
		equal(t, "is awake", b.deepShown(e, "Creaking", "IS_ACTIVE"), any(true))
		b.SetMode(p, Creative)
		b.pass(2)
		equal(t, "can move again", b.deepShown(e, "Creaking", "CAN_MOVE"), any(true))
	})
}
