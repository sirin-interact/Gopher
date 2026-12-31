package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestHitsPushAlongTheFlight has shots hit somebody at his side.
func TestHitsPushAlongTheFlight(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		for _, c := range []struct {
			name  string
			force float32
		}{{"arrow", 1.5}, {"small_fireball", 0.5}, {"breeze_wind_charge", 0.7}, {"shulker_bullet", 1}} {
			p, link := b.join("Anna", 0.5, 64, 0.5)
			b.pass(1)
			link.got = nil
			shot := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(c.name)), At: geom.Vec3{X: 0.75, Y: 65, Z: 2.5}, Way: geom.Vec3{Z: -1}, Force: c.force})
			tilted := false
			b.until("it hits", 40, func() bool {
				for _, m := range link.got {
					if x, ok := m.(*out.HurtTilt); ok {
						tilted = true
						near(t, "the side of "+c.name, float64(between180(x.Yaw-90)), 0)
					}
				}
				return !alive(shot) || tilted
			})
			if !tilted {
				t.Errorf("%s does not hit", c.name)
			}
			b.exit(p.Entity, entity.Discarded)
			if alive(shot) {
				b.exit(shot, entity.Discarded)
			}
		}
	})
}
