package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// newRailway is a flat world with the experiment for minecarts and a limit in blocks per second.
func newRailway(t testing.TB, pace int32) *lab {
	d := *entitytest.New()
	d.Features = []key.Key{cartFeature}
	b := newLabWith(t, &d, nil)
	b.rules.carts = pace
	b.blocks.Fill(-20, 63, -20, 60, 63, 20, "stone")
	return b
}

// laid is a row of equal blocks from one x to another.
type laid struct {
	from, to, y, z int32
	block          string
}

func corners() []laid {
	list := []laid{{0, 1, 0, 0, "rail[shape=east_west]"}, {10, 13, 0, 8, "rail[shape=east_west]"}}
	for i := range int32(8) {
		list = append(list, laid{2 + i, 2 + i, 0, i, "rail[shape=south_west]"}, laid{2 + i, 2 + i, 0, i + 1, "rail[shape=north_east]"})
	}
	return list
}

func (b *lab) build(parts []laid) {
	for _, p := range parts {
		if p.y > 0 {
			b.blocks.Fill(p.from, 63+p.y, p.z, p.to, 63+p.y, p.z, "stone")
		}
	}
	for _, p := range parts {
		b.blocks.Fill(p.from, 64+p.y, p.z, p.to, 64+p.y, p.z, p.block)
	}
}

// measured is where a cart was some ticks after its start.
type measured struct {
	tick                int
	x, y, z, yaw, pitch float64
}

