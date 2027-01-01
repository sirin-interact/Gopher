package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestEyeblossomsFollowTheNight(t *testing.T) {
	whereKnown(t, "minecraft:open_eyeblossom", func(t *testing.T, s *scene) {
		s.fill(p3(-5, 0, -5), p3(5, 0, 5), "dirt")
		s.put(p3(0, 1, 0), "closed_eyeblossom")
		s.put(p3(2, 1, 0), "closed_eyeblossom")
		randomBlossom(s.l, p3(0, 1, 0), s.l.get(p3(0, 1, 0)))
		s.expect(p3(0, 1, 0), "closed_eyeblossom")
		s.sky.time = 14000
		randomBlossom(s.l, p3(0, 1, 0), s.l.get(p3(0, 1, 0)))
		s.expect(p3(0, 1, 0), "open_eyeblossom")
		s.expect(p3(2, 1, 0), "closed_eyeblossom")
		s.run(20)
		s.expect(p3(2, 1, 0), "open_eyeblossom")
		s.sky.time = 24000
		randomBlossom(s.l, p3(2, 1, 0), s.l.get(p3(2, 1, 0)))
		s.run(20)
		s.expect(p3(0, 1, 0), "closed_eyeblossom")
	})
}

func TestWitherRosesHurt(t *testing.T) {
	whereKnown(t, "minecraft:wither_rose", func(t *testing.T, s *scene) {
		s.fill(p3(0, 0, 0), p3(0, 0, 0), "dirt")
		s.put(p3(0, 1, 0), "wither_rose")
		s.b.Inside(s.l.Level, s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5}))
		if len(s.crowd.ailing) != 1 || s.crowd.ailing[0] != "minecraft:wither" {
			t.Errorf("the rose causes %v", s.crowd.ailing)
		}
	})
}

func TestDragonEggsTeleport(t *testing.T) {
	whereKnown(t, "minecraft:dragon_egg", func(t *testing.T, s *scene) {
		_, shown := s.b.data.LevelEvents["PARTICLES_DRAGON_EGG_TELEPORT"]
		at, floating := p3(0, 1, 0), 0
		for range 30 {
			s.raw(at, "dragon_egg")
			s.news.happens = nil
			s.l.teleportEgg(at, s.l.get(at))
			var eggs []pos
			for x := int32(-16); x <= 16; x++ {
				for y := int32(-8); y <= 9; y++ {
					for z := int32(-16); z <= 16; z++ {
						if s.name(p3(x, y, z)) == "dragon_egg" {
							eggs = append(eggs, p3(x, y, z))
						}
					}
				}
			}
			if len(eggs) != 1 || eggs[0] == at {
				t.Fatalf("eggs at %v", eggs)
			}
			to := eggs[0]
			if s.l.air(block.Next(to, geom.Down)) {
				floating++
			}
			if events := s.news.happens; len(events) == 1 != shown || shown && (events[0].Pos != at || events[0].Data != (to.X+16)<<16|(to.Y+7)<<8|(to.Z+16)) {
				t.Errorf("on the way to %v: %+v", to, events)
			}
			s.raw(to, "air")
		}
		if old := s.b.data.ID("minecraft:item", "minecraft:golden_dandelion") == registry.None; floating > 0 != old {
			t.Errorf("%d of 30 eggs have nothing below them", floating)
		}
	})
}

func TestEggsHatch(t *testing.T) {
	whereKnown(t, "minecraft:sniffer_egg", func(t *testing.T, s *scene) {
		s.put(p3(0, 1, 0), "sniffer_egg")
		s.until(int(Usual().Hatch)+3*snifferLate, "a sniffer", func() bool { return len(s.crowd.hatched) > 0 })
		if s.expect(p3(0, 1, 0), "air"); s.crowd.hatched[0] != "minecraft:sniffer" {
			t.Errorf("%v hatches", s.crowd.hatched)
		}
	})
	whereKnown(t, "minecraft:frogspawn", func(t *testing.T, s *scene) {
		s.raw(p3(0, 0, 0), "water")
		s.put(p3(0, 1, 0), "frogspawn")
		s.until(spawnMost, "tadpoles", func() bool { return len(s.crowd.hatched) > 0 })
		if n := len(s.crowd.hatched); n < 2 || n > mostTadpoles || s.crowd.hatched[0] != "minecraft:tadpole" {
			t.Errorf("%v hatch", s.crowd.hatched)
		}
	})
	whereKnown(t, "minecraft:dried_ghast", func(t *testing.T, s *scene) {
		at := p3(0, 1, 0)
		chance := func() { s.l.kind(s.l.get(at)).random(s.l, at, s.l.get(at)) }
		s.put(at, "dried_ghast[waterlogged=false]")
		chance()
		s.run(ghastStage + 1)
		s.expect(at, "dried_ghast[hydration=0]")
		s.put(at, "dried_ghast[waterlogged=true]")
		for n := range ghastWet + 1 {
			s.run(ghastStage + 1)
			s.expect(at, fmt.Sprintf("dried_ghast[hydration=%d]", n)) // nothing happens before a random tick
			chance()
			s.run(ghastStage - 1)
			chance()
			s.expect(at, fmt.Sprintf("dried_ghast[hydration=%d]", n))
			s.run(1)
		}
		if len(s.crowd.hatched) != 1 || s.crowd.hatched[0] != "minecraft:happy_ghast" {
			t.Errorf("%v hatches", s.crowd.hatched)
		}
		if id := s.b.data.ID("minecraft:sound_event", "minecraft:entity.ghastling.spawn"); id != registry.None && !slices.Contains(s.news.sounds, id) {
			t.Error("nobody hears the ghastling")
		}
	})
}

