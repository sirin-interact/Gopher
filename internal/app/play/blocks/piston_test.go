package blocks

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestPistonPushesAndPulls(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "sticky_piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(2, 1, 0), "oak_planks")
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(1)
	s.expect(p3(0, 1, 0), "sticky_piston[extended=true]")
	s.expect(p3(1, 1, 0), "moving_piston[type=sticky]")
	s.expect(p3(3, 1, 0), "moving_piston")
	s.run(2)
	s.expect(p3(1, 1, 0), "piston_head[facing=east,type=sticky]")
	s.expect(p3(2, 1, 0), "stone")
	s.expect(p3(3, 1, 0), "oak_planks")
	s.put(p3(-1, 1, 0), "air")
	s.run(3)
	s.expect(p3(0, 1, 0), "sticky_piston[extended=false,facing=east]")
	s.expect(p3(1, 1, 0), "stone")
	s.expect(p3(2, 1, 0), "air")
	s.expect(p3(3, 1, 0), "oak_planks")
	if len(s.l.tickers) != 0 {
		t.Errorf("%d block entities still tick", len(s.l.tickers))
	}
}

// As recorded on Paper: clients are told of the head that comes out, but not of the blocks that it pushes, and of nothing that is drawn in.
func TestClientsMoveBlocksByThemselves(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "sticky_piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(2, 1, 0), "oak_planks")
	hushed := func(what string, want ...pos) {
		t.Helper()
		s.run(1)
		if got := s.news.hushed; !slices.Equal(got, want) {
			t.Errorf("%s: clients are not told of %v, want %v", what, got, want)
		}
		for _, p := range want {
			s.expect(p, "moving_piston")
		}
		s.run(2)
		if got := s.news.hushed; len(got) != len(want) {
			t.Errorf("%s: clients are not told how it ends, but of %v", what, got)
		}
		s.news.hushed = nil
	}
	s.put(p3(-1, 1, 0), "redstone_block")
	hushed("out", p3(3, 1, 0), p3(2, 1, 0))
	s.put(p3(-1, 1, 0), "air")
	hushed("in", p3(0, 1, 0), p3(1, 1, 0))
	s.expect(p3(1, 1, 0), "stone")
}

func TestPistonLimit(t *testing.T) {
	for _, n := range []int32{12, 13} {
		s := newScene(t).floor()
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.fill(p3(1, 1, 0), p3(n, 1, 0), "stone")
		s.put(p3(0, 2, 0), "redstone_block")
		s.run(3)
		if out := s.is(p3(0, 1, 0), block.Extended); out != (n == 12) {
			t.Errorf("piston with %d blocks extended: %t", n, out)
		}
	}
}

func TestPistonIsStoppedOrBreaks(t *testing.T) {
	for _, c := range []struct {
		block, after string
		out          bool
	}{{"obsidian", "obsidian", false}, {"chest", "chest", false}, {"torch", "air", true}, {"bedrock", "bedrock", false}, {"piston", "piston", true}} {
		s := newScene(t).floor()
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.put(p3(1, 1, 0), c.block)
		s.put(p3(0, 1, 1), "redstone_block")
		s.run(3)
		if out := s.is(p3(0, 1, 0), block.Extended); out != c.out {
			t.Errorf("%s: extended is %t", c.block, out)
		}
		if c.after == c.block && c.out {
			s.expect(p3(2, 1, 0), c.after)
		}
	}
}

// Power for the place above a piston counts, but the piston notices it only with the next update.
func TestPistonPowerFromAbove(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.put(p3(1, 2, 0), "redstone_block")
	s.run(3)
	s.expect(p3(0, 1, 0), "piston[extended=false]")
	s.put(p3(-1, 1, 0), "stone")
	s.run(3)
	s.expect(p3(0, 1, 0), "piston[extended=true]")
}

func TestSlimeTakesNeighboursAlong(t *testing.T) {
	s := newScene(t)
	s.put(p3(0, 1, 0), "sticky_piston[facing=up]")
	s.put(p3(0, 2, 0), "slime_block")
	s.put(p3(1, 2, 0), "stone")
	s.put(p3(-1, 2, 0), "honey_block")
	s.put(p3(0, 2, 1), "slime_block")
	s.put(p3(0, 2, 2), "oak_planks")
	s.put(p3(0, 0, 0), "redstone_block")
	s.run(3)
	s.expect(p3(0, 3, 0), "slime_block")
	s.expect(p3(1, 3, 0), "stone")
	s.expect(p3(-1, 2, 0), "honey_block")
	s.expect(p3(0, 3, 2), "oak_planks")
	s.put(p3(0, 0, 0), "air")
	s.run(3)
	s.expect(p3(1, 2, 0), "stone")
	s.expect(p3(0, 2, 2), "oak_planks")
}