// TestCartsAsMeasured holds the carts of the experiment against those of the official 26.4.1.
func TestCartsAsMeasured(t *testing.T) {
	for what, c := range map[string]struct {
		parts     []laid
		ridden    bool
		at, speed geom.Vec3
		pace      int32
		want      []measured
	}{
		"faster than the limit": {
			[]laid{{0, 39, 0, 0, "rail[shape=east_west]"}},
			false, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 2, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.9, 0.1, 0.5, 0, 0}, {2, 1.29, 0.1, 0.5, 0, 0}, {4, 2.04099, 0.1, 0.5, 0, 0}, {8, 3.43357, 0.1, 0.5, 0, 0}, {12, 4.69203, 0.1, 0.5, 0, 0}, {16, 5.82928, 0.1, 0.5, 0, 0}, {24, 7.78574, 0.1, 0.5, 0, 0}, {40, 10.68828, 0.1, 0.5, 0, 0}},
		},
		"up a slope and off its end": {
			[]laid{{0, 2, 0, 0, "rail[shape=east_west]"}, {3, 3, 0, 0, "rail[shape=ascending_east]"}, {4, 4, 1, 0, "rail[shape=ascending_east]"}, {5, 5, 2, 0, "rail[shape=ascending_east]"}},
			true, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 0.8, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.9, 0.1, 0.5, 0, 0}, {2, 1.2988, 0.1, 0.5, 0, 0}, {4, 2.09281, 0.1, 0.5, 0, 0}, {8, 3.64312, 0.74311, 0.5, 0, -45}, {12, 5.05843, 2.15842, 0.5, 0, -45}, {16, 6.61268, 3.67267, 0.5, 0, -40.89218}, {24, 8.52148, 4.04167, 0.5, 0, 26.28017}, {40, 10.52145, 0, 0.5, 0, 0}},
		},
		"against a wall": {
			[]laid{{0, 4, 0, 0, "rail[shape=east_west]"}, {5, 5, 0, 0, "stone"}},
			false, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 0.4, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.89, 0.1, 0.5, 0, 0}, {2, 1.27025, 0.1, 0.5, 0, 0}, {4, 2.00247, 0.1, 0.5, 0, 0}, {8, 3.36023, 0.1, 0.5, 0, 0}, {12, 4.51, 0.1, 0.5, 0, 0}, {16, 4.51, 0.1, 0.5, 0, 0}, {24, 4.51, 0.1, 0.5, 0, 0}, {40, 4.51, 0.1, 0.5, 0, 0}},
		},
		"down from the middle of a slope": {
			[]laid{{0, 19, 0, 0, "rail[shape=east_west]"}, {20, 20, 0, 0, "rail[shape=ascending_east]"}, {21, 21, 1, 0, "rail[shape=ascending_east]"}, {22, 22, 2, 0, "rail[shape=ascending_east]"}, {23, 23, 3, 0, "rail[shape=ascending_east]"}, {24, 24, 4, 0, "rail[shape=ascending_east]"}, {25, 27, 5, 0, "rail[shape=east_west]"}},
			false, geom.Vec3{X: 23.5, Y: 3.5625, Z: 0.5}, geom.Vec3{X: 0, Y: 0, Z: 0}, 8,
			[]measured{{1, 23.49238, 3.59239, 0.5, 0, -44.96237}, {2, 23.47734, 3.57735, 0.5, 0, -45}, {4, 23.42571, 3.52572, 0.5, 0, -45}, {8, 23.24119, 3.3412, 0.5, 0, -45}, {12, 22.95707, 3.05708, 0.5, 0, -45}, {16, 22.58293, 2.68294, 0.5, 0, -45}, {24, 21.59844, 1.69845, 0.5, 0, -45}, {40, 19.03255, 0.1, 0.5, 0, 0}},
		},
		"through corners": {
			corners(),
			true, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 0.4, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.8988, 0.1, 0.5, 0, 0}, {2, 1.2964, 0.1, 0.5, 0, 0}, {4, 2.06225, 0.1, 0.56224, 314.99884, 0}, {8, 3.17175, 0.1, 1.67174, 314.99884, 0}, {12, 4.26799, 0.1, 2.76799, 314.99884, 0}, {16, 5.35113, 0.1, 3.85114, 314.99884, 0}, {24, 7.47876, 0.1, 5.97877, 314.99884, 0}, {40, 12.2396, 0.1, 8.5, 0, 0}},
		},
		"over a hill at 100 blocks per second": {
			[]laid{{0, 3, 0, 0, "rail[shape=east_west]"}, {4, 4, 0, 0, "rail[shape=ascending_east]"}, {5, 5, 1, 0, "rail[shape=ascending_east]"}, {6, 6, 2, 0, "rail[shape=ascending_east]"}, {7, 7, 3, 0, "rail[shape=ascending_east]"}, {8, 8, 4, 0, "rail[shape=ascending_east]"}, {9, 10, 5, 0, "rail[shape=east_west]"}, {11, 11, 4, 0, "rail[shape=ascending_west]"}, {12, 12, 3, 0, "rail[shape=ascending_west]"}, {13, 13, 2, 0, "rail[shape=ascending_west]"}, {14, 14, 1, 0, "rail[shape=ascending_west]"}, {15, 15, 0, 0, "rail[shape=ascending_west]"}, {16, 40, 0, 0, "rail[shape=east_west]"}},
			true, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 1.7, Y: 0, Z: 0}, 100,
			[]measured{{1, 2.1949, 0.1, 0.5, 0, 0}, {2, 3.88472, 0.1, 0.5, 0, 0}, {4, 7.14894, 3.24893, 0.5, 0, -45}, {8, 13.42385, 2.67616, 0.5, 0, 45}, {12, 19.96979, 0.1, 0.5, 0, 0}, {16, 26.46953, 0.1, 0.5, 0, 0}, {24, 39.237, 0.1, 0.5, 0, 0}, {40, 46.89404, 0, 0.5, 0, 0}},
		},
		"from a block with a powered rail": {
			[]laid{{0, 2, 0, 0, "powered_rail[shape=east_west,powered=true]"}, {3, 19, 0, 0, "rail[shape=east_west]"}, {-1, -1, 0, 0, "stone"}},
			false, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 0, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.7, 0.1, 0.5, 0, 0}, {2, 0.955, 0.1, 0.5, 0, 0}, {4, 1.62453, 0.1, 0.5, 0, 0}, {8, 3.41642, 0.1, 0.5, 0, 0}, {12, 4.95741, 0.1, 0.5, 0, 0}, {16, 6.34999, 0.1, 0.5, 0, 0}, {24, 8.7457, 0.1, 0.5, 0, 0}, {40, 12.2999, 0.1, 0.5, 0, 0}},
		},
		"over a rail without power": {
			[]laid{{0, 1, 0, 0, "rail[shape=east_west]"}, {2, 19, 0, 0, "powered_rail[shape=east_west,powered=false]"}},
			false, geom.Vec3{X: 0.5, Y: 0.0625, Z: 0.5}, geom.Vec3{X: 0.4, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.89, 0.1, 0.5, 0, 0}, {2, 1.27025, 0.1, 0.5, 0, 0}, {4, 2.00001, 0.1, 0.5, 0, 0}, {8, 2.15201, 0.1, 0.5, 0, 0}, {12, 2.15201, 0.1, 0.5, 0, 0}, {16, 2.15201, 0.1, 0.5, 0, 0}, {24, 2.15201, 0.1, 0.5, 0, 0}, {40, 2.15201, 0.1, 0.5, 0, 0}},
		},
		"into a valley": {
			[]laid{{0, 0, 2, 0, "rail[shape=ascending_west]"}, {1, 1, 1, 0, "rail[shape=ascending_west]"}, {2, 2, 0, 0, "rail[shape=ascending_west]"}, {3, 4, 0, 0, "rail[shape=east_west]"}, {5, 5, 0, 0, "rail[shape=ascending_east]"}, {6, 6, 1, 0, "rail[shape=ascending_east]"}, {7, 7, 2, 0, "rail[shape=ascending_east]"}},
			false, geom.Vec3{X: 0.5, Y: 2.5625, Z: 0.5}, geom.Vec3{X: 0, Y: 0, Z: 0}, 8,
			[]measured{{1, 0.50762, 2.59239, 0.5, 0, 44.96237}, {2, 0.52266, 2.57735, 0.5, 0, 45}, {4, 0.57429, 2.52572, 0.5, 0, 45}, {8, 0.75881, 2.3412, 0.5, 0, 45}, {12, 1.04293, 2.05708, 0.5, 0, 45}, {16, 1.41707, 1.68294, 0.5, 0, 45}, {24, 2.40156, 0.69845, 0.5, 0, 45}, {40, 4.65781, 0.1, 0.5, 0, 0}},
		},
		"on the ground": {
			[]laid{},
			false, geom.Vec3{X: 0.5, Y: 0, Z: 0.5}, geom.Vec3{X: 0.3, Y: 0, Z: 0.2}, 8,
			[]measured{{1, 0.8, 0, 0.7, 146.30994, 0}, {2, 0.95, 0, 0.8, 146.30994, 0}, {4, 1.0625, 0, 0.875, 146.30994, 0}, {8, 1.09766, 0, 0.89844, 146.30994, 0}, {12, 1.09971, 0, 0.8998, 146.30994, 0}, {16, 1.09971, 0, 0.8998, 146.30994, 0}, {24, 1.09971, 0, 0.8998, 146.30994, 0}, {40, 1.09971, 0, 0.8998, 146.30994, 0}},
		},
		"from above onto a slope": {
			[]laid{{0, 2, 0, 0, "rail[shape=east_west]"}, {3, 3, 0, 0, "rail[shape=ascending_east]"}, {4, 4, 1, 0, "rail[shape=ascending_east]"}, {5, 5, 2, 0, "rail[shape=ascending_east]"}, {6, 6, 3, 0, "rail[shape=ascending_east]"}},
			false, geom.Vec3{X: 5.3, Y: 5, Z: 0.5}, geom.Vec3{X: 0, Y: 0, Z: 0}, 8,
			[]measured{{1, 5.3, 4.96, 0.5, 0, 0}, {2, 5.3, 4.882, 0.5, 0, 0}, {4, 5.3, 4.61951, 0.5, 0, 0}, {8, 5.3, 3.71601, 0.5, 0, 0}, {12, 5.28738, 2.77054, 0.5, 0, -45}, {16, 5.21451, 2.60052, 0.5, 0, -45}, {24, 4.82115, 1.92116, 0.5, 0, -45}, {40, 2.73049, 0.1, 0.5, 0, 0}},
		},
	} {
		b := newRailway(t, c.pace)
		b.build(c.parts)
		c.at.Y += 64
		cart := b.launch("minecart", c.at.X, c.at.Y, c.at.Z)
		if c.ridden {
			pig, m := b.put("pig", c.at.X, c.at.Y+1, c.at.Z)
			m.Still = true
			b.Mount(pig, cart)
		}
		cart.Body.Vel = c.speed
		cart.Next = cart.Body
		n := 0
		for _, w := range c.want {
			b.pass(w.tick - n)
			n = w.tick
			got := cart.Body
			far := math.Abs(got.Pos.X-w.x) + math.Abs(got.Pos.Y-64-w.y) + math.Abs(got.Pos.Z-w.z)
			turned := math.Abs(float64(between180(got.Rot.Yaw-float32(w.yaw)))) + math.Abs(float64(got.Rot.Pitch)-w.pitch)
			if far > 1e-3 || turned > 0.1 {
				t.Errorf("%s: after %d ticks the cart is at %v %v, want %v", what, n, got.Pos, got.Rot, w)
				break
			}
		}
	}
}

