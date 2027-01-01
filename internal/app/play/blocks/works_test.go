package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestMachinesRunWithoutBeings: where only blocks run, nothing falls and nothing gets a random tick.
func TestMachinesRunWithoutBeings(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		sculkScene(t, d)
		works := false
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) {
			e.Active = func(*tick.Level, geom.ChunkPos) bool { return false }
			e.Works = func(*tick.Level, geom.ChunkPos) bool { return works }
		}).floor()
		s.random, s.rules["minecraft:random_tick_speed"] = true, mostRandom
		hopper, chest, sensor, leaves := p3(0, 1, 4), p3(1, 1, 4), p3(8, 1, 12), p3(4, 1, 14)
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.put(p3(0, 2, 0), "redstone_block")
		s.put(hopper, "hopper[facing=east]")
		s.put(chest, "chest")
		s.stock(hopper, 0, "stone", 1)
		s.put(p3(0, 1, 9), "water")
		s.put(leaves, "oak_leaves[distance=7,persistent=false]")
		s.put(p3(14, 12, 14), "sand")
		s.put(sensor, "sculk_sensor")
		s.hears(noise.Step, p3(11, 1, 12), s.crowd.add("cow", geom.Vec3{X: 11.5, Y: 1, Z: 12.5}), "")
		s.put(p3(9, 1, 2), "sculk_catalyst")
		s.b.Dies(s.l.Level, geom.Vec3{X: 12.5, Y: 1, Z: 2.5}, 20)
		for _, works = range []bool{false, true} {
			s.run(1)
			spreads := s.l.isVein(s.l.get(p3(12, 1, 2)))
			s.run(19)
			for what, done := range map[string]bool{
				"the piston moves": s.name(p3(1, 1, 0)) == "piston_head", "the hopper empties": s.count(hopper) == 0 && s.count(chest) == 1,
				"the water flows": s.name(p3(1, 1, 9)) == "water", "the sand lets go": s.name(p3(14, 12, 14)) == "air",
				"the sensor hears": s.power(sensor) > 0, "sculk spreads": spreads,
			} {
				if done != works {
					t.Errorf("blocks run: %v, %s: %v", works, what, done)
				}
			}
		}
		if s.name(leaves) != "oak_leaves" {
			t.Error("leaves get random ticks")
		}
		if len(s.l.bodies) != 1 || s.l.bodies[0].Body.Pos.Y != 12 {
			t.Error("sand falls")
		}
	})
}
