package encounters

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const newWither = "{Invul:220,Health:100f}"

// theWither returns the only wither, which has to be there.
func (b *lab) theWither() *entity.Entity {
	b.t.Helper()
	list := b.all("wither")
	if len(list) != 1 {
		b.t.Fatalf("%d withers", len(list))
	}
	return list[0]
}

func (b *lab) witherHealth() float32 {
	b.t.Helper()
	return entities.LivingOf(b.theWither()).Health
}

// witherLure summons a cow that stays where it is.
func (b *lab) witherLure(at geom.Vec3) *entity.Entity {
	return b.summon("cow", at, "{NoAI:1b,PersistenceRequired:1b}")
}

func TestChargeOfAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(3.5, 64, 0.5))
		p.Mode = entities.Creative
		e := b.summon("wither", at(0.5, 70, 0.5), newWither)
		health := float32(100)
		for left := witherCharge - 1; left >= 0; left-- {
			if b.pass(1); left == 100 {
				b.restart()
				p, e = b.people["Anna"], b.theWither()
				continue // the bar comes with the next tick
			}
			x := entities.LivingOf(e)
			if x.Health < health || e.Body.Pos != at(0.5, 70, 0.5) || witherChargeLeft(e) != left {
				b.t.Fatalf("with %d ticks left it has %v health, is at %v and says %d", left, x.Health, e.Body.Pos, witherChargeLeft(e))
			}
			if health = x.Health; left > 0 && (b.hit(p, e, 50) || b.hit(nil, e, 50) || x.Health != health) {
				b.t.Fatalf("it is hurt with %d ticks left", left)
			}
			if shown, _ := e.Meta[b.s.known.charge].(int32); shown != left {
				b.t.Fatalf("clients see %d of %d ticks", shown, left)
			}
			if list := b.bars(p); len(list) != 1 || math.Abs(float64(list[0].Value-(1-float32(left)/220))) > 1e-6 && left > 0 {
				b.t.Fatalf("with %d ticks left the bars are %v", left, list)
			}
			if n := b.ears.count("Exploding wither"); (n == 1) != (left == 0) || len(b.events(b.s.known.witherSpawns)) != n {
				b.t.Fatalf("with %d ticks left there were %d explosions and %d calls", left, n, len(b.events(b.s.known.witherSpawns)))
			}
		}
		if health != 300 || !b.events(b.s.known.witherSpawns)[0].everyone || b.ears.count("Priming wither") != 1 || b.ears.count("Launching") != 0 {
			b.t.Errorf("it begins with %v health after %v", health, b.ears.calls)
		}
		b.restart()
		if b.pass(3); b.ears.count("Exploding wither") != 1 || witherChargeLeft(b.theWither()) != 0 {
			b.t.Error("a wither is born twice")
		}

		b.ents.Erase(b.theWither(), entities.Erased)
		b.ears.calls = nil
		b.ents.Kill(b.summon("wither", at(0.5, 70, 0.5), "{Invul:3}"))
		if b.pass(10); b.ears.count("Dying wither") != 1 || b.ears.count("Exploding wither") != 0 {
			b.t.Errorf("a dead wither is born: %v", b.ears.calls)
		}
	})
}

func TestBirthOfAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, c := range []struct {
			name           string
			more           string
			before         func()
			explodes, hole bool
			sounds         int
		}{
			{"usual", "", func() {}, true, true, 1},
			{"without griefing", "", func() { b.rules["minecraft:mob_griefing"] = 0 }, true, false, 1},
			{"silent", ",Silent:1b", func() {}, true, true, 0},
			{"nobody wants the explosion", "", func() { b.ears.refuse = only("Priming wither") }, false, false, 1},
			{"nobody wants it to grow", "", func() { b.ears.refuse = only("Healing wither") }, true, true, 1},
		} {
			b.fill(-3, 61, -3, 3, 66, 3, "dirt")
			b.rules["minecraft:mob_griefing"], b.ears.refuse, b.ears.calls, b.news = 1, nil, nil, nil
			c.before()
			e := b.summon("wither", at(0.5, 64, 0.5), "{Invul:3,Health:100f"+c.more+"}")
			b.pass(3)
			hole := b.name(2, 64, 0) == "air"
			if (b.ears.count("Exploding wither") == 1) != c.explodes || hole != c.hole || len(b.events(b.s.known.witherSpawns)) != c.sounds {
				b.t.Errorf("%s: %v, a hole: %t, sounds: %d", c.name, b.ears.calls, hole, len(b.events(b.s.known.witherSpawns)))
			}
			if x := entities.LivingOf(e); x.Health != 110 && (x.Health != 100 || c.name != "nobody wants it to grow") {
				b.t.Errorf("%s: health %v", c.name, x.Health)
			}
			b.ents.Erase(e, entities.Erased)
			b.pass(1)
		}

		b.ears.refuse = nil
		for _, call := range []string{"Healing wither", "Priming wither", "Exploding wither"} {
			b.ears.meddle = func(now string, e *entity.Entity, _ any) {
				if now == call || now == call+" WITHER_SPAWN" {
					b.ents.Erase(e, entities.Erased)
				}
			}
			b.summon("wither", at(0.5, 80, 0.5), "{Invul:1,Health:100f}")
			b.ears.calls, b.news = nil, nil
			if b.pass(3); len(b.all("wither")) != 0 || !strings.HasPrefix(b.ears.calls[len(b.ears.calls)-1], call) || len(b.events(b.s.known.witherSpawns)) != 0 {
				b.t.Errorf("after %s there are %d withers, %v", call, len(b.all("wither")), b.ears.calls)
			}
		}
		b.ears.meddle = nil

		b.ents.Kill(b.summon("wither", at(0.5, 80, 0.5), newWither))
		if b.pass(25); len(b.all("wither")) != 0 || b.lying("nether_star") != 1 {
			b.t.Errorf("%d withers and %d stars after a command killed one that charges", len(b.all("wither")), b.lying("nether_star"))
		}
	})
}

func TestPreyOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching", "Hurting")
		for _, c := range []struct {
			name, more string
			away       float64
			want       bool
		}{
			{"cow", "{NoAI:1b}", 10, true}, {"villager", "{NoAI:1b}", 10, true}, {"iron_golem", "{NoAI:1b}", 10, true}, {"creeper", "{NoAI:1b}", 10, true},
			{"cow", "{NoAI:1b}", 39, true}, {"cow", "{NoAI:1b}", 42, false}, {"cow", "{NoAI:1b,Invulnerable:1b}", 10, false},
			{"zombie", "{NoAI:1b}", 10, false}, {"skeleton_horse", "{NoAI:1b}", 10, false}, {"wither", "{NoAI:1b}", 10, false}, {"ghast", "{NoAI:1b}", 10, false},
			{"armor_stand", "", 10, false}, {"minecart", "", 10, false}, {"end_crystal", "", 10, false},
		} {
			e := b.summon("wither", at(0.5, 70, 0.5), "")
			o := b.summon(c.name, at(0.5+c.away, 70, 0.5), c.more)
			b.pass(11)
			got, _ := e.Meta[b.s.known.followed[0]].(int32)
			if want := map[bool]int32{true: int32(o.ID)}[c.want]; got != want {
				b.t.Errorf("%s %s, %v away: it hunts %d, not %d", c.name, c.more, c.away, got, want)
			}
			b.ents.Erase(e, entities.Erased)
			b.ents.Erase(o, entities.Erased)
		}
		e := b.summon("wither", at(0.5, 70, 0.5), "")
		p := b.join("Anna", at(8.5, 64, 0.5))
		hunts := func() bool { return b.land.withers.mind(e).heads[0].target == p.ID }
		for _, mode := range []uint8{uint8(entities.Survival), uint8(entities.Creative), uint8(entities.Adventure), uint8(entities.Spectator)} {
			b.ents.SetMode(p, entities.Mode(mode))
			if b.pass(12); hunts() != (mode == uint8(entities.Survival) || mode == uint8(entities.Adventure)) {
				b.t.Errorf("in mode %d it hunts a player: %t", mode, hunts())
			}
		}
	})
}

func TestWithersChooseTheirTarget(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 70, 0.5), "")
		m := func() *witherMind { return b.land.withers.mind(e) }
		b.ears.refuse = only("Launching", "Hurting cow", "Hurting player", "Hurting pig")
		far, close := b.witherLure(at(0.5, 64, 20.5)), b.witherLure(at(0.5, 64, -9.5))
		b.pass(11)
		if m().heads[0].target != close.ID || b.ears.count("Targeting wither CLOSEST_ENTITY") == 0 {
			b.t.Errorf("it does not hunt the closest: %v", b.ears.calls)
		}
		entities.LivingOf(e).SetPause(0)
		b.ents.Hurt(e, entities.Source{Type: b.ents.Damage("minecraft:mob_attack").Type, By: far}, 5)
		if b.pass(31); m().heads[0].target != far.ID || b.ears.count("Targeting wither TARGET_ATTACKED_ENTITY") != 1 {
			b.t.Errorf("it does not hunt who hurt it: %v", b.ears.calls)
		}
		b.ents.Erase(far, entities.Erased)
		if b.pass(1); m().heads[0].target != 0 && m().heads[0].target != close.ID || b.ears.count("Targeting wither FORGOT_TARGET") != 1 {
			b.t.Errorf("it hunts somebody who is gone: %v", b.ears.calls)
		}
		b.ents.Erase(close, entities.Erased)
		b.pass(11)

		p := b.join("Anna", at(9.5, 64, 0.5))
		if b.pass(11); m().heads[0].target != p.ID || b.ears.count("Targeting wither CLOSEST_PLAYER") == 0 {
			b.t.Errorf("it does not hunt a player: %v", b.ears.calls)
		}
		b.leave(p)
		if b.pass(1); m().heads[0].target != 0 || e.Meta[b.s.known.followed[0]] != int32(0) {
			b.t.Error("it hunts a player who has left")
		}

		pig := b.summon("pig", at(-20.5, 64, 0.5), "{NoAI:1b}")
		b.ears.refuse = only("Targeting", "Launching")
		if b.pass(20); m().heads[0].target != 0 || m().heads[1].target != 0 {
			b.t.Error("it hunts although somebody objects")
		}
		b.ears.refuse = only("Launching", "Hurting pig")
		zombie := b.summon("zombie", at(-20.5, 64, 9.5), "{NoAI:1b}")
		b.ears.meddle = func(call string, _ *entity.Entity, about any) {
			if to, ok := about.(**entity.Entity); ok && *to != nil {
				*to = zombie
			}
		}
		if b.pass(11); m().heads[0].target != 0 {
			b.t.Error("it hunts its own kind because a listener says so")
		}
		b.ears.meddle = nil
		if b.pass(11); m().heads[0].target != pig.ID {
			b.t.Error("it has forgotten how to hunt")
		}
		b.ears.refuse = only("Launching", "Hurting", "Targeting")
		b.ents.Erase(pig, entities.Erased)
		if b.pass(1); m().heads[0].target != 0 {
			b.t.Error("a listener makes it hunt somebody who is gone")
		}
		b.ears.refuse = only("Launching", "Hurting")
		pig = b.summon("pig", at(-20.5, 64, 0.5), "{NoAI:1b}")
		b.pass(11)
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Targeting wither FORGOT_TARGET" {
				b.ents.Erase(e, entities.Erased)
			}
		}
		b.ents.Erase(pig, entities.Erased)
		if b.pass(3); len(b.all("wither")) != 0 {
			b.t.Error("a listener removes it in vain")
		}

		b.ears.refuse, b.ears.meddle = only("Targeting"), nil
		b.summon("pig", at(-20.5, 64, 0.5), "{NoAI:1b}")
		e, b.ears.calls = b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}"), nil
		for range 100 {
			b.pass(1)
			b.s.witherSeeks(b.land, e, m())
		}
		if n := b.ears.count("Targeting"); n != 10 {
			b.t.Errorf("it looks for somebody %d times in 100 ticks", n)
		}
	})
}

