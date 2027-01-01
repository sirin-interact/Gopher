package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// onEveryMeadow runs a test with the data of the tests and with that of each version.
func onEveryMeadow(t *testing.T, run func(t *testing.T, b *lab)) {
	t.Run("small", func(t *testing.T) { run(t, newMeadow(t, nil)) })
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { run(t, newPackLab(t, version, &testSky{})) })
	}
}

// lay puts something into the world that does nothing by itself, or returns nil when the data does not have it.
func (b *lab) lay(t *testing.T, name string, x, y, z float64) *entity.Entity {
	t.Helper()
	if b.Types.ID(key.MC(name)) == registry.None {
		return nil
	}
	var more []any
	if name == "item" {
		more = []any{"Item", nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1))}
	}
	e := b.load(t, name, geom.Vec3{X: x, Y: y, Z: z}, more...)
	if m, ok := e.Logic.(*Mob); ok {
		m.Still = name == "shulker"
	}
	return e
}

// TestWhoStandsOnWhom drops things on others and compares with where they came to lie in the official server.
func TestWhoStandsOnWhom(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		everybody := []string{"item", "cow", "armor_stand", "minecart", "oak_boat"}
		vessels := everybody[3:]
		place := 0
		for _, c := range []struct {
			below string
			top   float64
			who   []string // of everybody
		}{
			{"oak_boat", 0.5625, everybody}, {"oak_chest_boat", 0.5625, everybody}, {"bamboo_raft", 0.5625, everybody}, {"shulker", 1, everybody},
			{"minecart", 0.7, vessels}, {"cow", 1.4, vessels}, {"armor_stand", 1.975, nil}, {"item", 0.25, nil},
		} {
			for _, name := range everybody {
				x, z := float64(place%14*6)-39.5, float64(place/14*6)-20.5
				place++
				below := b.lay(t, c.below, x, 64, z)
				if below == nil {
					break
				}
				e, want := b.lay(t, name, x, 64+c.top+0.4, z), 64.0
				for _, who := range c.who {
					if who == name {
						want += c.top
					}
				}
				for range 14 {
					b.pass(1)
					for _, o := range []*entity.Entity{e, below} {
						o.Body.Vel.X, o.Body.Vel.Z, o.Next.Vel.X, o.Next.Vel.Z = 0, 0, 0, 0
					}
				}
				if got := e.Body.Pos.Y; math.Abs(got-want) > 1e-5 {
					t.Errorf("%s on %s at %v, want %v", name, c.below, got, want)
				}
				b.exit(e, entity.Discarded)
				b.exit(below, entity.Discarded)
			}
		}
	})
}

// The heights are those of an orb in the official server.
func TestOrbsFloatDownOnBoats(t *testing.T) {
	b := newMeadow(t, nil)
	b.launch("oak_boat", 0.5, 64, 0.5)
	orb := b.load(t, "experience_orb", geom.Vec3{X: 0.5, Y: 65.5625, Z: 0.5}, "Value", int32(3))
	b.pass(12)
	if y := orb.Body.Pos.Y - 64.5625; y < 0.1 || y > 0.2 {
		t.Errorf("after 12 ticks %v above the boat, want 0.17", y)
	}
	b.pass(18)
	if y := orb.Body.Pos.Y - 64.5625; y < 0 || y > 0.01 {
		t.Errorf("after 30 ticks %v above the boat, want 0.0035", y)
	}
}

