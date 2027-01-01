package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestWhatBlocksDoThemselvesIsHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, hears := spied(t, d)
		at, over := p3(0, 1, 2), p3(0, 2, 2)
		changes, breaks := sound{noise.BlockChange, at, nil}, sound{noise.BlockDestroy, at, nil}
		// again repeats what depends on chance until the block is another one.
		again := func(f func()) {
			for before, i := s.l.get(at), 0; s.l.get(at) == before && i < 1e5; i++ {
				f()
			}
		}
		for _, c := range []struct {
			what, before, over string
			does               func(s state)
			want               []sound
		}{
			{"rain in a cauldron", "cauldron", "air", func(state) { again(func() { s.l.fillFromSky(at, false) }) }, []sound{changes}},
			{"rain in a full cauldron", "water_cauldron[level=3]", "air", func(state) {
				for range 1000 {
					s.l.fillFromSky(at, false)
				}
			}, nil},
			{"a path below a block", "dirt_path", "stone", func(st state) { tickSoil(s.l, at, st) }, []sound{changes}},
			{"farmland below a block", "farmland", "stone", func(st state) { tickSoil(s.l, at, st) }, []sound{changes}},
			{"dry farmland", "farmland[moisture=0]", "air", func(st state) { randomFarmland(s.l, at, st) }, []sound{changes}},
			{"farmland that dries", "farmland[moisture=7]", "air", func(st state) { randomFarmland(s.l, at, st) }, nil},
			{"a book put into a shelf", "chiseled_bookshelf[facing=north]", "air", func(st state) { s.l.storageAt(at).Inventory.Set(0, s.item("book", 1)); s.run(1) }, []sound{changes}},
			{"a book taken out of a shelf", "chiseled_bookshelf[facing=north,slot_0_occupied=true]", "air", func(st state) {
				for _, left := range []item.Stack{s.item("book", 1), {}} { // it has to be in there first
					s.l.storageAt(at).Inventory.Set(0, left)
					s.run(1)
				}
			}, []sound{changes}},
		} {
			s.put(over, "air")
			s.put(at, c.before)
			s.raw(over, c.over)
			hears(c.what, func() { c.does(s.l.get(at)) }, c.want...)
		}
		s.put(over, "air")
		s.put(block.Next(at, geom.Down), "sand")
		for hatch := range 3 {
			s.put(at, fmt.Sprintf("turtle_egg[hatch=%d]", hatch))
			want := changes
			if hatch == 2 {
				want = breaks
			}
			hears(fmt.Sprintf("an egg that was cracked %d times", hatch), func() { again(func() { randomEggs(s.l, at, s.l.get(at)) }) }, want)
		}
		s.put(at, "farmland")
		cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1.9375, Z: 2.5})
		hears("trampled farmland", func() { s.b.Land(s.l.Level, at, cow, 5) }, sound{noise.BlockChange, at, cow})
		for fluid, pot := range map[string]string{"water": "water_cauldron[level=1]", "lava": "lava_cauldron"} {
			s.raw(at, "cauldron")
			s.raw(p3(0, 3, 2), "pointed_dripstone[vertical_direction=down,thickness=tip]")
			s.raw(p3(0, 4, 2), "stone")
			s.raw(p3(0, 5, 2), fluid)
			hears(fluid+" that drips into a cauldron", func() { tickCauldron(s.l, at, s.l.get(at)) }, changes)
			s.expect(at, pot)
		}
	})
}

func TestDriedGhastsAreHeardWhenTheirWaterChanges(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, hears := spied(t, d)
		at := p3(0, 1, 2)
		for before, want := range map[string][]sound{
			"dried_ghast[hydration=2,waterlogged=false]": {{noise.BlockChange, at, nil}},
			"dried_ghast[hydration=2,waterlogged=true]":  {{noise.BlockChange, at, nil}},
			"dried_ghast[hydration=0,waterlogged=false]": nil,
			"dried_ghast[hydration=3,waterlogged=true]":  nil, // it becomes a young one
		} {
			s.put(at, before)
			hears(before, func() { tickGhast(s.l, at, s.l.get(at)) }, want...)
		}
	})
}

func TestGeysersAreHeard(t *testing.T) {
	whereKnown(t, "minecraft:potent_sulfur", func(t *testing.T, s *scene) {
		if len(s.data.GameEvents) == 0 {
			t.Skip("no noises")
		}
		x, at := &spy{s: s}, p3(0, 2, 0)
		s.fill(p3(-5, 1, -5), p3(5, 3, 5), "stone")
		s.put(p3(0, 1, 0), "magma_block")
		s.put(at, "potent_sulfur")
		s.put(p3(0, 3, 0), "water")
		s.b.env.Listener = x
		for _, want := range []noise.Event{noise.BlockActivate, noise.BlockDeactivate, noise.BlockActivate} {
			x.heard = nil
			s.until(40*ticksPerSecond, "a noise", func() bool { return len(x.heard) > 0 })
			if x.heard[0] != (sound{want, at, nil}) {
				t.Errorf("%v is heard, want %v", x.heard, want)
			}
		}
	})
}

func TestResinIsHeard(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		x, at := &spy{s: s}, p3(5, 5, 5)
		s.fill(p3(2, 2, 2), p3(8, 8, 8), "stone")
		s.heart(at)
		s.put(p3(6, 6, 5), "air")
		s.b.env.Listener, s.b.hot = x, Noises
		s.l.resin(at)
		if want := []sound{{noise.BlockPlace, p3(6, 6, 5), nil}}; !slices.Equal(x.heard, want) {
			t.Errorf("resin is heard as %v, want %v", x.heard, want)
		}
	})
}