func TestCartsStopWhereTheyLeaveTheRail(t *testing.T) {
	b := newRailway(t, 100)
	b.blocks.Fill(0, 64, 0, 4, 64, 0, "rail[shape=east_west]")
	b.blocks.Fill(6, 64, -1, 6, 66, 1, "stone")
	cart := b.launch("minecart", 4.4, 64.1, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 1.5})
	b.pass(1)
	near(t, "place", cart.Body.Pos.X, 5.51)
	near(t, "speed", cart.Body.Vel.X, 0)
}

func TestCartsNeedTheExperiment(t *testing.T) {
	b := newMeadow(t, nil)
	b.rules.carts = 100
	b.blocks.Fill(0, 64, 0, 40, 64, 0, "rail[shape=east_west]")
	cart := b.launch("minecart", 0.5, 64.0625, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 2})
	b.pass(1)
	if x := cart.Body.Pos.X; x > 1 {
		t.Errorf("the cart got to %v", x)
	}
	if _, ok := cart.Logic.(*Cart).TakePath(); ok {
		t.Error("clients hear of its path")
	}
}

func TestTheRuleLimitsCarts(t *testing.T) {
	for pace, want := range map[int32]float64{0: 0.4, 1: 0.05, 8: 0.4, 100: 2.925, 1000: 2.925} {
		b := newRailway(t, pace)
		b.blocks.Fill(0, 64, 0, 40, 64, 0, "rail[shape=east_west]")
		cart := b.launch("minecart", 0.5, 64.1, 0.5)
		b.SetVelocity(cart, geom.Vec3{X: 3})
		b.pass(1)
		near(t, "way", cart.Body.Pos.X-0.5, want)
	}
}

