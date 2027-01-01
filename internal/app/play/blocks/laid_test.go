package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ways puts a block down the ways commands do.
var ways = map[string]func(s *scene, p pos, text string){
	"setblock": (*scene).put,
	"clone": func(s *scene, p pos, text string) {
		s.t.Helper()
		was := s.l.get(p)
		s.b.Clone(s.l.Level, p, s.state(text))
		s.b.Notify(s.l.Level, p, was)
	},
	"strict": func(s *scene, p pos, text string) { s.b.Place(s.l.Level, p, s.written(text), true) },
}

// Measured: a repeater or comparator of a command stays as it is written until something beside it changes, one of a player looks for power.
func TestDiodesOfCommandsWait(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for name, lay := range ways {
			for _, kind := range []string{"repeater", "comparator"} {
				for _, lit := range []string{"false", "true"} {
					s := sceneOf(t, d, "minecraft:overworld").floor()
					at, source := p3(0, 1, 0), p3(-1, 1, 0)
					if lit == "false" {
						s.raw(source, "redstone_block")
					}
					lay(s, at, kind+"[facing=west,powered="+lit+"]")
					s.run(10)
					s.expect(at, kind+"[powered="+lit+"]")
					s.put(p3(0, 1, 1), "stone")
					if s.run(10); name != "strict" && s.is(at, block.Powered) == (lit == "true") {
						t.Errorf("%s: a %s stays powered=%s beside a change", name, kind, lit)
					}
				}
			}
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.raw(p3(0, 1, 3), "redstone_block")
		p := s.player()
		p.stand(0.5, 1, 0.5, 180, 0)
		for _, kind := range []string{"repeater", "comparator"} {
			p.hold(kind, 1)
			p.click(p3(0, 0, 2), geom.Up)
			s.run(10)
			s.expect(p3(0, 1, 2), kind+"[facing=south,powered=true]")
			s.put(p3(0, 1, 2), "air")
		}
	})
}

// Measured: without the word strict a copy does what a block does that is put down, but it does not fit to what is around it.
func TestWhatClonesDo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, x := range []struct{ block, beside, clone, strict string }{
			{"target[power=10]", "", "target[power=0]", "target[power=10]"},
			{"detector_rail[powered=true]", "", "detector_rail[powered=false]", "detector_rail[powered=true]"},
			{"powered_rail[powered=true]", "", "powered_rail[powered=false]", "powered_rail[powered=true]"},
			{"powered_rail[powered=false]", "redstone_block", "powered_rail[powered=true]", "powered_rail[powered=false]"},
			{"redstone_wire[power=15]", "", "redstone_wire[power=0]", "redstone_wire[power=15]"},
			{"redstone_wire[power=0]", "redstone_block", "redstone_wire[power=15]", "redstone_wire[power=0]"},
			{"observer[powered=true]", "", "observer[powered=false]", "observer[powered=true]"},
			{"redstone_torch[lit=false]", "", "redstone_torch[lit=true]", "redstone_torch[lit=false]"},
			{"piston[facing=up]", "redstone_block", "piston[extended=true]", "piston[extended=false]"},
			{"tnt", "redstone_block", "air", "tnt"},
			{"copper_bulb", "redstone_block", "copper_bulb[lit=true,powered=true]", "copper_bulb[lit=false]"},
			{"composter[level=7]", "", "composter[level=8]", "composter[level=7]"},
			{"scaffolding[distance=3]", "", "scaffolding[distance=0]", "scaffolding[distance=3]"},
			{"rail[shape=north_south]", "rail[shape=north_south]", "rail[shape=east_west]", "rail[shape=north_south]"},
			{"redstone_lamp", "redstone_block", "redstone_lamp[lit=false]", "redstone_lamp[lit=false]"},
			{"hopper", "redstone_block", "hopper[enabled=true]", "hopper[enabled=true]"},
			{"stone_button[face=floor,powered=true]", "", "stone_button[powered=true]", "stone_button[powered=true]"},
			{"oak_leaves[distance=3]", "", "oak_leaves[distance=3]", "oak_leaves[distance=3]"},
			{"oak_fence", "stone", "oak_fence[west=false]", "oak_fence[west=false]"},
		} {
			for name, want := range map[string]string{"clone": x.clone, "strict": x.strict} {
				s := sceneOf(t, d, "minecraft:overworld").floor()
				at := p3(4, 1, 4)
				if x.beside != "" {
					s.raw(p3(3, 1, 4), x.beside)
				}
				b, from := s.written(x.block), p3(9, 1, 9)
				if d.BlockOf(b.State).Entity != registry.None {
					s.raw(from, x.block)
					s.l.ensureEntity(from, b.State)
					b.Data = s.b.Saved(s.l.Level, from)
				}
				if name == "clone" {
					s.b.Clone(s.l.Level, at, b.State)
				}
				if name == "strict" || b.Data != nil {
					s.b.Place(s.l.Level, at, b, true)
				}
				s.run(25)
				if s.expect(at, want); t.Failed() {
					t.Fatalf("%s by %s", x.block, name)
				}
			}
		}
	})
}

