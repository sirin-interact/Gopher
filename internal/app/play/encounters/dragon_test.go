package encounters

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// eachDragonLand runs a script in the End of every version, where no fight brings a dragon of its own.
func eachDragonLand(t *testing.T, script func(b *lab)) {
	eachVersionIn(t, theEnd, func(b *lab) {
		b.land.fight, b.from.broken = nil, map[key.Key]error{fightFile: errors.New("no fight")}
		script(b)
	})
}

// dragonIn brings a dragon that is in a phase, and that everybody knows. more is what else is said about it.
func dragonIn(b *lab, phase int32, at geom.Vec3, more string) *entity.Entity {
	b.t.Helper()
	e := b.summon("ender_dragon", at, fmt.Sprintf("{DragonPhase:%d%s}", phase, more))
	b.pass(1)
	return e
}

// onlyDragon returns the dragon that is there after a restart.
func onlyDragon(b *lab) *entity.Entity {
	b.t.Helper()
	list := b.all("ender_dragon")
	if len(list) != 1 {
		b.t.Fatalf("%d dragons", len(list))
	}
	return list[0]
}

func dragonHealth(e *entity.Entity) float32 { return entities.LivingOf(e).Health }

func dragonDamage(b *lab, name string, by, direct *entity.Entity) entities.Source {
	return entities.Source{Type: b.ents.Damage(key.MC(name)).Type, By: by, Direct: direct}
}

// dragonOfFight does something while a dragon is the one of a fight.
func dragonOfFight(b *lab, e *entity.Entity, act func()) {
	was := b.land.fight
	b.land.fight = &fight{dragon: e.UUID}
	act()
	b.land.fight = was
}

// dragonCried reports whether a sound is as loud as a dragon that dies, and one of a hostile being.
func dragonCried(n news) bool {
	x := n.message.(*out.Sound)
	return x.Volume == 5 && x.Source == hostile
}

func dragonNear(x, y float32) bool { return math.Abs(float64(x-y)) < 0.01 }

func TestDragonCut(t *testing.T) {
	for _, c := range []struct{ points, want float32 }{{0, 0}, {0.5, 0.625}, {1, 1.25}, {7, 2.75}, {796, 200}} {
		if got := dragonCut(c.points); got != c.want {
			t.Errorf("of %v points %v are left", c.points, got)
		}
	}
}

