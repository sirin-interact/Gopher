package blocks

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// bounded is a scene with the border of the recordings, 40.5 wide around 0.3 0.7. Blocks are inside from -19 to 20.
func bounded(t *testing.T, d *registry.Data) (*scene, *entity.Border) {
	ends := &entity.Border{West: -19.95, North: -19.55, East: 20.55, South: 20.95}
	return sceneOf(t, d, "minecraft:overworld", func(e *Env) {
		e.Edges = func(*tick.Level) (west, north, east, south float64) {
			return ends.West, ends.North, ends.East, ends.South
		}
	}).floor(), ends
}

func TestPistonsAtTheBorder(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			name, piston string
			x            int32
			extends      bool
		}{
			{"out of it", "east", 20, false}, {"up to it", "east", 19, true}, {"out of it in the west", "west", -19, false}, {"up to it in the west", "west", -18, true},
			{"outside", "up", 21, false}, {"outside in the west", "up", -20, false}, {"in the last row", "up", 20, true}, {"back in", "west", 21, true},
		} {
			s, _ := bounded(t, d)
			s.put(p3(c.x, 1, 0), "piston[facing="+c.piston+"]")
			s.put(p3(c.x, 1, 1), "redstone_block")
			s.run(4)
			if s.expect(p3(c.x, 1, 0), fmt.Sprintf("piston[extended=%t]", c.extends)); t.Failed() {
				t.Fatal(c.name)
			}
		}
	})
}

func TestPistonPushesOutOfTheBorder(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, ends := bounded(t, d)
		s.put(p3(19, 1, 0), "piston[facing=east]")
		s.put(p3(20, 1, 0), "stone")
		s.put(p3(19, 1, 1), "redstone_block")
		s.run(20)
		s.expect(p3(20, 1, 0), "piston_head")
		s.expect(p3(21, 1, 0), "moving_piston") // it does not arrive
		ends.East = 40
		s.run(4)
		s.expect(p3(21, 1, 0), "stone")
	})
}

func TestPistonBreaksOutsideAndPullsNothingIn(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := bounded(t, d)
		s.put(p3(20, 1, 0), "piston[facing=east]")
		s.put(p3(21, 1, 0), "torch")
		s.put(p3(20, 1, 1), "redstone_block")
		s.run(4)
		s.expect(p3(20, 1, 0), "piston[extended=true]")

		s, ends := bounded(t, d)
		ends.East = 40
		s.put(p3(19, 1, 0), "sticky_piston[facing=east]")
		s.put(p3(19, 1, 1), "redstone_block")
		s.run(4)
		s.put(p3(21, 1, 0), "stone")
		ends.East = 20.55
		s.put(p3(19, 1, 1), "air")
		s.run(4)
		s.expect(p3(19, 1, 0), "sticky_piston[extended=false]")
		s.expect(p3(20, 1, 0), "air")
		s.expect(p3(21, 1, 0), "stone")
	})
}

func TestBlockEntitiesRestOutside(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, ends := bounded(t, d)
		places := map[int32]bool{20: true, 21: false, 25: false, -19: true, -20: false}
		for x := range places {
			s.put(p3(x, 1, 0), "chest")
			s.put(p3(x, 2, 0), "hopper[facing=down]")
			s.put(p3(x, 1, 4), "furnace")
			s.stock(p3(x, 1, 4), 0, "cobblestone", 64)
			s.stock(p3(x, 2, 0), 0, "stone", 3)
		}
		s.run(40)
		for x, works := range places {
			want := int32(0)
			if works {
				want = 3
			}
			if n := s.count(p3(x, 1, 0)); n != want {
				t.Errorf("the hopper at %d has moved %d things, want %d", x, n, want)
			}
			if lit := s.is(p3(x, 1, 4), block.Lit); lit != works {
				t.Errorf("the furnace at %d is lit: %v", x, lit)
			}
		}
		// Hoppers that sleep take no turn either, and all go on where the border lets them.
		s.stock(p3(20, 2, 0), 0, "stone", 0)
		s.run(200)
		ends.East = 20
		s.stock(p3(20, 2, 0), 0, "stone", 2)
		if s.run(200); s.count(p3(20, 1, 0)) != 3 {
			t.Error("a hopper works although the border has left it outside")
		}
		ends.East = 40
		if s.run(60); s.count(p3(20, 1, 0)) != 5 || s.count(p3(25, 1, 0)) != 3 {
			t.Errorf("hoppers do not go on: %d and %d", s.count(p3(20, 1, 0)), s.count(p3(25, 1, 0)))
		}
	})
}