func TestShortPulseLeavesBlockBehind(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "sticky_piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(1)
	s.put(p3(-1, 1, 0), "air")
	s.run(4)
	s.expect(p3(0, 1, 0), "sticky_piston[extended=false]")
	s.expect(p3(1, 1, 0), "air")
	s.expect(p3(2, 1, 0), "stone")
}

// Two pairs of sticky pistons open and close a door of two by two blocks.
func TestPistonDoor(t *testing.T) {
	s := newScene(t).floor()
	for y := int32(1); y <= 2; y++ {
		s.put(p3(-3, y, 0), "sticky_piston[facing=east]")
		s.put(p3(-2, y, 0), "stone")
		s.put(p3(4, y, 0), "sticky_piston[facing=west]")
		s.put(p3(3, y, 0), "stone")
		s.put(p3(-4, y, 0), "stone")
		s.put(p3(5, y, 0), "stone")
	}
	switchDoor := func(on bool) {
		text := "air"
		if on {
			text = "redstone_block"
		}
		for y := int32(1); y <= 2; y++ {
			s.put(p3(-3, y, 1), text)
			s.put(p3(4, y, 1), text)
		}
		s.run(4)
	}
	for range 5 {
		switchDoor(true)
		for y := int32(1); y <= 2; y++ {
			s.expect(p3(-1, y, 0), "stone")
			s.expect(p3(2, y, 0), "stone")
			s.expect(p3(-2, y, 0), "piston_head")
		}
		switchDoor(false)
		for y := int32(1); y <= 2; y++ {
			s.expect(p3(-2, y, 0), "stone")
			s.expect(p3(-1, y, 0), "air")
			s.expect(p3(3, y, 0), "stone")
			s.expect(p3(2, y, 0), "air")
		}
	}
}

func TestPistonCarriesEntities(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	cow := s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 1, Z: 0.5})
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(3)
	if x := cow.Body.Box().Min.X; x < 2 || x > 2.02 {
		t.Errorf("the cow stands at %v", x)
	}
}

func TestPistonsTakeDownWhatLiesLoose(t *testing.T) {
	s := newScene(t).floor()
	cushion := s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 1, Z: 0.5})
	s.crowd.loose = append(s.crowd.loose, cushion)
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.put(p3(-1, 1, 0), "redstone_block")
	if s.run(6); cushion.Body.Pos.X != 1.5 {
		t.Errorf("it was pushed to %v", cushion.Body.Pos)
	}
}

func TestBrokenPistonTakesItsOtherHalfAlong(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	build := func() {
		s.put(p3(2, 1, 0), "piston[facing=up]")
		s.put(p3(1, 1, 0), "redstone_block")
		s.run(3)
		s.expect(p3(2, 2, 0), "piston_head")
	}
	build()
	s.b.breakBy(p, p3(2, 2, 0))
	s.expect(p3(2, 1, 0), "air")
	build()
	s.b.breakBy(p, p3(2, 1, 0))
	s.expect(p3(2, 2, 0), "air")
	if n := s.crowd.dropped["piston"]; n != 2 {
		t.Errorf("%d pistons dropped, want 2", n)
	}
}