func TestDragonsAreHurtByFew(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		cow := b.summon("cow", at(20, 64, 0), "{NoAI:1b}")
		neck := float32(3)
		if b.s.known.wholeNeck {
			neck = 8
		}
		for _, c := range []struct {
			what string
			src  entities.Source
			part int // -1 for none
			hit  float32
			want float32
		}{
			{"a blow on the head", dragonDamage(b, "player_attack", p.Entity, nil), dragonHead, 8, 8},
			{"a blow on the neck", dragonDamage(b, "player_attack", p.Entity, nil), dragonNeck, 8, neck},
			{"a blow on a wing", dragonDamage(b, "player_attack", p.Entity, nil), dragonWing, 8, 3},
			{"half a point", dragonDamage(b, "player_attack", p.Entity, nil), dragonBody, 0.5, 0.625},
			{"nothing", dragonDamage(b, "player_attack", p.Entity, nil), dragonBody, 0, 0},
			{"magic of a player", dragonDamage(b, "indirect_magic", p.Entity, nil), -1, 8, 3},
			{"an explosion", dragonDamage(b, "explosion", nil, nil), -1, 8, 3},
			{"an explosion of a player", dragonDamage(b, "player_explosion", p.Entity, nil), -1, 8, 3},
			{"a cow", dragonDamage(b, "mob_attack", cow, nil), -1, 8, 0},
			{"a fall", dragonDamage(b, "fall", nil, nil), -1, 8, 0},
			{"magic", dragonDamage(b, "magic", nil, nil), -1, 8, 0},
			{"lightning", dragonDamage(b, "lightning_bolt", nil, nil), -1, 8, 0},
			{"the void", dragonDamage(b, "out_of_world", nil, nil), -1, 8, 0},
			{"a command", dragonDamage(b, "generic_kill", nil, nil), -1, 8, 0},
		} {
			e := dragonIn(b, dragonHovers, at(0.5, 90, 0.5), "")
			if c.part >= 0 {
				b.s.aim = aim{dragon: e.ID, part: c.part}
			}
			b.ears.calls = nil
			hurt := b.ents.Hurt(e, c.src, c.hit)
			if b.s.aim = (aim{}); hurt != (c.want > 0) || !dragonNear(200-dragonHealth(e), c.want) || b.ears.count("Hurting ender_dragon") != min(1, int(math.Ceil(float64(c.want)))) {
				b.t.Errorf("%s: %t, it loses %v of %v, asked %v", c.what, hurt, 200-dragonHealth(e), c.want, b.ears.calls)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// A harder hit in the pause of another one adds only what it is more.
func TestDragonHitsInAPause(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p, r := b.join("Anna", at(0.5, 64, 0.5)), rand.New(rand.NewPCG(1, 2))
		src := dragonDamage(b, "player_attack", p.Entity, nil)
		b.news = nil
		for range 20 {
			e := dragonIn(b, dragonHovers, at(0.5, 90, 0.5), "")
			most := float32(0)
			for range 5 {
				points := r.Float32() * 40
				most = max(most, points)
				b.s.aim = aim{dragon: e.ID, part: dragonBody}
				b.ents.Hurt(e, src, points)
				b.s.aim = aim{}
			}
			if !dragonNear(200-dragonHealth(e), dragonCut(most)) {
				b.t.Errorf("hits up to %v take %v", most, 200-dragonHealth(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
		if n := len(b.sounds("entity.ender_dragon.hurt")); n != 20 {
			b.t.Errorf("20 dragons cry %d times", n)
		}
	})
}

// Old clients know nothing of the parts, so the closest one counts. What plugins do in the name of a player hits the body, wherever that one is.
func TestDragonHitsWithoutAPart(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		p.Abilities.Invulnerable = true
		e := dragonIn(b, dragonHovers, at(0.5, 64, 0.5), ",NoAI:1b")
		mob := e.Logic.(*entities.Mob)
		x, z := dragonAhead(e.Body.Rot.Yaw)
		neck := dragonCut(1)
		if b.s.known.wholeNeck {
			neck = 1
		}
		for _, c := range []struct {
			what string
			at   geom.Vec3
			want float32 // of a blow of 1 point
		}{
			{"in front of the head, which is in the neck", at(0.5+9*x, 64, 0.5+9*z), neck},
			{"behind the tail", at(0.5-9*x, 64, 0.5-9*z), dragonCut(1)},
			{"in its box, but far from all parts", at(0.5+8*x+8*z, 71, 0.5+8*z-8*x), 0},
			{"far away", at(0.5+60*x, 64, 0.5+60*z), 0},
		} {
			b.pass(20) // until a blow has all of its strength
			for how, want := range map[string]float32{"a blow": c.want, "a plugin": dragonCut(8)} {
				b.carry(p, b.land, c.at)
				mob.SetPause(0)
				mob.Parts = nil // as after a command has changed it
				b.ents.SetHealth(e, 200)
				if how == "a blow" {
					b.ents.Attack(p, e)
				} else {
					b.hit(p, e, 8)
				}
				if got := 200 - dragonHealth(e); !dragonNear(got, want) {
					b.t.Errorf("%s of who is %s does %v instead of %v", how, c.what, got, want)
				}
			}
		}

		// Damage of an explosion that names no part counts for the body, whoever stands at the head and whatever has hit it before.
		b.carry(p, b.land, at(0.5+9*x, 64, 0.5+9*z))
		mob.SetPause(0)
		b.ents.SetHealth(e, 200)
		b.s.aim = aim{dragon: e.ID, part: dragonHead, direct: b.shoot(nil, at(60, 64, 60), at(0, 1, 0), 1)}
		if b.ents.Hurt(e, dragonDamage(b, "player_explosion", p.Entity, nil), 8); !dragonNear(dragonHealth(e), 197) {
			b.t.Errorf("an explosion leaves %v", dragonHealth(e))
		}
	})
}

// A bed beside the head is the quick way to kill a dragon.
func TestExplosionsHitPartsOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e := dragonIn(b, dragonLooks, b.s.dragonLanding(b.land), ",NoAI:1b")
		x, z := dragonAhead(e.Body.Rot.Yaw)
		for _, c := range []struct {
			what      string
			ahead, up float64
			away      float64 // to the middle of the lower side of the part
			whole     bool
		}{{"at the head", 8, 1.5, math.Sqrt(2.5), true}, {"behind the tail", -8, 1.5, math.Sqrt(4.25), false}, {"far above", 0, 17, 10, false}} {
			entities.LivingOf(e).SetPause(0)
			b.ents.SetHealth(e, 200)
			force := 1 - c.away/10
			want := float32((force*force + force) / 2 * 70)
			if want > 0 {
				want++
			}
			if !c.whole {
				want = dragonCut(want)
			}
			b.blocks.Explode(b.land.Level, blocks.Explosion{At: plus(e.Body.Pos, at(c.ahead*x, c.up, c.ahead*z)), Power: 5, Spares: true, Block: b.state("red_bed")})
			if lost := 200 - dragonHealth(e); !dragonNear(lost, want) {
				b.t.Errorf("an explosion %s takes %v instead of %v", c.what, lost, want)
			}
		}
		// A gust does not hurt it, and neither does what is too far away.
		for _, c := range []blocks.Explosion{{At: at(8*x, 1.5, 8*z), Power: 5, Gust: 1}, {At: at(10*x, 1.5, 10*z), Power: 1, Spares: true}} {
			entities.LivingOf(e).SetPause(0)
			b.ents.SetHealth(e, 200)
			c.At = plus(e.Body.Pos, c.At)
			if b.blocks.Explode(b.land.Level, c); dragonHealth(e) != 200 {
				b.t.Errorf("%+v leaves %v", c, dragonHealth(e))
			}
		}

		// The next damage has nothing to do with the part that a small one has hit.
		b.blocks.Explode(b.land.Level, blocks.Explosion{At: plus(e.Body.Pos, at(8*x, 1.5, 8*z)), Power: 1, Spares: true})
		entities.LivingOf(e).SetPause(0)
		b.ents.SetHealth(e, 200)
		if b.ents.Hurt(e, b.ents.Damage("minecraft:explosion"), 8); !dragonNear(dragonHealth(e), 197) {
			b.t.Errorf("after an explosion at the head 8 points leave %v", dragonHealth(e))
		}
	})
}

