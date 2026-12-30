package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestOthersSendMobs(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	b.pass(2)
	b.Mute(e, 0, true) // or it goes elsewhere at times
	to := geom.Vec3{X: 9.5, Y: 64, Z: 0.5}
	if way, ok := b.FindWay(e, to, 0); !ok || !way.Reaches || way.Places[len(way.Places)-1] != (geom.BlockPos{X: 9, Y: 64}) {
		t.Errorf("the way is %+v", way)
	}
	if _, ok := b.WayOf(e); ok {
		t.Error("it goes a way that was only looked for")
	}
	equal(t, "goes", b.Send(e, to, 1, 0), true)
	b.pass(20)
	way, _ := b.WayOf(e)
	if b.Stay(e); way.Next == 0 || m.mind.at < len(m.mind.way) {
		t.Errorf("a cow that was sent away and stopped: %+v", way)
	}
	b.Send(e, to, 1, 0)
	b.until("it is there", 200, func() bool { return math.Hypot(e.Body.Pos.X-to.X, e.Body.Pos.Z-to.Z) < 1 })

	m.Still = true
	equal(t, "goes without a will", b.Send(e, geom.Vec3{Y: 64}, 1, 0), false)
	m.Still = false
	b.exit(e, entity.Discarded)
	equal(t, "goes when it is gone", b.Send(e, geom.Vec3{Y: 64}, 1, 0), false)
}

// TestOthersSendRiders sends a zombie away that steers a horse.
func TestOthersSendRiders(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 8.5)
	e, v := b.jockey("zombie", "zombie_horse", 0.5, 0.5)
	b.pass(2)
	b.Mute(e, 0, true)
	b.Mute(v, 0, true)
	to := geom.Vec3{X: 9.5, Y: 64, Z: 0.5}
	equal(t, "goes", b.Send(e, to, 1, 0), true)
	b.until("they are there", 200, func() bool { return math.Hypot(v.Body.Pos.X-to.X, v.Body.Pos.Z-to.Z) < 2 })
	equal(t, "still rides", e.Vehicle, v.ID)
}

func TestRulesOfPluginsHoldBackGoals(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	flees := func(want bool, what string) {
		t.Helper()
		b.Stay(e)
		m.pause = 0
		b.Hurt(e, b.Damage("minecraft:lava"), 0.1)
		at := e.Body.Pos
		b.pass(60)
		if far := math.Sqrt(between(e.Body.Pos, at)); far > 2 != want {
			t.Errorf("%s it runs %.1f blocks", what, far)
		}
	}
	flees(true, "without a rule")
	b.until("it calms down", 200, func() bool { return b.Ranks(e)[0] > 1 })
	b.Rule(e, [parts]int8{0, Unruled, Unruled, Unruled})
	flees(false, "while something more important uses its legs")
	b.Rule(e, [parts]int8{3, Unruled, Unruled, Unruled})
	flees(true, "while something less important uses its legs")
	b.Rule(e, [parts]int8{Unruled, Unruled, Unruled, Unruled})
	b.Mute(e, Walks, false)
	flees(false, "without goals for its legs")
}