func TestBoatsAndShulkersStopWalkers(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			name   string
			width  float64 // 0 for those who let others through
			height float64
		}{{"oak_boat", 1.375, 0.5625}, {"shulker", 1, 1}, {"minecart", 0, 0}, {"armor_stand", 0, 0}} {
			z := float64(i*8) - 20.5
			o := b.lay(t, c.name, 0.5, 64, z)
			if o == nil {
				continue
			}
			for name, step := range map[string]float32{"walks": 0, "steps up": 0.6} {
				e := b.lay(t, "cow", -3.5, 64, z)
				to, want := e.Body, geom.Vec3{X: 0.5, Y: 64, Z: z}
				to.OnGround = true
				if c.width > 0 {
					if want.X = 0.5 - c.width/2 - 0.45; float64(step) > c.height {
						want.X, want.Y = 0.5, 64+c.height
					}
				}
				if _, ok := b.rooms[0].space.MoveBy(&to, geom.Vec3{X: 4}, &entity.Traits{Stance: entity.Stance{By: e}, Step: step}); !ok || math.Abs(to.Pos.X-want.X)+math.Abs(to.Pos.Y-want.Y) > 1e-5 {
					t.Errorf("a cow %s against %s and gets to %v, want %v", name, c.name, to.Pos, want)
				}
				b.exit(e, entity.Discarded)
			}
			if m, ok := o.Logic.(*Mob); ok {
				m.Health = 0
				size := entity.Size{Width: 0.2, Height: 0.2}
				equal(t, "a dead one is in the way", b.rooms[0].space.Caught(size.At(o.Body.Pos), nil), false)
			}
		}
	})
}

// TestThingsLeaveBoats lets a boat appear around an item and an orb.
func TestThingsLeaveBoats(t *testing.T) {
	b := newMeadow(t, nil)
	for i, name := range []string{"item", "experience_orb"} {
		z := float64(i*8) + 0.5
		e := b.lay(t, name, 0.8, 64, z)
		b.launch("oak_boat", 0.5, 64, z)
		b.pass(60)
		if e.Body.Pos.X < 0.5+0.6875 && math.Abs(e.Body.Pos.Z-z) < 0.6875 && e.Body.Pos.Y < 64.5 {
			t.Errorf("%s is still in the boat at %v", name, e.Body.Pos)
		}
	}
}

// TestPlayersRowAgainstOthers compares with where the official server lets a boat get.
func TestPlayersRowAgainstOthers(t *testing.T) {
	b := newMeadow(t, nil)
	for i, c := range []struct {
		name  string
		stops bool
	}{{"oak_boat", true}, {"minecart", true}, {"cow", true}, {"armor_stand", false}, {"item", false}} {
		z := float64(i*8) - 20.5
		p, _ := b.join("Anna", 0.5, 64, z+2)
		boat := b.launch("oak_boat", 0.5, 64, z)
		b.Interact(p, boat, Touch{})
		b.lay(t, c.name, 3, 64, z)
		equal(t, "rows up to "+c.name, b.Drive(p, geom.Vec3{X: 1.4, Y: 64, Z: z}, geom.Rot{}, true), true)
		if c.stops {
			gap := b.lay(t, c.name, 9, 64, z).Body.Size.Width/2 + boat.Body.Size.Width/2
			b.Drive(p, geom.Vec3{X: 3 - float64(gap) - 0.02, Y: 64, Z: z}, geom.Rot{}, true)
			equal(t, "slips into "+c.name, b.Drive(p, geom.Vec3{X: 3 - float64(gap) + 0.15, Y: 64, Z: z}, geom.Rot{}, true), false)
		}
		equal(t, "rows through "+c.name, b.Drive(p, geom.Vec3{X: 3, Y: 64, Z: z}, geom.Rot{}, true), !c.stops)
		b.Leave(p)
	}
}

// TestPlayersStopVessels compares with the official server.
func TestPlayersStopVessels(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 0.5)
	cart, boat := b.launch("minecart", -1, 64, 0.5), b.launch("oak_boat", 0.5, 67, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 0.4})
	b.pass(20)
	if x, y := cart.Body.Pos.X-0.5, boat.Body.Pos.Y-64; math.Abs(x+0.79) > 0.02 || math.Abs(y-1.8) > 1e-5 {
		t.Errorf("the cart gets to %.3f, want -0.790, and the boat to %.3f above the ground, want 1.8", x, y)
	}
}

