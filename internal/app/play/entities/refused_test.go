package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestRefusedTargetsMakeNobodyAngry hits beings that a listener lets hunt nobody, from the start on or later.
func TestRefusedTargetsMakeNobodyAngry(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.env.Sky.(*testSky).darkness = night
		b.env.Clock = func(*tick.Level) int64 { return 1000 + int64(b.clock) }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
		pass := func(n int) {
			for range n {
				b.SetHealth(p.Entity, 20)
				b.pass(1)
			}
		}
		for _, c := range []struct {
			name  string
			lasts int
		}{
			{"enderman", endermanRage + endermanRageMore}, {"iron_golem", rage + rageMore}, {"polar_bear", rage + rageMore}, {"zombified_piglin", deadPiglinRage + deadPiglinRageMore},
		} {
			x := &jealous{spare: p.ID}
			b.env.Listener = x
			e, m := b.put(c.name, 0.5, 64, 10.5)
			m.Stays = true
			b.hits(p, e, 1)
			pass(1000)
			equal(t, c.name+": questions after a hit", len(x.heard), 1)
			anger := m.Nature.(interface{ fury() *Fury }).fury()
			equal(t, c.name+": anger after a hit", anger.Until, calm)

			x.spare = 0
			b.hits(p, e, 1)
			pass(8)
			equal(t, c.name+": anger at who may be hunted", anger.raging(b.now(b.level, e)), true)
			x.spare = p.ID
			b.SetTarget(e, nil, AimByPlugin)
			pass(c.lasts + 50)
			equal(t, c.name+": anger that is refused later", anger.raging(b.now(b.level, e)), false)
			b.exit(e, entity.Discarded)
		}
	})
}
