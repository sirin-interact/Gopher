package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestGolems(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		p.stand(0.5, 1, -2.5, 0, 0)
		snowman := func() {
			s.fill(p3(0, 1, 0), p3(0, 2, 0), "snow_block")
			p.hold("carved_pumpkin", 1)
			p.click(p3(0, 2, 0), geom.Up)
		}
		s.crowd.refuses = true
		snowman()
		s.expect(p3(0, 3, 0), "carved_pumpkin")
		s.crowd.hatched, s.crowd.refuses = nil, false
		s.put(p3(0, 3, 0), "air")
		snowman()
		s.expect(p3(0, 3, 0), "air")
		s.expect(p3(0, 1, 0), "air")

		s.fill(p3(0, 1, 0), p3(0, 2, 0), "iron_block")
		s.raw(p3(1, 2, 0), "iron_block")
		s.put(p3(0, 3, 0), "carved_pumpkin")
		s.expect(p3(0, 3, 0), "carved_pumpkin")
		s.put(p3(0, 3, 0), "air")
		s.raw(p3(-1, 2, 0), "iron_block")
		s.put(p3(0, 3, 0), "carved_pumpkin")
		s.expect(p3(0, 3, 0), "air")
		s.expect(p3(1, 2, 0), "air")
		if n := s.crowd.hatched; len(n) != 2 || n[0] != "minecraft:snow_golem" || n[1] != "minecraft:iron_golem" {
			t.Errorf("%v appear", n)
		}

		s.put(p3(0, 1, 0), "exposed_copper")
		s.put(p3(0, 2, 0), "carved_pumpkin[facing=west]")
		if d.ID("minecraft:block", "minecraft:exposed_copper_chest") != registry.None {
			s.expect(p3(0, 1, 0), "exposed_copper_chest[facing=west]")
			s.expect(p3(0, 2, 0), "air")
			if !slices.Contains(s.news.sounds, d.ID("minecraft:sound_event", "minecraft:entity.copper_golem.spawn")) {
				t.Error("nobody hears the copper golem")
			}
		} else {
			s.expect(p3(0, 2, 0), "carved_pumpkin")
		}
	})
}