// Those who travel in something do not hold it up, and boats in minecarts stay in them.
func TestCompanyIsNotInTheWay(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	cart, boat, pig := b.launch("minecart", 0.5, 64.0625, 0.5), b.launch("oak_boat", 2.5, 64.0625, 0.5), b.cow(0.5, 64, 4.5)
	equal(t, "the cow gets in", b.Mount(pig, boat), true)
	b.SetVelocity(cart, geom.Vec3{X: 0.4})
	b.until("the cart takes the boat along", 10, func() bool { return boat.Vehicle == cart.ID })
	from := cart.Body.Pos.X
	b.pass(10)
	if cart.Body.Pos.X < from+1 || flat(boat, cart) > 0.1 || pig.Vehicle != boat.ID {
		t.Errorf("the cart is at %v, the boat at %v, and the cow rides on %d", cart.Body.Pos, boat.Body.Pos, pig.Vehicle)
	}
}

// TestVesselsMeet compares with the places that minecarts and boats had in the official server, 6 and 25 ticks after the start. Those
// of 1.21.11 and 26.4.1 are the same.
func TestVesselsMeet(t *testing.T) {
	type thing struct {
		name string
		x, z float64
		v    float64
	}
	cart := func(x, v float64) thing { return thing{"minecart", x, 0, v} }
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-40, 64, 0, 40, 64, 0, "rail[shape=east_west]")
		b.blocks.Fill(-40, 64, 1, 40, 64, 1, "rail[shape=east_west]")
		for _, c := range []struct {
			name        string
			things      []thing
			soon, later []float64
		}{
			{"a cart hits another one", []thing{cart(0, 0.3), cart(1.6, 0)}, []float64{1.199, 2.818}, []float64{3.277, 6.078}},
			{"a fast one", []thing{cart(0, 0.8), cart(3, 0)}, []float64{2.396, 3.679}, []float64{4.994, 7.854}},
			{"head on", []thing{cart(0, 0.3), cart(2.5, -0.2)}, []float64{0.963, 2.316}, []float64{1.353, 4.088}},
			{"two too close", []thing{cart(0, 0), cart(0.5, 0)}, []float64{-0.315, 0.851}, []float64{-1.09, 1.533}},
			{"a cart passes one on the next track", []thing{cart(0, 0.3), {"minecart", 2, 1, 0}}, []float64{1.629, 2}, []float64{4.797, 2}},
			{"two side by side", []thing{cart(0, 0.3), {"minecart", 0.6, 1, 0.3}}, []float64{1.629, 2.229}, []float64{4.797, 5.397}},
			{"a chest hits a cart", []thing{{"chest_minecart", 0, 0, 0.3}, cart(1.6, 0)}, []float64{1.294, 2.913}, []float64{4.723, 6.453}},
			{"a cart hits a furnace", []thing{cart(0, 0.3), {"furnace_minecart", 1.6, 0, 0}}, []float64{0.372, 1.6}, []float64{-0.317, 1.6}},
			{"a furnace hits a cart", []thing{{"furnace_minecart", 0, 0, 0.3}, cart(1.6, 0)}, []float64{1.2, 2.84}, []float64{3.376, 6.734}},
			{"a chest stops at a boat", []thing{{"chest_minecart", 0, 0, 0.3}, {"oak_boat", 1.9, 0, 0}}, []float64{0.7225, 1.9}, []float64{0.7225, 1.9}},
			{"boats keep away", []thing{{"oak_boat", 0, 8, 0}, {"oak_boat", 1.45, 8, 0}}, []float64{-0.204, 1.66}, []float64{-0.224, 1.674}},
			{"a boat hits a boat", []thing{{"oak_boat", 0, 8, 0.4}, {"oak_boat", 1.7, 8, 0}}, []float64{0.244, 2.04}, []float64{0.226, 2.074}},
		} {
			var all []*entity.Entity
			for _, x := range c.things {
				if b.Types.ID(key.MC(x.name)) == registry.None {
					break
				}
				e := b.launch(x.name, x.x-9.5, 64, x.z+0.5)
				edit(e, func(b *entity.Body) { b.Rot = geom.Rot{} })
				b.SetVelocity(e, geom.Vec3{X: x.v})
				all = append(all, e)
			}
			if len(all) == len(c.things) {
				for i, want := range [][]float64{c.soon, c.later} {
					b.pass([]int{6, 19}[i])
					for j, e := range all {
						if got := e.Body.Pos.X + 9.5; math.Abs(got-want[j]) > 0.2 {
							t.Errorf("%s: after %d ticks the %s from %g is at %.3f, want %.3f", c.name, []int{6, 25}[i], c.things[j].name, c.things[j].x, got, want[j])
						}
					}
				}
			}
			for _, e := range all {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestWhomCartsTakeAlong compares with the official server: a cart takes along what comes within its reach while it rolls, but stops at
// what it runs into in the same tick.
func TestWhomCartsTakeAlong(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	for at, want := range map[float64]float64{1.4: 2.68, 1.5: 2.68, 1.6: 0.66, 1.7: 0.76, 1.8: 2.70, 1.9: 2.70, 2.0: 1.06, 2.1: 2.73, 2.2: 2.73, 2.3: 1.36, 2.4: 1.46, 2.5: 2.77, 3.0: 2.06} {
		cart, cow := b.launch("minecart", 0.5, 64, 0.5), b.cow(0.5+at, 64, 0.5)
		b.SetVelocity(cart, geom.Vec3{X: 0.4})
		m := cow.Logic.(*Mob)
		m.Still = true
		b.pass(9)
		if got := cart.Body.Pos.X - 0.5; math.Abs(got-want) > 0.01 || (cow.Vehicle == cart.ID) != (want > at) {
			t.Errorf("a cow at %g: the cart gets to %.3f, want %.2f, and the cow rides on %d", at, got, want, cow.Vehicle)
		}
		b.exit(cow, entity.Discarded)
		b.exit(cart, entity.Discarded)
	}
}

// TestPluginsKeepVesselsApart: every side is asked about before the other one pushes it.
func TestPluginsKeepVesselsApart(t *testing.T) {
	b := newMeadow(t, nil)
	r := &ranger{refuse: true, wants: Clashes}
	b.env.Listener = r
	b.Entities.hears = r.Wants()
	b.blocks.Fill(-20, 64, 8, 20, 64, 8, "rail[shape=east_west]")
	one, other := b.launch("oak_boat", 0, 64, 0.5), b.launch("oak_boat", 1.45, 64, 0.5)
	cart, next := b.launch("minecart", 0, 64, 8.5), b.launch("minecart", 0.5, 64, 8.5)
	for _, e := range []*entity.Entity{cart, next} {
		edit(e, func(b *entity.Body) { b.Rot = geom.Rot{} })
	}
	b.pass(1)
	equal(t, "questions", r.times("clash"), 8) // in the turn of each one about both
	b.pass(9)
	near(t, "way between the boats", other.Body.Pos.X-one.Body.Pos.X, 1.45)
	near(t, "way between the carts", next.Body.Pos.X-cart.Body.Pos.X, 0.5)
	r.refuse = false
	b.pass(10)
	if boats, carts := other.Body.Pos.X-one.Body.Pos.X, next.Body.Pos.X-cart.Body.Pos.X; boats < 1.6 || carts < 1 {
		t.Errorf("the boats are %.3f apart, and the carts %.3f", boats, carts)
	}
}

// TestPluginsHearWhomVesselsMeet compares with Paper 1.21.11 and 26.4.1 how often plugins are asked in 60 ticks and how far a vessel gets.
// Each push is an event, and so is everybody in the way of a minecart, which goes on when a plugin refuses that.
func TestPluginsHearWhomVesselsMeet(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-20, 64, 0, 9, 64, 1, "rail[shape=east_west]")
		for _, c := range []struct {
			vessel string
			v      float64
			other  string
			x, z   float64
			heard  int
			place  float64
		}{
			{"minecart", 0.4, "cow", 3, 0, 1, 2.06},
			{"hopper_minecart", 0.4, "pig", 3, 0, 1, 2.06},
			{"minecart", 0.4, "oak_boat", 3, 0, 1, 1.82},
			{"minecart", 0.4, "minecart", 3, 0, 4, 6.05},
			{"minecart", 0.4, "armor_stand", 3, 0, 3, 9.7},
			{"minecart", 0, "armor_stand", 0.3, 0, 2, -2.27},
			{"minecart", 0, "armor_stand", 0.6, 0, 0, 0},
			{"minecart", 0, "pig", 1.05, 0, 0, 0},
			{"minecart", 0, "minecart", 0, 1, 240, 0},
			{"oak_boat", 0, "armor_stand", 0.8, 0, 0, 0},
			{"oak_boat", 0, "cow", 1.1, 0, 0, 0},
		} {
			for _, refuse := range []bool{false, true} {
				x := &wayside{all: refuse}
				b.env.Listener, b.Entities.hears = x, Bumps
				e, other := b.lay(t, c.vessel, 0.5, 64, 0.5), b.lay(t, c.other, 0.5+c.x, 64, 0.5+c.z)
				for _, e := range []*entity.Entity{e, other} {
					if edit(e, func(b *entity.Body) { b.Rot = geom.Rot{} }); isVessel(e) {
						continue
					}
					if m, ok := e.Logic.(*Mob); ok {
						m.Still = true
					}
				}
				b.SetVelocity(e, geom.Vec3{X: c.v})
				for range 60 {
					b.pass(1)
					b.tickVehicles(nil)
				}
				name, got := fmt.Sprintf("%s at %g with %s at %g", c.vessel, c.v, c.other, c.x), e.Body.Pos.X-0.5
				switch {
				case !refuse && (math.Abs(got-c.place) > 0.1 || len(x.met) != c.heard):
					t.Errorf("%s gets to %.3f, want %.3f, and %d events, want %d", name, got, c.place, len(x.met), c.heard)
				case refuse && (c.v == 0 && math.Abs(got) > 0.1 || c.v != 0 && got < 9):
					t.Errorf("%s gets to %.3f when a plugin refuses it", name, got)
				}
				equal(t, name+", taken along", other.Vehicle == e.ID, c.vessel == "oak_boat" && c.other == "cow")
				b.exit(e, entity.Discarded)
				b.exit(other, entity.Discarded)
			}
		}
	})
}

