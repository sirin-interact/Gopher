package blocks

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// whereKnown runs f in every version that has a block.
func whereKnown(t *testing.T, name key.Key, f func(t *testing.T, s *scene)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", name) == registry.None {
			t.Skip("not in this version")
		}
		f(t, sceneOf(t, d, "minecraft:overworld").floor())
	})
}

func TestBrittleIceCracksBelowFeet(t *testing.T) {
	whereKnown(t, "minecraft:brittle_ice", func(t *testing.T, s *scene) {
		at := p3(0, 5, 0)
		s.fill(p3(-1, 5, 0), p3(2, 5, 0), "brittle_ice")
		stray := s.crowd.add("stray", geom.Vec3{X: 0.5, Y: 6, Z: 0.5})
		stray.Body.OnGround = true
		s.b.Step(s.l.Level, at, stray)
		s.run(100)
		s.expect(at, "brittle_ice[age=0]")
		s.crowd.Remove(nil, stray)

		cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 6, Z: 0.5})
		cow.Body.OnGround = true
		s.rules["minecraft:mob_griefing"] = 0
		s.b.Step(s.l.Level, at, cow)
		s.expect(at, "brittle_ice[age=0]")
		s.rules["minecraft:mob_griefing"] = 1
		s.b.Step(s.l.Level, at, cow)
		s.expect(at, "brittle_ice[age=1]")
		s.b.Step(s.l.Level, at, cow)
		s.expect(at, "brittle_ice[age=1]")
		s.run(crackEvery)
		s.expect(at, "brittle_ice[age=2]")
		cow.Body.OnGround = false
		s.run(crackEvery * 3)
		s.expect(at, "brittle_ice[age=2]")
		cow.Body.OnGround = true
		s.b.Step(s.l.Level, at, cow)
		s.expect(at, "brittle_ice[age=3]")
		s.expect(p3(1, 5, 0), "brittle_ice[age=0]")
		s.raw(p3(2, 5, 0), "brittle_ice[age=3]")
		s.raw(p3(-1, 5, 0), "brittle_ice[age=3]")
		s.raw(p3(-2, 5, 0), "brittle_ice[age=3]")
		s.run(crackEvery)
		s.expect(at, "air")
		s.expect(p3(-1, 5, 0), "air")
		s.expect(p3(-2, 5, 0), "brittle_ice[age=3]") // measured: only what is beside the block below somebody breaks with it
		s.expect(p3(1, 5, 0), "brittle_ice[age=1]")
		s.expect(p3(2, 5, 0), "brittle_ice[age=3]")
	})
}

func TestBlueIceFreezesWater(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.put(p3(0, 1, 0), "blue_ice")
		s.put(p3(1, 1, 0), "water")
		s.run(1)
		want := "water"
		if d.ID("minecraft:block", "minecraft:brittle_ice") != registry.None {
			want = "brittle_ice"
		}
		s.expect(p3(1, 1, 0), want)
	})
}

func TestIcicles(t *testing.T) {
	whereKnown(t, "minecraft:icicle", func(t *testing.T, s *scene) {
		s.put(p3(0, 10, 0), "packed_ice")
		s.put(p3(0, 9, 0), "icicle[vertical_direction=down]")
		s.expect(p3(0, 9, 0), "icicle[thickness=tip,attached=true]")
		for y := int32(9); y > 5; y-- {
			for i := 0; s.name(p3(0, y-1, 0)) != "icicle"; i++ {
				if i > 20000 {
					t.Fatal("the icicle does not grow")
				}
				randomIcicle(s.l, p3(0, y, 0), s.l.get(p3(0, y, 0)))
			}
		}
		s.expect(p3(0, 9, 0), "icicle[thickness=base,attached=true]")
		s.expect(p3(0, 5, 0), "icicle[thickness=tip,attached=false]")
		for range 5000 {
			randomIcicle(s.l, p3(0, 5, 0), s.l.get(p3(0, 5, 0)))
		}
		s.expect(p3(0, 4, 0), "air")

		// What melts falls, and the part at the ceiling stays.
		s.put(p3(0, 6, 0), "magma_block")
		s.run(30)
		s.expect(p3(0, 7, 0), "icicle[thickness=tip]")
		randomIcicle(s.l, p3(0, 7, 0), s.l.get(p3(0, 7, 0)))
		s.expect(p3(0, 7, 0), "air")
		randomIcicle(s.l, p3(0, 8, 0), s.l.get(p3(0, 8, 0)))
		s.expect(p3(0, 8, 0), "air")
		randomIcicle(s.l, p3(0, 9, 0), s.l.get(p3(0, 9, 0)))
		s.expect(p3(0, 9, 0), "icicle[attached=true]")
	})
}