func TestDragonsOnTheirPerch(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 20.5))
		for phase, bounces := range map[int32]bool{dragonLooks: true, dragonBreathes: true, dragonRoars: true, dragonHovers: false, dragonLands: false} {
			e := dragonIn(b, phase, b.s.dragonLanding(b.land), ",NoAI:1b")
			for _, name := range []string{"arrow", "trident", "wind_charge", "snowball"} {
				kind, bounces := name, bounces
				if name == "snowball" {
					kind, bounces = "thrown", bounces && b.s.known.sparesPerched != nil
				}
				e.Logic.(*entities.Mob).SetPause(0)
				b.ents.SetHealth(e, 200)
				x := b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.types.ID(key.MC(name)), By: p.Entity, At: at(0.5, 65.5, 8), Way: at(0, 0, -1), Force: 2})
				if x == nil {
					b.t.Fatalf("no %s flies", name)
				}
				b.ents.Hurt(e, dragonDamage(b, kind, p.Entity, x), 8)
				if hurt := dragonHealth(e) < 200; hurt == bounces {
					b.t.Errorf("%s on a dragon in phase %d: hurt %t", name, phase, hurt)
				}
				if fly, ok := x.Logic.(*entities.Projectile); ok && bounces && fly.Fire < dragonOnFire {
					b.t.Errorf("%s does not burn", name)
				}
				b.ents.Erase(x, entities.Erased)
			}
			e.Logic.(*entities.Mob).SetPause(0)
			b.ents.SetHealth(e, 200)
			if b.hit(p, e, 8); !dragonNear(dragonHealth(e), 197) {
				b.t.Errorf("a blow in phase %d leaves %v", phase, dragonHealth(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// A dragon leaves its perch after a quarter of its health, and what it has suffered is saved.
func TestDragonsLoseTheirPatience(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		r := rand.New(rand.NewPCG(3, 4))
		for _, phase := range []int32{dragonLooks, dragonBreathes, dragonRoars, dragonHovers, dragonHovers} {
			e := dragonIn(b, phase, b.s.dragonLanding(b.land), "")
			var sum float64
			for sum <= 50 {
				if dragonPhase(e) == dragonTakesOff {
					b.t.Fatalf("it leaves after %v", sum)
				}
				before := dragonHealth(e)
				b.s.aim = aim{dragon: e.ID, part: dragonBody}
				e.Logic.(*entities.Mob).SetPause(0)
				b.ents.Hurt(e, dragonDamage(b, "explosion", nil, nil), r.Float32()*30)
				b.s.aim = aim{}
				sum += float64(before - dragonHealth(e))
				if had, _ := e.Extra.Float64(dragonPatience); had > 50 || sum < 49.9 && math.Abs(had-sum) > 0.01 {
					b.t.Fatalf("it knows of %v, not of %v", had, sum)
				}
				if sum < 45 {
					b.restart()
					e = onlyDragon(b)
				}
			}
			if had, _ := e.Extra.Float64(dragonPatience); dragonPhase(e) != dragonTakesOff || had != 0 {
				b.t.Errorf("after %v it is in phase %d and knows of %v", sum, dragonPhase(e), had)
			}
			b.ents.Erase(e, entities.Erased)
			b.pass(1)
		}
		weak := dragonIn(b, dragonLooks, b.s.dragonLanding(b.land), `,Health:100f,attributes:[{id:"minecraft:max_health",base:100d}]`)
		for _, phase := range []int32{dragonLooks, dragonTakesOff} {
			entities.LivingOf(weak).SetPause(0)
			if b.ents.Hurt(weak, dragonDamage(b, "explosion", nil, nil), 60); dragonPhase(weak) != phase {
				b.t.Errorf("with %v of 100 health left it is in phase %d", dragonHealth(weak), dragonPhase(weak))
			}
		}
	})
}

// slayDragon lets a dragon fly home to die, and returns when it is dead.
func slayDragon(b *lab, p *entities.Player, e *entity.Entity) {
	b.t.Helper()
	b.s.setDragonPhase(e, dragonCircles)
	b.hit(p, e, 5000)
	if dragonHealth(e) != 1 || dragonPhase(e) != dragonDying {
		b.t.Fatalf("a deadly hit leaves %v health in phase %d", dragonHealth(e), dragonPhase(e))
	}
	if b.hit(p, e, 6000) {
		b.t.Error("a dying dragon is hurt")
	}
	b.until("the dragon is dead", dragonDiesAfter+2, func() bool { return entities.LivingOf(e).Dead() })
}

func TestDragonsDie(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for _, worth := range []int32{12000, 500, 7, 0, -3} {
			p := b.join("Anna", at(0.5, 64, 90.5))
			e := dragonIn(b, dragonHovers, at(40, 90, 0.5), "")
			b.news, b.ears.calls = nil, nil
			var killer *entity.Entity
			b.ears.meddle = func(call string, _ *entity.Entity, about any) {
				if d, ok := about.(*entities.Death); ok && call == "Dying ender_dragon" {
					if d.Experience != 500 {
						b.t.Errorf("worth %d", d.Experience)
					}
					killer, d.Experience = d.Source.By, worth
				}
			}
			slayDragon(b, p, e)
			if killer != p.Entity || b.points() != 0 {
				b.t.Errorf("killed by %v, at once %d points", killer, b.points())
			}
			var paid []int
			for ticks, had := 1, int32(0); len(b.all("ender_dragon")) > 0; ticks++ {
				if ticks > dragonFalls+1 {
					b.t.Fatal("it never goes")
				}
				b.pass(1)
				if now := b.points(); now != had {
					if share := worth / 25 * 2; share > 0 && len(paid) < 9 && now-had != share {
						b.t.Errorf("%d points instead of %d", now-had, share)
					}
					paid, had = append(paid, ticks), now
				}
				for _, orb := range b.all("experience_orb") {
					if n := orb.Logic.(*entities.Orb).Value; n > 1237 { // nine shares of 960, and then 960 and 2400
						b.t.Errorf("an orb with %d of %d points", n, worth)
					}
				}
				if ticks == 60 || ticks == 170 {
					b.restart()
				}
			}
			if got := b.points(); got != max(worth, 0) {
				b.t.Errorf("%d of %d points", got, worth)
			}
			if worth >= 500 && (len(paid) != 10 || paid[9]-paid[0] != 45) {
				b.t.Errorf("points after %v ticks", paid)
			}
			if n := b.ears.count("Dying ender_dragon"); n != 1 {
				b.t.Errorf("it dies %d times", n)
			}
			if n, cries, hurts := len(b.events(b.s.known.dragonDies)), len(b.sounds("entity.generic.death")), len(b.sounds("entity.ender_dragon.hurt")); n != 1 || cries != 1 || hurts != 0 {
				b.t.Errorf("its death is heard %d times, and it cries %d times and %d times as if it were only hurt", n, cries, hurts)
			}
			for _, orb := range b.all("experience_orb") {
				b.ents.Erase(orb, entities.Erased)
			}
			b.leave(b.people["Anna"])
		}
	})
}

