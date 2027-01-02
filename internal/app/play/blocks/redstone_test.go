package blocks

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestWireLosesPowerWithDistance(t *testing.T) {
	s := newScene(t).floor()
	for x := int32(1); x <= 17; x++ {
		s.put(p3(x, 1, 0), "redstone_wire")
	}
	s.put(p3(0, 1, 0), "redstone_block")
	for x := int32(1); x <= 17; x++ {
		s.expect(p3(x, 1, 0), fmt.Sprintf("redstone_wire[power=%d,east=side,west=side,north=none,south=none]", max(0, 16-x)))
	}
	s.put(p3(0, 1, 0), "air")
	for x := int32(1); x <= 17; x++ {
		s.expect(p3(x, 1, 0), "redstone_wire[power=0]")
	}
}

func TestWireForms(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "redstone_wire")
	s.expect(at, "redstone_wire[north=none,south=none,east=none,west=none]")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.expect(at, "redstone_wire[north=none,south=none,east=side,west=side]")
	s.put(p3(0, 1, 1), "lever[face=floor]")
	s.expect(at, "redstone_wire[north=none,south=side,east=side,west=none]")
	s.put(p3(0, 1, 1), "air")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(1, 2, 0), "redstone_wire")
	s.expect(at, "redstone_wire[east=up]")
	s.put(p3(0, 2, 0), "stone")
	s.expect(at, "redstone_wire[east=side,north=side]")
	s.put(p3(0, 2, 0), "glass")
	s.expect(at, "redstone_wire[east=up]")
}

func TestWireNeedsGround(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "redstone_wire")
	s.put(p3(0, 0, 0), "air")
	s.expect(p3(0, 1, 0), "air")
	if s.crowd.dropped["redstone"] != 1 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

func TestLeverPowersThroughBlock(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	s.put(p3(2, 1, 0), "stone")
	s.put(p3(1, 1, 0), "lever[face=wall,facing=west]")
	s.put(p3(3, 1, 0), "redstone_lamp")
	s.put(p3(2, 1, 1), "redstone_wire")
	if !p.click(p3(1, 1, 0), geom.West) {
		t.Fatal("the lever did nothing")
	}
	s.expect(p3(1, 1, 0), "lever[powered=true]")
	s.expect(p3(3, 1, 0), "redstone_lamp[lit=true]")
	s.expect(p3(2, 1, 1), "redstone_wire[power=15]")
	p.click(p3(1, 1, 0), geom.West)
	s.expect(p3(3, 1, 0), "redstone_lamp[lit=true]")
	s.run(4)
	s.expect(p3(3, 1, 0), "redstone_lamp[lit=false]")
}

func TestTorchInverts(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(2, 1, 0), "redstone_wall_torch[facing=east]")
	s.put(p3(0, 1, 0), "redstone_block")
	s.expect(p3(2, 1, 0), "redstone_wall_torch[lit=true]")
	s.put(p3(1, 2, 0), "redstone_block")
	// A redstone block powers its neighbours but does not get through them.
	s.run(4)
	s.expect(p3(2, 1, 0), "redstone_wall_torch[lit=true]")
	s.put(p3(1, 1, 1), "lever[face=wall,facing=south]")
	s.player().click(p3(1, 1, 1), geom.South)
	s.run(1)
	s.expect(p3(2, 1, 0), "redstone_wall_torch[lit=true]")
	s.run(1)
	s.expect(p3(2, 1, 0), "redstone_wall_torch[lit=false]")
}

func TestTorchBurnsOut(t *testing.T) {
	s := newScene(t).floor()
	// The torch feeds the block it hangs on.
	s.put(p3(0, 1, 0), "stone")
	s.put(p3(0, 2, 1), "stone")
	s.put(p3(0, 1, 1), "redstone_wall_torch[facing=south]")
	s.put(p3(0, 2, 0), "redstone_wire")
	s.run(80)
	s.expect(p3(0, 1, 1), "redstone_wall_torch[lit=false]")
	s.run(60)
	s.expect(p3(0, 1, 1), "redstone_wall_torch[lit=false]")
}