func TestHeadBrokenInCreativeModeDropsNothing(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.creative = true
	s.put(p3(0, 1, 2), "piston[facing=up]")
	s.put(p3(1, 1, 2), "redstone_block")
	s.run(3)
	s.expect(p3(0, 2, 2), "piston_head")
	s.b.breakBy(p, p3(0, 2, 2))
	s.expect(p3(0, 1, 2), "air")
	s.expect(p3(0, 2, 2), "air")
	if len(s.crowd.dropped) != 0 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

// Whatever a piston moves, in the end there is as much of it as before.
func TestPistonsNeitherLoseNorMakeBlocks(t *testing.T) {
	r := dice(3)
	words := []string{"air", "air", "slime_block", "honey_block", "stone", "oak_planks", "obsidian", "observer[facing=down]", "tnt"}
	s := newScene(t).floor()
	s.sky.time = 6000
	for round := range 400 {
		s.run(20) // what still moves comes to rest
		for _, e := range s.l.bodies {
			s.crowd.Remove(s.l.Level, e)
		}
		for c := range s.l.world.All() {
			for _, e := range c.Entities {
				s.l.dropEntity(e.Pos) // fill leaves them behind
			}
		}
		s.fill(p3(-9, 1, -9), p3(9, 12, 9), "air")
		s.run(1)
		for x := int32(-3); x <= 3; x++ {
			for y := int32(1); y <= 4; y++ {
				for z := int32(-3); z <= 3; z++ {
					s.raw(p3(x, y, z), words[r.IntN(len(words))])
				}
			}
		}
		at := p3(0, 2, 0)
		facing := []string{"up", "north", "south", "west", "east"}[r.IntN(5)]
		s.raw(at, "sticky_piston[facing="+facing+"]")
		power := p3(0, 1, 0)
		s.raw(power, "bedrock")
		count := func() (n [3]int) {
			for x := int32(-6); x <= 6; x++ {
				for y := int32(1); y <= 8; y++ {
					for z := int32(-6); z <= 6; z++ {
						name := s.name(p3(x, y, z))
						if m := s.l.movingAt(p3(x, y, z)); m != nil {
							name = strings.TrimPrefix(string(s.data.BlockOf(m.state).Key), "minecraft:")
						}
						switch name {
						case "slime_block", "honey_block":
							n[0]++
						case "stone", "oak_planks", "obsidian", "observer":
							n[1]++
						case "tnt":
							n[2]++
						}
					}
				}
			}
			return n
		}
		before := count()
		s.put(power, "daylight_detector[power=15]") // does not move
		s.run(5)
		s.put(power, "bedrock")
		s.run(5)
		after := count()
		for _, e := range s.l.bodies {
			if _, lit := e.Logic.(*Primed); lit {
				after[2]++
			}
		}
		if after != before {
			t.Fatalf("round %d, facing %s: %v became %v", round, facing, before, after)
		}
	}
}

// An observer that is pushed away tells the TNT beside it, which goes off in the middle of the stroke.
func TestPistonDoesNotDoubleTnt(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.raw(p3(1, 1, 0), "tnt")
	s.raw(p3(1, 2, 0), "redstone_block")
	s.raw(p3(2, 1, 0), "observer[facing=east,powered=true]")
	s.l.schedule(p3(2, 1, 0), s.l.get(p3(2, 1, 0)), 2)
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(4)
	s.expect(p3(3, 1, 0), "observer")
	if n := len(s.l.bodies); n != 1 || s.name(p3(2, 1, 0)) == "tnt" {
		t.Errorf("%d lit TNT, and %s was pushed", n, s.name(p3(2, 1, 0)))
	}
}

func TestPistonDoublesTntWhenTheOwnerWantsIt(t *testing.T) {
	s := newScene(t).floor()
	s.l.settings.DoublingPistons = true
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.raw(p3(1, 1, 0), "tnt")
	s.raw(p3(1, 2, 0), "redstone_block")
	s.raw(p3(2, 1, 0), "observer[facing=east,powered=true]")
	s.l.schedule(p3(2, 1, 0), s.l.get(p3(2, 1, 0)), 2)
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(4)
	s.expect(p3(3, 1, 0), "observer")
	if s.expect(p3(2, 1, 0), "tnt"); len(s.l.bodies) != 1 {
		t.Errorf("%d lit TNT", len(s.l.bodies))
	}
}

// A piston that takes the place of an extended one gets the order of that one to retract.
func TestRetractingPistonLeavesOtherBlocksAlone(t *testing.T) {
	for _, wanted := range []bool{false, true} {
		s := newScene(t).floor()
		s.l.settings.BreakingPistons = wanted
		s.raw(p3(0, 1, 0), "piston[facing=up,extended=true]")
		s.raw(p3(1, 1, 0), "bedrock")
		s.l.announce(p3(0, 1, 0), s.l.get(p3(0, 1, 0)), pistonPulls, uint8(geom.Up))
		s.raw(p3(0, 1, 0), "piston[facing=east]")
		s.run(4)
		s.expect(p3(1, 1, 0), map[bool]string{false: "bedrock", true: "air"}[wanted])
	}
}

// The head of a piston that an explosion hits on its way takes the piston along.
func TestExplosionsMakeNoHeadlessPistons(t *testing.T) {
	for _, wanted := range []bool{false, true} {
		s := newScene(t).floor()
		s.l.settings.HeadlessPistons = wanted
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.put(p3(-1, 1, 0), "obsidian")
		s.put(p3(0, 1, 1), "redstone_block")
		s.until(5, "the stroke", func() bool { return s.l.movingAt(p3(1, 1, 0)) != nil })
		s.l.explode(&explosion{at: geom.Vec3{X: 1.9, Y: 1.5, Z: 0.5}, power: 1.2})
		s.run(4)
		s.expect(p3(0, 1, 0), map[bool]string{false: "air", true: "piston[extended=true]"}[wanted])
	}
}

// guard forbids pistons to touch some places.
type guard struct {
	Quiet
	keep pos
}

func (g *guard) Moving(_ Place, _ geom.Face, _ bool, list []geom.BlockPos) bool {
	return !slices.Contains(list, g.keep)
}

func TestListenerHearsOfBlocksPistonsBreak(t *testing.T) {
	g := &guard{keep: p3(2, 1, 0)}
	s := newScene(t, func(e *Env) { e.Listener = g }).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(2, 1, 0), "torch")
	s.put(p3(0, 2, 0), "redstone_block")
	s.run(3)
	s.expect(p3(2, 1, 0), "torch")
	s.expect(p3(0, 1, 0), "piston[extended=false]")
}