func TestCartsTellTheirPath(t *testing.T) {
	b := newRailway(t, 100)
	b.build(corners())
	cart := b.launch("minecart", 0.5, 64.1, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 3})
	b.pass(1)
	path, ok := cart.Logic.(*Cart).TakePath()
	if !ok || len(path) < 4 {
		t.Fatalf("the path has %d pieces", len(path))
	}
	from, long := geom.Vec3{X: 0.5, Y: 64.1, Z: 0.5}, 0.0
	for i, s := range path {
		way := math.Sqrt(minus(s.Pos, from).Squared())
		near(t, "weight", float64(s.Weight), way)
		if yaw := between180(s.Rot.Yaw); i > 2 && i < len(path)-1 && math.Abs(math.Abs(float64(yaw))-45) > 1 {
			t.Errorf("piece %d turns to %v", i, yaw)
		}
		from, long = s.Pos, long+way
	}
	near(t, "end", minus(from, cart.Body.Pos).Squared(), 0)
	near(t, "length", long, 2.925)
	if again, _ := cart.Logic.(*Cart).TakePath(); len(again) > 0 {
		t.Error("the same path comes twice")
	}
}

// pressing notes which blocks feel something inside of them.
type pressing struct {
	Feeling
	at []geom.BlockPos
}

func (*pressing) Listens(*tick.Level) bool                     { return false }
func (*pressing) Reacts(registry.ID) (inside, under, hit bool) { return true, false, false }
func (x *pressing) Inside(_ *tick.Level, e *entity.Entity)     { x.at = append(x.at, blockAt(e.Body.Pos)) }

func TestFastCartsPressWhatTheyPass(t *testing.T) {
	b := newRailway(t, 100)
	b.blocks.Fill(0, 64, 0, 40, 64, 0, "rail[shape=east_west]")
	feels := &pressing{}
	b.SetFeeling(feels)
	cart := b.launch("minecart", 0.5, 64.1, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 5})
	b.pass(1)
	for x := int32(1); x <= 5; x++ {
		if !slices.Contains(feels.at, geom.BlockPos{X: x, Y: 64}) {
			t.Errorf("the rail at %d feels nothing, only %v", x, feels.at)
		}
	}
	near(t, "place", cart.Body.Pos.X, 5.375)
}

