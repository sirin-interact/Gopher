package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestSensorsHearChestsOnVehicles: when somebody opens and closes them, but not hoppers.
func TestSensorsHearChestsOnVehicles(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		p := a.person()
		at := geom.BlockPos{X: 12, Y: 4, Z: 8}
		r.must("tp Alice 10.5 4 6.5") // near enough for an open window
		a.confirm()
		r.must("setblock 12 4 8 minecraft:sculk_sensor")
		active := func() bool { return r.block(at) != stateOf(r.data, "minecraft:sculk_sensor") }
		rests := func() { r.until("a quiet sensor", func() bool { return !active() }) }
		for _, c := range []struct {
			what  string
			heard bool
		}{{"chest_minecart", true}, {"oak_chest_boat", true}, {"hopper_minecart", false}} {
			r.must("summon minecraft:" + c.what + " 10.5 4 8.5 {NoGravity:1b}")
			a.wait(30)
			rests()
			for _, opens := range []bool{true, false} {
				r.do(func() {
					if opens {
						cart := r.kinds(r.main(), key.Key("minecraft:"+c.what))[0]
						stores{r.Game}.Show(p.body, cart, r.entities.Cargo(cart))
					} else {
						p.screen.Close(container.ByPlayer)
					}
				})
				heard := false
				for range 12 {
					a.wait(1)
					heard = heard || active()
				}
				if heard != c.heard {
					t.Errorf("a sensor hears %s, opened %v: %v", c.what, opens, heard)
				}
				a.wait(45)
				rests()
			}
			r.must("kill @e[type=!player]")
			a.wait(45)
			rests()
		}
		r.must("summon minecraft:chest_minecart 10.5 4 8.5 {NoGravity:1b}")
		a.wait(30)
		rests()
		r.do(func() {
			cart := r.kinds(r.main(), "minecraft:chest_minecart")[0]
			p.body.Mode = entities.Spectator
			stores{r.Game}.Show(p.body, cart, r.entities.Cargo(cart))
			p.body.Mode = entities.Survival
			p.screen.Close(container.ByPlayer)
		})
		for range 12 {
			if a.wait(1); active() {
				t.Fatal("a sensor hears a spectator")
			}
		}
	})
}