// Measured: what is beside a copied block fits to it, also to air, and the copy only to what comes after it.
func TestNeighboursOfClones(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(4, 8, 4)
		for _, x := range []struct {
			there string
			side  face
			copy  string
			turns string
			joins string
		}{
			{"oak_fence", geom.East, "oak_fence", "oak_fence[west=true]", "oak_fence[east=true]"}, {"oak_fence", geom.East, "barrel", "oak_fence[west=true]", "barrel"},
			{"glass_pane", geom.South, "glass_pane", "glass_pane[north=true]", "glass_pane[south=true]"}, {"brown_mushroom_block", geom.Up, "brown_mushroom_block", "brown_mushroom_block[down=false]", "brown_mushroom_block[up=false]"},
			{"wall_torch[facing=east]", geom.East, "air", "air", "air"}, {"wall_torch[facing=east]", geom.West, "air", "wall_torch", "air"}, {"torch", geom.Up, "air", "air", "air"},
			{"white_carpet", geom.Up, "air", "air", "air"}, {"poppy", geom.North, "air", "air", "air"}, {"oak_door[half=lower]", geom.Up, "air", "air", "air"}, {"ladder[facing=east]", geom.East, "stone", "ladder", "stone"},
			{"stone", geom.East, "oak_fence", "stone", "oak_fence[east=false]"},
		} {
			if d.Version.Name == "test" && x.there == "brown_mushroom_block" {
				continue
			}
			s, beside := sceneOf(t, d, "minecraft:overworld"), block.Next(at, x.side)
			s.raw(at, "barrier")
			s.raw(beside, x.there)
			s.b.Clone(s.l.Level, at, s.state(x.copy))
			s.expect(beside, x.turns)
			s.expect(at, x.joins)
		}
	})
}

// Measured: repeaters and comparators look for their hold when the block below changes its shape, and whenever a neighbour tells of a change.
func TestDiodesFallWithoutAHold(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, kind := range []string{"repeater", "comparator"} {
			s, at := sceneOf(t, d, "minecraft:overworld"), p3(4, 8, 4)
			s.raw(at, kind)
			s.b.Clone(s.l.Level, p3(4, 9, 4), s.state("stone"))
			s.expect(at, kind)
			s.b.Notify(s.l.Level, p3(4, 9, 4), 0)
			s.expect(at, "air")
			if s.crowd.popped != 1 {
				t.Errorf("a %s leaves %d things", kind, s.crowd.popped)
			}
		}
	})
}

// Measured: a rod that a command puts down with power gives it for 8 ticks.
func TestRodsOfCommandsLetGo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("lightning_rod"); err != nil {
			t.Skip("no rods")
		}
		for name, lay := range ways {
			s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
			lay(s, at, "lightning_rod[powered=true]")
			s.run(7)
			s.expect(at, "lightning_rod[powered=true]")
			if s.run(1); s.is(at, block.Powered) != (name == "strict") {
				t.Errorf("%s: a rod after 8 ticks is %v", name, s.is(at, block.Powered))
			}
		}
	})
}

// Measured: a rail that finds nobody to connect with stays a slope.
func TestLonelyRailsStaySlopes(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for name, lay := range ways {
			for _, kind := range []string{"rail", "powered_rail", "detector_rail", "activator_rail"} {
				if _, err := d.ParseState(kind); err != nil {
					continue
				}
				s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
				s.raw(p3(1, 1, 0), "stone")
				lay(s, at, kind+"[shape=ascending_east]")
				s.run(2)
				s.expect(at, kind+"[shape=ascending_east]")
				s.raw(p3(4, 1, 1), kind+"[shape=north_south]")
				if lay(s, p3(4, 1, 0), kind+"[shape=ascending_east]"); name != "strict" {
					s.expect(p3(4, 1, 0), kind+"[shape=north_south]")
				}
			}
		}
	})
}
