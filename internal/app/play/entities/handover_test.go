package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// rewrites does what a plugin does that stores a value on a being, or takes something from its data.
func (b *lab) rewrites(e *entity.Entity, without ...string) *Mob {
	b.t.Helper()
	c := b.Save(e)
	for _, name := range without {
		c.Delete(name)
	}
	if err := b.Rewrite(e, c); err != nil {
		b.t.Fatal(err)
	}
	return e.Logic.(*Mob)
}

func TestRewrittenWitchesDrinkUp(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		e, m := b.put("witch", 12.5, 64, 2.5)
		usual := m.Value(b.known.speed)
		witchDrinks(b.Entities, e, m, &deed{name: "minecraft:healing"})
		b.pass(witchGulp / 2)
		m = b.rewrites(e)
		equal(t, "ticks until the bottle is empty", b.until("it has drunk", witchGulp, func() bool { return m.Gear[MainHand].Count == 0 }), witchGulp-witchGulp/2)
		near(t, "speed", m.Value(b.known.speed), usual)
		equal(t, "shown to drink", b.metaOf(e, "Witch", "DATA_USING_ITEM"), any(false))
	})
}

func TestRewrittenPiglinsCalmDown(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.env.Clock = func(*tick.Level) int64 { return 1000 + int64(b.clock) }
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		usual := m.Value(b.known.speed)
		b.netherHits(p.Entity, e, 1)
		b.until("it is faster", 10, func() bool { return m.Value(b.known.speed) > usual })
		b.exit(p.Entity, entity.Unloaded)
		b.until("it loses its target", 10, func() bool { return m.mind.target == 0 })
		m = b.rewrites(e)
		b.pass(4)
		near(t, "speed while it is angry", m.Value(b.known.speed), usual+deadPiglinHurry.Amount)
		m = b.rewrites(e, "anger_end_time", "angry_at")
		b.pass(4)
		near(t, "speed of one that a plugin has calmed", m.Value(b.known.speed), usual)
	})
}

func TestRewrittenGhastsCloseTheirMouth(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 20.5)
		e, _ := b.put("ghast", 0.5, 70, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		shown := func() bool { return b.metaOf(e, "Ghast", "DATA_IS_CHARGING") == any(true) }
		b.until("it opens its mouth", 60, shown)
		b.rewrites(e)
		equal(t, "goes on", shown(), true)
		b.SetMode(p, Creative)
		b.pass(4)
		equal(t, "open without a target", shown(), false)
	})
}

func TestRewrittenVexesStopCharging(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("vex", 12.5, 66, 0.5)
		m.Nature.(*Vex).Home = &geom.BlockPos{X: 6, Y: 68}
		flag := b.Types.Of(e.Type, "Vex", "DATA_FLAGS_ID")
		b.until("it charges", 2000, func() bool { return e.Flag(flag, vexCharging) })
		b.rewrites(e)
		b.pass(1)
		equal(t, "goes on", e.Flag(flag, vexCharging), true)
		b.SetMode(p, Creative)
		b.pass(4)
		equal(t, "charges without a target", e.Flag(flag, vexCharging), false)
	})
}

// TestRewrittenMobsStopToo has beings that show how they get on, and stop after a rewrite.
func TestRewrittenMobsStopToo(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, starts := range map[string]func(e *entity.Entity, m *Mob){
			"cat":    func(e *entity.Entity, m *Mob) { stalkShows(b.Entities, e, m, &deed{n: float32(stalkRuns)}) },
			"ocelot": func(e *entity.Entity, m *Mob) { stalkShows(b.Entities, e, m, &deed{n: float32(stalkRuns)}) },
			"drowned": func(e *entity.Entity, m *Mob) {
				m.Nature.(*drownedLife).swims = true
				drownedStretches(b.Entities, e, m, nil)
			},
			"spider": func(e *entity.Entity, m *Mob) {
				m.clings = true
				climbs(b.Entities, e, m, nil)
			},
		} {
			e, m := b.put(name, 0.5, 64, 0.5)
			m.wantsNothing()
			looks := func() [3]bool {
				return [3]bool{e.Flag(b.known.flags, flagSprinting|flagSwimming), e.Body.Pose != b.known.standing, e.Flag(b.known.climbing, 1)}
			}
			before := looks()
			starts(e, m)
			equal(t, name+" shows it", looks() != before, true)
			b.rewrites(e).wantsNothing()
			b.pass(4)
			equal(t, name+" afterwards", looks(), before)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestRewrittenTradersKeepTheirPrices(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		b.env.Shops = &testShop{}
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, x := b.gossiper(0.5, 0.5)
		x.notes(p.UUID, hasTraded, 25)
		after := int32(0)
		if b.data.Version.Protocol >= pricesStay {
			after = -5
		}
		for range 4 {
			equal(t, "opens", b.Interact(p, e, Touch{}), true)
			equal(t, "discount", villagerIn(e).Trader.Offers[0].Discount, int32(-5))
			x = b.rewrites(e).Nature.(*Villager)
			b.EndTrade(p, e)
			equal(t, "discount afterwards", x.Trader.Offers[0].Discount, after)
			equal(t, "ticks until it may learn", x.wait, learnPause)
		}
	})
}

