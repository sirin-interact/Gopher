package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestWhereRidersGetOff has the places on the official servers from 1.21.11 to 26.4.1, from the feet of the vehicle. The one who gets off
// looks north, the vehicle west.
func TestWhereRidersGetOff(t *testing.T) {
	side := geom.Vec3{Z: -1}
	pond, lava, deep, pool := "water", "lava", "deep", "pool"
	for _, version := range []string{versions[0], versions[len(versions)-1]} {
		t.Run(version, func(t *testing.T) {
			for _, x := range []struct {
				of, in string
				want   geom.Vec3
				wide   bool // a cow gets off
			}{
				{of: "pig", want: side}, {of: "pig", in: pond, want: side}, {of: "pig", in: lava, want: side}, {of: "sheep", want: side}, {of: "chicken", want: side}, {of: "panda", in: deep, want: side}, {of: "bee", want: side}, {of: "nautilus", in: deep, want: side},
				{of: "pig", in: "oak_slab", want: plus(side, geom.Vec3{Y: 0.5})}, {of: "pig", in: "stone", want: geom.Vec3{Y: 0.9}}, {of: "pig", in: "oak_trapdoor[open=true,facing=north]", want: geom.Vec3{Y: 0.9}},
				{of: "strider", want: side}, {of: "strider", in: deep, want: side}, {of: "strider", in: lava, want: geom.Vec3{Y: 1.7}}, {of: "strider", in: "stone", want: plus(side, geom.Vec3{Y: 1})},
				{of: "spider", want: geom.Vec3{Y: 0.9}}, {of: "ravager", want: geom.Vec3{Y: 2.2}}, {of: "iron_golem", want: geom.Vec3{Y: 2.7}}, {of: "villager", want: geom.Vec3{Y: 1.95}}, {of: "item_display", want: geom.Vec3{}},
				{of: "minecart", want: side}, {of: "minecart", in: pond, want: side}, {of: "minecart", in: lava, want: side}, {of: "minecart", in: deep, want: side}, {of: "minecart", in: "oak_trapdoor[open=true,facing=north]", want: side},
				{of: "minecart", in: pool, want: plus(side, geom.Vec3{Y: -1})},
				{of: "minecart", want: side, wide: true}, {of: "minecart", in: "oak_trapdoor[open=true,facing=north]", want: geom.Vec3{Y: 0.7}, wide: true},
			} {
				b := newPackLab(t, version, &testSky{})
				b.place(-4, 62, -4, 4, 63, 4, "stone")
				switch x.in {
				case "":
				case deep:
					b.place(-2, 64, -2, 2, 66, 2, "water")
				case pool:
					b.place(-2, 63, -2, 2, 63, 2, "water")
					b.place(0, 63, 0, 0, 63, 0, "stone")
				default:
					b.place(-2, 64, -2, 2, 64, 2, x.in)
				}
				b.place(0, 64, 0, 0, 66, 0, "air")
				at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
				yaw := float32(90)
				if x.of == "minecart" {
					yaw = 0
				}
				e := b.load(t, x.of, at, "NoAI", int8(1), "NoGravity", int8(1))
				b.setPlace(e, at, geom.Rot{Yaw: yaw})
				who := "zombie"
				if x.wide {
					who = "cow"
				}
				rider, m := b.put(who, 3.5, 64, 3.5)
				m.Still = true
				b.setPlace(rider, rider.Body.Pos, geom.Rot{Yaw: 180})
				equal(t, "gets on", b.Mount(rider, e), true)
				rider.Body.Rot.Yaw = 180
				b.Dismount(rider)
				if got := rider.Body.Pos.Minus(at); got.Minus(x.want).Squared() > 1e-9 {
					t.Errorf("off a %s in %q: %v, want %v", x.of, x.in, got, x.want)
				}
			}
		})
	}
}

// TestGettingUpFromCushions has whoever gets up standing on the cushion, whatever is around it.
func TestGettingUpFromCushions(t *testing.T) {
	for _, version := range []string{"26.3", "26.4.1"} {
		for _, around := range []string{"air", "stone", "water"} {
			b := newPackLab(t, version, &testSky{})
			b.place(-4, 62, -4, 4, 63, 4, "stone")
			b.place(-1, 64, -1, 1, 65, 1, around)
			b.place(0, 64, 0, 0, 65, 0, "air")
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			rider, _ := b.put("zombie", 3.5, 64, 3.5)
			equal(t, "sits down", b.Mount(rider, b.load(t, "cushion", at)), true)
			b.Dismount(rider)
			equal(t, "place in "+around, rider.Body.Pos.Minus(at), geom.Vec3{Y: 0.25})
		}
	}
}