func TestFastCartsTakeAndPush(t *testing.T) {
	b := newRailway(t, 100)
	b.blocks.Fill(-20, 64, 0, 40, 64, 0, "rail[shape=east_west]")
	pig, m := b.put("pig", 6.5, 64, 0.5)
	m.Still = true
	cart := b.launch("minecart", 0.5, 64.1, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 3})
	b.pass(4)
	equal(t, "the pig rides", pig.Vehicle, cart.ID)

	b = newRailway(t, 8)
	b.blocks.Fill(-20, 64, 0, 40, 64, 0, "rail[shape=east_west]")
	one, other := b.launch("minecart", 0.5, 64.1, 0.5), b.launch("minecart", 3.5, 64.1, 0.5)
	b.SetVelocity(one, geom.Vec3{X: 0.4})
	b.pass(40)
	if gap := other.Body.Pos.X - one.Body.Pos.X; other.Body.Pos.X < 4 || gap < 0.97 {
		t.Errorf("the carts are at %v and %v", one.Body.Pos, other.Body.Pos)
	}
}

func TestRidersPushToAllSides(t *testing.T) {
	for _, c := range []struct {
		yaw   float32
		wants uint8
		way   float64
	}{{-90, WantsAhead, 1}, {-90, WantsBack, -1}, {0, WantsLeft, 1}, {0, WantsRight, -1}, {0, WantsAhead, -1}, {180, WantsAhead, -1}, {-90, 0, 0}} {
		b := newRailway(t, 8)
		b.blocks.Fill(-20, 64, 0, 40, 64, 0, "rail[shape=east_west]")
		p, _ := b.join("Anna", 0.5, 64, 1.5)
		cart := b.launch("minecart", 0.5, 64.1, 0.5)
		b.Interact(p, cart, Touch{})
		b.Look(p.Entity, geom.Rot{Yaw: c.yaw})
		b.Steer(p, c.wants)
		b.pass(1)
		near(t, "speed", cart.Body.Vel.X, 0.000997*c.way)
	}
}

func TestRidersPushOverRailsWithoutPower(t *testing.T) {
	b := newRailway(t, 8)
	b.blocks.Fill(-20, 64, 0, 40, 64, 0, "powered_rail[shape=east_west,powered=false]")
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	cart := b.launch("minecart", 0.5, 64.1, 0.5)
	b.Interact(p, cart, Touch{})
	b.Look(p.Entity, geom.Rot{Yaw: -90})
	b.SetVelocity(cart, geom.Vec3{X: 0.3})
	b.Steer(p, WantsAhead)
	for i, want := range []float64{0.14955, 0.074551, 0.075324, 0.076095} {
		b.pass(1)
		if got := cart.Body.Vel.X; math.Abs(got-want) > 1e-5 {
			t.Errorf("tick %d: the speed is %v, not %v", i, got, want)
		}
	}
	b.Steer(p, 0)
	b.pass(1)
	near(t, "speed without a push", cart.Body.Vel.X, 0.076095*0.997/2)
}

// TestBombsAtWalls lets carts with TNT run into a wall. Those that stand still at the end of the tick stay whole.
func TestBombsAtWalls(t *testing.T) {
	for _, c := range []struct {
		x, speed    float64
		rails, wall int32
		bursts      bool
	}{{0.5, 0.4, 5, 6, true}, {0.5, 0.6, 5, 6, true}, {0.5, 0.7, 5, 6, false}, {0.5, 0.8, 5, 6, true}, {0.5, 0.9, 5, 6, false}, {0.5, 1, 5, 6, true},
		{0.5, 2, 5, 6, false}, {4.4, 0.9, 4, 6, false}, {4.4, 0.4, 4, 6, false}, {5.2, 1, -1, 6, false}} {
		b := newRailway(t, 100)
		if c.rails >= 0 {
			b.blocks.Fill(0, 64, 0, c.rails, 64, 0, "rail[shape=east_west]")
		}
		b.blocks.Fill(c.wall, 64, -1, c.wall, 66, 1, "stone")
		cart := b.launch("tnt_minecart", c.x, 64.1, 0.5)
		b.SetVelocity(cart, geom.Vec3{X: c.speed})
		b.pass(30)
		if gone := b.level.Ents.ByID(cart.ID) == nil; gone != c.bursts {
			t.Errorf("from %v with %v on %d rails: gone %v, want %v, at %v", c.x, c.speed, c.rails+1, gone, c.bursts, cart.Body.Pos)
		}
	}
}

