package blocks

import "testing"

// TestNothingHappensInAFixedWorld: leaves that would fall leave nothing behind, and a bucket stays full.
func TestNothingHappensInAFixedWorld(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		s := farm(t)
		s.rules["minecraft:random_tick_speed"] = 300
		s.fill(p3(4, 1, -4), p3(12, 4, 4), "oak_leaves[distance=7]")
		p := s.player()
		p.stand(0.5, 1, 0.5, south, 50)
		p.hold("water_bucket", 1)
		s.l.world.Fixed = fixed
		if s.b.Use(p, false); p.holds() == "1 water_bucket" != fixed {
			t.Errorf("fixed: %v, the player holds %s", fixed, p.holds())
		}
		s.run(400)
		if left := s.name(p3(8, 2, 0)) == "oak_leaves"; left != fixed || s.crowd.popped == 0 != fixed {
			t.Errorf("fixed: %v, the leaves are still there: %v, and %d items", fixed, left, s.crowd.popped)
		}
	}
}
