package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestWhereRidersOfCartsGetOff compares with the official server, for a cart in the middle of nine blocks. What stands around it is stones
// two blocks high, unless noted otherwise.
func TestWhereRidersOfCartsGetOff(t *testing.T) {
	n, s, w, e := [2]int32{0, -1}, [2]int32{0, 1}, [2]int32{-1, 0}, [2]int32{1, 0}
	nw, ne, sw, se := [2]int32{-1, -1}, [2]int32{1, -1}, [2]int32{-1, 1}, [2]int32{1, 1}
	for _, c := range []struct {
		name   string
		yaw    float32
		stones [][2]int32
		steps  [][2]int32 // one block high
		holes  [][2]int32 // one block deep
		aside  geom.Vec3  // where the cart is, from the middle of its block
		want   geom.Vec3  // where the rider gets to, from there
	}{
		{name: "south", want: geom.Vec3{Z: -1}},
		{name: "aside", aside: geom.Vec3{X: 0.2, Z: -0.1}, want: geom.Vec3{Z: -1}},
		{name: "west", yaw: 90, want: geom.Vec3{X: 1}},
		{name: "north", yaw: 180, want: geom.Vec3{Z: 1}},
		{name: "east", yaw: 270, want: geom.Vec3{X: -1}},
		{name: "a third of the way", yaw: 30, want: geom.Vec3{Z: -1}},
		{name: "two thirds of the way", yaw: 60, want: geom.Vec3{X: 1}},
		{name: "one side taken", stones: [][2]int32{n}, want: geom.Vec3{Z: 1}},
		{name: "both sides taken", stones: [][2]int32{n, s}, want: geom.Vec3{X: 1, Z: -1}},
		{name: "one corner taken", stones: [][2]int32{n, s, w, e, ne}, want: geom.Vec3{X: 1, Z: 1}},
		{name: "two corners taken", stones: [][2]int32{n, s, ne, se}, want: geom.Vec3{X: -1, Z: -1}},
		{name: "three corners taken", stones: [][2]int32{n, s, ne, se, nw}, want: geom.Vec3{X: -1, Z: 1}},
		{name: "only the ends free", stones: [][2]int32{n, s, ne, se, nw, sw}, want: geom.Vec3{X: 1}},
		{name: "only one end free", stones: [][2]int32{n, s, ne, se, nw, sw, e}, want: geom.Vec3{X: -1}},
		{name: "everything taken", stones: [][2]int32{n, s, ne, se, nw, sw, e, w}, want: geom.Vec3{Y: 0.7}},
		{name: "a step on one side", steps: [][2]int32{n}, want: geom.Vec3{Z: 1}},
		{name: "steps all around", stones: [][2]int32{n}, steps: [][2]int32{s, w, e, nw, ne, sw, se}, want: geom.Vec3{Y: 1, Z: 1}},
		{name: "a hole on one side", holes: [][2]int32{n}, want: geom.Vec3{Z: 1}},
		{name: "holes in a row", stones: [][2]int32{s}, holes: [][2]int32{nw, n, ne}, want: geom.Vec3{X: 1, Z: 1}},
	} {
		b := newMeadow(t, nil)
		put := func(all [][2]int32, y0, y1 int32, block string) {
			for _, p := range all {
				b.blocks.Fill(p[0], y0, p[1], p[0], y1, p[1], block)
			}
		}
		put(c.stones, 64, 65, "stone")
		put(c.steps, 64, 64, "stone")
		put(c.holes, 63, 63, "air")
		put(c.holes, 62, 62, "stone")
		cart := b.launch("minecart", 0.5+c.aside.X, 64, 0.5+c.aside.Z)
		pig, _ := b.put("pig", 3.5, 64, 3.5)
		b.Mount(pig, cart)
		b.Look(cart, geom.Rot{Yaw: c.yaw})
		b.Dismount(pig)
		want := plus(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, c.want)
		if off := pig.Body.Pos.Minus(want).Squared(); off > 1e-9 {
			t.Errorf("%s: the rider stands at %v, not at %v", c.name, pig.Body.Pos, want)
		}
	}
}

// TestBoatsLeaveAloneWhoHasGotOff: the pause belongs to the one who got off, so another boat waits as well. A command does not.
func TestBoatsLeaveAloneWhoHasGotOff(t *testing.T) {
	b := newMeadow(t, nil)
	boat, other := b.launch("oak_boat", 0.5, 64, 0.5), b.launch("oak_boat", 6.5, 64, 0.5)
	pig, m := b.put("pig", 0.5, 64, 1.45)
	m.wantsNothing()
	if n := b.until("the boat takes the pig", 3, func() bool { return pig.Vehicle == boat.ID }); n > 2 {
		t.Errorf("the first boat waits for %d ticks", n)
	}
	b.Dismount(pig)
	n := b.until("the other boat takes the pig", 80, func() bool {
		if pig.Vehicle == 0 {
			b.Move(pig, Place{Level: b.level, Pos: plus(other.Body.Pos, geom.Vec3{Z: 0.95})})
		}
		return pig.Vehicle != 0
	})
	equal(t, "ticks until a boat takes it again", n, 60)
	equal(t, "boat", pig.Vehicle, other.ID)
	b.Dismount(pig)
	equal(t, "gets on by a command", b.Mount(pig, boat), true)

	// Only the pig pushes until then, and not the boat as well.
	b.Dismount(pig)
	b.Move(pig, Place{Level: b.level, Pos: plus(boat.Body.Pos, geom.Vec3{Z: 0.9})})
	from := pig.Body.Pos.Z
	for i, want := range []float64{0, 0.0474, 0.14, 0.2405} {
		if b.pass(1); math.Abs(pig.Body.Pos.Z-from-want) > 0.003 {
			t.Errorf("%d ticks after it got off, the boat has pushed the pig for %.4f blocks, not for %.4f", i+1, pig.Body.Pos.Z-from, want)
		}
	}
}

// TestThePauseAfterARideWaitsInFrozenTime: nobody who is frozen gets closer to the next ride.
func TestThePauseAfterARideWaitsInFrozenTime(t *testing.T) {
	b := newMeadow(t, nil)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	pig, m := b.put("pig", 0.5, 64, 1.45)
	m.wantsNothing()
	b.Mount(pig, boat)
	b.Dismount(pig)
	for range 2 * afootFor {
		b.sweep(&tick.Tick{Still: true})
	}
	n := b.until("the boat takes the pig", 80, func() bool {
		if pig.Vehicle == 0 {
			b.Move(pig, Place{Level: b.level, Pos: plus(boat.Body.Pos, geom.Vec3{Z: 0.95})})
		}
		return pig.Vehicle != 0
	})
	equal(t, "ticks until the boat takes it again", n, 60)
}