// Measured: observers beside the way pulse once, two ticks after the stroke begins, wherever the piston changes something.
func TestObserversSeeWhatIsOnItsWay(t *testing.T) {
	for _, x := range []struct {
		piston, row string
		back        bool
		sees        int
	}{
		{"piston", "", false, 2}, {"piston", "stone", false, 3}, {"piston", "stone stone", false, 4}, {"piston", "stone", true, 2},
		{"sticky_piston", "", false, 2}, {"sticky_piston", "stone", false, 3}, {"sticky_piston", "stone stone", false, 4},
		{"sticky_piston", "", true, 2}, {"sticky_piston", "stone", true, 3}, {"sticky_piston", "stone stone", true, 3},
	} {
		s := newScene(t).floor()
		s.put(p3(0, 1, 0), x.piston+"[facing=east]")
		for i, name := range strings.Fields(x.row) {
			s.put(p3(int32(i)+1, 1, 0), name)
		}
		switched := "redstone_block"
		if x.back {
			s.put(p3(-1, 1, 0), switched)
			s.run(8)
			switched = "air"
		}
		for i := range int32(5) {
			s.put(p3(i, 1, 1), "observer[facing=north]")
		}
		s.run(8)
		s.put(p3(-1, 1, 0), switched)
		var pulses [5][]int
		for tick := range 12 {
			s.run(1)
			for i := range pulses {
				if s.is(p3(int32(i), 1, 1), block.Powered) {
					pulses[i] = append(pulses[i], tick)
				}
			}
		}
		for i, at := range pulses {
			if want := pulses[0][:min(len(pulses[0]), 2)]; i < x.sees && (len(at) != 2 || !slices.Equal(at, want)) || i >= x.sees && len(at) > 0 {
				t.Errorf("%+v: the observers pulse in %v, want the first %d together", x, pulses, x.sees)
				break
			}
		}
	}
}

// Measured: what stands on a moved row falls as soon as the stroke begins, and fences beside let go.
func TestThingsOnAMovedRowFall(t *testing.T) {
	for _, row := range []string{"stone", "slime_block"} {
		s, pulls := newScene(t), row == "slime_block"
		s.put(p3(0, 1, 0), "sticky_piston[facing=east]")
		for x := range int32(3) {
			s.put(p3(x+1, 1, 0), row)
		}
		switched, first := "redstone_block", int32(1)
		if pulls {
			s.put(p3(-1, 1, 0), switched)
			s.run(8)
			switched, first = "air", 2
		}
		for x := range int32(3) {
			s.put(p3(first+x, 2, 0), "torch")
			if !pulls { // slime would take them along
				s.put(p3(first+x, 1, 1), "oak_fence[north=true]")
			}
		}
		s.crowd.dropped = nil
		s.put(p3(-1, 1, 0), switched)
		s.until(4, "the stroke begins", func() bool { return s.name(p3(first+1, 1, 0)) == "moving_piston" })
		for x := range int32(3) {
			s.expect(p3(first+x, 2, 0), "air")
			if !pulls {
				s.expect(p3(first+x, 1, 1), "oak_fence[north=false]")
			}
		}
		if n := s.crowd.dropped["torch"]; n != 3 {
			t.Errorf("%s: %d torches fall, want 3", row, n)
		}
	}
}