// repeaters returns when each repeater of a line turns on after its input did.
func TestRepeaterDelays(t *testing.T) {
	for delay := 1; delay <= 4; delay++ {
		s := newScene(t).floor()
		s.put(p3(2, 1, 0), fmt.Sprintf("repeater[facing=west,delay=%d]", delay))
		s.put(p3(3, 1, 0), "redstone_wire")
		s.put(p3(1, 1, 0), "redstone_block")
		s.run(2*delay - 1)
		s.expect(p3(2, 1, 0), "repeater[powered=false]")
		s.run(1)
		s.expect(p3(2, 1, 0), "repeater[powered=true]")
		s.expect(p3(3, 1, 0), "redstone_wire[power=15]")
		s.put(p3(1, 1, 0), "air")
		s.run(2 * delay)
		s.expect(p3(3, 1, 0), "redstone_wire[power=0]")
	}
}

func TestAdventurersLeaveCircuitsAlone(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p, at := s.player(), p3(0, 1, 2)
		for _, c := range []struct{ is, becomes string }{
			{"repeater[delay=1]", "repeater[delay=2]"}, {"comparator[mode=compare]", "comparator[mode=subtract]"},
			{"daylight_detector[inverted=false]", "daylight_detector[inverted=true]"},
			{"redstone_wire[east=side,north=side,south=side,west=side]", "redstone_wire[east=none,north=none,south=none,west=none]"},
		} {
			s.put(at, c.is)
			p.fits = func(pos) bool { return false }
			p.click(at, geom.Up)
			s.expect(at, c.is)
			p.fits = nil
			p.click(at, geom.Up)
			s.expect(at, c.becomes)
		}
		s.put(at, "repeater[delay=1]")
		p.fits = func(pos) bool { return true }
		p.hold("stone", 1)
		p.click(at, geom.Up)
		s.expect(at, "repeater[delay=1]")
		s.expect(p3(0, 2, 2), "stone")
	})
}

func TestPowerMovesHeads(t *testing.T) {
	whereKnown(t, "minecraft:dragon_head", func(t *testing.T, s *scene) {
		at, power := p3(0, 1, 2), p3(1, 1, 2)
		for i := range s.data.Blocks {
			b := &s.data.Blocks[i]
			if b.Key != "minecraft:skeleton_skull" && !strings.HasSuffix(string(b.Key), "_head") && !strings.HasSuffix(string(b.Key), "_skull") || b.Class == "PistonHeadBlock" {
				continue
			}
			name := strings.TrimPrefix(string(b.Key), "minecraft:")
			s.put(at, name)
			s.put(p3(0, 1, 3), "observer[facing=north]")
			s.expect(at, name+"[powered=false]")
			s.put(power, "redstone_block")
			s.expect(at, name+"[powered=true]")
			s.run(2)
			s.expect(p3(0, 1, 3), "observer[powered=true]")
			s.put(power, "air")
			s.expect(at, name+"[powered=false]")
			s.put(p3(0, 1, 3), "air")
		}
		s.put(at, "air")
		s.put(power, "redstone_block")
		p := s.player()
		p.hold("dragon_head", 9)
		p.click(p3(0, 0, 2), geom.Up)
		s.expect(at, "dragon_head[powered=true]")
		p.stand(1.5, 1, 0.5, 0, 0)
		p.click(power, geom.North)
		s.expect(p3(1, 1, 1), "dragon_wall_head[facing=north,powered=true]")
	})
}

func TestRepeaterStretchesShortPulse(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(2, 1, 0), "repeater[facing=west,delay=4]")
	s.put(p3(1, 1, 0), "redstone_block")
	s.run(1)
	s.put(p3(1, 1, 0), "air")
	on := 0
	for range 40 {
		s.run(1)
		if s.is(p3(2, 1, 0), block.Powered) {
			on++
		}
	}
	if on != 8 {
		t.Errorf("the pulse lasts %d ticks, want 8", on)
	}
}