func TestWithersStrikeBack(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching", "Hurting cow", "Hurting player", "Targeting wither TARGET_ATTACKED_ENTITY")
		p, cow := b.join("Anna", at(20.5, 64, 0.5)), b.witherLure(at(0.5, 64, -9.5))
		e := b.summon("wither", at(0.5, 70, 0.5), "")
		expect := func(what string, target *entity.Entity, asked int) {
			b.t.Helper()
			got, n := b.land.withers.mind(e).heads[0].target, b.ears.count("Targeting wither TARGET_ATTACKED_ENTITY")
			if got != target.ID || n != asked {
				b.t.Errorf("%s: it hunts %d, not %d, and has asked %d times, not %d times", what, got, target.ID, n, asked)
			}
		}
		b.hit(p, e, 1)
		b.pass(30)
		expect("somebody objects", cow, 1)
		b.ears.refuse = only("Launching", "Hurting cow", "Hurting player")
		for range 3 {
			b.hit(p, e, 1)
			b.pass(15)
			expect("a hit", p.Entity, 2)
		}
		b.carry(p, b.land, at(60.5, 64, 60.5))
		b.pass(11)
		b.hit(p, e, 1)
		b.pass(11)
		expect("a hit from far away", cow, 2)
		b.ears.refuse = only("Launching")
		b.ents.Kill(cow)
		if b.pass(1); !b.s.here(b.land, cow) || b.land.withers.mind(e).heads[0].target != 0 {
			b.t.Error("it hunts the dead")
		}

		b.carry(p, b.land, at(20.5, 64, 0.5))
		b.ents.Erase(e, entities.Erased)
		b.ears.calls = nil
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Targeting wither TARGET_ATTACKED_ENTITY" {
				b.ents.Erase(e, entities.Erased)
			}
		}
		b.hit(p, b.summon("wither", at(0.5, 70, 0.5), ""), 1)
		if b.pass(11); b.ears.calls[len(b.ears.calls)-1] != "Targeting wither TARGET_ATTACKED_ENTITY" {
			b.t.Errorf("a listener has removed it: %v", b.ears.calls)
		}
	})
}

// TestFlightOfWithers is about properties, because the numbers of the game are not known exactly.
func TestFlightOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(3, 4))
		b.ears.refuse = only("Launching", "Hurting cow")
		cow := b.witherLure(at(0.5, 64, 0.5))
		farthest := 0.0
		for _, armored := range []bool{false, true} {
			for range 6 {
				from := at(r.Float64()*50-25, 64+r.Float64()*20, r.Float64()*50-25)
				e := b.summon("wither", from, map[bool]string{false: "{}", true: "{Health:100f}"}[armored])
				b.pass(200)
				for range 100 {
					b.pass(1)
					up, side := e.Body.Pos.Y-cow.Body.Pos.Y, math.Hypot(e.Body.Pos.X-cow.Body.Pos.X, e.Body.Pos.Z-cow.Body.Pos.Z)
					if side > 3.5 || !armored && (up < 4 || up > 6.5) || armored && math.Abs(up) > 1 {
						b.t.Fatalf("from %v, armored: %t: it is %.2f above and %.2f to the side", from, armored, up, side)
					}
					farthest = max(farthest, side)
					if ahead := yawOf(minus(cow.Body.Pos, e.Body.Pos)); e.Body.HeadYaw != ahead || !armored && e.Body.Rot.Pitch < 45 {
						b.t.Fatalf("it looks to %v and %v down, its target is at %v", e.Body.HeadYaw, e.Body.Rot.Pitch, ahead)
					}
				}
				b.ents.Erase(e, entities.Erased)
			}
		}
		if farthest < 0.5 {
			b.t.Errorf("it comes as close as %.2f", farthest)
		}
		b.ents.Erase(cow, entities.Erased)

		e := b.summon("wither", at(0.5, 80, 0.5), "{}")
		height := 80.0
		farthest = 0
		for range 2000 {
			b.pass(1)
			if e.Body.Pos.Y > height {
				b.t.Fatalf("without a target it gets up from %v to %v", height, e.Body.Pos.Y)
			}
			height, farthest = e.Body.Pos.Y, max(farthest, apart(e.Body.Pos, at(0.5, height, 0.5)))
		}
		if height != 64 || farthest < 2 {
			b.t.Errorf("after 2000 ticks without a target it is at %v and was %v away", height, farthest)
		}

		cart := b.summon("minecart", at(20.5, 64, 0.5), "")
		b.ents.Ride(e, cart)
		b.witherLure(at(0.5, 64, 0.5))
		if b.pass(60); e.Vehicle != cart.ID || math.Hypot(e.Body.Pos.X-cart.Body.Pos.X, e.Body.Pos.Z-cart.Body.Pos.Z) > 0.1 {
			b.t.Errorf("it is at %v and its cart at %v", e.Body.Pos, cart.Body.Pos)
		}
	})
}

