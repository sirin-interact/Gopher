package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestCanCrit: only who falls freely hits critically, whatever the strength of the blow.
func TestCanCrit(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 2.5, 64, 0.5)
		stone := b.load(t, "item", geom.Vec3{X: 2.5, Y: 64, Z: 2.5}, "Item", b.env.Items.Encode(b.stack("stone", 1)))
		falls := func() { p.Fallen, p.Body.OnGround = 1, false }
		for _, c := range []struct {
			what string
			do   func()
			at   *entity.Entity
			want bool
		}{
			{"on the ground", func() { p.Fallen, p.Body.OnGround = 0, true }, cow, false}, {"falls", falls, cow, true}, {"falls on an item", falls, stone, false},
			{"rises", func() { falls(); p.Fallen = 0 }, cow, false}, {"runs", func() { falls(); p.SetFlag(b.known.flags, flagSprinting, true) }, cow, false},
			{"flies", func() { falls(); p.SetFlag(b.known.flags, flagSprinting, false); p.Abilities.Flying = true }, cow, false},
		} {
			c.do()
			equal(t, c.what, b.CanCrit(p, c.at), c.want)
		}
	})
}

// TestAirDrag has what the wiki says of each kind, and what the attribute makes of it.
func TestAirDrag(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		near(t, "a player", b.AirDrag(p.Entity), 0.98)
		for what, want := range map[string]float64{"cow": 0.98, "arrow": 0.99, "fireball": 0.95, "snowball": 0.99, "wind_charge": 1, "minecart": 0.95, "experience_orb": 0.98, "tnt": 0.98, "item_display": 1} {
			near(t, what, b.AirDrag(b.load(t, what, geom.Vec3{X: 8.5, Y: 70, Z: 0.5})), want)
		}
		if b.known.drags != registry.None {
			e, m := b.put("cow", 0.5, 64, 4.5)
			m.SetBase(b.known.drags, 2)
			near(t, "a cow with twice the drag", b.AirDrag(e), 0.96)
		}
	})
}