// TestMinecartsBesideOthers compares with the places on the official server after 10 and 30 ticks, which are the same in 1.21.11 and
// 26.4.1. Only the plain minecart minds armor stands, one with somebody in it is pushed like an empty one, and TNT does not explode when
// a being stops it.
func TestMinecartsBesideOthers(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		blasts := &testBlasts{}
		b.env.Blasts = blasts
		b.blocks.Fill(-40, 64, 0, 40, 64, 0, "rail[shape=east_west]")
		for _, c := range []struct {
			name        string
			cart        string
			v           float64
			loaded      bool
			other       string
			at          float64 // blocks in front of the cart
			rails       bool
			soon, later float64
		}{
			{"a cow beside a loaded one on rails", "minecart", 0, true, "cow", 0.3, true, -1.4495, -5.739},
			{"a cow beside a loaded one", "minecart", 0, true, "cow", 0.3, false, -0.4001, -0.6996},
			{"a stand beside one on rails", "minecart", 0, false, "armor_stand", 0.3, true, -0.7326, -1.7188},
			{"a stand beside a loaded one on rails", "minecart", 0, true, "armor_stand", 0.3, true, -0.6303, -2.0516},
			{"a stand beside one", "minecart", 0, false, "armor_stand", 0.3, false, -0.1493, -0.1497},
			{"a stand just in reach on rails", "minecart", 0, false, "armor_stand", 0.44, true, -0.3843, -0.8674},
			{"a stand just out of reach on rails", "minecart", 0, false, "armor_stand", 0.443, true, 0, 0},
			{"a stand just in reach", "minecart", 0, false, "armor_stand", 0.446, false, -0.0496, -0.0496},
			{"a stand just out of reach", "minecart", 0, false, "armor_stand", 0.4485, false, 0, 0},
			{"a stand beside a chest on rails", "chest_minecart", 0, false, "armor_stand", 0.3, true, 0, 0},
			{"a stand beside a chest", "chest_minecart", 0, false, "armor_stand", 0.3, false, 0, 0},
			{"TNT hits a cow on rails", "tnt_minecart", 0.3, false, "cow", 2.5, true, 1.56, 1.56},
			{"TNT hits a cow fast on rails", "tnt_minecart", 0.8, false, "cow", 2.5, true, 1.56, 1.56},
			{"TNT hits a boat on rails", "tnt_minecart", 0.3, false, "oak_boat", 2.5, true, 1.3225, 1.3225},
			{"TNT hits a cow", "tnt_minecart", 0.3, false, "cow", 1.4, false, 0.46, 0.46},
			{"TNT hits a cow fast", "tnt_minecart", 0.8, false, "cow", 1.4, false, 0.46, 0.46},
			{"TNT hits a boat", "tnt_minecart", 0.3, false, "oak_boat", 1.4, false, 0.0732, 0.0728},
			{"a furnace beside the rails", "furnace_minecart", 0.8, false, "", 0, false, 0.3996, 0.3996},
		} {
			y, z := 64.0, 8.5
			if c.rails {
				y, z = 64.0625, 0.5
			}
			cart := b.launch(c.cart, 0.5, y, z)
			edit(cart, func(b *entity.Body) { b.Rot = geom.Rot{} })
			all := []*entity.Entity{cart}
			if c.loaded {
				rider := b.lay(t, "cow", 0.5, y, z)
				rider.Logic.(*Mob).Still = true
				equal(t, "gets in", b.Seat(rider, cart), true)
				all = append(all, rider)
			}
			if c.other != "" {
				o := b.lay(t, c.other, 0.5+c.at, 64, z)
				if m, ok := o.Logic.(*Mob); ok {
					m.Still = true
				}
				all = append(all, o)
			}
			b.SetVelocity(cart, geom.Vec3{X: c.v})
			for i, want := range []float64{c.soon, c.later} {
				b.pass([]int{10, 20}[i])
				if got := cart.Body.Pos.X - 0.5; !alive(cart) || math.Abs(got-want) > 0.002 {
					t.Errorf("%s: after %d ticks it is at %.4f, want %.4f, and there is one: %v", c.name, []int{10, 30}[i], got, want, alive(cart))
				}
			}
			for _, e := range all {
				if alive(e) {
					b.exit(e, entity.Discarded)
				}
			}
		}
		equal(t, "explosions", len(blasts.list), 0)
	})
}