func TestWithersDoNotFlyThroughBlocks(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching", "Hurting cow")
		b.fill(4, 64, -3, 5, 72, 3, "obsidian")
		b.witherLure(at(12.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 65, 0.5), "{}")
		for range 300 {
			if b.pass(1); b.land.space.Stuck(entity.Grow(e.Body.Box(), -1e-3, -1e-3, -1e-3), entity.Stance{}) {
				b.t.Fatalf("it is inside of a block at %v", e.Body.Pos)
			}
		}
		if e.Body.Pos.X > 4 {
			b.t.Errorf("it is at %v behind the wall", e.Body.Pos)
		}
	})
}

func TestWithersThatDoNothing(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(8.5, 64, 0.5))
		for _, c := range []struct {
			name, more string
			set        func(on bool)
		}{
			{"without a will", "{NoAI:1b,Health:100f}", func(bool) {}},
			{"without a will, charging", "{NoAI:1b,Health:100f,Invul:50}", func(bool) {}},
			{"in a chunk that does not run", "{Health:100f}", func(on bool) { b.inactive[geom.ChunkPos{}] = on }},
			{"charging in a chunk that does not run", "{Health:100f,Invul:50}", func(on bool) { b.inactive[geom.ChunkPos{}] = on }},
			{"dead", "{Health:0f}", func(bool) {}},
		} {
			c.set(true)
			e := b.summon("wither", at(0.5, 70, 0.5), c.more)
			left, health := witherChargeLeft(e), entities.LivingOf(e).Health
			b.ears.calls = nil
			b.pass(15)
			if e.Body.Pos != at(0.5, 70, 0.5) || entities.LivingOf(e).Health != health || witherChargeLeft(e) != left || len(b.ears.calls) != 0 {
				b.t.Errorf("%s: at %v, health %v, %v", c.name, e.Body.Pos, entities.LivingOf(e).Health, b.ears.calls)
			}
			want := health / 300
			if left > 0 {
				want = 1 - float32(left)/220
			}
			if list := b.bars(p); len(list) != 1 || list[0].Value != want {
				b.t.Errorf("%s: the bars are %v", c.name, list)
			}
			c.set(false)
			if b.s.here(b.land, e) {
				b.ents.Erase(e, entities.Erased)
			}
			if b.pass(1); len(b.bars(p)) != 0 {
				b.t.Errorf("%s: it is gone, but its bar is not", c.name)
			}
		}
		for _, data := range []string{"{}", "{NoAI:1b,PersistenceRequired:1b}", "{Invul:200}"} {
			b.difficulty = normal
			e := b.summon("wither", at(0.5, 70, 0.5), data)
			b.pass(3)
			b.difficulty = peaceful
			if b.pass(1); b.s.here(b.land, e) || b.lying("nether_star") != 0 || b.points() != 0 || b.ears.count("Dying") != 0 || len(b.bars(p)) != 0 {
				b.t.Errorf("in peaceful one with %s stays or leaves something", data)
			}
		}
	})
}

// TestWithersAtTheEdge puts the target where nothing runs, and where nothing is loaded.
func TestWithersAtTheEdge(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Hurting")
		const end = labSize*16 + 16
		b.inactive[geom.ChunkPos{X: 1}] = true
		for _, c := range [][3]float64{{8.5, 23.5, 16}, {end - 8.5, end - 0.1, end}} {
			from, edge := c[0], c[2]
			b.witherLure(at(c[1], 64, 0.5))
			e := b.summon("wither", at(from, 66, 0.5), "{}")
			for range 200 {
				if b.pass(1); !b.s.here(b.land, e) || e.Body.Pos.X >= edge {
					b.t.Fatalf("it leaves the land that runs: %v", e.Body.Pos)
				}
			}
			if apart(e.Body.Pos, at(from, 66, 0.5)) < 1 {
				b.t.Errorf("it stays at %v", e.Body.Pos)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

func TestWithersInTheVoid(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.summon("wither", at(0.5, float64(b.land.Dim.MinY)-60, 0.5), "{}")
		b.until("it is dead", 1200, func() bool { return b.ears.count("Dying wither") == 1 })
		if b.pass(25); len(b.all("wither")) != 0 || b.points() != 0 {
			b.t.Errorf("%d withers in the void, %d points", len(b.all("wither")), b.points())
		}
	})
}

func TestWithersTakeNoEffects(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 70, 0.5), "{}")
		b.ents.AddEffect(e, entities.Effect{ID: b.s.known.hero, Ticks: 1000}, entities.ByOrder, nil)
		if b.pass(1); len(entities.LivingOf(e).Effects()) != 0 {
			b.t.Errorf("effects %v", entities.LivingOf(e).Effects())
		}
	})
}

func TestWhatHurtsWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 20.5))
		p.Mode = entities.Creative
		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
		x := entities.LivingOf(e)
		zombie, cow, other := b.summon("zombie", at(20.5, 64, 0.5), "{NoAI:1b}"), b.witherLure(at(25.5, 64, 0.5)), b.summon("wither", at(-20.5, 64, 0.5), "{NoAI:1b}")
		thing := func(name string, by *entity.Entity) *entity.Entity {
			if name == "ice_ball" { // has no flight yet
				return b.summon(name, at(0.5, 90, 0.5), "")
			}
			o := b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.types.ID(key.MC(name)), By: by, At: at(0.5, 90, 0.5), Way: at(0, 1, 0), Force: 0.1})
			if o == nil {
				b.t.Fatalf("no %s", name)
			}
			return o
		}
		names := []string{"arrow", "spectral_arrow", "trident", "wind_charge", "snowball", "firework_rocket"}
		if b.s.known.iceBall != registry.None {
			names = append(names, "ice_ball")
		}
		for _, health := range []float32{300, 150.5, 150, 1} {
			hurts := func(what, damage string, by, direct *entity.Entity, want bool) {
				b.t.Helper()
				x.SetPause(0)
				b.ents.SetHealth(e, health)
				b.ears.calls = nil
				got := b.ents.Hurt(e, entities.Source{Type: b.ents.Damage(key.MC(damage)).Type, By: by, Direct: direct}, 0.1)
				if got != want || (x.Health < health) != want || (b.ears.count("Hurting wither") == 1) != want {
					b.t.Errorf("%s at %v health: %t, asked %v", what, health, got, b.ears.calls)
				}
			}
			for _, name := range names {
				armored := health <= 150 && !slices.Contains([]string{"snowball", "firework_rocket"}, name)
				hurts(name, "arrow", p.Entity, thing(name, p.Entity), !armored)
			}
			hurts("a player", "player_attack", p.Entity, nil, true)
			hurts("a cow", "mob_attack", cow, nil, true)
			hurts("a zombie", "mob_attack", zombie, nil, false)
			hurts("another wither", "mob_attack", other, nil, false)
			hurts("the skull of another wither", "wither_skull", other, thing("wither_skull", other), false)
			hurts("the explosion of that skull", "explosion", nil, thing("wither_skull", other), false)
			hurts("the explosion of a skull of a player", "explosion", nil, thing("wither_skull", p.Entity), true)
			hurts("an explosion of nobody", "explosion", nil, nil, true)
			hurts("drowning", "drown", nil, nil, false)
			hurts("the void", "out_of_world", nil, nil, true)
		}
	})
}

func TestHitsMakeWithersAngry(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 20.5))
		e := b.summon("wither", at(0.5, 70, 0.5), "{NoAI:1b}")
		b.pass(1)
		m := b.land.withers.mind(e)
		b.hit(p, e, 5)
		if m.heads[0].idle != 0 || m.heads[1].idle != 3 || m.heads[2].idle != 3 || m.foe != p.ID || m.breaks != 20 || len(b.sounds("entity.wither.hurt")) != 1 {
			b.t.Errorf("after a hit it knows %+v", m)
		}
		b.ears.refuse = only("Hurting")
		entities.LivingOf(e).SetPause(0)
		if b.hit(p, e, 5); m.heads[1].idle != 3 || len(b.sounds("entity.wither.hurt")) != 1 {
			b.t.Errorf("after a refused hit it knows %+v", m)
		}
	})
}