// Measured: rails land with the slime that carries them. They do not lie on honey, a hole or a slab.
func TestRailsLandWithWhatCarriesThem(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, name := range []string{"rail", "powered_rail", "detector_rail", "activator_rail"} {
			for _, x := range []struct {
				below, to string // of the rail, and of the place where it lands
				up, stays bool
			}{{"slime_block", "air", false, true}, {"slime_block", "air", true, true}, {"honey_block", "air", false, false}, {"stone", "stone", false, true}, {"stone", "air", false, false}, {"stone", "oak_slab", false, false}} {
				if _, err := d.ParseState(x.to); err != nil {
					continue
				}
				if _, err := d.ParseState(name); err != nil {
					continue
				}
				s := sceneOf(t, d, "minecraft:overworld")
				from, shape, along := p3(1, 2, 0), "east_west", x.below != "stone"
				s.raw(p3(1, 1, 0), x.below)
				s.raw(p3(2, 1, 0), x.to)
				if x.up {
					shape = "ascending_east"
					s.raw(p3(2, 1, 0), "slime_block")
					s.raw(p3(2, 2, 0), "slime_block")
				}
				s.raw(from, name+"[shape="+shape+"]")
				piston := p3(0, 2, 0)
				if along {
					piston.Y = 1
				}
				s.raw(piston, "piston[facing=east]")
				s.put(block.Next(piston, geom.West), "redstone_block")
				s.run(12)
				if there := s.name(block.Next(from, geom.East)) == name; there != x.stays || s.crowd.dropped[name] != 1 && !x.stays {
					t.Errorf("%s from %s to %s, up %v: lies there %v, %d have dropped", name, x.below, x.to, x.up, there, s.crowd.dropped[name])
				}
				if x.stays && s.crowd.dropped[name] != 0 {
					t.Errorf("%s from %s to %s, up %v: it lies there and %d have dropped", name, x.below, x.to, x.up, s.crowd.dropped[name])
				}
			}
		}
	})
}

// mite is a small being with its feet at y over the middle of the block x.
func (c *crowd) mite(x, y float64) *entity.Entity {
	e := c.add("cow", geom.Vec3{X: x + 0.5, Y: y, Z: 0.5})
	e.Body.Size.Width, e.Body.Size.Height = 0.4, 0.3
	e.Next = e.Body
	c.store.Moved(e)
	return e
}

// path runs until a being has been somewhere in each of the ticks and compares how high or far it was.
func (s *scene) path(what string, at func() float64, want ...float64) {
	s.t.Helper()
	for i, w := range want {
		if s.run(1); math.Abs(at()-w) > 1e-6 {
			s.t.Errorf("%s: at %.4f in tick %d, want %v", what, at(), i+1, w)
		}
	}
}

// landing returns where something small ends that falls from y.
func (s *scene) landing(x, y float64) float64 {
	s.t.Helper()
	box := entity.Size{Width: 0.1, Height: 0.1}.At(geom.Vec3{X: x, Y: y, Z: 0.5})
	d, ok := s.l.space.Slide(box, geom.Vec3{Y: -8}, 0, false, entity.Stance{})
	if !ok {
		s.t.Fatal("no land")
	}
	return y + d.Y
}

type nudged struct{ at []float64 }

func (n *nudged) Budged(e *entity.Entity, _ *entity.Space) { n.at = append(n.at, e.Body.Pos.Y) }

func TestPistonsTellWhomTheyMove(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "piston[facing=up]")
	mite, n := s.crowd.mite(1, 2), &nudged{}
	mite.Logic = n
	s.put(p3(0, 1, 0), "redstone_block")
	if s.run(3); len(n.at) != 2 || math.Abs(n.at[1]-3.01) > 1e-6 {
		t.Errorf("it heard of a push at %v", n.at)
	}
}

