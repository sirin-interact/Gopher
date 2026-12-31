package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestFireballsBeginBeforeTheMove has a blaze and a ghast that fly while they shoot. The blaze only turns its head.
func TestFireballsBeginBeforeTheMove(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 12.5, 72, 0.5)
		for _, c := range []struct {
			name, shot string
			up, ahead  float64
		}{{"blaze", "small_fireball", 1.4, 0}, {"ghast", "fireball", 2.5, 4}} {
			e, m := b.put(c.name, 0.5, 70, 0.5)
			b.aimAt(m, p.Entity)
			was, moved := e.Body, false
			b.until("it shoots", 300, func() bool {
				p.Health = 20
				if len(b.of(c.shot)) > 0 {
					return true
				}
				was = e.Body
				return false
			})
			moved = e.Body.Pos != was.Pos
			way := geom.Rot{Yaw: yawTo(gunnerWay(was.Pos, p.Entity))}.Direction()
			at, want := b.of(c.shot)[0].Body.Pos, plus(was.Pos, geom.Vec3{X: way.X * c.ahead, Y: c.up, Z: way.Z * c.ahead})
			if !moved || math.Sqrt(between(at, want)) > 0.01 {
				t.Errorf("%s at %v (moved: %v) shoots from %v, want %v", c.name, was.Pos, moved, at, want)
			}
			if c.name == "blaze" {
				equal(t, "its body", e.Body.Rot.Yaw, 0)
			}
			b.exit(e, entity.Discarded)
			b.exit(b.of(c.shot)[0], entity.Discarded)
		}
	})
}