func TestSpikesFallOnHeadsAndBreakByTridents(t *testing.T) {
	for _, kind := range []string{"icicle", "sulfur_spike", "pointed_dripstone"} {
		whereKnown(t, key.MC(kind), func(t *testing.T, s *scene) {
			s.put(p3(0, 10, 0), "stone")
			s.put(p3(0, 9, 0), kind+"[vertical_direction=down]")
			s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
			s.put(p3(0, 10, 0), "air")
			s.run(60)
			if s.crowd.hurt["minecraft:falling_stalactite"] == 0 || s.crowd.dropped[kind] != 1 {
				t.Errorf("hurt %v, dropped %v, %s is left", s.crowd.hurt, s.crowd.dropped, s.text(p3(0, 1, 0)))
			}
			s.put(p3(3, 1, 0), kind)
			for name, broken := range map[string]bool{"arrow": false, "trident": true} {
				thing := s.crowd.add(name, geom.Vec3{X: 3.5, Y: 1.5, Z: 0.5})
				thing.Body.Vel = geom.Vec3{X: 2}
				s.put(p3(3, 1, 0), kind)
				s.b.Strike(s.l.Level, p3(3, 1, 0), geom.West, geom.Vec3{}, thing)
				if (s.name(p3(3, 1, 0)) == "air") != broken {
					t.Errorf("%s leaves %s", name, s.text(p3(3, 1, 0)))
				}
			}
		})
	}
}

func TestSulfurSpikesGrowBelowSulfur(t *testing.T) {
	whereKnown(t, "minecraft:sulfur_spike", func(t *testing.T, s *scene) {
		s.put(p3(0, 7, 0), "sulfur")
		s.put(p3(0, 6, 0), "sulfur_spike[vertical_direction=down]")
		s.put(p3(5, 7, 0), "stone")
		s.put(p3(5, 6, 0), "sulfur_spike[vertical_direction=down]")
		for range 20000 {
			for _, x := range []int32{0, 5} {
				for y := int32(6); y > 0; y-- {
					if at := p3(x, y, 0); s.name(at) == "sulfur_spike" {
						randomSulfurSpike(s.l, at, s.l.get(at))
					}
				}
			}
		}
		s.expect(p3(0, 4, 0), "sulfur_spike[vertical_direction=down]")
		s.expect(p3(0, 3, 0), "air")
		s.expect(p3(0, 1, 0), "sulfur_spike[vertical_direction=up]")
		s.expect(p3(5, 5, 0), "air")
	})
}

func TestSpikesDoNotGrowIntoWater(t *testing.T) {
	for kind, c := range map[string]struct {
		root   string
		random func(*level, pos, state)
	}{"icicle": {"packed_ice", randomIcicle}, "sulfur_spike": {"sulfur", randomSulfurSpike}} {
		whereKnown(t, key.MC(kind), func(t *testing.T, s *scene) {
			for deep, grows := range map[int32]bool{0: false, 1: true} { // blocks of air between the tip and the water
				tip := p3(4*deep, 8, 0)
				s.raw(block.Next(tip, geom.Up), c.root)
				s.raw(tip, kind+"[vertical_direction=down]")
				s.fill(block.Far(tip, geom.Down, 4), block.Far(tip, geom.Down, 1+deep), "water")
				for range 10000 {
					for _, at := range []pos{tip, block.Next(tip, geom.Down)} {
						if s.name(at) == kind {
							c.random(s.l, at, s.l.get(at))
						}
					}
				}
				if got := s.name(block.Next(tip, geom.Down)) == kind; got != grows {
					t.Errorf("%s with %d blocks above water grows: %v", kind, deep, got)
				}
				s.expect(block.Far(tip, geom.Down, 1+deep), "water")
			}
		})
	}
}