// The last blow is seen and heard at once, and the end of the dying dragon only in what the client draws.
func TestWhatIsSeenOfDyingDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		e := dragonIn(b, dragonCircles, at(12, 80, 0.5), "")
		pose := b.ents.Types.Of(e.Type, "Entity", "DATA_POSE")
		stands := e.Meta[pose]
		b.news = nil
		b.hit(p, e, 5000)
		cries := b.sounds("entity.generic.death")
		if n := b.shown("DEATH"); n != 1 || len(cries) != 1 || !dragonCried(cries[0]) || e.Meta[pose] == stands || dragonPhase(e) != dragonDying {
			b.t.Errorf("the last blow: it falls %d times, %d cries, pose %v in phase %d", n, len(cries), e.Meta[pose], dragonPhase(e))
		}
		if n := len(b.sounds("entity.ender_dragon.hurt")); n != 0 {
			b.t.Errorf("the last blow: %d cries as if it were only hurt", n)
		}
		b.news = nil
		b.until("it is dead", dragonDiesAfter+2, func() bool { return entities.LivingOf(e).Dead() })
		b.pass(2)
		if n := b.shown("DEATH"); n != 0 || len(b.sounds("entity.generic.death")) != 0 || len(b.events(b.s.known.dragonDies)) != 1 {
			b.t.Errorf("the end: it falls %d times, and is heard %d times", n, len(b.events(b.s.known.dragonDies)))
		}
		b.ents.Erase(e, entities.Erased)

		e = dragonIn(b, dragonCircles, at(12, 80, 0.5), "")
		b.news = nil
		if b.ents.Kill(e); !entities.LivingOf(e).Dead() || b.shown("DEATH") != 0 || len(b.sounds("entity.ender_dragon.hurt")) != 0 {
			b.t.Errorf("the command: dead %t, it falls %d times and cries %d times", entities.LivingOf(e).Dead(), b.shown("DEATH"), len(b.sounds("entity.ender_dragon.hurt")))
		}
	})
}