func TestWithersBreakBlocks(t *testing.T) {
	eachVersion(t, func(b *lab) {
		// Its column is free, everything around is full.
		special := map[geom.BlockPos]string{pos(1, 64, 0): "bedrock", pos(-1, 65, 1): "water", pos(1, 67, 1): "obsidian", pos(-1, 64, -1): "chest", pos(1, 66, -1): "lava"}
		start := func() *entity.Entity {
			b.fill(-3, 64, -3, 3, 69, 3, "stone")
			b.fill(0, 64, 0, 0, 67, 0, "air")
			for p, what := range special {
				b.set(p.X, p.Y, p.Z, what)
			}
			for _, e := range append(b.all("item"), b.all("wither_skull")...) {
				b.ents.Erase(e, entities.Erased)
			}
			b.news, b.ears.calls = nil, nil
			e := b.summon("wither", at(0.5, 64, 0.5), "{}")
			b.pass(1)
			return e
		}
		// left returns what is still there of the 36 places.
		left := func() (n int) {
			for x := int32(-3); x <= 3; x++ {
				for y := int32(64); y <= 69; y++ {
					for z := int32(-3); z <= 3; z++ {
						inside := max(x, -x) <= 1 && max(z, -z) <= 1 && y <= 67
						there := b.name(x, y, z) != "air"
						if !inside && !there {
							b.t.Errorf("%d %d %d is gone", x, y, z)
						}
						if inside && there {
							n++
						}
					}
				}
			}
			return n
		}
		stop := func(e *entity.Entity) {
			b.ears.refuse, b.ears.meddle = nil, nil
			b.rules["minecraft:mob_griefing"] = 1
			if b.s.here(b.land, e) {
				b.ents.Erase(e, entities.Erased)
			}
		}

		e := start()
		b.hit(nil, e, 1)
		if b.pass(19); left() != 32 || b.ears.count("Changing") != 0 {
			b.t.Errorf("%d blocks after 19 ticks", left())
		}
		b.pass(1)
		if b.name(1, 64, 0) != "bedrock" || b.name(1, 67, 1) != "air" || b.name(-1, 64, -1) != "air" || b.lying("cobblestone") == 0 || b.lying("chest") != 1 {
			b.t.Errorf("around it are %s, %s and %s", b.name(1, 64, 0), b.name(1, 67, 1), b.name(-1, 64, -1))
		}
		if n := b.ears.count("Changing wither"); n != 29 || len(b.events(b.s.known.witherBreaks)) != 1 {
			b.t.Errorf("asked for %d blocks, %d sounds", n, len(b.events(b.s.known.witherBreaks)))
		}
		stop(e)

		e = start()
		for _, y := range []int32{64, 65, 66, 67} { // so that it stays where it is
			b.fill(-1, y, -1, 1, y, -1, "bedrock")
			b.fill(-1, y, 1, 1, y, 1, "bedrock")
			b.set(-1, y, 0, "bedrock")
			b.set(1, y, 0, "bedrock")
		}
		breaks := 0
		for tick := 1; tick <= 100; tick++ {
			if tick%5 == 1 {
				entities.LivingOf(e).SetPause(0)
				b.hit(nil, e, 0.01)
			}
			b.set(1, 65, 0, "stone")
			b.pass(1)
			if n := len(b.events(b.s.known.witherBreaks)); n != breaks {
				if breaks = n; tick%20 != 0 {
					b.t.Errorf("it breaks blocks in tick %d", tick)
				}
			}
		}
		if breaks != 5 {
			b.t.Errorf("with steady hits it breaks blocks %d times", breaks)
		}
		stop(e)

		e = start()
		b.rules["minecraft:mob_griefing"] = 0
		b.hit(nil, e, 1)
		if b.pass(25); left() != 32 || len(b.events(b.s.known.witherBreaks)) != 0 {
			b.t.Errorf("%d blocks although mobs may not", left())
		}
		stop(e)

		e = start()
		b.ears.refuse = only("Changing")
		b.hit(nil, e, 1)
		if b.pass(25); left() != 32 || len(b.events(b.s.known.witherBreaks)) != 0 {
			b.t.Errorf("%d blocks although a listener objects", left())
		}
		stop(e)

		e = start()
		b.ears.meddle = func(call string, _ *entity.Entity, about any) {
			if call == "Changing wither" {
				p := about.(geom.BlockPos)
				b.set(p.X, p.Y, p.Z, "gold_block")
			}
		}
		b.hit(nil, e, 1)
		if b.pass(25); b.name(1, 65, 0) != "gold_block" {
			b.t.Error("it breaks what a listener has put there")
		}
		stop(e)

		e = start()
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Changing wither" && b.ears.count("Changing") == 5 {
				b.ents.Erase(e, entities.Erased)
			}
		}
		b.hit(nil, e, 1)
		if b.pass(25); b.ears.count("Changing") != 5 || len(b.all("wither")) != 0 {
			b.t.Errorf("asked %d times", b.ears.count("Changing"))
		}
		stop(e)
	})
}

func TestWithersBreakOut(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-2, 64, -2, 2, 70, 2, "stone")
		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
		b.pass(25)
		if x := entities.LivingOf(e); b.name(0, 66, 0) != "air" || x.Health >= 300 || x.Health < 290 {
			b.t.Errorf("%s around its eyes, health %v", b.name(0, 66, 0), x.Health)
		}
		b.ents.Erase(e, entities.Erased)
		b.fill(-2, 64, -2, 2, 70, 2, "stone")
		b.witherLure(at(5.5, 64, 0.5))
		b.until("it would look for a target", witherLooks, func() bool { return b.s.now%witherLooks == witherLooks-1 })
		e, b.ears.calls = b.summon("wither", at(0.5, 64, 0.5), "{Health:0.5f}"), nil
		if b.pass(1); !entities.LivingOf(e).Dead() || b.ears.count("Targeting") != 0 {
			b.t.Errorf("the wall has not killed it for good: %v", b.ears.calls)
		}
	})
}

func TestWithersMend(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 64, 0.5), "{Health:100f}")
		b.pass(400)
		if x := entities.LivingOf(e); x.Health != 120 || b.ears.count("Healing wither REGEN") != 20 {
			b.t.Errorf("after 400 ticks it has %v health", x.Health)
		}
		b.ears.refuse = only("Healing")
		if b.pass(100); entities.LivingOf(e).Health != 120 {
			b.t.Error("it mends although a listener objects")
		}
		b.news = nil
		for range 100 * witherTalks {
			b.s.witherMends(b.land, e, nil)
		}
		if n := len(b.sounds("entity.wither.ambient")); n < 60 || n > 150 {
			b.t.Errorf("it talks %d times, not about 100 times", n)
		}
	})
}

func TestSilentWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 64, 0.5), "{Silent:1b}")
		b.fill(-1, 65, -1, 1, 65, 1, "stone")
		b.set(0, 65, 0, "air")
		b.hit(nil, e, 1)
		b.pass(400)
		b.ents.Kill(e)
		b.pass(5)
		if b.lying("cobblestone") == 0 {
			b.t.Error("it breaks nothing")
		}
		for _, n := range b.news {
			if m, ok := n.message.(*out.Sound); ok && strings.HasPrefix(string(m.Name), "minecraft:entity.wither.") {
				b.t.Errorf("it makes the sound %s", m.Name)
			}
		}
		if len(b.events(b.s.known.witherBreaks)) != 0 {
			b.t.Error("it is to be heard when it breaks blocks")
		}
	})
}

func TestWhatWithersLeave(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 60.5))
		cow := b.witherLure(at(60.5, 64, 0.5))
		wolf := b.summon("wolf", at(60.5, 64, 9.5), "{NoAI:1b,Invulnerable:1b}")
		if err := b.ents.Rewrite(wolf, b.ents.Save(wolf).Put("Owner", uuidInts(p.UUID))); err != nil {
			b.t.Fatal(err)
		}
		by := func(o *entity.Entity) entities.Source {
			return entities.Source{Type: b.ents.Damage("minecraft:mob_attack").Type, By: o}
		}
		for _, c := range []struct {
			name          string
			kill          func(e *entity.Entity)
			stars, points int32
		}{
			{"a player", func(e *entity.Entity) { b.hit(p, e, 1e6) }, 1, 50},
			{"a cow", func(e *entity.Entity) { b.ents.Hurt(e, by(cow), 1e6) }, 1, 0},
			{"a command", func(e *entity.Entity) { b.ents.Kill(e) }, 1, 0},
			{"a command after a player", func(e *entity.Entity) { b.hit(p, e, 1); b.pass(100); b.ents.Kill(e) }, 1, 50},
			{"a command long after a player", func(e *entity.Entity) { b.hit(p, e, 1); b.pass(101); b.ents.Kill(e) }, 1, 0},
			{"a wolf of a player", func(e *entity.Entity) { b.ents.Hurt(e, by(wolf), 1e6) }, 1, 50},
			{"a command that names a player", func(e *entity.Entity) { entities.Blame(e, p.Entity); b.ents.Kill(e) }, 1, 50},
			{"a command that names nobody", func(e *entity.Entity) { b.hit(p, e, 1); entities.Blame(e, nil); b.ents.Kill(e) }, 1, 0},
			{"a player, without drops", func(e *entity.Entity) { b.rules["minecraft:mob_drops"] = 0; b.hit(p, e, 1e6) }, 0, 0},
			{"a player, and a listener takes all", func(e *entity.Entity) {
				b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
					if d, ok := about.(*entities.Death); ok {
						if len(d.Drops) != 1 || d.Experience != 50 {
							b.t.Errorf("the listener sees %+v", d)
						}
						d.Drops, d.Experience = nil, 0
					}
				}
				b.hit(p, e, 1e6)
			}, 0, 0},
		} {
			b.news = nil
			e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
			b.pass(1)
			c.kill(e)
			b.pass(5)
			if len(b.bars(p)) != 1 || b.bars(p)[0].Value != 0 || !b.s.here(b.land, e) {
				b.t.Errorf("%s: the bars of a dead wither are %v", c.name, b.bars(p))
			}
			b.pass(25)
			if b.lying("nether_star") != c.stars || b.points() != c.points || len(b.all("wither")) != 0 || len(b.bars(p)) != 0 {
				b.t.Errorf("killed by %s: %d stars, %d points, %d withers", c.name, b.lying("nether_star"), b.points(), len(b.all("wither")))
			}
			if len(b.sounds("entity.wither.death")) != 1 {
				b.t.Errorf("killed by %s: it cries %d times", c.name, len(b.sounds("entity.wither.death")))
			}
			b.rules["minecraft:mob_drops"], b.ears.meddle = 1, nil
			for _, name := range []string{"item", "experience_orb"} {
				for _, o := range b.all(name) {
					b.ents.Erase(o, entities.Erased)
				}
			}
		}

		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b,Health:20f}")
		b.news, b.ears.refuse = nil, only("Dying wither")
		b.hit(p, e, 1e6)
		if b.pass(30); b.witherHealth() != 300 || b.lying("nether_star") != 0 || b.points() != 0 || len(b.sounds("entity.wither.death")) != 0 {
			b.t.Errorf("a refused death: %v health, %d stars", b.witherHealth(), b.lying("nether_star"))
		}
		b.ears.refuse = nil
		b.hit(p, e, 1e6)
		b.pass(5)
		b.restart()
		b.pass(30)
		if len(b.all("wither")) != 0 || b.lying("nether_star") != 1 || b.points() != 50 || b.ears.count("Dying wither") != 12 || len(b.sounds("entity.wither.death")) != 1 {
			b.t.Errorf("a restart while it dies: %d withers, %d stars, %d points, %d deaths", len(b.all("wither")), b.lying("nether_star"), b.points(), b.ears.count("Dying wither"))
		}
	})
}

