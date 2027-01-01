package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestLightningLooksForATarget(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("lightning_rod"); err != nil {
			t.Skip("no lightning rods")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.sky.rain, s.sky.thunder = true, true
		plains := d.ID("minecraft:worldgen/biome", "minecraft:plains")
		for c := range s.l.world.All() {
			for y := s.l.Dim.MinY; y < s.l.Dim.MinY+s.l.Dim.Height(); y++ {
				for i := range int32(256) {
					c.SetBiome(i&15, y, i>>4, plains)
				}
			}
		}
		strike := func(at pos) flash {
			t.Helper()
			s.crowd.flashes = nil
			s.l.thunder(at)
			if len(s.crowd.flashes) != 1 {
				t.Fatalf("%d flashes", len(s.crowd.flashes))
			}
			return s.crowd.flashes[0]
		}
		if got := strike(p3(5, 1, 5)); got != (flash{p3(5, 1, 5), false}) {
			t.Errorf("it hits %v instead of the ground", got)
		}
		s.crowd.add("cow", geom.Vec3{X: 7.5, Y: 1, Z: 5.5})
		if got := strike(p3(5, 1, 5)); got.at != p3(7, 1, 5) {
			t.Errorf("it hits %v instead of the cow", got)
		}
		s.put(p3(-20, 1, 10), "lightning_rod")
		s.put(p3(20, 1, 10), "stone")
		s.put(p3(20, 2, 10), "lightning_rod")
		s.put(p3(20, 3, 10), "stone") // this one is covered
		if got := strike(p3(5, 1, 5)); got != (flash{p3(-20, 2, 10), true}) {
			t.Errorf("it hits %v instead of the lightning rod", got)
		}
		s.sky.rain = false
		if s.crowd.flashes = nil; s.l.stormy() {
			t.Error("lightning without rain")
		}
		s.l.thunder(p3(5, 1, 5))
		if len(s.crowd.flashes) != 0 {
			t.Error("it strikes where it does not rain")
		}
	})
}

func TestLightningStrikesNearPlayersOnly(t *testing.T) {
	s := newScene(t).floor()
	s.sky.rain, s.sky.thunder = true, true
	for x, strikes := range map[float64]bool{8: true, 8 + 127.9: true, 8 - 127.9: true, 8 + 128.1: false, 8 - 128.1: false} {
		s.crowd.far, s.crowd.flashes = &geom.Vec3{X: x, Y: 300, Z: 8}, nil
		if s.l.thunder(p3(15, 1, 15)); len(s.crowd.flashes) > 0 != strikes {
			t.Errorf("lightning in the chunk of 8 8 with a player at %v 8: %v", x, !strikes)
		}
	}
}

func TestThunderstormsStrikeByChance(t *testing.T) {
	s := newScene(t).floor()
	s.sky.rain, s.sky.thunder = true, true
	s.l.settings.Thunder = 100
	s.rules["minecraft:random_tick_speed"] = 0
	s.random = true
	s.run(100)
	if n := len(s.crowd.flashes); n < 20 || n > 60 { // of 36 chunks for 100 ticks
		t.Errorf("%d flashes", n)
	}
	if s.l.settings.Thunder, s.crowd.flashes = 0, nil; len(s.crowd.flashes) != 0 {
		t.Error("lightning although the settings forbid it")
	}
	s.run(100)
	if len(s.crowd.flashes) != 0 {
		t.Error("lightning although the settings forbid it")
	}
}

func TestLightningPowersRodsAndCleansCopper(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("waxed_oxidized_copper"); err != nil {
			t.Skip("no old copper")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.fill(p3(0, 1, 0), p3(4, 5, 4), "oxidized_copper")
		s.fill(p3(0, 1, 6), p3(0, 1, 6), "waxed_oxidized_copper")
		s.put(p3(2, 6, 2), "lightning_rod")
		s.put(p3(2, 7, 2), "redstone_lamp") // a rod gives power to what it stands on alone
		s.b.Discharge(s.l.Level, p3(2, 6, 2), nil)
		s.expect(p3(2, 6, 2), "lightning_rod[powered=true]")
		cleaned := 0
		for x := range int32(5) {
			for y := range int32(5) {
				for z := range int32(5) {
					if s.name(p3(x, y+1, z)) != "oxidized_copper" {
						cleaned++
					}
				}
			}
		}
		if cleaned == 0 || cleaned > (leastWalks+moreWalks)*longestWalk {
			t.Errorf("%d blocks were cleaned", cleaned)
		}
		s.b.Discharge(s.l.Level, p3(0, 1, 0), nil)
		s.expect(p3(0, 1, 0), "copper_block")
		s.b.Discharge(s.l.Level, p3(0, 1, 6), nil)
		s.expect(p3(0, 1, 6), "waxed_oxidized_copper")
		s.run(10)
		s.expect(p3(2, 6, 2), "lightning_rod[powered=false]")
	})
}

func TestLightningLightsFires(t *testing.T) {
	s := newScene(t).floor()
	s.b.Scorch(s.l.Level, p3(3, 1, 3), 4, nil)
	s.expect(p3(3, 1, 3), "fire")
	s.rules["minecraft:fire_spread_radius_around_player"] = 0
	s.b.Scorch(s.l.Level, p3(13, 1, 13), 4, nil)
	s.expect(p3(13, 1, 13), "air")
}