func TestCartsArePlacedOnTheRail(t *testing.T) {
	b := newRailway(t, 8)
	p, _ := b.join("Anna", 3.5, 64, 3.5)
	place := func(costs *price, x, y, z float64) *entity.Entity {
		return b.Entities.launch(b.level, b.Types.ID("minecraft:minecart"), geom.Vec3{X: x, Y: y, Z: z}, 0, b.stack("minecart", 1), costs, nil)
	}
	pays := func() *price {
		b.hold(p, "minecart", 1)
		return &price{p, p.Held, b.stack("minecart", 1)}
	}
	for i, c := range []struct {
		rail string
		at   geom.Vec3
		yaw  float32
	}{
		{"rail[shape=east_west]", geom.Vec3{X: 0.5, Y: 64.1, Z: 0.5}, 0},
		{"rail[shape=north_south]", geom.Vec3{X: 0.5, Y: 64.1, Z: 0.5}, -90},
		{"rail[shape=south_east]", geom.Vec3{X: 0.75, Y: 64.1, Z: 0.75}, 45},
	} {
		x := float64(i * 4)
		b.blocks.Put(int32(x), 64, 0, c.rail)
		cart := place(pays(), x+0.5, 64.0625, 0.5)
		if cart == nil {
			t.Fatalf("no cart on %s", c.rail)
		}
		c.at.X += x
		if off := minus(cart.Body.Pos, c.at).Squared(); off > 1e-9 || math.Mod(math.Abs(float64(between180(cart.Body.Rot.Yaw-c.yaw))), 180) > 0.1 {
			t.Errorf("on %s the cart is at %v with yaw %v, not at %v with %v", c.rail, cart.Body.Pos, cart.Body.Rot.Yaw, c.at, c.yaw)
		}
		if place(pays(), x+0.5, 64.0625, 0.5) != nil {
			t.Errorf("a player puts a second cart into the one on %s", c.rail)
		}
		if place(nil, x+0.5, 64.0625, 0.5) == nil {
			t.Errorf("a dispenser puts no second cart into the one on %s", c.rail)
		}
	}
}

func TestRidersGetOffIntoTheNextBlock(t *testing.T) {
	for yaw, want := range map[float32]geom.Vec3{0: {X: -0.5, Y: 64, Z: 0.5}, 90: {X: 0.5, Y: 64, Z: -0.5}, 270: {X: 0.5, Y: 64, Z: 1.5}} {
		b := newRailway(t, 8)
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		cart := b.launch("minecart", 0.7, 64, 0.4)
		b.Interact(p, cart, Touch{})
		b.Look(cart, geom.Rot{Yaw: yaw})
		b.Dismount(p.Entity)
		if off := minus(p.Body.Pos, want).Squared(); off > 1e-9 {
			t.Errorf("with yaw %v the rider stands at %v, not at %v", yaw, p.Body.Pos, want)
		}
	}
}

// TestCrowdsBesideTheRailHideNothing has more beings near a cart than it asks about in a tick, and only the last one on the rail.
func TestCrowdsBesideTheRailHideNothing(t *testing.T) {
	for _, c := range []struct {
		pace  int32
		speed float64
		beast string
		x, z  func(i int) float64
	}{
		{8, 0.4, "chicken", func(i int) float64 { return 4.2 + 0.5*float64(i)/40 }, func(int) float64 { return -0.7 }},
		{100, 4.5, "pig", func(i int) float64 { return float64(i) / 4 }, func(i int) float64 { return -3 - float64(i%5) }},
	} {
		b := newRailway(t, c.pace)
		b.blocks.Fill(0, 64, 0, 40, 64, 0, "rail[shape=east_west]")
		for i := range 40 {
			_, m := b.put(c.beast, c.x(i), 64, c.z(i))
			m.Still = true
		}
		_, m := b.put("pig", 5.5, 64, 0.5)
		m.Still = true
		cart := b.launch("chest_minecart", 0.5, 64.1, 0.5)
		b.SetVelocity(cart, geom.Vec3{X: c.speed})
		b.pass(40)
		near(t, "place", cart.Body.Pos.X, 5.5-0.45-0.49)
	}
}

// wayside is a listener for what vehicles run into. It can forbid what comes of that.
type wayside struct {
	Quiet
	all    bool
	blocks int
	met    []string // what may happen, by meeting
}

