package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestSpawnPointsInNewLand: a command may choose land where nobody has ever been.
func TestSpawnPointsInNewLand(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		r.must("spawnpoint Alice 3000 20 3000 90 20")
		r.must("kill Alice")
		a.push(in.Respawn{})
		r.until("Alice is there", func() bool { return a.at().X == 3000.5 })
	})
}

// TestAnchorsOfCommandsKeepTheirCharge: only those pay for a respawn who have touched the anchor.
func TestAnchorsOfCommandsKeepTheirCharge(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		who := a.person()
		r.must("execute in the_nether run forceload add 0 0 15 15")
		r.until("the Nether", func() bool {
			return !strings.Contains(r.run("execute in the_nether run setblock 8 20 8 respawn_anchor[charges=4]"), "not loaded")
		})
		r.must("execute in the_nether run fill 6 21 6 10 23 10 air")
		for i, forced := range []bool{true, false} {
			r.do(func() {
				who.body.Home = &entities.Home{Spot: entities.Spot{Dim: theNether, Pos: geom.BlockPos{X: 8, Y: 20, Z: 8}}, Forced: forced}
				r.entities.SetHealth(who.body.Entity, 0)
				r.revive(who, true)
			})
			if got := r.run(fmt.Sprintf("execute in the_nether if block 8 20 8 respawn_anchor[charges=%d]", 4-i)); !strings.Contains(got, "passed") {
				t.Errorf("home of a command %v: the anchor does not have %d charges: %s", forced, 4-i, got)
			}
		}
	})
}