// TestWhichSideOfPigs has where one gets off a pig by the way that it looks.
func TestWhichSideOfPigs(t *testing.T) {
	for yaw, want := range map[float32]geom.Vec3{0: {X: -1}, 30: {X: -1}, 44: {X: -1}, 46: {Z: -1}, 90: {Z: -1}, 180: {X: 1}, -90: {Z: 1}} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.place(-4, 62, -4, 4, 63, 4, "stone")
		at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		e := b.load(t, "pig", at, "NoAI", int8(1))
		b.setPlace(e, at, geom.Rot{Yaw: yaw})
		rider, _ := b.put("zombie", 3.5, 64, 3.5)
		equal(t, "gets on", b.Mount(rider, e), true)
		b.Dismount(rider)
		equal(t, "place beside a pig", rider.Body.Pos.Minus(at), want)
	}
}

// TestInFrontOfStriders has where a rider gets off a strider by its own look, and by what is shut.
func TestInFrontOfStriders(t *testing.T) {
	s, sw, se := [2]int32{0, 1}, [2]int32{-1, 1}, [2]int32{1, 1}
	for _, x := range []struct {
		yaw  float32
		shut [][2]int32
		want geom.Vec3
	}{
		{yaw: 0, want: geom.Vec3{Z: 1}}, {yaw: 25, want: geom.Vec3{Z: 1}}, {yaw: 44, want: geom.Vec3{X: -1, Z: 1}}, {yaw: 70, want: geom.Vec3{X: -1}}, {yaw: 135, want: geom.Vec3{X: -1, Z: -1}}, {yaw: -90, want: geom.Vec3{X: 1}},
		{yaw: 0, shut: [][2]int32{s}, want: geom.Vec3{X: 1, Z: 1}}, {yaw: 10, shut: [][2]int32{s}, want: geom.Vec3{X: 1, Z: 1}}, {yaw: -10, shut: [][2]int32{s}, want: geom.Vec3{X: 1, Z: 1}},
		{yaw: 0, shut: [][2]int32{s, se}, want: geom.Vec3{X: -1, Z: 1}}, {yaw: 0, shut: [][2]int32{s, sw}, want: geom.Vec3{X: 1, Z: 1}}, {yaw: 0, shut: [][2]int32{s, sw, se}, want: geom.Vec3{Y: 1.7}},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.place(-4, 62, -4, 4, 63, 4, "stone")
		for _, p := range x.shut {
			b.place(p[0], 64, p[1], p[0], 66, p[1], "stone")
		}
		at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		e := b.load(t, "strider", at, "NoAI", int8(1))
		rider, _ := b.put("zombie", 3.5, 64, 3.5)
		equal(t, "gets on", b.Mount(rider, e), true)
		rider.Body.Rot.Yaw = x.yaw
		b.Dismount(rider)
		if got := rider.Body.Pos.Minus(at); got.Minus(x.want).Squared() > 1e-9 {
			t.Errorf("looks %v, shut %v: %v, want %v", x.yaw, x.shut, got, x.want)
		}
	}
}

// TestWhoOutgrowsABoat has who got off when it grew up in the official servers.
func TestWhoOutgrowsABoat(t *testing.T) {
	for _, version := range versions {
		for on, kinds := range map[string]map[string]bool{
			"oak_boat": {
				"horse": false, "donkey": false, "mule": false, "camel": false, "polar_bear": false, "sniffer": false, "happy_ghast": false,
				"hoglin": true, "cow": true, "sheep": true, "llama": true, "panda": true, "turtle": true, "goat": true, "strider": true, "villager": true,
			},
			"minecart": {"horse": true, "camel": true},
			"strider":  {"horse": true},
		} {
			for name, stays := range kinds {
				b := newPackLab(t, version, &testSky{})
				b.place(-4, 63, -4, 4, 63, 4, "stone")
				at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
				e := b.load(t, name, at, "NoAI", int8(1), "Age", int32(-5), "IsImmuneToZombification", int8(1))
				b.Mount(e, b.load(t, on, at, "NoAI", int8(1)))
				b.pass(3)
				equal(t, "sits as a young one", e.Vehicle != 0, true)
				b.pass(7)
				if sits := e.Vehicle != 0; sits != stays || e.Logic.(*Mob).Baby() {
					t.Errorf("%s: a grown %s sits on a %s: %t", version, name, on, sits)
				}
			}
		}
	}
}

func TestCommandsMakeHorsesOutgrowBoats(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-4, 63, -4, 4, 63, 4, "stone")
	at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
	e := b.load(t, "horse", at, "NoAI", int8(1), "Age", int32(-5000))
	b.Mount(e, b.load(t, "oak_boat", at))
	for _, age := range []int32{-4000, 0} {
		if err := b.Rewrite(e, b.Save(e).Put("Age", age)); err != nil {
			t.Fatal(err)
		}
		equal(t, "sits", e.Vehicle != 0, age < 0)
	}
}
