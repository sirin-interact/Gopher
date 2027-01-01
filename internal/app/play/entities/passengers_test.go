package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The sides are those of the official servers. They do not depend on how a minecart came to look where it looks.
func TestSidesOfCartsThatRoll(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-8, 64, 0, 8, 64, 0, "rail[shape=east_west]")
		for _, c := range []struct{ way, side float64 }{{0.3, 1}, {-0.3, -1}} {
			cart := b.launch("minecart", 0.5, 64.0625, 0.5)
			cow, _ := b.put("cow", 0.5, 64, 0.5)
			b.Mount(cow, cart)
			b.SetVelocity(cart, geom.Vec3{X: c.way})
			b.pass(3)
			near(t, "yaw", float64(cart.Body.Rot.Yaw), 0)
			b.Dismount(cow)
			near(t, "side", cow.Body.Pos.Z, 0.5+c.side)
			b.cleared()
		}
	})
}

// TestHowLowTheySit compares with the heights on Paper 1.21.11 and 26.4.1.
func TestHowLowTheySit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			rider  string
			scale  float64
			on     string
			height float64
		}{
			{"spider", 1, "minecart", -0.125}, {"spider", 1, "pig", 0.5562}, {"spider", 1, "horse", 1.1313}, {"spider", 1, "camel", 2}, {"spider", 2, "camel", 1.375},
			{"spider", 2, "minecart", -0.4375}, {"spider", 0.5, "minecart", 0.1875}, {"cave_spider", 1, "minecart", 0.1875}, {"cave_spider", 2, "minecart", -0.25},
			{"villager", 1, "minecart", 0}, {"villager", 2, "minecart", 0}, {"wandering_trader", 1, "minecart", 0}, {"villager", 1, "oak_boat", 0.1875}, {"pig", 1, "minecart", 0.1875},
		} {
			if b.Types.ID(key.MC(c.rider)) == registry.None || b.Types.ID(key.MC(c.on)) == registry.None {
				continue
			}
			v, rider := b.lay(t, c.on, 0.5, 64, 0.5), b.lay(t, c.rider, 0.5, 64, 0.5)
			for _, e := range []*entity.Entity{v, rider} {
				if m, ok := e.Logic.(*Mob); ok {
					m.Still = true
				}
			}
			rider.Logic.(*Mob).SetBase(b.known.scale, c.scale)
			b.pass(1)
			if rider.Vehicle != v.ID {
				equal(t, c.rider+" rides on "+c.on, b.Seat(rider, v), true)
			}
			near(t, c.rider+" on "+c.on, rider.Body.Pos.Y-v.Body.Pos.Y, c.height)
			b.cleared()
		}
	})
}

// Carts that roll over an activator rail keep dolphins up to 26.1.2, which get in again at once. Those that stand there never did.
func TestDolphinsInCarts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		old := b.data.Version.Protocol < dolphinsPause
		for _, name := range []string{"dolphin", "cow"} {
			b.blocks.Fill(-4, 64, 0, 12, 64, 0, "rail[shape=east_west]")
			b.blocks.Put(2, 64, 0, "activator_rail[powered=true,shape=east_west]")
			cart := b.launch("minecart", -1.5, 64.0625, 0.5)
			rider, m := b.put(name, -1.5, 64, 0.5)
			m.Dull = true
			b.Mount(rider, cart)
			b.SetVelocity(cart, geom.Vec3{X: 0.6})
			walks := 0 // ticks at whose end it is not in the cart
			for range 18 {
				if b.pass(1); rider.Vehicle != cart.ID {
					walks++
				}
			}
			if cart.Body.Pos.X < 3.5 {
				t.Errorf("the cart is still at %v", cart.Body.Pos.X)
			}
			equal(t, "a cart that rolls keeps a "+name, walks == 0, old && name == "dolphin")
			b.Erase(rider, Erased)
			b.Erase(cart, Erased)

			cart = b.launch("minecart", 2.5, 64.0625, 0.5)
			rider, m = b.put(name, 2.5, 64, 0.5)
			m.Dull = true
			b.Mount(rider, cart)
			b.pass(3)
			equal(t, "a cart that stands keeps a "+name, rider.Vehicle == cart.ID, false)
			b.Erase(rider, Erased)
			b.Erase(cart, Erased)
		}
	})
}