func TestRewrittenCreepersBurnOn(t *testing.T) {
	x := &pestMeddler{}
	b := newMeadow(t, func(e *Env) { e.Blasts, e.Listener = &testBlasts{}, x })
	b.join("Anna", 0.5, 64, 0.5)
	hissing := func() (*entity.Entity, *Creeper) {
		e, m := b.put("creeper", 2.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		b.until("it hisses", 300, func() bool { return m.Nature.(*Creeper).Swell > 0 })
		return e, m.Nature.(*Creeper)
	}
	fuse := func(change bool) int {
		e, _ := hissing()
		return b.until("it explodes", 2*creeperFuse, func() bool {
			if alive(e) && change {
				b.rewrites(e)
				equal(t, "shown to swell", e.Meta[b.known.swelling], any(int32(1)))
			}
			return !alive(e)
		})
	}
	equal(t, "ticks of a fuse while plugins change something in each of them", fuse(true), fuse(false))

	e, was := hissing()
	was.skulled = true
	equal(t, "has made somebody leave a head", b.rewrites(e).Nature.(*Creeper).skulled, true)
	x.asked, x.does = 0, func(e *entity.Entity) bool { b.rewrites(e); return false }
	b.until("it wants to explode", 2*creeperFuse, func() bool { return x.asked > 0 })
	b.pass(creeperFuse / 2)
	equal(t, "explosions of one that a plugin has refused and changed", x.asked, 1)
	now := e.Logic.(*Mob).Nature.(*Creeper).Swell
	equal(t, "its fuse begins anew", now > 0 && now <= creeperFuse/2, true)
}

func TestRewrittenMobsStillBringOthers(t *testing.T) {
	b := newMeadow(t, nil)
	zombie := *b.kinds[b.Types.ID("minecraft:zombie")]
	turning := func() *Turning { return newTurning(false, "FrostbiteConversionTime") }
	for what, c := range map[string]struct {
		was, fresh nature
		brings     func(nature) bool
	}{
		"husk":         {&Husk{Turning: turning(), brings: true}, &Husk{Turning: turning()}, func(x nature) bool { return x.(*Husk).brings }},
		"drowned":      {&drownedLife{Turning: turning(), rides: true}, &drownedLife{Turning: turning()}, func(x nature) bool { return x.(*drownedLife).rides }},
		"strider":      {&Strider{brings: striderBringsBaby}, &Strider{}, func(x nature) bool { return x.(*Strider).brings != nil }},
		"cold strider": {&Strider{cold: true}, &Strider{}, func(x nature) bool { return x.(*Strider).cold }},
	} {
		k := zombie
		k.nature = func() nature { return c.fresh }
		b.teach("zombie", &k)
		e, m := b.put("zombie", 0.5, 64, 0.5)
		m.Nature = c.was
		equal(t, what+" goes on", c.brings(b.rewrites(e).Nature), true)
		b.exit(e, entity.Discarded)
	}
	b.teach("zombie", &zombie)

	// A plugin that changes whoever is about to appear.
	b.env.Listener = &jockeyJudge{meets: func(e *entity.Entity) { b.rewrites(e) }}
	b.teach("horse", zombieHorseKind())
	b.join("Anna", 0.5, 64, 20.5)
	horse := b.Spawn(b.level, b.Types.ID("minecraft:horse"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
	b.pass(3)
	riders := b.of("zombie")
	equal(t, "zombies that came with a zombie horse", len(riders), 1)
	equal(t, "ride on it", len(riders) == 1 && riders[0].Vehicle == horse.ID, true)
}