func TestRepeaterLocks(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(2, 1, 0), "repeater[facing=west]")
	s.put(p3(2, 1, 1), "repeater[facing=south]")
	s.put(p3(2, 1, 2), "redstone_block")
	s.run(4)
	s.expect(p3(2, 1, 0), "repeater[locked=true,powered=false]")
	s.put(p3(1, 1, 0), "redstone_block")
	s.run(6)
	s.expect(p3(2, 1, 0), "repeater[powered=false]")
	s.put(p3(2, 1, 2), "air")
	s.run(6)
	s.expect(p3(2, 1, 0), "repeater[locked=false,powered=true]")
}

func TestComparator(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	in, out := p3(1, 1, 0), p3(3, 1, 0)
	s.put(p3(2, 1, 0), "comparator[facing=west]")
	s.put(out, "redstone_wire")
	s.put(in, "composter[level=5]")
	s.run(2)
	s.expect(out, "redstone_wire[power=5]")
	s.put(p3(2, 1, 1), "redstone_block")
	s.run(2)
	s.expect(out, "redstone_wire[power=0]")
	s.put(p3(2, 1, 1), "air")
	s.put(in, "cake[bites=2]")
	s.run(2)
	s.expect(out, "redstone_wire[power=10]")
	p.click(p3(2, 1, 0), geom.Up)
	s.expect(p3(2, 1, 0), "comparator[mode=subtract]")
	s.put(p3(2, 1, 1), "redstone_wire[power=0]")
	s.put(p3(2, 1, 2), "target")
	s.put(p3(2, 1, 2), "target[power=4]")
	s.run(2)
	s.expect(out, "redstone_wire[power=6]")
}

// Behind a solid block a comparator is no neighbour of what it measures.
func TestComparatorHearsThroughABlock(t *testing.T) {
	s := newScene(t).floor()
	at, meter, air := p3(0, 1, 0), p3(2, 1, 0), s.state("air")
	s.put(p3(1, 1, 0), "stone")
	s.put(meter, "comparator[facing=west]")
	s.put(p3(-1, 1, 0), "redstone_block") // turns the hopper off as soon as it is placed
	for by, remove := range map[string]func(){
		"a plugin":                  func() { s.b.Set(s.l.Level, at, air, true) },
		"a plugin with a hopper":    func() { s.b.Set(s.l.Level, at, s.state("hopper"), true) },
		"a plugin with many blocks": func() { s.b.SetAll(s.l.Level, []Change{{at, air}}, true) },
		"a command":                 func() { s.put(at, "air") },
		"a player":                  func() { s.b.BreakAt(s.l.Level, at, false, nil) },
	} {
		for _, kind := range []string{"chest", "composter[level=5]"} {
			s.put(at, kind)
			if kind == "chest" {
				s.stock(at, 0, "stone", 64)
			}
			s.run(2)
			before := s.l.comparatorOutput(meter)
			remove()
			s.run(2)
			if after := s.l.comparatorOutput(meter); before == 0 || after != 0 {
				t.Errorf("%s removes a %s: the comparator gave %d and gives %d", by, kind, before, after)
			}
		}
	}
}

// A clock of repeaters in a ring keeps its pulse.
func TestClockKeepsRunning(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "repeater[facing=west,delay=2]")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.put(p3(1, 1, 1), "redstone_wire")
	s.put(p3(0, 1, 1), "repeater[facing=east,delay=2]")
	s.put(p3(-1, 1, 1), "redstone_wire")
	s.put(p3(-1, 1, 0), "redstone_wire")
	s.put(p3(-1, 1, -1), "redstone_block")
	s.run(3)
	s.put(p3(-1, 1, -1), "air")
	var turns []int
	was := s.is(p3(0, 1, 0), block.Powered)
	for i := range 160 {
		s.run(1)
		if now := s.is(p3(0, 1, 0), block.Powered); now != was {
			turns = append(turns, i)
			was = now
		}
	}
	if len(turns) < 36 {
		t.Fatalf("the clock turned %d times: %v", len(turns), turns)
	}
	for i := 3; i < len(turns); i++ {
		if period := turns[i] - turns[i-2]; period != 8 {
			t.Fatalf("period %d at %d, want 8: %v", period, turns[i], turns)
		}
	}
}

