package encounters

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestWatchedCreakingsAreNotBlownAway has an explosion and a geyser, which push everybody else.
func TestWatchedCreakingsAreNotBlownAway(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.join("Anna", at(0.5, ground0, 0.5))
		for name, moves := range map[string]bool{"creaking": false, "cow": true} {
			from := at(0.5, ground0, 9.5)
			if moves {
				from.Z = -9.5
			}
			e := b.summon(name, from, "{Health:1000f}")
			b.until("it stands", 40, func() bool { return b.ents.Rooted(e) || moves && e.Body.OnGround })
			was := e.Body.Pos
			b.blocks.Explode(b.land.Level, blocks.Explosion{At: at(2.5, ground0, from.Z), Power: 2, Spares: true})
			if b.pass(5); (e.Body.Pos != was) != moves {
				b.t.Errorf("an explosion moves the %s from %v to %v", name, was, e.Body.Pos)
			}
			e.Body.Vel = geom.Vec3{}
			b.hands.Beings.Push(e, geom.Vec3{Y: 1})
			if (e.Body.Vel != geom.Vec3{}) != moves {
				b.t.Errorf("a geyser gives the %s the speed %v", name, e.Body.Vel)
			}
		}
	})
}
