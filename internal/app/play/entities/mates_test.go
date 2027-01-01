package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestTouchesSpareTheirTeam: since 26.3 slimes and pufferfish do nothing to those in their team when that wants it so.
func TestTouchesSpareTheirTeam(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		later := b.data.Version.Data >= version263
		for _, name := range []string{"slime", "magma_cube", "pufferfish", "zombie"} {
			touch := hits
			if name == "pufferfish" {
				touch = pufferStings
			}
			e, m := b.put(name, 0.5, 60, 0.5)
			switch x := m.Nature.(type) {
			case *Slime:
				x.become(b.Entities, e, 2)
			case *Pufferfish:
				x.Puff = 2
			}
			for _, peace := range []bool{false, true} {
				b.env.Peace = func(a, c *entity.Entity) bool {
					return peace && (a == e && c == p.Entity || a == p.Entity && c == e)
				}
				b.ClearEffects(p.Entity, ByHit)
				p.pause = 0
				b.SetHealth(p.Entity, 20)
				touch(b.Entities, e, m, &deed{other: p.ID})
				spared := peace && later && name != "zombie"
				equal(t, name+" hurts", p.Health < 20, !spared)
				equal(t, name+" poisons", p.Effect(b.known.poison) > 0, name == "pufferfish" && !spared)
			}
			if name == "slime" {
				p.pause = 0
				b.SetHealth(p.Entity, 20)
				b.LetHit(e, p.Entity)
				equal(t, "a slime hurts when a plugin wants it", p.Health < 20, true)
			}
			b.Vanish(e)
		}
	}
}