// TestRestartsOfAFight stops the server after every tick.
func TestRestartsOfAFight(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p := b.join("Anna", at(3.5, 64, 60.5))
		b.rules["minecraft:mob_griefing"] = 0
		b.summon("wither", at(0.5, 64, 0.5), "{Invul:3,Health:280f}")
		for tick := range 12 {
			if tick == 3 && (b.ears.count("Exploding wither") != 1 || b.witherHealth() != 290) {
				b.t.Errorf("%d explosions, %v health", b.ears.count("Exploding wither"), b.witherHealth())
			}
			if tick >= 3 && b.ears.count("Dying") == 0 {
				b.hit(p, b.theWither(), 80)
			}
			b.pass(1)
			b.restart()
			p = b.people["Anna"]
		}
		b.pass(20)
		if b.ears.count("Exploding wither") != 1 || b.ears.count("Dying wither") != 1 || len(b.sounds("entity.wither.death")) != 1 || len(b.all("wither")) != 0 {
			b.t.Errorf("%d withers in the end: %v", len(b.all("wither")), b.ears.calls)
		}
		if b.lying("nether_star") != 1 || b.points() != witherPoints {
			b.t.Errorf("%d stars, %d points", b.lying("nether_star"), b.points())
		}
		if age, _ := b.ents.Save(b.all("item")[0]).Int32("Age"); age > -5000 {
			b.t.Errorf("a star of age %d", age)
		}
	})
}

func TestStarsOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.hit(nil, b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}"), 1e6)
		star := b.all("item")[0]
		was := star.Body
		if age, _ := b.ents.Save(star).Int32("Age"); age != int32(witherStarAge) {
			b.t.Errorf("at once a star of age %d", age)
		}
		b.pass(1)
		age, _ := b.ents.Save(star).Int32("Age")
		if !b.s.here(b.land, star) || age > -5990 || star.Body.Vel == (geom.Vec3{}) && was.Vel != (geom.Vec3{}) || star.Logic.(*entities.Item).Delay <= 0 {
			b.t.Errorf("a star of age %d at %+v", age, star.Body)
		}
		b.ents.DropItem(b.land.Level, at(9.5, 64, 9.5), geom.Vec3{}, item.Stack{Item: b.s.known.star, Count: 2}, 0)
		b.pass(5900)
		b.restart()
		if b.pass(200); b.lying("nether_star") != 1 {
			b.t.Errorf("%d stars after 6100 ticks", b.lying("nether_star"))
		}
		if b.pass(5800); b.lying("nether_star") != 1 {
			b.t.Error("the star of a wither does not live as long as it should")
		}
		if b.pass(200); b.lying("nether_star") != 0 {
			b.t.Error("the star of a wither lives for ever")
		}
	})
}

func TestBarsOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		first := b.summon("wither", at(5.5, 64, 0.5), `{NoAI:1b,Health:50f,attributes:[{id:"minecraft:max_health",base:100d}]}`)
		second := b.summon("wither", at(-60.5, 64, 0.5), `{NoAI:1b,CustomName:"Berta"}`)
		b.pass(1)
		values := map[float32]*out.BossBar{}
		for _, x := range b.bars(p) {
			values[x.Value] = x
		}
		half, full := values[0.5], values[1]
		if len(values) != 2 || half == nil || full == nil || half.Color != 5 || half.Flags != 1 || half.Style != 0 {
			b.t.Fatalf("the bars are %v", b.bars(p))
		}
		if name := fmt.Sprint(half.Title.Value); name != fmt.Sprint(translate("entity.minecraft.wither").Value) || fmt.Sprint(full.Title.Value) != fmt.Sprint(text.Plain("Berta").Value) {
			b.t.Errorf("titles %v and %v", half.Title.Value, full.Title.Value)
		}
		b.carry(p, b.land, at(30.5, 64, 0.5))
		if b.pass(1); len(b.bars(p)) != 1 {
			b.t.Errorf("%d bars far from the second wither", len(b.bars(p)))
		}
		b.carry(p, b.land, at(17.5, 64, 0.5))
		if b.pass(1); len(b.bars(p)) != 1 {
			b.t.Errorf("%d bars, 78 blocks away from the second wither", len(b.bars(p)))
		}
		b.carry(p, b.land, at(0.5, 64, 0.5))
		b.pass(1)
		b.carry(p, b.land, at(17.5, 64, 0.5))
		if b.pass(1); len(b.bars(p)) != 2 {
			b.t.Errorf("%d bars, 78 blocks away from the second wither whose bar was there", len(b.bars(p)))
		}
		b.carry(p, b.land, at(0.5, 64, 0.5))
		b.ents.Move(first, entities.Place{Level: b.in(nether).Level, Pos: at(0.5, 70, 0.5)})
		if b.pass(2); len(b.bars(p)) != 1 {
			b.t.Errorf("%d bars after a wither has moved to another land", len(b.bars(p)))
		}
		b.carry(p, b.in(nether), at(0.5, 64, 0.5))
		if b.pass(1); len(b.bars(p)) != 1 || b.bars(p)[0].Value != 0.5 {
			b.t.Errorf("the bars are %v in the other land", b.bars(p))
		}
		b.carry(p, b.land, at(0.5, 64, 0.5))
		b.unload(second)
		if b.pass(1); len(b.bars(p)) != 0 || len(b.land.witherBars) != 0 {
			b.t.Errorf("%d bars after both are gone", len(b.bars(p)))
		}
		b.summon("wither", at(5.5, 64, 0.5), "{NoAI:1b}")
		if b.pass(1); len(b.bars(p)) != 1 {
			b.t.Error("no bar for a new one")
		}
		b.restart() // the lab looks for bars that are left at the end
		if b.pass(1); len(b.bars(b.people["Anna"])) != 1 {
			b.t.Error("no bar after a restart")
		}
	})
}
