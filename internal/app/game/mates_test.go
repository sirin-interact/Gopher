package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestBlastsSpareTheirTeam: since 26.3 the blast of a mob or a cart does not hurt its team when that has no friendly fire, but still pushes.
// TNT, crystals and commands hurt as always.
func TestBlastsSpareTheirTeam(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("team add red")
		r.must("team add blue")
		r.must("summon minecraft:cow 20.5 4 20.5 {Tags:[v],NoAI:1b}")
		r.must("team join red @e[tag=v]")
		for i, kind := range []key.Key{"creeper", "wither", "sulfur_cube", "tnt_minecart", "tnt", "end_crystal", "fireball", "wither_skull"} {
			spares := i < 4
			if r.data.ID("minecraft:entity_type", "minecraft:"+kind) == registry.None {
				continue
			}
			r.must("summon minecraft:" + string(kind) + " 20.5 30 20.5 {Tags:[x],NoGravity:1b,NoAI:1b,fuse:1000}")
			for _, c := range []struct {
				fire, team string
				spares     bool
			}{{"true", "red", false}, {"false", "red", r.data.Version.Protocol >= protocol26_3}, {"false", "blue", false}} {
				r.must("team modify red friendlyFire " + c.fire)
				r.must("team join " + c.team + " @e[tag=x]")
				r.do(func() {
					cow, by := r.kinds(r.main(), "minecraft:cow")[0], r.kinds(r.main(), "minecraft:"+kind)[0]
					l := entities.LivingOf(cow)
					hit := func(f func(entities.Source)) bool {
						r.entities.SetHealth(cow, 10)
						l.SetPause(0)
						src := r.entities.Damage("minecraft:explosion")
						src.Direct = by
						f(src)
						return l.Health < 10
					}
					pushed := false
					got := hit(func(src entities.Source) { pushed = r.entities.Blow(cow, src, 2) })
					if want := !(c.spares && spares); got != want || !pushed {
						t.Errorf("%s in team %s with friendly fire %s: hurts a cow of the red team %v, not %v, and pushes it %v", kind, c.team, c.fire, got, want, pushed)
					}
					if !hit(func(src entities.Source) { r.entities.Hurt(cow, src, 2) }) {
						t.Errorf("a command spares the team of %s", kind)
					}
				})
			}
			r.must("kill @e[tag=x]")
			r.until(fmt.Sprintf("the end of the %s", kind), func() (gone bool) {
				r.do(func() { gone = len(r.kinds(r.main(), "minecraft:"+kind)) == 0 })
				return gone
			})
		}
	})
}