func TestObserverSeesChanges(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "observer[facing=west]")
	s.put(p3(2, 1, 0), "redstone_wire")
	s.run(10)
	s.put(p3(0, 1, 0), "stone")
	s.run(1)
	s.expect(p3(1, 1, 0), "observer[powered=false]")
	s.run(1)
	s.expect(p3(2, 1, 0), "redstone_wire[power=15]")
	s.run(2)
	s.expect(p3(2, 1, 0), "redstone_wire[power=0]")
}

func TestButtonAndPlate(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	for _, c := range []struct {
		block string
		ticks int
	}{{"stone_button", 20}, {"oak_button", 30}} {
		s.put(p3(0, 1, 3), c.block+"[face=floor]")
		p.click(p3(0, 1, 3), geom.Up)
		s.run(c.ticks - 1)
		s.expect(p3(0, 1, 3), c.block+"[powered=true]")
		s.run(1)
		s.expect(p3(0, 1, 3), c.block+"[powered=false]")
	}
	plate := p3(5, 1, 5)
	s.put(plate, "stone_pressure_plate")
	s.put(p3(6, 1, 5), "redstone_lamp")
	cow := s.crowd.add("cow", geom.Vec3{X: 5.5, Y: 1, Z: 5.5})
	s.b.Inside(s.l.Level, cow)
	s.expect(p3(6, 1, 5), "redstone_lamp[lit=true]")
	s.run(100)
	s.expect(plate, "stone_pressure_plate[powered=true]")
	s.crowd.Remove(s.l.Level, cow)
	s.run(24)
	s.expect(plate, "stone_pressure_plate[powered=false]")
	s.expect(p3(6, 1, 5), "redstone_lamp[lit=false]")
}

func TestDoorsFollowPower(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	s.raw(p3(2, 1, 0), "iron_door[half=lower]")
	s.raw(p3(2, 2, 0), "iron_door[half=upper]")
	if p.click(p3(2, 1, 0), geom.North) {
		t.Error("an iron door opens by hand")
	}
	s.put(p3(2, 0, 0), "redstone_block")
	s.expect(p3(2, 1, 0), "iron_door[open=true,powered=true]")
	s.expect(p3(2, 2, 0), "iron_door[open=true,powered=true]")
	s.put(p3(2, 0, 0), "stone")
	s.expect(p3(2, 2, 0), "iron_door[open=false,powered=false]")
	s.put(p3(2, 2, 0), "air")
	s.expect(p3(2, 1, 0), "air")
}

func TestRails(t *testing.T) {
	s := newScene(t).floor()
	for z := int32(0); z < 12; z++ {
		s.put(p3(0, 1, z), "powered_rail")
	}
	s.put(p3(1, 1, 0), "redstone_block")
	for z := int32(0); z < 12; z++ {
		s.expect(p3(0, 1, z), fmt.Sprintf("powered_rail[powered=%t,shape=north_south]", z <= 8))
	}
	s.put(p3(10, 1, 0), "rail")
	s.put(p3(11, 1, 0), "rail")
	s.expect(p3(10, 1, 0), "rail[shape=east_west]")
	s.put(p3(10, 1, 1), "rail")
	s.expect(p3(10, 1, 0), "rail[shape=south_east]")
	s.put(p3(12, 1, 0), "stone")
	s.put(p3(12, 2, 0), "rail")
	s.expect(p3(11, 1, 0), "rail[shape=ascending_east]")
}

