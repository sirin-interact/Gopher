package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestBodiesTurnAfterHeads has how far heads of the official server went back after a look to the side, by the ticks for which they had been still.
func TestBodiesTurnAfterHeads(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for still, want := range map[int]float64{5: 76, 8: 75, 10: 68, 12: 52, 14: 38, 16: 23, 25: 0} {
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		th := b.shoreThought(e)
		th.turnHead()
		for range 90/headTurn + still + 1 - lookFor {
			th.lookAt(plus(th.b.Pos, geom.Vec3{X: 5, Y: float64(m.eyes)}), headTurn)
			th.turnHead()
		}
		for range 60 {
			th.turnHead()
		}
		if back := float64(th.b.HeadYaw + 90); math.Abs(back-want) > 1.5 {
			t.Errorf("after %d ticks it went back by %v, want %v", still, back, want)
		}
		for range 20 {
			m.mind.went = 0.1
			th.turnHead()
		}
		equal(t, "ahead while it walks", th.b.HeadYaw, 0)
		b.exit(e, entity.Discarded)
	}

	// Somebody who goes around it slowly, by so many degrees in a tick.
	for turn, want := range map[float64]float64{0.5: 1, 5: 75} {
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		th := b.shoreThought(e)
		th.turnHead()
		for i := range int(150 / turn) {
			sin, cos := math.Sincos(turn * float64(i) * math.Pi / 180)
			th.lookAt(plus(th.b.Pos, geom.Vec3{X: -5 * sin, Y: float64(m.eyes), Z: 5 * cos}), headTurn)
			th.turnHead()
		}
		was := th.b.HeadYaw
		for range 60 {
			th.turnHead()
		}
		if back := float64(was - th.b.HeadYaw); math.Abs(back-want) > 10 {
			t.Errorf("after %v degrees in a tick it went back by %v", turn, back)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestHeadsStayWhileTheWayIsBarred has a golem without any speed. It turns to its way, but its head follows only when it gets on.
func TestHeadsStayWhileTheWayIsBarred(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	m.SetBase(b.known.speed, 0)
	b.pass(3)
	equal(t, "there is a way", b.shoreThought(e).walk(geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, 1, 0), true)
	th := b.shoreThought(e)
	for range 5 {
		th.b.Rot.Yaw -= 18 // towards its way
		th.turnHead()
	}
	equal(t, "body and head", [2]float32{th.b.Rot.Yaw, th.b.HeadYaw}, [2]float32{-90, 0})
}