// A dragon speaks soon after it came, and says nothing for a while when it was hurt.
func TestWhenDragonsSpeak(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		if m := b.land.dragons.mind(dragonIn(b, dragonHovers, at(12, 80, 60.5), "")); m.quiet != 1 {
			b.t.Errorf("a new dragon may say something %d ticks after it came", m.quiet)
		}
		e := dragonIn(b, dragonCircles, at(12, 80, 0.5), "")
		m := b.land.dragons.mind(e)
		m.quiet = 900
		if b.hit(b.join("Anna", at(0.5, 64, 90.5)), e, 8); m.quiet != -dragonCalls {
			b.t.Errorf("it may say something %d ticks after a hit", m.quiet)
		}
		m.quiet = 20
		entities.LivingOf(e).SetPause(0)
		if b.hit(b.people["Anna"], e, 5000); m.quiet != 20 || dragonPhase(e) != dragonDying {
			b.t.Errorf("it may say something %d ticks after the last blow, in phase %d", m.quiet, dragonPhase(e))
		}
	})
}

// Voices are more often close to the usual height than far from it.
func TestVoices(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		near := 0
		for range 4000 {
			v := math.Abs(float64(b.s.voice() - 1))
			if v > 0.2 {
				b.t.Fatalf("a voice is %v off", v)
			}
			if v < 0.1 {
				near++
			}
		}
		if near < 2850 || near > 3150 { // three of four
			b.t.Errorf("%d of 4000 voices are close", near)
		}
	})
}

func TestDragonsGiveNothingWithoutTheRule(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.rules["minecraft:mob_drops"], b.rules["minecraft:global_sound_events"] = 0, 0
		e := dragonIn(b, dragonHovers, at(20, 80, 0.5), "")
		slayDragon(b, b.join("Anna", at(0.5, 64, 90.5)), e)
		start := e.Body.Pos
		if b.pass(50); apart(e.Body.Pos, plus(start, at(0, 5, 0))) > 0.01 || e.Body.Vel != at(0, dragonAscends, 0) {
			b.t.Errorf("in 50 ticks it rises from %v to %v with %v", start, e.Body.Pos, e.Body.Vel)
		}
		b.until("it is gone", dragonFalls+1, func() bool { return !b.s.here(b.land, e) })
		if heard := b.events(b.s.known.dragonDies); b.points() != 0 || len(heard) != 1 || heard[0].everyone {
			b.t.Errorf("%d points, heard %v", b.points(), heard)
		}
	})
}

// Whoever keeps a dragon alive gets all of it back, and is not asked again and again.
func TestDragonsThatMustNotDie(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		for _, what := range []string{"Dying", "Hurting"} {
			e := dragonIn(b, dragonCircles, at(12, 80, 0.5), "")
			b.hit(p, e, 5000)
			b.ears.calls, b.ears.refuse = nil, only(what+" ender_dragon")
			b.until("somebody is asked", dragonDiesAfter+2, func() bool { return b.ears.count(what+" ender_dragon") > 0 })
			b.pass(20)
			if n := b.ears.count(what + " ender_dragon"); n != 1 || dragonHealth(e) != 200 || dragonSits(dragonPhase(e)) || dragonPhase(e) == dragonDying || e.Extra.Has(dragonRewardKey) {
				b.t.Errorf("refused %s: asked %d times, health %v, phase %d", what, n, dragonHealth(e), dragonPhase(e))
			}
			b.ears.refuse = nil
			slayDragon(b, p, e)
			b.until("it is gone", dragonFalls+1, func() bool { return !b.s.here(b.land, e) })
		}
	})
}

func TestDragonsAndTheCommand(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for phase := range dragonHovers + 1 {
			e := dragonIn(b, phase, at(50, 80, 0.5), "")
			b.ears.calls, b.ears.refuse = nil, only("Dying")
			if b.ents.Kill(e); dragonHealth(e) != 200 || b.ears.count("Dying") != 1 || dragonPhase(e) == dragonDying {
				b.t.Errorf("phase %d: a refused death leaves %v health in phase %d", phase, dragonHealth(e), dragonPhase(e))
			}
			b.ears.refuse = nil
			b.pass(1)
			e.Logic.(*entities.Mob).SetPause(0)
			b.ents.Kill(e)
			if b.pass(2); b.s.here(b.land, e) || b.points() != 0 || b.ears.count("Going ender_dragon DEATH") != 1 {
				b.t.Errorf("phase %d: there %t, %d points", phase, b.s.here(b.land, e), b.points())
			}
		}
	})
}