func (*wayside) Wants() Frequent                                    { return Bumps }
func (x *wayside) Bumping(*entity.Entity, geom.BlockPos, geom.Vec3) { x.blocks++ }
func (x *wayside) Meeting(_, _ *entity.Entity, takes, pushes *bool) {
	x.met = append(x.met, map[bool]string{true: "takes", false: "leaves"}[*takes]+map[bool]string{true: " and pushes", false: ""}[*pushes])
	*takes, *pushes = *takes && !x.all, *pushes && !x.all
}

// meets sends a cart towards a pig while somebody listens, or nobody when x is nil.
func meets(t *testing.T, cart string, at float64, x *wayside) (b *lab, e, pig *entity.Entity, pass func(ticks int)) {
	b = newRailway(t, 8)
	b.blocks.Fill(-20, 64, 0, 40, 64, 0, "rail[shape=east_west]")
	pig, _ = b.put("pig", at, 64, 0.5)
	pig.Logic.(*Mob).wantsNothing()
	if x != nil {
		b.env.Listener, b.Entities.hears = x, Bumps
	}
	e = b.launch(cart, 0.5, 64.1, 0.5)
	b.SetVelocity(e, geom.Vec3{X: 0.4})
	return b, e, pig, func(ticks int) {
		for range ticks {
			b.pass(1)
			if x != nil {
				b.tickVehicles(nil)
			}
		}
	}
}

func TestPluginsDecideWhomACartPushes(t *testing.T) {
	_, plain, moved, pass := meets(t, "chest_minecart", 3.5, nil)
	pass(12)
	if moved.Body.Pos.X < 3.55 {
		t.Fatalf("the cart at %v does not push the pig at %v", plain.Body.Pos, moved.Body.Pos)
	}
	x := &wayside{}
	_, e, pig, pass := meets(t, "chest_minecart", 3.5, x)
	pass(12)
	near(t, "place of the cart", e.Body.Pos.X, plain.Body.Pos.X)
	near(t, "place of the pig", pig.Body.Pos.X, moved.Body.Pos.X)
	if len(x.met) == 0 || x.met[0] != "leaves and pushes" || x.blocks != 0 {
		t.Errorf("plugins hear %q and of %d blocks", x.met, x.blocks)
	}
	x = &wayside{all: true}
	_, e, pig, pass = meets(t, "chest_minecart", 3.5, x)
	pass(12)
	near(t, "place of a pig that a plugin protects", pig.Body.Pos.X, 3.5)
	near(t, "place of the cart before it", e.Body.Pos.X, 3.5-0.45-0.49)
	if n := len(x.met); n < 2 || n > 12 {
		t.Errorf("plugins hear %q", x.met)
	}
}

func TestPluginsHearOnceWhoGetsIn(t *testing.T) {
	for _, at := range []float64{4.05, 4.1, 3.5} {
		x := &wayside{}
		_, e, pig, pass := meets(t, "minecart", at, x)
		for n := 0; n < 20 && pig.Vehicle == 0; n++ {
			pass(1)
		}
		equal(t, "the pig rides", pig.Vehicle, e.ID)
		pass(3)
		if !slices.Equal(x.met, []string{"takes"}) || x.blocks != 0 {
			t.Errorf("from %v plugins hear %q and of %d blocks", at, x.met, x.blocks)
		}
	}
}

func TestPluginsHearOfWalls(t *testing.T) {
	x := &wayside{}
	b, _, _, pass := meets(t, "chest_minecart", 30, x)
	b.blocks.Put(3, 64, 0, "stone")
	pass(12)
	if x.blocks == 0 || len(x.met) != 0 {
		t.Errorf("plugins hear of %d blocks and %q", x.blocks, x.met)
	}
}

func TestNoVehicleListWithoutCollisions(t *testing.T) {
	b := newRailway(t, 8)
	b.env.Listener, b.Entities.hears = &wayside{}, Bumps
	for i := range 32 {
		b.launch("chest_minecart", 2*float64(i)+0.5, 64, 0.5)
	}
	if n := testing.AllocsPerRun(100, func() { b.tickVehicles(nil) }); n != 0 {
		t.Fatalf("the collision listener costs %v allocations with nothing in the way", n)
	}
}

