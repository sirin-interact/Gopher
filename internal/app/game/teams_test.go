package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
)

func TestWardensSpareTheirTeam(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a, b := r.join("Alice"), r.join("Bob")
		alice, bob := a.person().body, b.person().body
		r.must("team add deep")
		r.must("team join deep Alice")
		at := a.at()
		r.must(fmt.Sprintf("summon minecraft:warden %g %g %g", at.X+3, at.Y, at.Z))
		r.must("team join deep @e[type=minecraft:warden]")
		dark := r.data.ID("minecraft:mob_effect", "minecraft:darkness")
		r.until("it is dark", func() (falls bool) {
			r.do(func() {
				alice.Health, bob.Health = 20, 20
				if entities.LivingOf(alice.Entity).Effect(dark) > 0 {
					t.Error("it is dark for the team of the warden")
				}
				falls = entities.LivingOf(bob.Entity).Effect(dark) > 0
			})
			return falls
		})
	})
}