// A dragon without a will cannot fly home.
func TestDragonsWithoutAWill(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(3.5, 64, 3.5))
		for phase := range dragonDying {
			e := dragonIn(b, phase, at(0.5, 66, 0.5), ",NoAI:1b,Motion:[1d,1d,0d]")
			if b.pass(30); e.Body.Pos != at(0.5, 66, 0.5) || e.Body.Vel != (geom.Vec3{}) || dragonPhase(e) != phase || p.Health != 20 {
				b.t.Errorf("phase %d: it is at %v in phase %d, a player has %v", phase, e.Body.Pos, dragonPhase(e), p.Health)
			}
			if b.hit(p, e, 5000); dragonPhase(e) != dragonDying && !dragonSits(phase) {
				b.t.Errorf("phase %d after a deadly hit", dragonPhase(e))
			}
			if b.pass(1); !entities.LivingOf(e).Dead() {
				b.t.Errorf("phase %d: it cannot die", phase)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// What is saved may come from another program, or from the moment of a crash.
func TestDragonsWithStrangeFiles(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		for _, c := range []struct {
			saved string
			phase int32
			age   int32 // as it is saved
			lives bool
		}{
			{"{}", dragonHovers, 0, true},
			{"{DragonPhase:77}", dragonHovers, 0, true},
			{"{DragonPhase:-1}", dragonHovers, 0, true},
			{"{DragonPhase:0b,DragonDeathTime:150,Gopher.Reward:12000}", dragonCircles, 150, true},
			{"{DragonPhase:9,Health:1f,DragonDeathTime:-20}", dragonDying, -20, true},
			{"{DragonDeathTime:300}", dragonHovers, 300, true},
			{"{DragonPhase:9,Health:0f,DragonDeathTime:900,Gopher.Reward:70}", dragonDying, 900, false},
			{"{DragonPhase:9,Health:0f,DragonDeathTime:-90,Gopher.Reward:70}", dragonDying, -90, false},
			{"{DragonPhase:9,Health:0f}", dragonDying, 0, false},
		} {
			e := b.summon("ender_dragon", at(60, 90, 0.5), c.saved)
			if c.lives {
				b.pass(3)
				age, _ := e.Extra.Int32(dragonDeathKey)
				if entities.LivingOf(e).Dead() || dragonPhase(e) != c.phase || age != c.age || e.Extra.Has(dragonRewardKey) {
					b.t.Errorf("%s: dead %t, phase %d, dying since %d", c.saved, entities.LivingOf(e).Dead(), dragonPhase(e), age)
				}
				b.s.setDragonPhase(e, dragonHovers)
				b.ears.calls, b.ears.meddle = nil, func(_ string, _ *entity.Entity, about any) {
					if d, ok := about.(*entities.Death); ok {
						d.Experience = 70
					}
				}
				b.hit(p, e, 5000)
				b.ears.meddle, b.ears.calls = nil, nil
			}
			start := e.Body.Pos
			if c.age < dragonFalls || !b.s.known.stays {
				lasts := max(dragonFalls-int(c.age), 1)
				if ticks := b.until("the dead dragon is gone", lasts, func() bool { return !b.s.here(b.land, e) }); ticks != lasts {
					b.t.Errorf("%s: it is gone after %d ticks", c.saved, ticks)
				}
			} else if b.pass(20); !b.s.here(b.land, e) || !dragonNear(float32(e.Body.Pos.Y-start.Y), 2) || b.points() != 4*4 {
				b.t.Errorf("%s: it is at %v and leaves %d points", c.saved, e.Body.Pos, b.points())
			}
			if b.ears.count("Dying") != 0 {
				b.t.Errorf("%s: it dies once more", c.saved)
			}
			for _, x := range append(b.all("experience_orb"), e) {
				b.ents.Erase(x, entities.Erased)
			}
		}
	})
}

// Listeners may do anything to a dragon while they are asked.
func TestDragonsAndRudeListeners(t *testing.T) {
	rude := map[string]func(b *lab, e *entity.Entity){
		"takes it away": func(b *lab, e *entity.Entity) { b.ents.Erase(e, entities.Erased) },
		"kills it":      func(b *lab, e *entity.Entity) { b.ents.Kill(e) },
		"moves it": func(b *lab, e *entity.Entity) {
			b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(30, 100, 30)})
		},
		"sends it away": func(b *lab, e *entity.Entity) {
			b.ents.Move(e, entities.Place{Level: b.in(overworld).Level, Pos: at(30, 100, 30)})
		},
	}
	eachDragonLand(t, func(b *lab) {
		for what, act := range rude {
			for _, call := range []string{"Hurting ender_dragon", "Dying ender_dragon", "Hurting player", "Hurting cow", "Shoving player", "Shoving cow", "Exploding ender_dragon", "Spitting ender_dragon", "Launching dragon_fireball", "Striking dragon_fireball", "Splitting dragon_fireball", "Healing ender_dragon"} {
				p := b.join("Anna", at(-1.5, 67, -5.5)) // next to its neck
				b.fill(-1, 67, -2, 1, 67, 2, "stone")
				b.summon("cow", at(2.5, 67, -5.5), "{NoAI:1b}")
				b.summon("end_crystal", at(9.5, 64, 9.5), "")
				e := b.summon("ender_dragon", at(0.5, 67, 0.5), "{DragonPhase:10,Health:100f}")
				done := false
				b.ears.meddle = func(asked string, who *entity.Entity, about any) {
					if hit, _ := about.(*entities.Hit); !b.s.here(b.land, e) && (who == e || hit != nil && hit.By == e) {
						b.t.Errorf("%s at %s: somebody is asked %s", what, call, asked)
					}
					if !done && strings.HasPrefix(asked, call) {
						done = true
						act(b, e)
					}
				}
				b.pass(5)
				b.hit(p, e, 20)
				if b.s.here(b.land, e) {
					b.s.spitDragon(b.land, e, p)
				}
				b.pass(30)
				b.hit(p, e, 5000)
				b.pass(dragonDiesAfter)
				if !done {
					b.t.Errorf("%s: nobody asked %s", what, call)
				}
				if (what == "sends it away" || what == "takes it away") && len(b.all("ender_dragon")) != 0 {
					b.t.Errorf("%s: it is still here after %s", what, call)
				}
				b.ears.meddle = nil
				b.leave(p)
				for l := range b.lands() {
					for _, e := range slices.Collect(l.ents.All()) {
						b.ents.Erase(e, entities.Erased)
					}
				}
				b.pass(1)
			}
		}
	})
}

func TestNoEffectStaysOnDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e := dragonIn(b, dragonHovers, at(0.5, 80, 0.5), "")
		wither := b.data.ID(effectTypes, "minecraft:wither")
		b.ents.AddEffect(e, entities.Effect{ID: wither, Level: 1, Ticks: 1000}, entities.ByUnknown, nil)
		if b.pass(100); entities.LivingOf(e).Effect(wither) != 0 || dragonHealth(e) != 200 {
			b.t.Errorf("it withers and has %v", dragonHealth(e))
		}
	})
}

// Whoever has beaten a dragon gets the credit, also after a restart or another login.
func TestWhoKillsDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for what, act := range map[string]func(){
			"nothing happens":     func() {},
			"the server restarts": func() { b.restart() },
			"the player comes back": func() {
				b.leave(b.people["Anna"])
				b.pass(1)
				b.join("Anna", at(0.5, 64, 90.5))
			},
		} {
			p := b.join("Anna", at(0.5, 64, 90.5))
			b.deeds = nil
			b.hit(p, dragonIn(b, dragonCircles, at(40, 90, 0.5), ""), 5000)
			if !slices.Equal(b.deeds, []string{"Anna minecraft:player_killed_entity"}) {
				b.t.Errorf("%s: deeds %v", what, b.deeds)
			}
			b.pass(1)
			act()
			var killer *entity.Entity
			b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
				if d, ok := about.(*entities.Death); ok {
					killer = d.Source.By
				}
			}
			b.until("it is dead", dragonDiesAfter+2, func() bool { return entities.LivingOf(onlyDragon(b)).Dead() })
			if p = b.people["Anna"]; killer != p.Entity {
				b.t.Errorf("%s: killed by %v", what, killer)
			}
			b.ears.meddle = nil
			b.ents.Erase(onlyDragon(b), entities.Erased)
			b.leave(p)
		}

		// Only a hit from the last five seconds counts.
		p := b.join("Anna", at(0.5, 64, 90.5))
		for ticks, counts := range map[int]bool{98: true, 105: false} {
			b.deeds = nil
			e := dragonIn(b, dragonCircles, at(40, 90, 0.5), "")
			b.hit(p, e, 4)
			b.pass(ticks)
			entities.LivingOf(e).SetPause(0)
			if b.ents.Hurt(e, dragonDamage(b, "explosion", nil, nil), 5000); e.Extra.Has(dragonHunterKey) != counts || len(b.deeds) == 1 != counts {
				b.t.Errorf("%d ticks after a hit: deeds %v", ticks, b.deeds)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// A dragon that sits or hovers does not fly home to die.
func TestDragonsThatDieAtOnce(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		for _, phase := range []int32{dragonBreathes, dragonLooks, dragonRoars, dragonHovers} {
			start := plus(b.s.dragonLanding(b.land), at(0, 10, 0))
			e := dragonIn(b, phase, start, "")
			start = e.Body.Pos
			pose := b.ents.Types.Of(e.Type, "Entity", "DATA_POSE")
			stands := e.Meta[pose]
			b.ears.calls, b.news = nil, nil
			if b.hit(p, e, 5000); !entities.LivingOf(e).Dead() || dragonPhase(e) != phase || e.Body.Pos != start || b.ears.count("Dying ender_dragon") != 1 {
				b.t.Errorf("phase %d: %v health in phase %d at %v, asked %v", phase, dragonHealth(e), dragonPhase(e), e.Body.Pos, b.ears.calls)
			}
			cries, hurts := b.sounds("entity.generic.death"), len(b.sounds("entity.ender_dragon.hurt"))
			if n := b.shown("DEATH"); n != 1 || len(cries) != 1 || !dragonCried(cries[0]) || hurts != 0 || e.Meta[pose] == stands {
				b.t.Errorf("phase %d: it falls %d times with %d cries and %d as if it were only hurt, pose %v", phase, n, len(cries), hurts, e.Meta[pose])
			}
			if b.until("it is gone", dragonFalls+1, func() bool { return !b.s.here(b.land, e) }); b.points() != 500 {
				b.t.Errorf("phase %d: %d points", phase, b.points())
			}
			for _, orb := range b.all("experience_orb") {
				b.ents.Erase(orb, entities.Erased)
			}
		}
	})
}