// Measured: a rail that cannot bend turns to the east or west as soon as one lies there, whatever else it is tied to.
func TestStraightRailsPreferEastWest(t *testing.T) {
	ways := map[string]pos{"north": p3(0, 1, -1), "south": p3(0, 1, 1), "east": p3(1, 1, 0), "west": p3(-1, 1, 0)}
	for _, kind := range []string{"powered_rail", "detector_rail", "activator_rail"} {
		if usualVersion(t).ID("minecraft:block", key.MC(kind)) == registry.None {
			continue
		}
		for _, first := range []string{"north", "south", "east", "west"} {
			for _, second := range []string{"north", "south", "east", "west"} {
				if first == second {
					continue
				}
				s := newScene(t).floor()
				s.put(p3(0, 1, 0), kind)
				s.put(ways[first], "rail")
				s.put(ways[second], "rail")
				want := "east_west"
				if ways[first].X == 0 && ways[second].X == 0 {
					want = "north_south"
				}
				if got := s.text(p3(0, 1, 0)); !strings.Contains(got, "shape="+want) {
					t.Errorf("rail to the %s, then to the %s: %s, want %s", first, second, got, want)
				}
			}
		}
	}
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "powered_rail")
	s.put(p3(0, 1, -1), "rail")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(1, 2, 0), "rail")
	s.expect(p3(0, 1, 0), "powered_rail[shape=ascending_east]")
	s.put(p3(0, 1, 5), "rail")
	s.put(p3(0, 1, 4), "rail")
	s.put(p3(1, 1, 5), "rail")
	s.expect(p3(0, 1, 5), "rail[shape=north_east]")
}

// A hook that is gone by the time it has looked at its string must not come back.
func TestTripwireHooksDoNotComeBack(t *testing.T) {
	for _, wanted := range []bool{false, true} {
		s := newScene(t).floor()
		s.l.settings.LooseHooks = wanted
		s.l.tighten(p3(0, 1, 0), s.state("tripwire_hook[facing=south]"), false, true, -1, 0)
		s.expect(p3(0, 1, 0), map[bool]string{false: "air", true: "tripwire_hook"}[wanted])
	}
}

func TestStringsStayAwayWhenAListenerTakesThem(t *testing.T) {
	s, x := rudely(t, usualVersion(t))
	at := p3(1, 1, 1)
	s.put(at, "tripwire[attached=true]")
	cow := s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 1, Z: 1.5})
	asked := false
	x.do = func(what string, p Place, _ *entity.Entity) {
		if what == "Triggering" && p.Pos == at {
			asked = true
			s.put(at, rock)
		}
	}
	s.b.Inside(s.l.Level, cow)
	if s.expect(at, rock); !asked {
		t.Fatal("nobody was asked")
	}
}

// A listener that presses what it is asked about does not keep it down for good.
func TestPlatesComeUpWhenAListenerPressesThem(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for free, pressed := range map[string]string{
			"oak_pressure_plate": "oak_pressure_plate[powered=true]", "light_weighted_pressure_plate": "light_weighted_pressure_plate[power=7]",
			"tripwire[attached=true]": "tripwire[attached=true,powered=true]",
		} {
			if name, _, _ := strings.Cut(free, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			s, x := rudely(t, d)
			at := p3(1, 1, 1)
			s.put(at, free)
			was, cow := s.l.get(at), s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 1, Z: 1.5})
			x.do = func(what string, _ Place, _ *entity.Entity) {
				if what == "Triggering" {
					s.raw(at, pressed)
				}
			}
			s.b.Inside(s.l.Level, cow)
			if s.l.get(at) == was {
				t.Errorf("%s is not pressed", free)
			}
			s.crowd.Remove(s.l.Level, cow)
			if s.run(25); s.l.get(at) != was {
				t.Errorf("%s stays down as %s", free, s.text(at))
			}
		}
	})
}

