package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestHowMobsSitInBoats looks at bodies and heads, and at which side of a full boat animals face.
func TestHowMobsSitInBoats(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		modern := b.data.Version.Data >= version263
		for _, c := range []struct {
			boat   string
			riders []string
			player bool
		}{
			{"oak_boat", []string{"cow"}, false}, {"oak_boat", []string{"zombie"}, false}, {"oak_boat", []string{"goat"}, false}, {"oak_chest_boat", []string{"cow"}, false}, {"oak_chest_boat", []string{"zombie"}, false},
			{"bamboo_raft", []string{"wolf", "wolf"}, false}, {"oak_boat", []string{"cow", "zombie"}, false}, {"oak_boat", []string{"zombie", "cow"}, false}, {"oak_boat", []string{"villager"}, true}, {"oak_boat", []string{"pig"}, true},
		} {
			for side := range 2 { // animals with even and odd numbers
				what := fmt.Sprint(c.riders, " in a ", c.boat, ", with a player: ", c.player, ", ", side)
				boat := b.launch(c.boat, 0.5, 64, 0.5)
				edit(boat, func(o *entity.Body) { o.Rot.Yaw = 90 })
				var all []*entity.Entity
				full := len(c.riders) == 2 || c.player || c.boat == "oak_chest_boat"
				for i, kind := range c.riders {
					e := b.load(t, kind, geom.Vec3{X: 0.5, Y: 64, Z: 2.5})
					if i == 0 && int(e.ID)&1 != side {
						b.exit(e, entity.Discarded)
						e = b.load(t, kind, geom.Vec3{X: 0.5, Y: 64, Z: 2.5})
					}
					equal(t, what+": gets in", b.Mount(e, boat), true)
					all = append(all, e)
				}
				if c.player {
					equal(t, what+": the player gets in", b.Mount(p.Entity, boat), true)
				}
				for tick := range 300 {
					b.pass(1)
					for _, e := range all {
						across := float32(0)
						if full && b.Types.Info(e.Type).Is("Animal") {
							across = []float32{90, -90}[e.ID&1]
						}
						body, head := float64(between180(e.Body.Rot.Yaw-90)), between180(e.Body.HeadYaw-e.Body.Rot.Yaw)
						_, goat := e.Logic.(*Mob).Nature.(*Goat)
						var ok bool
						switch {
						case modern:
							ok = near180(float32(body), across) && math.Abs(float64(head)) < map[bool]float64{true: 15.1, false: 75.1}[goat]
						case goat:
							ok = math.Abs(body) < 105.1 && math.Abs(float64(between180(e.Body.HeadYaw-90))) < 15.1
						default:
							ok = math.Abs(body) < 105.1 && near180(head, across)
						}
						if !ok {
							t.Fatalf("%s: after %d ticks the body of %v is %v degrees off the boat and its head %v off the body", what, tick, e.Type, body, head)
						}
					}
				}
				b.exit(boat, entity.Discarded)
				for _, e := range all {
					b.exit(e, entity.Discarded)
				}
				b.Dismount(p.Entity)
			}
		}
	})
}

func near180(a, b float32) bool { return math.Abs(float64(between180(a-b))) < 0.1 }

// TestRidersTurn: who rides wants to walk now and then, which turns it around in a cart and, before 26.3, in a boat. Since then only its head
// turns a little. Birds do not want to fly there.
func TestRidersTurn(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		b.SetMode(p, Creative) // nobody has her as its target
		modern := b.data.Version.Data >= version263
		for _, c := range []struct {
			kind, in     string
			turns, looks bool
		}{{"cow", "minecart", true, false}, {"cow", "oak_boat", !modern, modern}, {"parrot", "oak_boat", false, false}, {"parrot", "minecart", false, false}, {"bee", "minecart", false, false}, {"allay", "oak_boat", false, false}, {"breeze", "oak_boat", true, false}} {
			v := b.launch(c.in, 0.5, 64, 0.5)
			e := b.load(t, c.kind, geom.Vec3{X: 0.5, Y: 64, Z: 2.5})
			b.Mount(e, v)
			b.pass(5)
			was, turns, looks := e.Body.Rot.Yaw, false, false
			for range 2000 {
				b.pass(1)
				turns = turns || !near180(was, e.Body.Rot.Yaw)
				if m := &e.Logic.(*Mob).mind; c.looks && m.at < len(m.way) {
					aside := math.Abs(float64(between180(e.Body.HeadYaw - e.Body.Rot.Yaw)))
					if looks = looks || aside > 14; aside > 15.1 {
						t.Fatalf("the head of a %s that wants to walk is %.1f degrees aside", c.kind, aside)
					}
				}
			}
			equal(t, c.kind+" in "+c.in, [2]bool{turns, looks}, [2]bool{c.turns, c.looks})
			b.exit(e, entity.Discarded)
			b.exit(v, entity.Discarded)
		}
	})
}
