package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// decide changes some of the usual settings of a lab.
func (b *lab) decide(change func(*Settings)) {
	set := Usual()
	change(&set)
	b.env.Settings = func(*tick.Level) Settings { return set }
	b.Reconfigure()
}

func TestOwnersSetWhomZombiesInfect(t *testing.T) {
	const many = 100
	b := newPackLab(t, "26.4.1", &testSky{})
	z, _ := b.put("zombie", 3.5, 64, 0.5)
	for _, c := range []struct {
		difficulty  uint8
		share       float64
		least, most int
	}{{easy, 1, many, many}, {hard, 0, 0, 0}, {hard, 0.4, 20, 60}, {easy, -1, 0, 0}, {hard, -1, many, many}} {
		b.rules.difficulty = c.difficulty
		b.decide(func(set *Settings) { set.Infection = c.share })
		for range many {
			e, _ := b.put("villager", 0.5, 64, 0.5)
			b.undeadKill(e, z)
		}
		list := b.of("zombie_villager")
		if n := len(list); n < c.least || n > c.most {
			t.Errorf("%d of %d are infected with difficulty %d and a share of %v", n, many, c.difficulty, c.share)
		}
		for _, e := range list {
			b.exit(e, entity.Discarded)
		}
		b.pass(25)
	}
}

func TestOwnersSetWhoIsImmune(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		suffers := func(kind, effect string) bool {
			e, m := b.put(kind, 0.5, 64, 0.5)
			defer b.exit(e, entity.Discarded)
			id := b.data.ID(effectTypes, key.MC(effect))
			b.AddEffect(e, Effect{ID: id, Ticks: 100}, ByUnknown, nil)
			return m.Effect(id) > 0
		}
		for _, c := range []struct {
			kind, effect string
			weak         func(*Settings)
		}{
			{"wither_skeleton", "wither", func(set *Settings) { set.WeakBones = true }},
			{"spider", "poison", func(set *Settings) { set.WeakSpiders = true }},
			{"cave_spider", "poison", func(set *Settings) { set.WeakSpiders = true }},
		} {
			b.decide(func(*Settings) {})
			equal(t, v+": "+c.effect+" works on a "+c.kind, suffers(c.kind, c.effect), false)
			b.decide(c.weak)
			equal(t, v+": "+c.effect+" works on a "+c.kind+" with another setting", suffers(c.kind, c.effect), true)
		}
		equal(t, "poison works on a zombie", suffers("zombie", "poison"), false)
		equal(t, "wither works on a spider", suffers("spider", "wither"), true)
	}
}

func TestOwnersLetGolemsAppearAnywhere(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-20, 64, -20, 20, 64, 20, "oak_slab[type=bottom]")
	kind := b.Types.ID("minecraft:iron_golem")
	found := func() bool {
		for range 20 {
			if _, ok := b.golemPlace(b.rooms[0], geom.BlockPos{Y: 65}, kind); ok {
				return true
			}
		}
		return false
	}
	equal(t, "a golem on slabs", found(), false)
	b.decide(func(set *Settings) { set.LooseGolems = true })
	equal(t, "a golem on slabs with another setting", found(), true)
}

func TestOwnersSetWhereFishAppear(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(0, 20, 0, 8, 90, 8, "water")
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	for _, name := range []string{"cod", "squid", "dolphin", "pufferfish"} {
		appears := func() (at [4]bool) {
			for i, y := range [...]int32{30, 55, 63, 80} {
				at[i] = b.kinds[b.Types.ID(key.MC(name))].spawns(w, 1, geom.BlockPos{X: 4, Y: y, Z: 4})
			}
			return at
		}
		b.decide(func(*Settings) {})
		equal(t, name+" as usual", appears(), [4]bool{false, true, true, false})
		b.decide(func(set *Settings) { set.WaterLow, set.WaterHigh = 25, 60 })
		equal(t, name+" where the owner wants it", appears(), [4]bool{true, true, false, false})
	}
}

func TestCreepersLeaveTheirEffects(t *testing.T) {
	for _, v := range versions {
		for _, quiet := range []bool{false, true} {
			b := newPackLab(t, v, &testSky{})
			b.decide(func(set *Settings) { set.NoClouds = quiet })
			speed := b.data.ID(effectTypes, "minecraft:speed")
			explode := func(ails bool) []*entity.Entity {
				e, m := b.put("creeper", 0.5, 64, 0.5)
				if ails {
					b.AddEffect(e, Effect{ID: speed, Ticks: 400, Level: 1, Flags: Visible}, ByUnknown, nil)
				}
				explodes(b.Entities, e, m, &deed{})
				equal(t, "it is gone", alive(e), false)
				return b.of("area_effect_cloud")
			}
			equal(t, v+": clouds of a healthy one", len(explode(false)), 0)
			clouds := explode(true)
			if len(clouds) != map[bool]int{false: 1, true: 0}[quiet] {
				t.Fatalf("%s: %d clouds, quiet %v", v, len(clouds), quiet)
			}
			if quiet {
				continue
			}
			cow, m := b.put("cow", 0.5, 64, 0.5)
			b.pass(cloudWaits + 2*cloudEvery)
			equal(t, "level of a cow in the cloud", m.Effect(speed), int32(2))
			c, _ := b.Save(clouds[0]).Compound("potion_contents")
			if list, _ := c.List("custom_effects"); list.Len() != 1 {
				t.Errorf("%s: saved with %v", v, c)
			}
			b.exit(cow, entity.Discarded)
			b.pass(creeperLasts + cloudWaits)
			equal(t, "clouds after a while", len(b.of("area_effect_cloud")), 0)
		}
	}
}

func TestParrotsHoldOn(t *testing.T) {
	for _, x := range []struct {
		name  string
		does  func(b *lab, p *Player)
		stays bool
	}{
		{"a fall", func(_ *lab, p *Player) { p.Fallen = 10 }, true},
		{"water", func(b *lab, _ *Player) { b.blocks.Put(0, 64, 0, "water") }, true},
		{"flying", func(b *lab, p *Player) {
			b.SetMode(p, Creative)
			p.Abilities.Flying = true
		}, true},
		{"crouching", func(b *lab, p *Player) { p.SetFlag(b.known.flags, flagSneaking, true) }, false},
		{"death", func(b *lab, p *Player) { b.Kill(p.Entity) }, false},
		{"watching", func(b *lab, p *Player) { b.SetMode(p, Spectator) }, false},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.decide(func(set *Settings) { set.FastParrots = true })
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.perch(p, 2)
		b.pass(shoulderRests)
		x.does(b, p)
		b.tickPlayers(nil)
		b.tickShoulders(nil)
		_, taken := b.shoulders(p)
		equal(t, "stays with "+x.name, taken == 1, x.stays)
		equal(t, "may come with "+x.name, b.shoulderBears(b.rooms[0], p), x.name == "a fall")
	}
}
