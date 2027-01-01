package entities

import (
	"slices"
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
		b.tickPlayers(&tick.Tick{})
		b.tickShoulders(nil)
		_, taken := b.shoulders(p)
		equal(t, "stays with "+x.name, taken == 1, x.stays)
		equal(t, "may come with "+x.name, b.shoulderBears(b.rooms[0], p), x.name == "a fall")
	}
}

func TestOwnersSetHowLongFishTake(t *testing.T) {
	b, _, p, _ := pond(t, "26.4.1")
	b.decide(func(set *Settings) { set.BiteLeast, set.BiteMost = 1000, 1010 })
	b.UseItem(p, false)
	_, h := b.bobber(p)
	b.until("the bobber waits", 100, func() bool { return h.phase == waiting && h.left > 0 })
	if h.left < 990 || h.left > 1010 {
		t.Errorf("a fish comes after %d ticks", h.left)
	}
}

func TestOwnersSetWhetherShotsGetTheSpeedOfWhoShoots(t *testing.T) {
	for _, loose := range []bool{false, true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.decide(func(set *Settings) { set.LooseShots = loose })
		e, _ := b.put("cow", 0.5, 70, 0.5)
		e.Body.Vel = geom.Vec3{X: 3}
		shot := b.ShootFrom(e, Shot{Kind: b.Types.ID("minecraft:snowball"), Force: 1}, 0)
		if fast := shot.Body.Vel.X > 2; fast == loose {
			t.Errorf("without the speed: %v, it flies with %v", loose, shot.Body.Vel)
		}
	}
}

func TestOwnersSetThePaceOfSmallZombies(t *testing.T) {
	for _, more := range []float64{0, 0.5, 2} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.decide(func(set *Settings) { set.BabySpeed = more })
		pace := func(kind string) float64 {
			e, m := b.put(kind, 0.5, 64, 0.5)
			usual := m.Value(b.known.speed)
			b.SetGrowth(e, -1000)
			b.hurries(m, b.rooms[0])
			return m.Value(b.known.speed) / usual
		}
		near(t, "zombie", pace("zombie"), 1+more)
		near(t, "husk", pace("husk"), 1+more)
		near(t, "piglin", pace("piglin"), 1+piglinBabySpeed)
	}
}

func TestOwnersSetHowOftenHorsesAreTraps(t *testing.T) {
	for odds, least := range map[float64]int{0: 0, 1: 20} {
		b := newPackLab(t, "26.4.1", &testSky{darkness: night})
		b.rules.difficulty = hard
		b.SetFeeling(&struckGround{})
		b.decide(func(set *Settings) { set.TrapOdds = odds })
		for range 20 {
			b.Thunder(b.level, geom.BlockPos{Y: 64}, false)
		}
		if n := len(b.byClass("SkeletonHorse")); n != least {
			t.Errorf("%d horses with odds of %v, want %d", n, odds, least)
		}
	}
}

func TestOwnersSetHowOftenPaintingsLookForTheirWall(t *testing.T) {
	for _, every := range []int32{4, 100} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.decide(func(set *Settings) { set.HangingCheck = every })
		b.place(0, 64, 0, 0, 64, 0, "stone")
		e := b.frame(t, "item_frame", geom.BlockPos{X: 0, Y: 64, Z: 1}, geom.South)
		b.pass(int(2 * every))
		equal(t, "it hangs", alive(e), true)
		b.blocks.Put(0, 64, 0, "air")
		if n := b.until("it falls", 200, func() bool { return !alive(e) }); n > int(every)+1 {
			t.Errorf("it falls after %d ticks, want %d at most", n, every)
		}
	}
}

func TestOwnersKeepPricesFromFalling(t *testing.T) {
	for kind, want := range map[bool]int32{false: -14, true: 0} {
		b := newPackLab(t, "26.4.1", &testSky{day: 50000})
		b.decide(func(set *Settings) { set.KindTraders = kind })
		e, m, x := b.villager(0.5, 0.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
		b.stock(e, x, 1)
		for i := range x.Trader.Offers {
			x.Trader.Offers[i].Uses, x.Trader.Offers[i].MaxUses, x.Trader.Offers[i].Demand = 1, 16, 0
		}
		fillsUp(b.Entities, e, m, &deed{})
		equal(t, "demand of what nobody buys", x.Trader.Offers[0].Demand, want)
		equal(t, "uses", x.Trader.Offers[0].Uses, 0)
	}
}

func TestOwnersSetTheLightForMonsters(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{darkness: night})
	b.visitorRoof(64)
	b.look(b.rooms[0])
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	appears := func() bool {
		for n := range 200 {
			d := dice(n)
			if w.gloomy(&d, geom.BlockPos{X: 4, Y: 64, Z: 4}) {
				return true
			}
		}
		return false
	}
	b.visitorLamps(5)
	equal(t, "monsters beside a lamp", appears(), false)
	b.decide(func(set *Settings) { set.SpawnLight = 7 })
	equal(t, "monsters beside a lamp where the owner lets them", appears(), true)
	b.visitorLamps(9)
	equal(t, "monsters beside a bright lamp", appears(), false)
}

func TestOwnersChooseTheChunksOfSlimes(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	where := func(salt int64) (list []geom.ChunkPos) {
		b.decide(func(set *Settings) { set.Slimes.Salt = salt })
		for x := range int32(40) {
			for z := range int32(40) {
				if p := (geom.ChunkPos{X: x, Z: z}); b.Slimes(b.level, p) {
					list = append(list, p)
				}
			}
		}
		return list
	}
	usual, other := where(slimeSalt), where(5)
	if len(usual) < 100 || len(other) < 100 || len(usual) > 220 || slices.Equal(usual, other) {
		t.Errorf("%d usual chunks and %d with another seed", len(usual), len(other))
	}
}

func TestOwnersTakeTheHarmOutOfTheVoid(t *testing.T) {
	for _, harm := range []float32{4, 0} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.decide(func(set *Settings) { set.VoidDamage = harm })
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 0.5, 64, 0.5)
		for _, e := range []*entity.Entity{p.Entity, cow} {
			b.setPlace(e, geom.Vec3{X: 0.5, Y: -400, Z: 0.5}, geom.Rot{})
		}
		b.pass(5)
		equal(t, "a player is hurt", p.Health < 20, harm > 0)
		equal(t, "a cow is hurt", LivingOf(cow).Health < 10, harm > 0)
		_, voids := b.Void(b.level, -400)
		equal(t, "others are hurt", voids, harm > 0)
	}
}