// hearsWalls counts the blocks that stop vehicles.
type hearsWalls struct {
	Quiet
	n int
}

func (*hearsWalls) Wants() Frequent                                    { return Bumps }
func (x *hearsWalls) Bumping(*entity.Entity, geom.BlockPos, geom.Vec3) { x.n++ }

func TestBeingsAreNoWalls(t *testing.T) {
	b := newMeadow(t, nil)
	x := &hearsWalls{}
	b.env.Listener, b.Entities.hears = x, Bumps
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	b.blocks.Fill(-20, 64, 8, 20, 64, 8, "stone")
	for i, c := range []struct {
		vessel, other string
		z             float64
		wall          bool
	}{{"chest_minecart", "cow", 4.5, false}, {"chest_minecart", "cow", 0.5, true}, {"chest_minecart", "oak_boat", 0.5, true}, {"oak_boat", "cow", 4.5, false}, {"oak_boat", "", 7, true}} {
		e := b.launch(c.vessel, 0.5, 64, c.z)
		speed := geom.Vec3{X: 0.3}
		if c.other == "" {
			speed = geom.Vec3{Z: 0.3}
		} else if m, ok := b.lay(t, c.other, 2.5, 64, c.z).Logic.(*Mob); ok {
			m.Still = true
		}
		b.SetVelocity(e, speed)
		x.n = 0
		for range 8 {
			b.pass(1)
			b.tickVehicles(nil)
		}
		if x.n > 0 != c.wall {
			t.Errorf("%d: %s against %q hits %d blocks, want some: %v", i, c.vessel, c.other, x.n, c.wall)
		}
		for _, o := range b.all() {
			b.exit(o, entity.Discarded)
		}
	}
}