func TestHopperReachesOverTheBorder(t *testing.T) {
	s, _ := bounded(t, usualVersion(t))
	s.put(p3(21, 1, 0), "chest")
	s.put(p3(20, 1, 0), "hopper[facing=east]")
	s.stock(p3(20, 1, 0), 0, "stone", 2)
	if s.run(30); s.count(p3(21, 1, 0)) != 2 {
		t.Errorf("%d things in the chest outside", s.count(p3(21, 1, 0)))
	}
}

func TestHopperOutsideTakesOneThing(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, ends := bounded(t, d)
		s.put(p3(25, 1, 0), "hopper")
		drop := func(want int32) {
			t.Helper()
			e := s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), geom.Vec3{X: 25.5, Y: 1.7, Z: 0.5}, geom.Vec3{}, &lying{s.item("cobblestone", 1)})
			if s.b.Inside(s.l.Level, e); s.count(p3(25, 1, 0)) != want {
				t.Errorf("it has %d of the things that fell into it, want %d", s.count(p3(25, 1, 0)), want)
			}
			s.crowd.Remove(nil, e)
			s.run(20)
		}
		drop(1)
		drop(1)
		ends.East = 40
		s.run(20)
		drop(2)
	})
}

func TestOtherBlocksWorkOutside(t *testing.T) {
	s, _ := bounded(t, usualVersion(t))
	s.put(p3(30, 1, 0), "redstone_block")
	s.put(p3(31, 1, 0), "repeater[facing=west]")
	s.put(p3(32, 1, 0), "redstone_lamp")
	s.run(4)
	s.expect(p3(32, 1, 0), "redstone_lamp[lit=true]")
	s.put(p3(30, 9, 5), "sand")
	s.run(60)
	s.expect(p3(30, 1, 5), "sand")
}

func TestCommandBlocksWorkOutside(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, r := commandScene(t, d)
		s.l.ends = entity.Border{West: -10, North: -10, East: 10, South: 10}
		s.order(p3(25, 1, 0), "repeating_command_block[facing=up]", `{Command:"again",auto:1b}`)
		s.order(p3(25, 1, 5), "command_block[facing=up]", `{Command:"once",auto:1b}`)
		if s.run(5); strings.Count(strings.Join(r.lines, ","), "again") < 4 || strings.Count(strings.Join(r.lines, ","), "once") != 1 {
			t.Errorf("they run %q", r.lines)
		}
	})
}

func TestSensorsOutsideAreDeaf(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		sculkScene(t, d)
		for x, hears := range map[int32]bool{20: true, 21: false, -20: false} {
			s, ends := bounded(t, d)
			s.put(p3(x, 1, 0), "sculk_sensor")
			cow := s.crowd.add("cow", geom.Vec3{X: float64(x), Y: 1, Z: 3.5})
			s.hears(noise.Step, p3(x, 1, 3), cow, "")
			awake := func() bool { return s.power(p3(x, 1, 0)) > 0 }
			if s.run(10); awake() != hears {
				t.Errorf("the sensor at %d has power: %v", x, !hears)
			}
			if !hears {
				ends.West, ends.East = -40, 40
				s.until(10, "the sensor hears after the border has grown", awake)
			}
		}
	})
}

func TestBorderStopsTnt(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := bounded(t, d)
		s.put(p3(18, 1, 0), "tnt")
		s.put(p3(18, 2, 0), "redstone_block")
		if len(s.l.bodies) != 1 {
			t.Fatalf("%d lit blocks of TNT", len(s.l.bodies))
		}
		e := s.l.bodies[0]
		e.Body.Vel = geom.Vec3{X: 5}
		if s.run(2); math.Abs(e.Body.Pos.X-20.51) > 1e-3 {
			t.Errorf("it comes to %v", e.Body.Pos.X)
		}
	})
}

func TestCatalystsOutsideRest(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		sculkScene(t, d)
		s, ends := bounded(t, d)
		s.put(p3(25, 1, 0), "sculk_catalyst")
		s.b.Dies(s.l.Level, geom.Vec3{X: 28.5, Y: 1, Z: 0.5}, 20)
		if s.run(3); s.l.isVein(s.l.get(p3(28, 1, 0))) {
			t.Error("a catalyst outside spreads sculk")
		}
		ends.East = 40
		if s.run(1); !s.l.isVein(s.l.get(p3(28, 1, 0))) {
			t.Error("it does not go on after the border has grown")
		}
	})
}