func TestPistonPushesAsFarAsItReaches(t *testing.T) {
	for _, c := range []struct {
		block string
		from  float64
		want  []float64
	}{
		{"stone", 3.1, []float64{3.51, 4.01, 4.01}},
		{"stone", 3.4, []float64{3.51, 4.01, 4.01}},
		{"stone", 3.6, []float64{3.6, 4.01, 4.01}},
		{"stone", 4.1, []float64{4.1, 4.1, 4.1}},
		{"honey_block", 3, []float64{3.4475, 3.9475, 3.9475}},
	} {
		s := newScene(t).floor()
		s.put(p3(1, 1, 0), "piston[facing=up]")
		s.put(p3(1, 2, 0), c.block)
		mite := s.crowd.mite(1, c.from)
		s.put(p3(0, 1, 0), "redstone_block")
		s.path(fmt.Sprintf("%s below %v", c.block, c.from), func() float64 { return mite.Body.Pos.Y }, c.want...)
	}
}

func TestBlocksOnTheirWayHoldBeings(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "sticky_piston[facing=up]")
	s.put(p3(1, 2, 0), "stone")
	s.put(p3(0, 1, 0), "redstone_block")
	s.path("onto stone that goes up", func() float64 { return s.landing(1.5, 6) }, 3.5, 4, 4)
	s.put(p3(0, 1, 0), "air")
	s.path("onto stone that goes down", func() float64 { return s.landing(1.5, 6) }, 3.5, 3, 3)
	s.put(p3(1, 2, 0), "air")
	s.put(p3(0, 1, 0), "redstone_block")
	s.run(3)
	s.put(p3(0, 1, 0), "air")
	s.path("onto the head that comes back", func() float64 { return s.landing(1.1, 6) }, 2.5, 2, 2)
}

func TestPistonsTogetherPushNoFartherThanOne(t *testing.T) {
	s := newScene(t).floor()
	for x := int32(1); x < 3; x++ {
		s.put(p3(x, 1, 0), "piston[facing=up]")
		s.put(p3(x, 2, 0), "stone")
	}
	mite := s.crowd.mite(1.5, 3)
	s.put(p3(0, 1, 0), "redstone_block")
	s.put(p3(3, 1, 0), "redstone_block")
	s.path("over two pistons", func() float64 { return mite.Body.Pos.Y }, 3.51, 4.01, 4.01)
}

func TestPushedBeingsStopAtWhatHasArrived(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "piston[facing=up]")
	s.put(p3(1, 2, 0), "stone")
	mite := s.crowd.mite(1, 2.1)
	mite.Body.Vel.Y, mite.Body.OnGround = 0.1, true
	s.put(p3(0, 1, 0), "redstone_block")
	s.path("between the head and the stone", func() float64 { return mite.Body.Pos.Y }, 2.51, 2.7, 2.7)
	if mite.Body.Vel.Y != 0 || mite.Body.OnGround {
		t.Errorf("it goes on with %v, on the ground: %v", mite.Body.Vel.Y, mite.Body.OnGround)
	}
}

func TestHoneyCarriesPlayersAllTheWay(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 2, 1), "piston[facing=east]")
	s.fill(p3(1, 2, 0), p3(1, 2, 1), "honey_block")
	p := s.player()
	p.body.Body.Pos, p.body.Body.OnGround = geom.Vec3{X: 1.5, Y: 2.9375, Z: 0.5}, true
	s.crowd.store.Moved(p.body)
	s.put(p3(0, 3, 1), "redstone_block")
	s.path("a player whose client is silent", func() float64 { return p.body.Body.Pos.X }, 2, 2.5, 2.5)
}