// TestCartsThatRestBesideACollision: those who hear of a boat at a wall need not know anything about other vehicles.
func TestCartsThatRestBesideACollision(t *testing.T) {
	b, x := newMeadow(t, nil), &hearsWalls{}
	b.env.Listener, b.Entities.hears = x, Bumps
	b.blocks.Fill(-20, 64, 8, 20, 64, 8, "stone")
	b.launch("chest_minecart", 10.5, 64, 0.5)
	b.SetVelocity(b.launch("oak_boat", 0.5, 64, 7), geom.Vec3{Z: 0.3})
	for range 8 {
		b.pass(1)
		b.tickVehicles(nil)
	}
	if x.n == 0 {
		t.Error("nobody has heard of the wall")
	}
}

// TestHeldVessels: one that a plugin moves is where the plugin has put it, and is not pushed.
func TestHeldVessels(t *testing.T) {
	b := newMeadow(t, nil)
	for i, name := range []string{"oak_boat", "minecart"} {
		z := float64(i*8) + 0.5
		one, held := b.launch(name, 0.5, 64, z), b.launch(name, 1.3, 64, z)
		b.pass(1)
		held.Still = true
		b.Move(held, Place{Level: b.level, Pos: geom.Vec3{X: one.Body.Pos.X - 0.9, Y: 64, Z: z}})
		from, vel := one.Body.Pos.X, held.Body.Vel
		b.pass(5)
		if one.Body.Pos.X < from+0.05 || held.Body.Vel != vel {
			t.Errorf("a %s gets from %.3f to %.3f beside a held one at %.3f with %v", name, from, one.Body.Pos.X, held.Body.Pos.X, held.Body.Vel)
		}
	}
}