func TestIceCrystalsAndShelfMushroomsHangOnBlocks(t *testing.T) {
	whereKnown(t, "minecraft:shelf_mushroom", func(t *testing.T, s *scene) {
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		s.put(p3(0, 2, 1), "stone")
		p.hold("shelf_mushroom", 2)
		p.click(p3(0, 2, 1), geom.North)
		s.expect(p3(0, 2, 0), "shelf_mushroom[facing=north,age=0]")
		p.hold("bone_meal", 1)
		p.click(p3(0, 2, 0), geom.North)
		s.expect(p3(0, 2, 0), "shelf_mushroom[facing=north,age=1]")
		s.put(p3(0, 2, 1), "air")
		s.expect(p3(0, 2, 0), "air")
	})
	whereKnown(t, "minecraft:ice_crystal", func(t *testing.T, s *scene) {
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		s.put(p3(0, 3, 0), "stone")
		p.hold("ice_crystal", 2)
		p.click(p3(0, 3, 0), geom.Down)
		s.expect(p3(0, 2, 0), "ice_crystal[facing=down]")
		s.put(p3(0, 3, 0), "air")
		s.expect(p3(0, 2, 0), "air")
	})
}

// lifter writes down whom geysers throw up.
type lifter struct {
	Quiet
	lifts []string
}

func (*lifter) Wants() Frequent { return Geysers }

func (x *lifter) Lifted(at Place, _ *entity.Entity, from geom.Vec3, gain float64) {
	x.lifts = append(x.lifts, fmt.Sprint(gain, " from ", from.X, " ", from.Y-float64(at.Pos.Y), " ", from.Z))
}

// Measured at 20 places for each depth: both times are whole seconds.
func TestGeysersCountInSeconds(t *testing.T) {
	for depth, want := range map[int32][2]int32{1: {300, 600}, 2: {500, 800}} {
		works := map[int32]bool{}
		for x := range int32(200) {
			rest, work := geyserTimes(p3(x, 0, 0), depth)
			if works[work] = true; rest < want[0] || rest > want[1] || rest%ticksPerSecond != 0 {
				t.Errorf("a geyser below %d blocks of water rests for %d ticks", depth, rest)
			}
		}
		if len(works) != 2 || !works[depth*ticksPerSecond] || !works[(depth+1)*ticksPerSecond] {
			t.Errorf("geysers below %d blocks of water work for %v ticks", depth, works)
		}
	}
}

func TestPotentSulfur(t *testing.T) {
	whereKnown(t, "minecraft:potent_sulfur", func(t *testing.T, s *scene) {
		heard := &lifter{}
		s.b.env.Listener = heard
		at := p3(0, 2, 0)
		s.fill(p3(-5, 1, -5), p3(5, 3, 5), "stone")
		s.put(at, "potent_sulfur")
		s.expect(at, "potent_sulfur[potent_sulfur_state=dry]")
		s.fill(p3(-2, 3, -2), p3(2, 3, 2), "water")
		s.put(p3(0, 3, 0), "stone")
		s.put(p3(0, 3, 0), "water")
		s.expect(at, "potent_sulfur[potent_sulfur_state=wet]")
		s.crowd.add("cow", geom.Vec3{X: 2.5, Y: 3.1, Z: 0.5})
		s.run(gasEvery)
		if len(s.crowd.ailing) != 1 || s.crowd.ailing[0] != "minecraft:nausea" {
			t.Errorf("the gas causes %v", s.crowd.ailing)
		}
		s.put(p3(0, 1, 0), "magma_block")
		s.expect(at, "potent_sulfur[potent_sulfur_state=dormant]")
		fish := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 7, Z: 0.5})
		erupting := func() bool { return s.is(at, 0) || s.text(at) == "potent_sulfur[potent_sulfur_state=erupting]" }
		if n := s.until(32*ticksPerSecond, "an eruption", erupting); n < 14*ticksPerSecond {
			t.Errorf("the geyser rests for %d ticks", n)
		}
		s.run(2)
		if fish.Body.Vel.Y <= 0 {
			t.Error("the geyser lifts nothing")
		}
		if x := heard.lifts; len(x) == 0 || x[0] != "0.2 from 0.5 2 0.5" {
			t.Errorf("others heard %q", x)
		}
		s.until(3*ticksPerSecond, "the end of it", func() bool { return !erupting() })
		s.put(p3(0, 1, 0), "lava")
		s.expect(at, "potent_sulfur[potent_sulfur_state=continuous]")
		saved := s.b.Saved(s.l.Level, at)
		if _, ok := saved.Int32("countdown"); !ok {
			t.Error("the time is not saved")
		}
		s.fill(p3(0, 3, 0), p3(0, 8, 0), "water")
		s.run(ventLooks)
		s.expect(at, "potent_sulfur[potent_sulfur_state=wet]")
	})
}