func TestTripwire(t *testing.T) {
	s := newScene(t)
	s.put(p3(0, 1, -1), "stone")
	s.put(p3(0, 1, 5), "stone")
	p := s.player()
	for z := int32(1); z < 4; z++ {
		s.put(p3(0, 1, z), "tripwire")
	}
	p.hold("tripwire_hook", 2)
	p.stand(2.5, 1, 2.5, 180, 0)
	p.click(p3(0, 1, -1), geom.South)
	p.stand(2.5, 1, 2.5, 0, 0)
	p.click(p3(0, 1, 5), geom.North)
	s.expect(p3(0, 1, 0), "tripwire_hook[attached=true,facing=south,powered=false]")
	s.expect(p3(0, 1, 4), "tripwire_hook[attached=true,facing=north]")
	s.expect(p3(0, 1, 2), "tripwire[attached=true]")
	cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 2.5})
	s.b.Inside(s.l.Level, cow)
	s.expect(p3(0, 1, 0), "tripwire_hook[powered=true]")
	s.crowd.Remove(s.l.Level, cow)
	s.run(25)
	s.expect(p3(0, 1, 0), "tripwire_hook[powered=false]")
	// Cutting the string gives a pulse before the hooks let go.
	s.l.destroy(p3(0, 1, 2), true)
	s.expect(p3(0, 1, 0), "tripwire_hook[powered=true]")
	s.run(10)
	s.expect(p3(0, 1, 0), "tripwire_hook[attached=false,powered=false]")
}

// Measured: what touches a string has to touch its outline, which reaches over the whole block and lies lower once hooks hold it.
func TestStringsFeelWhatTouchesThem(t *testing.T) {
	d := readyVersion(t)
	for _, x := range []struct {
		tied   bool
		off, y float64
		want   bool
	}{{false, 0, 0.45, true}, {false, 0, 0.51, false}, {false, 0, -0.2, true}, {false, 0, -0.26, false}, {true, 0, 0.15, true}, {true, 0, 0.16, false}, {true, 0, -0.18, true}, {true, 0, -0.19, false},
		{false, 0.62, 0.07, true}, {false, 0.63, 0.07, false}, {true, 0.62, 0.07, true}, {true, -0.62, 0.07, true}, {true, -0.63, 0.07, false}} {
		s := sceneOf(t, d, "minecraft:overworld")
		at := p3(4, 4, 4)
		s.put(at, fmt.Sprintf("tripwire[attached=%t]", x.tied))
		e := s.crowd.add("item", geom.Vec3{X: 4.5 + x.off, Y: 4 + x.y, Z: 4.5})
		s.b.Inside(s.l.Level, e)
		if got := s.is(at, block.Powered); got != x.want {
			t.Errorf("a string, tied %v, feels an item %v aside and %v above: %v", x.tied, x.off, x.y, got)
		}
	}
}

// Measured: what goes through a string within one tick presses it where it meets its shape, and the string lets go again.
func TestStringsFeelWhatWentThroughThem(t *testing.T) {
	d := readyVersion(t)
	for _, x := range []struct {
		who  string
		tied bool
		low  float64
		to   float64 // Z at the end of its way
		want bool
	}{
		{"arrow", false, 0.49, 4.5, true}, {"arrow", false, 0.51, 4.5, false}, {"arrow", true, 0.15, 4.5, true}, {"arrow", true, 0.2, 4.5, false}, {"item", false, -0.2, 4.5, true},
		{"item", true, -0.2, 4.5, false}, {"falling_block", false, 0.1, 4.5, true}, {"arrow", false, 0.1, 6.5, true}, {"arrow", false, 0.1, 9.5, false},
	} {
		s := sceneOf(t, d, "minecraft:overworld")
		at := p3(4, 4, 4)
		s.put(at, fmt.Sprintf("tripwire[attached=%t]", x.tied))
		s.put(p3(4, 4, 5), "tripwire[powered=true]")
		e := s.crowd.add(x.who, geom.Vec3{X: 7.5, Y: 4 + x.low, Z: x.to})
		s.b.Through(s.l.Level, e, geom.Vec3{X: 2.5, Y: 4 + x.low, Z: 4.5}, e.Body.Pos)
		if got := s.is(at, block.Powered); got != x.want {
			t.Errorf("a string, tied %v, feels %s going by at %v to %v: %v", x.tied, x.who, x.low, x.to, got)
		}
		if s.run(10); s.is(at, block.Powered) {
			t.Errorf("a string, tied %v, does not let go of %s", x.tied, x.who)
		}
	}
}

func TestCopperBulbToggles(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "copper_bulb")
	for i := range 4 {
		s.put(p3(1, 1, 0), "redstone_block")
		s.expect(at, fmt.Sprintf("copper_bulb[lit=%t,powered=true]", i%2 == 0))
		s.put(p3(1, 1, 0), "air")
		s.expect(at, fmt.Sprintf("copper_bulb[lit=%t,powered=false]", i%2 == 0))
	}
}