// TestPluginsSetTheDamageOfMinecarts as on Paper 1.21.11 and 26.4.1, where it heals by a point in every tick.
func TestPluginsSetTheDamageOfMinecarts(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		e := b.lay(t, "minecart", 0.5, 64, 0.5)
		equal(t, "needs more", b.Show(e, b.known.cracks, float32(30)), false)
		b.Paint(e, b.known.cracks, float32(30))
		b.pass(10)
		equal(t, "damage", e.Logic.(*Cart).Damage, float32(20))
		equal(t, "clients see", e.Meta[b.known.cracks], any(float32(20)))
	})
}

// TestBoatsBesideMinecarts compares with Paper 1.21.11 and 26.4.1 what plugins hear in 60 ticks of a boat that stands beside a minecart on grass, and
// how far the two get. On rails the minecart is higher than the boat, which leaves it alone then.
func TestBoatsBesideMinecarts(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			x, cart, boat float64
			heard         int
		}{{0.9, -0.296, 1.344, 10}, {1.1, -0.2, 1.399, 6}, {1.3, -0.099, 1.449, 2}, {1.5, 0, 1.5, 0}} {
			x := &wayside{}
			b.env.Listener, b.Entities.hears = x, Bumps
			cart, boat := b.lay(t, "minecart", 0.5, 64, 0.5), b.lay(t, "oak_boat", 0.5+c.x, 64, 0.5)
			for range 60 {
				b.pass(1)
				b.tickVehicles(nil)
			}
			if at, to := cart.Body.Pos.X-0.5, boat.Body.Pos.X-0.5; !nearly(at, c.cart) || !nearly(to, c.boat) {
				t.Errorf("a minecart with a boat at %g gets to %.3f and the boat to %.3f, want %.3f and %.3f", c.x, at, to, c.cart, c.boat)
			}
			equal(t, fmt.Sprintf("events with a boat at %g", c.x), len(x.met), c.heard)
			b.exit(cart, entity.Discarded)
			b.exit(boat, entity.Discarded)
		}
	})
}