func TestVehicleListenersOnlySeeTheirOwnCollisions(t *testing.T) {
	x := &wayside{all: true}
	b, _, pig, pass := meets(t, "chest_minecart", 3.5, x)
	b.Entities.hears = BlockBumps
	pass(12)
	if len(x.met) != 0 || pig.Body.Pos.X < 3.55 {
		t.Errorf("a block listener affected the pig at %v: %q", pig.Body.Pos, x.met)
	}

	b, _, _, pass = meets(t, "chest_minecart", 30, x)
	b.Entities.hears = EntityBumps
	b.blocks.Put(3, 64, 0, "stone")
	pass(12)
	equal(t, "blocks heard by an entity listener", x.blocks, 0)
}

func TestCartsAtTheEdgeOfTheLoadedChunks(t *testing.T) {
	b := newRailway(t, 100)
	b.blocks.Fill(110, 63, 0, 127, 63, 0, "stone")
	b.blocks.Fill(110, 64, 0, 127, 64, 0, "rail[shape=east_west]")
	cart := b.launch("minecart", 122.5, 64.1, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 3})
	b.pass(1)
	cart.Logic.(*Cart).TakePath()
	stands := cart.Body.Pos
	for range 3 {
		b.pass(1)
		if path, _ := cart.Logic.(*Cart).TakePath(); cart.Body.Pos != stands || len(path) != 0 {
			t.Fatalf("the cart stands at %v, not at %v, and clients hear of %d pieces", cart.Body.Pos, stands, len(path))
		}
	}
}

// threaded notes the boxes that strings hear of.
type threaded struct {
	pressing
	ways [][2]geom.Vec3
	away bool // sends elsewhere whoever is inside of a block
}

func (x *threaded) Inside(_ *tick.Level, e *entity.Entity) {
	if x.away {
		e.Body.Pos.X += 1000
		e.Next = e.Body
	}
}

func (x *threaded) Through(_ *tick.Level, _ *entity.Entity, from, to geom.Vec3) {
	x.ways = append(x.ways, [2]geom.Vec3{from, to})
}

// Measured: a string feels what flies through it within one tick, also askew.
func TestStringsHearOfWhatFliesThrough(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &threaded{}
		b.SetFeeling(feels)
		b.blocks.Put(3, 70, 0, "tripwire[powered=false]")
		b.blocks.Put(8, 70, 0, "tripwire[powered=true]")
		for _, name := range []string{"arrow", "snowball", "item", "experience_orb", "pig", "firework_rocket", "trident", "armor_stand"} {
			for _, x := range []struct {
				from    float64
				crosses bool
			}{{1.5, true}, {-9.5, false}, {6.5, false}} {
				feels.ways = nil
				e := b.throw(name, x.from, geom.Vec3{X: 3, Z: 0.25})
				if name == "armor_stand" { // one without weight does not move
					e.Set(b.known.noGravity, false)
				}
				b.pass(1)
				got := false
				for _, way := range feels.ways {
					got = got || way[0].X < 3 && way[1].X > 4
				}
				if got != x.crosses {
					t.Errorf("%s from %v: strings hear of %v", name, x.from, feels.ways)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// Measured: an arrow that flies askew meets what lies on the straight line, not what lies along its two sides.
func TestStringsHearOfArrowsThatFlyAskew(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &threaded{}
		b.SetFeeling(feels)
		b.blocks.Put(3, 70, 2, "tripwire[powered=false]")
		e := b.throw("arrow", 1.5, geom.Vec3{X: 3, Z: 3})
		from := e.Body.Pos
		if b.pass(1); len(feels.ways) != 1 || feels.ways[0] != [2]geom.Vec3{from, e.Body.Pos} {
			t.Errorf("strings hear of %v, not of the way from %v to %v", feels.ways, from, e.Body.Pos)
		}
	})
}

func TestStringsHearNothingOfWhoWasSentAway(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &threaded{away: true}
		b.SetFeeling(feels)
		b.blocks.Put(3, 70, 0, "tripwire[powered=false]")
		for _, name := range []string{"arrow", "item"} {
			e := b.throw(name, 1.5, geom.Vec3{X: 3, Z: 0.25})
			if b.pass(1); e.Body.Pos.X < 1000 || len(feels.ways) != 0 {
				t.Errorf("%s is at %v, strings hear of %v", name, e.Body.Pos, feels.ways)
			}
			b.exit(e, entity.Discarded)
		}
	})
}
