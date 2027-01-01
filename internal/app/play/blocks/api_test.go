package blocks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestPowerForPlugins(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "stone")
	s.put(p3(0, 1, 1), "stone")
	s.put(p3(0, 2, 1), "redstone_wire[power=9]")
	s.put(p3(1, 1, 0), "redstone_block")
	power := func(at pos, side geom.Face, strong bool) int { return s.b.Power(s.l.Level, at, side, strong) }
	if n, m := power(at, geom.East, false), power(at, noFace, false); n != 15 || m != 15 {
		t.Errorf("next to a block of redstone: %d, %d", n, m)
	}
	if n := power(at, geom.West, false); n != 0 {
		t.Errorf("%d from the empty side", n)
	}
	if n := power(at, noFace, true); n != 0 {
		t.Errorf("a block of redstone powers a stone with %d", n)
	}
}

func TestLidsOfPlugins(t *testing.T) {
	s := newScene(t).floor()
	chest, barrel := p3(0, 1, 0), p3(5, 1, 5)
	s.put(chest, "trapped_chest")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.put(barrel, "barrel")
	hold := func(at pos, open bool) bool { return s.b.HoldLid(s.l.Level, at, open) }
	if !hold(chest, true) || !hold(chest, true) || !hold(barrel, true) || hold(p3(0, 0, 0), true) {
		t.Error("the wrong blocks have lids")
	}
	s.b.Opened(s.l.Level, chest)
	s.expect(p3(1, 1, 0), "redstone_wire[power=2]")
	if !s.is(barrel, block.Open) {
		t.Error("the barrel is shut")
	}
	hold(chest, false)
	hold(chest, false)
	s.expect(p3(1, 1, 0), "redstone_wire[power=1]")
	if hold(barrel, false); s.is(barrel, block.Open) {
		t.Error("the barrel stays open")
	}
}

// clerk is a listener that hears why somebody writes.
type clerk struct {
	Quiet
	why     string
	refuses bool
}

func (c *clerk) Signing(_ Player, _ Place, _ bool, why string) bool {
	c.why = why
	return !c.refuses
}

func TestSignsForPlugins(t *testing.T) {
	c := &clerk{refuses: true}
	s := newScene(t, func(e *Env) { e.Listener = c }).floor()
	at := p3(0, 1, 2)
	s.put(at, "oak_sign")
	p := s.player()
	p.stand(0.5, 1, 0.5, south, 50)
	if !s.b.EditSign(p, at, true) || c.why != signByPlugin || len(p.windows) != 0 {
		t.Errorf("after a refusal of %q: %+v", c.why, p.windows)
	}
	c.refuses = false
	if s.b.EditSign(p, p3(0, 0, 2), true) || !s.b.EditSign(p, at, false) || len(p.windows) != 1 || p.windows[0].Front {
		t.Fatalf("windows %+v", p.windows)
	}
	s.b.Write(p, &in.SignText{Pos: at, Lines: [4]string{"back"}})
	if lines, _, _ := s.sign(at, "back_text"); lines[0] != "back" {
		t.Errorf("the back says %v", lines)
	}
}

func TestTreesForPlugins(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Flora = bush{} }).floor()
	r := rand.New(rand.NewPCG(1, 1))
	for species, want := range map[int]bool{0: false, 2: true, len(Species): false} {
		changes, known := s.b.Tree(s.l.Level, p3(0, 1, 0), species, r)
		if known != want || known != (len(changes) > 0) {
			t.Errorf("species %d: %d changes, %v", species, len(changes), known)
		}
	}
	s.expect(p3(0, 1, 0), "air")
}