func TestRetractingPistonThrowsOutWhoIsInIt(t *testing.T) {
	const front = 5
	for _, c := range []struct{ from, first, last float64 }{ // all above the front
		{0.8, 0.8, 0.8}, {0.7, 0.19, 0.02}, {0.4, 0.02, 0.02}, {0, 0.02, 0.02}, {-0.2, -0.2, 0.02}, {-0.3, 0.01, 0.02},
		{-0.5, 0.01, 0.02}, {-0.7, -0.24, 0.02}, {-0.9, -1.06, -1.31}, {-1.1, -1.1, -1.31},
	} {
		s := newScene(t).floor()
		s.put(p3(1, front-1, 0), "piston[facing=up]")
		s.put(p3(0, front-1, 0), "redstone_block")
		s.run(4)
		mite := s.crowd.mite(1, front+c.from)
		s.put(p3(0, front-1, 0), "air")
		s.path(fmt.Sprintf("from %v", c.from), func() float64 { return mite.Body.Pos.Y - front }, c.first, c.last, c.last)
	}
}

func TestSlimeLaunchesWhoIsInIt(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "piston[facing=up]")
	s.put(p3(1, 2, 0), "slime_block")
	over, in := s.crowd.mite(1, 3), s.crowd.mite(1, 2.5)
	s.put(p3(0, 1, 0), "redstone_block")
	if s.run(1); over.Body.Vel.Y != 1 || math.Abs(over.Body.Pos.Y-3.51) > 1e-6 {
		t.Errorf("who stands on slime is at %v with a speed of %v", over.Body.Pos.Y, over.Body.Vel.Y)
	}
	if in.Body.Vel.Y != 1 || in.Body.Pos.Y != 2.5 {
		t.Errorf("who is in slime is at %v with a speed of %v", in.Body.Pos.Y, in.Body.Vel.Y)
	}
}

func TestSlimeMovesPlayersSince26_3(t *testing.T) {
	for protocol, want := range map[int32]float64{776: 3, 777: 4.01} {
		d := *usualVersion(t)
		d.Version.Protocol = protocol
		s := sceneOf(t, &d, "minecraft:overworld")
		s.floor()
		s.put(p3(1, 1, 0), "piston[facing=up]")
		s.put(p3(1, 2, 0), "slime_block")
		p := s.player()
		p.body.Body.Pos = geom.Vec3{X: 1.5, Y: 3, Z: 0.5}
		s.crowd.store.Moved(p.body)
		s.put(p3(0, 1, 0), "redstone_block")
		if s.run(3); math.Abs(p.body.Body.Pos.Y-want) > 1e-6 || p.body.Body.Vel != (geom.Vec3{}) {
			t.Errorf("protocol %d: the player is at %v with a speed of %v, want %v", protocol, p.body.Body.Pos.Y, p.body.Body.Vel, want)
		}
	}
}

func TestHoneyTakesAlongWhoStandsOnIt(t *testing.T) {
	for _, c := range []struct {
		x, y   float64
		stands bool
		want   float64
	}{
		{1.5, 2.9375, true, 2.5}, {1, 2.9375, true, 2}, {2, 2.9375, true, 3}, {0.95, 2.9375, true, 0.95}, {1.5, 3.5, true, 2.5}, {1.5, 3.51, true, 1.5}, {1.5, 2.9375, false, 1.5},
	} {
		s := newScene(t).floor()
		s.put(p3(0, 2, 1), "piston[facing=east]")
		s.fill(p3(1, 2, 0), p3(1, 2, 1), "honey_block") // the nearer one without a head behind it
		mite := s.crowd.mite(0, c.y)
		mite.Body.Pos.X, mite.Body.OnGround = c.x, c.stands
		s.crowd.store.Moved(mite)
		s.put(p3(0, 3, 1), "redstone_block")
		s.run(1)
		mite.Body.OnGround = c.stands // what its own tick finds out
		if s.run(2); math.Abs(mite.Body.Pos.X-c.want) > 1e-6 {
			t.Errorf("from %v, %v, standing: %v: it is at %v, want %v", c.x, c.y, c.stands, mite.Body.Pos.X, c.want)
		}
	}
}

// Measured: the face of a moving block is that of its piston, as a byte, also when it is pulled the other way.
func TestMovingBlocksAreSavedAsInTheGame(t *testing.T) {
	s, saved := newScene(t), nbt.NewCompound()
	(&movingData{table: s.b.table, state: s.state("stone"), facing: geom.East}).Save(saved)
	if way, _ := saved.Get("facing"); way != int8(5) {
		t.Errorf("saved as %s", nbt.Format(saved))
	}
	if again := readMoving(s.b, saved).(*movingData); again.facing != geom.East || again.state != s.state("stone") || again.extending || again.source {
		t.Errorf("read as %+v", again)
	}
}
