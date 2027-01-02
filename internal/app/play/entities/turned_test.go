package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestRidersTurnAlong: whoever has no will of its own turns with what it rides when that is put elsewhere with another look. Somebody who only
// turns a boat takes nobody along, but nobody is more than 105 degrees from its bow.
func TestRidersTurnAlong(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, in := range []string{"oak_boat", "minecart", "pig", "horse", "armor_stand"} {
			for _, who := range []string{"armor_stand", "mannequin", "item_display", "zombie"} {
				if in == "oak_boat" && who == "zombie" { // it looks ahead
					continue
				}
				at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
				v := b.load(t, in, at, "NoAI", int8(1))
				b.setPlace(v, at, geom.Rot{Yaw: 30})
				e := b.load(t, who, at, "NoAI", int8(1))
				e.Body.Rot.Yaw, e.Body.HeadYaw = 10, 10
				b.Mount(e, v)
				equal(t, who+" gets on "+in, e.Body.Rot.Yaw, map[bool]float32{true: 30, false: 10}[in == "horse"])
				b.Look(e, geom.Rot{Yaw: 10})
				b.pass(2)
				equal(t, who+" in "+in, e.Body.Rot.Yaw, float32(10))
				b.Move(v, Place{Level: b.level, Pos: at, Rot: geom.Rot{Yaw: 30}})
				equal(t, who+" in "+in+" that looks where it did", e.Body.Rot.Yaw, float32(10))
				b.Move(v, Place{Level: b.level, Pos: at, Rot: geom.Rot{Yaw: 120}})
				equal(t, who+" in "+in+" that looks elsewhere", e.Body.Rot.Yaw, float32(100))
				b.pass(2)
				equal(t, who+" in "+in+" later", e.Body.Rot.Yaw, float32(100))
				b.Look(v, geom.Rot{Yaw: -150})
				b.pass(3)
				want := float32(100)
				if in == "oak_boat" {
					want = 105
				}
				equal(t, who+" in "+in+" that somebody turns", e.Body.Rot.Yaw, want)
				b.exit(e, entity.Discarded)
				b.exit(v, entity.Discarded)
			}
		}
	})
}
