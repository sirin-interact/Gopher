package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func homed(reach, x, y, z int32) []any {
	return []any{"home_radius", reach, "home_pos", []int32{x, y, z}, "PersistenceRequired", int8(1)}
}

// wayFrom returns how far somebody is from the middle of a block.
func wayFrom(e *entity.Entity, x, z int32) float64 {
	return math.Hypot(e.Body.Pos.X-float64(x)-0.5, e.Body.Pos.Z-float64(z)-0.5)
}

func TestMobsStayAtHome(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, -8.5)
		b.SetMode(p, Creative)
		var all []*entity.Entity
		kinds := []string{"cow", "chicken", "pig", "creeper", "horse", "villager"}
		for i := range kinds {
			x := int32(i*12 - 30)
			all = append(all, b.load(t, kinds[i], geom.Vec3{X: float64(x) + 0.5, Y: 64, Z: 0.5}, homed(4, x, 64, 0)...))
		}
		way := make([]float64, len(all))
		for range 6000 {
			b.pass(1)
			for i, e := range all {
				way[i] = max(way[i], wayFrom(e, int32(i*12-30), 0))
			}
		}
		for i, far := range way {
			if far > 4.5 || far < 0.5 {
				t.Errorf("the %s was %.1f blocks from home at most", kinds[i], far)
			}
		}
	})
}

// TestWalksLeadHome: each is up to half of its length closer to home along both axes, and ends there if that is in reach.
func TestWalksLeadHome(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			x, reach    int32
			least, most float64 // blocks towards home that walks lead
			mean        float64
			inside      bool
		}{{16, -1, -10, 10, 0, false}, {16, 4, -10, 14, 2, false}, {30, 4, -10, 14, 2, false}, {14, 4, 10, 14, 0, true}, {-14, 4, 10, 14, 0, true}} {
			what := fmt.Sprintf("%d blocks away from a home of %d", c.x, c.reach)
			e := b.load(t, "cow", geom.Vec3{X: float64(c.x) + 0.5, Y: 64, Z: 0.5}, homed(c.reach, 0, 64, 0)...)
			sum, n, least, most := 0.0, 0.0, 99.0, -99.0
			for range 4000 {
				to, ok := b.shoreThought(e).place(10, 7, nil)
				if !ok {
					continue
				}
				if out := math.Hypot(to.X-0.5, to.Z-0.5) >= 4; c.inside && out {
					t.Fatalf("%s: a walk to %v", what, to)
				}
				d := (e.Body.Pos.X - to.X) * math.Copysign(1, float64(c.x))
				sum, n, least, most = sum+d, n+1, min(least, d), max(most, d)
			}
			if n < 100 || least < c.least-1 || most > c.most+1 || !c.inside && (most < c.most-1 || math.Abs(sum/n-c.mean) > 0.6) {
				t.Errorf("%s: %v walks lead %.2f blocks closer, from %.1f to %.1f", what, n, sum/n, least, most)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFlightsLeadHome: those that fly are drawn closer to it, too, but neither up nor down.
func TestFlightsLeadHome(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			kind        string
			reach, home int32
			mean        float64
		}{{"parrot", -1, 90, 0}, {"parrot", 40, 90, 2}, {"bee", 40, 50, 2}, {"allay", 40, 90, 2}} {
			e := b.load(t, c.kind, geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, homed(c.reach, 20, c.home, 0)...)
			up, side, n := 0.0, 0.0, 0.0
			for range 4000 {
				if to, ok := b.shoreThought(e).roost(10, 2, 0, 180, func(p geom.BlockPos) geom.BlockPos { return p }); ok {
					up, side, n = up+to.Y-e.Body.Pos.Y, side+to.X-e.Body.Pos.X, n+1
				}
			}
			if n < 1000 || math.Abs(up/n) > 0.3 || math.Abs(side/n-c.mean) > 0.5 {
				t.Errorf("a %s with a reach of %d: %v flights lead %.2f closer and %.2f up", c.kind, c.reach, n, side/n, up/n)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestHomesOfNoSize: whoever is at home then does not stir. Without a home a cow walks around.
func TestHomesOfNoSize(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, -8.5)
		b.SetMode(p, Creative)
		for _, reach := range []int32{-1, 0} {
			e := b.load(t, "cow", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, homed(reach, 0, 64, 0)...)
			far := 0.0
			for range 3000 {
				b.pass(1)
				far = max(far, wayFrom(e, 0, 0))
			}
			equal(t, fmt.Sprintf("a cow with a home of %d walks around", reach), far > 0.5, reach < 0)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestGhastlingsFlyAroundTheirHome: around the last one that they have found, not around the one that they were loaded with.
func TestGhastlingsFlyAroundTheirHome(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		e := b.load(t, "happy_ghast", geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, append(homed(32, 20, 70, 0), "Age", int32(-24000))...)
		for _, home := range []int32{20, -20} {
			e.Logic.(*Mob).Nature.(*HappyGhast).Home = geom.BlockPos{X: home, Y: 70}
			side, n := 0.0, 0.0
			for range 4000 {
				if to, ok := b.shoreThought(e).roost(10, 2, 0, 180, func(p geom.BlockPos) geom.BlockPos { return p }); ok {
					side, n = side+to.X-e.Body.Pos.X, n+1
				}
			}
			if want := math.Copysign(2, float64(home)); n < 1000 || math.Abs(side/n-want) > 0.5 {
				t.Errorf("%v flights with a home at %d lead %.2f blocks there", n, home, side/n)
			}
		}
	})
}

func TestWhoGoesHome(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, -6.5)
		b.SetMode(p, Creative)
		for _, kind := range []string{"blaze", "bee", "villager", "guardian", "elder_guardian"} {
			y := int32(64)
			if strings.HasSuffix(kind, "guardian") {
				y = 56
				b.blocks.Fill(-20, 50, -20, 40, 63, 20, "water")
			}
			e := b.load(t, kind, geom.Vec3{X: 16.5, Y: float64(y), Z: 0.5}, homed(4, 0, y, 0)...)
			b.until("the "+kind+" is at home", 2500, func() bool { return wayFrom(e, 0, 0) < 4 })
			far := 0.0
			for range 1000 {
				b.pass(1)
				far = max(far, wayFrom(e, 0, 0))
			}
			if far > 7 {
				t.Errorf("the %s goes %.1f blocks away again", kind, far)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestGolemsAndWolvesStayNearHome: they begin to run after somebody outside, and give that up at once. Spiders do not.
func TestGolemsAndWolvesStayNearHome(t *testing.T) {
	inEveryPack(t, testSky{darkness: 15}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, -20.5)
		for _, c := range []struct{ hunter, prey string }{{"iron_golem", "husk"}, {"wolf", "sheep"}, {"spider", "iron_golem"}} {
			for _, reach := range []int32{-1, 4} {
				o := b.load(t, c.prey, geom.Vec3{X: 12.5, Y: 64, Z: 0.5}, "NoAI", int8(1), "PersistenceRequired", int8(1))
				e := b.load(t, c.hunter, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, homed(reach, 0, 64, 0)...)
				far := 0.0
				for range 200 {
					b.pass(1)
					far = max(far, wayFrom(e, 0, 0))
				}
				if far < 7 != (reach > 0 && c.hunter != "spider") {
					t.Errorf("a %s with a home of %d gets %.1f blocks away", c.hunter, reach, far)
				}
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}