func TestRepeatersBeforeOthersAreFaster(t *testing.T) {
	s := newScene(t).floor()
	for z, c := range []struct {
		next string
		want int8
	}{{"stone", -1}, {"repeater[facing=west]", -3}, {"comparator[facing=north]", -3}, {"repeater[facing=east]", -1}} {
		at := p3(0, 1, int32(3*z))
		s.put(at, "repeater[facing=west]")
		s.put(block.Next(at, geom.East), c.next)
		s.put(block.Next(at, geom.West), "redstone_block")
		found := false
		for _, w := range s.l.world.Column(at.Chunk()).BlockTicks {
			if w.Pos == at {
				if found = true; w.Priority != c.want {
					t.Errorf("before %s the priority is %d, want %d", c.next, w.Priority, c.want)
				}
			}
		}
		if !found {
			t.Errorf("before %s nothing is scheduled", c.next)
		}
	}
}

func TestSlopingRailNeedsItsHill(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(1, 2, 0), "rail")
	s.put(p3(0, 1, 0), "rail")
	s.expect(p3(0, 1, 0), "rail[shape=ascending_east]")
	s.put(p3(1, 1, 0), "air")
	s.expect(p3(0, 1, 0), "air")
}

// Block events of chunks that do not run wait for them.
func TestPistonsWaitForTheirChunk(t *testing.T) {
	runs := false
	s := newScene(t, func(e *Env) { e.Active = func(*tick.Level, geom.ChunkPos) bool { return runs } }).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.put(p3(0, 2, 0), "redstone_block")
	s.run(5)
	s.expect(p3(0, 1, 0), "piston[extended=false]")
	runs = true
	s.run(3)
	s.expect(p3(1, 1, 0), "piston_head")
	if len(s.l.events)+len(s.l.announced) != 0 {
		t.Error("events are left")
	}
}

// TestPistonTriesOnceATick: whoever is told of a piston gives it reason to try again, each time.
func TestPistonTriesOnceATick(t *testing.T) {
	piston, front, beside := p3(0, 1, 0), p3(1, 1, 0), p3(0, 1, 1)
	for _, refuses := range []bool{false, true} {
		x := &rude{refuses: refuses}
		s := newScene(t, func(e *Env) { e.Listener = x }).floor()
		tries := 0
		again := func(p pos, text string) {
			if tries++; tries < 100 { // or it would never end
				s.put(p, "air")
				s.put(p, text)
			}
		}
		if refuses {
			x.do = func(what string, _ Place, _ *entity.Entity) {
				if what == "Moving" {
					again(beside, "stone")
				}
			}
		} else {
			s.put(front, "torch")
			s.crowd.hear = func() { again(front, "torch") }
		}
		s.put(piston, "piston[facing=east]")
		s.put(block.Next(piston, geom.Up), "redstone_block")
		for n := range 5 {
			if s.run(1); tries != n+1 {
				t.Fatalf("refused %t: %d tries in %d ticks", refuses, tries, n+1)
			}
		}
		x.do, x.refuses, s.crowd.hear = nil, false, nil
		s.run(3)
		s.expect(front, "piston_head")
	}
}

func TestTargetsTellHowWellTheyWereHit(t *testing.T) {
	var told []string
	s := newScene(t, func(e *Env) {
		e.Feat = func(_ Place, what Feat, by *entity.Entity, _ key.Key, n int, _ []item.Stack) {
			told = append(told, fmt.Sprint(what == TargetHit, by.ID, n))
		}
	}).floor()
	at, arrow := p3(0, 1, 0), s.crowd.add("arrow", geom.Vec3{})
	s.put(at, "target")
	s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{X: 0.5, Y: 1.5}, arrow)
	s.run(12)
	s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{X: 0.2, Y: 1.5}, arrow) // measured: this one counts as well, but the power and its end stay
	s.expect(at, "target[power=15]")
	s.run(9)
	s.expect(at, "target[power=0]")
	s.run(9)
	s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{X: 0.01, Y: 1.5}, arrow)
	if want := []string{fmt.Sprint(true, arrow.ID, 15), fmt.Sprint(true, arrow.ID, 6), fmt.Sprint(true, arrow.ID, 1)}; !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}