// A listener of the last blow may break the crystal of another dragon.
func TestDragonsDieOneByOne(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		crystal := b.summon("end_crystal", at(-60, 80, 0.5), "")
		other := dragonIn(b, dragonHovers, at(-60, 90, 0.5), "")
		e := dragonIn(b, dragonCircles, at(12, 80, 0.5), "")
		b.hit(b.join("Anna", at(0.5, 64, 90.5)), e, 5000)
		b.ears.meddle = func(call string, who *entity.Entity, _ any) {
			if call == "Hurting ender_dragon" && who == e {
				b.ents.Erase(crystal, entities.Erased)
				dragonOfFight(b, other, func() { b.s.crystalLost(b.land, crystal, crystalMind{struck: true}) })
			}
		}
		b.until("it is gone", dragonDiesAfter+dragonFalls, func() bool { return !b.s.here(b.land, e) })
		if b.points() != 500 || dragonHealth(other) != 190 {
			b.t.Errorf("%d points, the other one has %v", b.points(), dragonHealth(other))
		}
	})
}

func TestSilentDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		e := dragonIn(b, dragonRoars, b.s.dragonLanding(b.land), ",Silent:1b")
		b.s.spitDragon(b.land, e, p)
		slayDragon(b, p, e)
		b.until("it is gone", dragonFalls+1, func() bool { return !b.s.here(b.land, e) })
		if n := len(b.events(b.s.known.dragonShoots)) + len(b.events(b.s.known.dragonDies)) + len(b.sounds("entity.ender_dragon.growl")) + len(b.sounds("entity.ender_dragon.hurt")) + len(b.sounds("entity.generic.death")); n != 0 {
			b.t.Errorf("it is heard %d times", n)
		}
	})
}

// A deadly hit counts whatever a dragon was about to do in the same tick.
func TestDragonsHitInTheMiddle(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, -30.5))
		b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
			if call == "Launching dragon_fireball" {
				b.hit(p, onlyDragon(b), 5000)
			}
		}
		e := dragonIn(b, dragonHovers, at(0.5, 80, 0.5), "")
		b.land.dragons.mind(e).target = p.ID
		b.s.setDragonPhase(e, dragonStrafes)
		if b.until("it spits", dragonGivesUp, func() bool { return b.ears.count("Launching") > 0 }); dragonPhase(e) != dragonDying {
			b.t.Errorf("hit while it spits it is in phase %d", dragonPhase(e))
		}
		b.ents.Erase(e, entities.Erased)

		crystal := b.summon("end_crystal", at(0.5, 64, 9.5), "")
		e = dragonIn(b, dragonHovers, b.s.dragonLanding(b.land), ",Health:5f")
		b.s.setDragonPhase(e, dragonLands)
		dragonOfFight(b, e, func() { b.s.crystalLost(b.land, crystal, crystalMind{}) })
		if b.pass(1); dragonPhase(e) != dragonDying {
			b.t.Errorf("hit while it lands it is in phase %d", dragonPhase(e))
		}
		b.ents.Erase(e, entities.Erased)

		// Who is taken away spits no more.
		crystal = b.summon("end_crystal", at(0.5, 64, 9.5), "")
		for _, goes := range []bool{false, true} {
			e = dragonIn(b, dragonHovers, at(0.5, 80, 0.5), ",Health:100f")
			b.until("its crystal feeds it", dragonFedEvery, func() bool { return b.s.now%dragonFedEvery == 0 })
			m := b.land.dragons.mind(e)
			m.target, m.phase, m.heals, b.ears.meddle = p.ID, dragonStrafes, crystal, nil
			for range 4 { // it shoots at the fifth look
				b.s.strafeDragon(b.land, e, m)
			}
			b.ears.calls, b.ears.meddle = nil, func(call string, _ *entity.Entity, _ any) {
				if strings.HasPrefix(call, "Healing ender_dragon") && goes {
					b.ents.Erase(e, entities.Erased)
				}
			}
			b.s.setDragonPhase(e, dragonStrafes)
			if b.s.leadDragon(b.land, e, m); (b.ears.count("Launching") == 0) != goes {
				b.t.Errorf("it goes: %t, asked %v", goes, b.ears.calls)
			}
		}
	})
}

// Plugins learn of a hit on a dragon what is left of it, and what they make of that counts.
func TestLayersOfDragonHits(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		src := dragonDamage(b, "player_attack", p.Entity, nil)
		for _, half := range []bool{false, true} {
			e, costs := dragonIn(b, dragonHovers, at(0.5, 90, 0.5), ""), float32(3)
			if half {
				costs /= 2
			}
			var saw entities.Layers
			b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
				if h, ok := about.(*entities.Hit); ok {
					if saw, _ = h.Layers(); half {
						h.SetBase(float32(saw[entities.LayerBase]) / 2)
					}
				}
			}
			b.s.aim = aim{dragon: e.ID, part: dragonBody}
			b.ents.Hurt(e, src, 8)
			b.s.aim, b.ears.meddle = aim{}, nil
			if saw != (entities.Layers{entities.LayerBase: 3}) || !dragonNear(200-dragonHealth(e), costs) {
				b.t.Errorf("half %t: %v, and it loses %v", half, saw, 200-dragonHealth(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}