// A plate that a listener takes away, or whose chunk goes, keeps nobody in mind who stood on it.
func TestPlatesForgetWhoStoodOnThem(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:oak_pressure_plate") == registry.None {
			t.Skip("no plates")
		}
		x, asked := &rude{}, 0
		x.asked = func(what string, _ *entity.Entity) {
			if what == "Triggering" {
				asked++
			}
		}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = x }).floor()
		at := p3(0, 1, 0)
		cow, other := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5}), s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		treads := func(what string, want int) {
			t.Helper()
			asked = 0
			s.raw(at, "oak_pressure_plate")
			s.b.Inside(s.l.Level, other)
			if s.b.Inside(s.l.Level, cow); asked != 2 || len(s.l.treaders[at]) != want {
				t.Errorf("%s: asked %d times, and %v are on the plate, want %d", what, asked, s.l.treaders, want)
			}
		}
		treads("two cows", 2)
		treads("a new plate", 2)
		s.b.Set(s.l.Level, at, block.Air, true)
		if len(s.l.treaders) != 0 {
			t.Errorf("%v is kept of a plate that is gone", s.l.treaders)
		}
		x.once("Triggering", func() { s.raw(at, "air") })
		treads("a plate that a listener takes away", 0)
		treads("another one", 2)
		s.l.world.Remove(at.Chunk())
		c := s.l.Dim.NewColumn(at.Chunk())
		c.Status, c.LightValid = world.Full, true
		if err := s.l.world.Add(c); err != nil {
			t.Fatal(err)
		}
		if s.b.Attach(s.l.Level, c); len(s.l.treaders) != 0 {
			t.Errorf("%v is kept of a chunk that went", s.l.treaders)
		}
	})
}

func TestLidsOfEnderChestsForPlugins(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:ender_chest") == registry.None {
			t.Skip("no ender chest")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 0)
		s.put(at, "ender_chest")
		shows := func(what string, events, sounds int, lid uint8) {
			t.Helper()
			s.run(1)
			if n := len(s.news.events); n != events || n > 0 && s.news.events[n-1].B != lid || len(s.news.sounds) != sounds {
				t.Errorf("%s: events %+v and %d sounds, want %d with %d at last, and %d", what, s.news.events, len(s.news.sounds), events, lid, sounds)
			}
			s.news.events, s.news.sounds = nil, nil
		}
		hold := func(open bool) {
			if !s.b.HoldLid(s.l.Level, at, open) {
				t.Error("an ender chest has no lid")
			}
		}
		s.run(1)
		s.news.events, s.news.sounds = nil, nil
		hold(true)
		hold(true)
		shows("a plugin opens it", 1, 1, 1)
		s.b.Opened(s.l.Level, at)
		shows("a player looks into it, too", 1, 0, 2)
		s.b.Closed(s.l.Level, at)
		shows("the player goes", 1, 0, 1)
		s.b.Closed(s.l.Level, at)
		s.run(1)
		s.news.events = nil
		hold(false)
		hold(false)
		shows("the plugin closes it", 1, 1, 0)
		if len(s.l.lids) != 0 {
			t.Errorf("%v is kept", s.l.lids)
		}
		hold(true)
		s.put(at, "air")
		if len(s.l.lids) != 0 {
			t.Errorf("%v is kept of a chest that is gone", s.l.lids)
		}
		fresh := func(what string) {
			t.Helper()
			s.run(1)
			s.news.events, s.news.sounds = nil, nil
			hold(true)
			shows(what, 1, 1, 1)
		}
		s.put(at, "ender_chest")
		fresh("a new chest")
		c := s.l.world.Column(at.Chunk())
		var with, without Cells
		section := int(at.Y-c.Dim.MinY)>>4 + 1
		c.Blocks(section).Unpack(with[:])
		without = with
		without[(at.Y&15)<<8|(at.Z&15)<<4|at.X&15] = uint16(block.Air)
		s.b.Edit(s.l.Level, c, section, &without)
		s.b.Edit(s.l.Level, c, section, &with)
		fresh("another one after a bulk edit")
		s.l.world.Remove(at.Chunk())
		c = s.l.Dim.NewColumn(at.Chunk())
		c.Status, c.LightValid = world.Full, true
		c.Set(at.X&15, at.Y, at.Z&15, s.state("ender_chest"))
		if err := s.l.world.Add(c); err != nil {
			t.Fatal(err)
		}
		s.b.Attach(s.l.Level, c)
		fresh("a chunk that came back")
	})
}