func TestDriedGhastsCanBeHeard(t *testing.T) {
	whereKnown(t, "minecraft:dried_ghast", func(t *testing.T, s *scene) {
		placed, enjoys := s.b.soundNamed("minecraft:block.dried_ghast.place"), s.b.soundNamed("minecraft:block.dried_ghast.place_in_water")
		hear := func(what string, want ...registry.ID) {
			t.Helper()
			heard := slices.DeleteFunc(s.news.sounds, func(id registry.ID) bool { return id != placed && id != enjoys })
			if !slices.Equal(heard, want) {
				t.Errorf("%s is heard as %v, not as %v", what, heard, want)
			}
			s.news.sounds = nil
		}
		p := s.player()
		p.stand(0.5, 1, 0.5, 0, 60)
		p.hold("dried_ghast", 9)
		p.click(p3(3, 0, 2), geom.Up)
		s.expect(p3(3, 1, 2), "dried_ghast[waterlogged=false]")
		hear("one on land", placed)
		s.raw(p3(0, 1, 2), "water")
		p.click(p3(0, 0, 2), geom.Up)
		s.expect(p3(0, 1, 2), "dried_ghast[waterlogged=true]")
		hear("one in water", enjoys)
		s.put(p3(-3, 1, 2), "dried_ghast[waterlogged=true]")
		hear("one of a command")
		s.l.pourInto(p3(3, 1, 2), s.state("water"), 0, nil, nil)
		s.expect(p3(3, 1, 2), "dried_ghast[waterlogged=true]")
		hear("a bucket", enjoys)
		s.fill(p3(-7, 1, -3), p3(-3, 1, -1), "stone")
		s.put(p3(-5, 1, -2), "dried_ghast[waterlogged=false]")
		s.put(p3(-6, 1, -2), "water")
		s.put(p3(-4, 1, -2), "water")
		s.run(20)
		s.expect(p3(-5, 1, -2), "dried_ghast[waterlogged=true]")
		hear("a spring", enjoys)
	})
}

func TestBoneMealOnSmallPlants(t *testing.T) {
	whereKnown(t, "minecraft:firefly_bush", func(t *testing.T, s *scene) {
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		s.fill(p3(-3, 0, -3), p3(3, 0, 3), "dirt")
		count := func(name string) (n int) {
			for _, at := range []pos{p3(0, 1, 0), p3(1, 1, 0), p3(-1, 1, 0), p3(0, 1, 1), p3(0, 1, -1)} {
				if s.name(at) == name {
					n++
				}
			}
			return n
		}
		s.put(p3(0, 1, 0), "firefly_bush")
		p.hold("bone_meal", 9)
		p.click(p3(0, 1, 0), geom.Up)
		if n := count("firefly_bush"); n != 2 {
			t.Errorf("%d bushes", n)
		}
		s.fill(p3(-1, 1, -1), p3(1, 1, 1), "air")
		s.put(p3(0, 1, 0), "short_dry_grass")
		p.click(p3(0, 1, 0), geom.Up)
		s.expect(p3(0, 1, 0), "tall_dry_grass")
		p.click(p3(0, 1, 0), geom.Up)
		if n := count("short_dry_grass"); n != 1 {
			t.Errorf("%d short grasses", n)
		}
	})
	whereKnown(t, "minecraft:small_dripleaf", func(t *testing.T, s *scene) {
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		ground := "clay"
		if s.data.Version.Name == "test" {
			ground = "dirt"
		}
		s.fill(p3(0, 0, 0), p3(0, 0, 0), ground)
		s.raw(p3(0, 1, 0), "small_dripleaf[facing=west,half=lower]")
		s.raw(p3(0, 2, 0), "small_dripleaf[facing=west,half=upper]")
		p.hold("bone_meal", 1)
		p.click(p3(0, 2, 0), geom.North)
		s.expect(p3(0, 1, 0), "big_dripleaf_stem[facing=west]")
		if name := s.name(p3(0, 2, 0)); name != "big_dripleaf" && name != "big_dripleaf_stem" {
			t.Errorf("%s is above", name)
		}
	})
	whereKnown(t, "minecraft:glow_lichen", func(t *testing.T, s *scene) {
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		s.put(p3(0, 1, 0), "glow_lichen[down=true]")
		p.hold("bone_meal", 2)
		p.click(p3(0, 1, 0), geom.North)
		n := 0
		for _, at := range []pos{p3(1, 1, 0), p3(-1, 1, 0), p3(0, 1, 1), p3(0, 1, -1)} {
			if s.name(at) == "glow_lichen" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("the lichen spreads to %d places", n)
		}
	})
}

func TestRainFillsCauldrons(t *testing.T) {
	whereKnown(t, "minecraft:cauldron", func(t *testing.T, s *scene) {
		s.put(p3(0, 1, 0), "cauldron")
		s.sky.rain = true
		for range 2000 {
			s.l.fillFromSky(p3(0, 1, 0), false)
		}
		s.expect(p3(0, 1, 0), "water_cauldron[level=3]")
		if s.data.Version.Name == "test" {
			return
		}
		s.put(p3(0, 1, 0), "cauldron")
		for range 2000 {
			s.l.fillFromSky(p3(0, 1, 0), true)
		}
		s.expect(p3(0, 1, 0), "powder_snow_cauldron[level=3]")
	})
}
