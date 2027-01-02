package entities

import (
	"slices"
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
				b.setPlace(v, at, geom.Rot{Yaw: 30, Pitch: 15})
				e := b.load(t, who, at, "NoAI", int8(1))
				e.Body.Rot, e.Body.HeadYaw = geom.Rot{Yaw: 10, Pitch: 20}, 10
				b.Mount(e, v)
				equal(t, who+" gets on "+in, e.Body.Rot, map[bool]geom.Rot{true: {Yaw: 30, Pitch: 15}, false: {Yaw: 10, Pitch: 20}}[in == "horse"])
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

type wake struct {
	Quiet
	ways [][2]geom.Vec3 // the places and the yaws before and after
}

func (x *wake) Rolls() bool { return true }

func (x *wake) Rolled(e *entity.Entity, from entity.Body) {
	x.ways = append(x.ways, [2]geom.Vec3{{X: from.Pos.X, Y: float64(from.Rot.Yaw)}, {X: e.Body.Pos.X, Y: float64(e.Body.Rot.Yaw)}})
}

type gate struct {
	Quiet
	to map[entity.ID]geom.Rot
}

func (x *gate) Teleporting(e *entity.Entity, to *Place, _ string) bool {
	x.to[e.ID] = to.Rot
	return true
}

// TestTeleportsThatOnlyTurn tell plugins of the riders, too.
func TestTeleportsThatOnlyTurn(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		x, at := &gate{to: map[entity.ID]geom.Rot{}}, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		b.env.Listener = x
		v, e, top := b.load(t, "minecart", at), b.load(t, "armor_stand", at), b.load(t, "item_display", at)
		b.Mount(top, e)
		b.Mount(e, v)
		b.Look(e, geom.Rot{Yaw: 10})
		b.Look(top, geom.Rot{Yaw: 50})
		b.Teleport(v, Place{Level: b.level, Pos: v.Body.Pos, Rot: geom.Rot{Yaw: 90}}, "COMMAND")
		if len(x.to) != 3 || x.to[v.ID].Yaw != 90 || x.to[e.ID].Yaw != 100 || x.to[top.ID].Yaw != 140 {
			t.Errorf("told %v", x.to)
		}
		if e.Body.Rot.Yaw != 100 || e.Vehicle != v.ID || top.Body.Rot.Yaw != 140 || top.Vehicle != e.ID {
			t.Errorf("the riders look to %v and %v", e.Body.Rot.Yaw, top.Body.Rot.Yaw)
		}
	})
}

// TestPluginsHearOfTurnedBoats: a boat that somebody puts or turns has gone that way for plugins. Minecarts have not.
func TestPluginsHearOfTurnedBoats(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		x := &wake{}
		b.env.Listener = x
		for _, kind := range []string{"oak_boat", "minecart"} {
			e := b.load(t, kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.pass(5)
			told := func(what string, want ...[2]geom.Vec3) {
				t.Helper()
				for range 3 {
					b.pass(1)
					b.tickVehicles(nil)
				}
				if kind == "minecart" {
					want = nil
				}
				if !slices.Equal(x.ways, want) {
					t.Errorf("%s %s: %v, want %v", kind, what, x.ways, want)
				}
				x.ways = nil
			}
			told("rests")
			b.Look(e, geom.Rot{Yaw: 50})
			b.Look(e, geom.Rot{Yaw: 120})
			told("turned", [2]geom.Vec3{{X: 0.5}, {X: 0.5, Y: 120}})
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, Rot: geom.Rot{Yaw: 120}})
			told("put elsewhere", [2]geom.Vec3{{X: 0.5, Y: 120}, {X: 1.5, Y: 120}})
			b.exit(e, entity.Discarded)
		}
	})
}