// Measured: a target that comes from elsewhere with power gives none and can be hit again.
func TestTargetsLoseTheirPowerOnTheWay(t *testing.T) {
	s := newScene(t).floor()
	at, arrow := p3(1, 1, 0), s.crowd.add("arrow", geom.Vec3{})
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.put(at, "target")
	s.put(p3(2, 1, 1), "redstone_lamp[lit=true]") // which goes out as soon as somebody tells it
	s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{X: 1.5, Y: 1.5}, arrow)
	s.expect(at, "target[power=15]")
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(5)
	s.expect(p3(2, 1, 0), "target[power=0]")
	s.run(8)
	s.expect(p3(2, 1, 1), "redstone_lamp[lit=true]")
	s.b.Strike(s.l.Level, p3(2, 1, 0), geom.North, geom.Vec3{X: 2.5, Y: 1.5}, arrow)
	s.expect(p3(2, 1, 0), "target[power=15]")
	s.put(p3(5, 1, 0), "target")
	s.put(p3(5, 1, 0), "target[power=9]")
	s.run(40)
	s.expect(p3(5, 1, 0), "target[power=9]")
}

// Measured: a detector rail looks for a cart as soon as it lies, whatever power it brings along.
func TestDetectorRailsLookForCartsWhereTheyLand(t *testing.T) {
	for _, stays := range []bool{false, true} {
		s := newScene(t).floor()
		at, to := p3(1, 1, 0), p3(2, 1, 0)
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.put(at, "detector_rail")
		cart := s.crowd.add("minecart", geom.Vec3{X: 1.5, Y: 1, Z: 0.5})
		s.b.Inside(s.l.Level, cart)
		s.expect(at, "detector_rail[powered=true]")
		if cart.Body.Pos.X = 2.5; !stays {
			s.crowd.Remove(s.l.Level, cart)
		}
		s.put(p3(-1, 1, 0), "redstone_block")
		s.run(5)
		s.expect(to, fmt.Sprintf("detector_rail[powered=%t]", stays))
		if stays {
			s.crowd.Remove(s.l.Level, cart)
			s.run(25)
			s.expect(to, "detector_rail[powered=false]")
		}
	}
}

// TestDetectorsWhereTheSunStands has a clock that goes on in the end, where no sun follows it. On Paper 26.4.1 a detector under the open sky of the end gives 15 at every time of both of its clocks, and one in the overworld what stands here.
func TestDetectorsWhereTheSunStands(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:dimension_type", "minecraft:the_end") == registry.None { // the version made by hand has no end
			blocktest.Register(d, "dimension_type", "overworld", "the_nether", "the_end")
			d.Reg["minecraft:dimension_type"].Values = []*nbt.Compound{nil, nil, nbt.NewCompound().PutBool("has_fixed_time", true)}
		}
		for dimension, want := range map[key.Key]map[int64]string{"minecraft:overworld": {3000: "13", 0: "7"}, "minecraft:the_end": {3000: "15", 0: "15", 18000: "15"}} {
			s := sceneOf(t, d, dimension)
			for time, power := range want {
				s.sky.time = time
				s.put(p3(0, 1, 0), "stone")
				s.put(p3(0, 1, 0), "daylight_detector")
				s.run(21)
				if got := s.text(p3(0, 1, 0)); !strings.Contains(got, "power="+power+"]") {
					t.Errorf("%s at %d: %s, want a power of %s", dimension, time, got, power)
				}
			}
			s.put(p3(0, 1, 0), "daylight_detector[inverted=true]")
			s.run(21)
			if got := s.text(p3(0, 1, 0)); !strings.Contains(got, "power=0]") {
				t.Errorf("%s: the other way round it is %s", dimension, got)
			}
		}
	})
}
