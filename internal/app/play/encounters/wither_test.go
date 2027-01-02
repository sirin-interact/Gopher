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
	"github.com/sirin-interact/gopher/internal/domain/command"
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

// rewrite changes one value of the saved form of a being.
func (b *lab) rewrite(e *entity.Entity, name string, v any) {
	b.t.Helper()
	if err := b.ents.Rewrite(e, b.ents.Save(e).Put(name, v)); err != nil {
		b.t.Fatal(err)
	}
}

func TestChargeOfAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(3.5, 64, 0.5))
		p.Mode = entities.Creative
		e := b.summon("wither", at(0.5, 70, 0.5), newWither)
		health, y := float32(100), 70.0
		for left := witherCharge - 1; left >= 0; left-- {
			b.pass(1)
			switch left {
			case witherCharge - 1:
				y = 70
			case witherCharge - 2:
				y = 69.95296
			case witherCharge - 3:
				y = 69.87826
			}
			if left == 100 {
				b.restart()
				p, e = b.people["Anna"], b.theWither()
				continue // the bar comes with the next tick
			}
			x := entities.LivingOf(e)
			if left < witherCharge-3 {
				y = min(y, max(64, e.Body.Pos.Y)) // it falls on
			}
			if left == 0 {
				y = 64 - 0.04704 // its explosion has just taken the ground from below it
			}
			if x.Health < health || math.Abs(e.Body.Pos.Y-y) > 1e-5 || left < 150 && left > 0 && y != 64 || witherChargeLeft(e) != left {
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
			name   string
			more   string
			before func()
			hole   bool // nobody is asked about an explosion that breaks nothing
			sounds int
		}{
			{"usual", "", func() {}, true, 1},
			{"without griefing", "", func() { b.rules["minecraft:mob_griefing"] = 0 }, false, 1},
			{"silent", ",Silent:1b", func() {}, true, 0},
			{"nobody wants the explosion", "", func() { b.ears.refuse = only("Priming wither") }, false, 1},
			{"nobody wants it to grow", "", func() { b.ears.refuse = only("Healing wither") }, true, 1},
		} {
			b.fill(-3, 61, -3, 3, 66, 3, "dirt")
			b.rules["minecraft:mob_griefing"], b.ears.refuse, b.ears.calls, b.news = 1, nil, nil, nil
			c.before()
			e := b.summon("wither", at(0.5, 64, 0.5), "{Invul:10,Health:100f"+c.more+"}")
			b.pass(10)
			hole := b.name(2, 64, 0) == "air"
			if (b.ears.count("Exploding wither") == 1) != c.hole || hole != c.hole || len(b.events(b.s.known.witherSpawns)) != c.sounds {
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
			b.summon("wither", at(0.5, 80, 0.5), "{Invul:10,Health:100f}")
			b.ears.calls, b.news = nil, nil
			if b.pass(12); len(b.all("wither")) != 0 || !strings.HasPrefix(b.ears.calls[len(b.ears.calls)-1], call) || len(b.events(b.s.known.witherSpawns)) != 0 {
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
		gone, barred := "Targeting wither TARGET_DIED", "Targeting wither TARGET_INVALID"
		if b.data.Version.Protocol < 775 { // Paper 1.21.11 gives one reason for all
			gone, barred = "Targeting wither FORGOT_TARGET", "Targeting wither FORGOT_TARGET"
		}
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
		if b.pass(1); m().heads[0].target != 0 && m().heads[0].target != close.ID || b.ears.count(gone) != 1 {
			b.t.Errorf("it hunts somebody who is gone: %v", b.ears.calls)
		}
		b.ents.Erase(close, entities.Erased)
		b.pass(11)

		p := b.join("Anna", at(9.5, 64, 0.5))
		if b.pass(11); m().heads[0].target != p.ID || b.ears.count("Targeting wither CLOSEST_PLAYER") == 0 {
			b.t.Errorf("it does not hunt a player: %v", b.ears.calls)
		}
		b.ears.refuse, b.ears.calls = only("Launching", "Hurting", "Targeting wither FORGOT_TARGET", "Targeting wither CLOSEST_PLAYER"), nil
		entities.LivingOf(e).Attributes.SetBase(b.s.known.followRange, 2)
		if b.pass(20); m().heads[0].target != p.ID || b.ears.count("Targeting wither FORGOT_TARGET") != 1 {
			b.t.Errorf("it gives up a target although somebody objects: %v", b.ears.calls)
		}
		b.ears.calls = nil
		b.ents.SetMode(p, entities.Creative)
		if b.pass(1); m().heads[0].target != 0 || b.ears.count(barred) != 1 {
			b.t.Errorf("it hunts somebody in creative mode: %v", b.ears.calls)
		}
		b.ents.SetMode(p, entities.Survival)
		entities.LivingOf(e).Attributes.SetBase(b.s.known.followRange, 40)
		b.ears.refuse = only("Launching", "Hurting")
		b.pass(11)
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
			if call == gone {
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
		if n := b.ears.count("Targeting"); n != 50 {
			b.t.Errorf("it looks for somebody %d times in 100 ticks", n)
		}
	})
}

// TestWhomWithersNotice is about those who hide from the heads that look for somebody new.
func TestWhomWithersNotice(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Hurting player", "Hurting cow", "Launching")
		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
		p := b.join("Anna", at(0.5, 64, 0.5))
		unseen := b.data.ID("minecraft:mob_effect", "minecraft:invisibility")
		looks := func() (heads [2]bool) {
			m := &witherMind{age: 1}
			b.pass(1)
			b.s.witherSeeks(b.land, e, m)
			b.s.sideHeadShoots(b.land, e, m, 1)
			return [2]bool{m.heads[0].target != 0, m.heads[1].target != 0}
		}
		for _, c := range []struct {
			name              string
			sneaks, invisible bool
			armor             int
			middle, side      float64 // blocks from which on nobody notices them
		}{
			{"usual", false, false, 0, 40, 20}, {"sneaking", true, false, 0, 32, 16},
			{"invisible", false, true, 0, 2.8, 2}, {"invisible with one piece of armor", false, true, 1, 7, 3.5}, {"invisible with two", false, true, 2, 14, 7},
			{"invisible with three", false, true, 3, 21, 10.5}, {"invisible in armor", false, true, 4, 28, 14}, {"invisible and sneaking", true, true, 4, 22.4, 11.2},
		} {
			b.ents.SetSneaking(p, c.sneaks)
			b.ents.RemoveEffect(p.Entity, unseen, entities.ByOrder)
			if c.invisible {
				b.ents.AddEffect(p.Entity, entities.Effect{ID: unseen, Ticks: entities.Endless}, entities.ByOrder, nil)
			}
			for i := range 4 {
				p.Inventory.Set(36+i, item.Stack{Item: b.data.ID(itemTypes, "minecraft:stone"), Count: int32(min(max(c.armor-i, 0), 1))})
			}
			for i, reach := range []float64{c.middle, c.side} {
				for _, off := range []float64{-0.05, 0.05} {
					b.carry(p, b.land, e.Body.Pos.Plus(geom.Vec3{X: reach + off}))
					if got := looks()[i]; got != (off < 0) {
						b.t.Errorf("%s: head %d notices a player %.2f away: %t", c.name, i, reach+off, got)
					}
				}
			}
		}
		b.leave(p)
		cow := b.summon("cow", at(3.4, 64, 0.5), "{NoAI:1b,active_effects:[{id:invisibility,duration:-1}]}")
		if b.pass(1); looks() != [2]bool{} {
			b.t.Error("it notices an invisible cow")
		}
		b.ents.Erase(cow, entities.Erased)

		b.fill(5, 64, -10, 5, 90, 10, "barrier")
		cow = b.witherLure(at(9.5, 64, 0.5))
		if looks() != [2]bool{} {
			b.t.Error("it notices a cow behind a wall")
		}
		far := b.witherLure(at(0.5, 64, 15.5))
		m := &witherMind{age: 1}
		if b.s.witherSeeks(b.land, e, m); m.heads[0].target != far.ID {
			b.t.Errorf("it hunts %d, not the other cow %d", m.heads[0].target, far.ID)
		}
		m.foe = cow.ID
		if b.s.witherSeeks(b.land, e, m); m.heads[0].target != cow.ID {
			b.t.Error("it does not mind who hurt it from behind a wall")
		}
	})
}

func TestWithersSpareTheirTeam(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
		mate, other := b.witherLure(at(0.5, 64, 4.5)), b.witherLure(at(0.5, 64, 12.5))
		b.teams = map[entity.ID]string{e.ID: "red", mate.ID: "red", other.ID: "blue"}
		m := &witherMind{age: 1}
		b.pass(1)
		b.s.witherSeeks(b.land, e, m)
		b.s.sideHeadShoots(b.land, e, m, 1)
		if m.heads[0].target != other.ID || m.heads[1].target != other.ID {
			b.t.Errorf("the heads aim at %d and %d, not at %d of another team", m.heads[0].target, m.heads[1].target, other.ID)
		}
		m.foe = mate.ID
		if b.s.witherSeeks(b.land, e, m); m.heads[0].target != other.ID {
			b.t.Error("it strikes back at a mate")
		}
	})
}

// TestWithersForget builds a wall between a wither and its target.
func TestWithersForget(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e, cow, pig := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}"), b.witherLure(at(9.5, 64, 0.5)), b.summon("pig", at(9.5, 64, 3.5), "{NoAI:1b}")
		wall := func(name string) { b.fill(5, 64, -10, 5, 90, 10, name) }
		for _, c := range []struct {
			name        string
			hits        []int  // ticks of hits
			built, open int    // ticks from which on the wall is there and has a hole, for 10 ticks
			pig         int    // tick in which a pig hits it, too
			told        string // what a listener says to that: "no", "the cow instead" or nothing
			ends        int    // tick in which it has forgotten, 0 for never
		}{
			{name: "hit", hits: []int{0}, ends: 302}, {name: "hit twice", hits: []int{0, 150}, ends: 302}, {name: "hit, seen for a while", hits: []int{0}, open: 200, ends: 511},
			{name: "hit in sight", hits: []int{0}, built: 100, ends: 401}, {name: "found", built: 100}, {name: "found, then hit", hits: []int{50}, built: 100, ends: 401},
			{name: "hit, then by a pig", hits: []int{0}, pig: 100, ends: 402}, {name: "hit, then by a pig that it may not hunt", hits: []int{0}, pig: 100, told: "no", ends: 302},
			{name: "hit, then by a pig instead of which it shall hunt the cow", hits: []int{0}, pig: 100, told: "the cow instead", ends: 302},
		} {
			b.ears.refuse, b.ears.meddle = only("Hurting", "Launching"), nil
			m, ended := &witherMind{age: 1}, 0
			wall("air")
			for i := range 700 {
				if slices.Contains(c.hits, i) {
					m.foe = cow.ID
				}
				if i > 0 && i == c.pig {
					switch m.foe = pig.ID; c.told {
					case "no":
						b.ears.refuse = only("Targeting wither TARGET_ATTACKED_ENTITY")
					case "the cow instead":
						b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
							if to, ok := about.(**entity.Entity); ok && *to == pig {
								*to = cow
							}
						}
					}
				}
				if i == c.built || c.open > 0 && i == c.open+10 {
					wall("barrier")
				} else if c.open > 0 && i == c.open {
					wall("air")
				}
				b.pass(1)
				had := m.heads[0].target
				if b.s.witherSeeks(b.land, e, m); had != 0 && m.heads[0].target == 0 {
					ended = i
					break
				}
			}
			if ended != c.ends {
				b.t.Errorf("%s: it forgets in tick %d, not %d", c.name, ended, c.ends)
			}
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
					if ahead := yawOf(cow.Body.Pos.Minus(e.Body.Pos)); e.Body.HeadYaw != ahead || !armored && e.Body.Rot.Pitch != 30 {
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

		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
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
		cow := b.witherLure(at(12.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 65, 0.5), "{}")
		b.land.withers.mind(e).foe = cow.ID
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
			if list := b.bars(p); len(list) != 1 || list[0].Value != 1 {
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
		for _, data := range []string{"{NoAI:1b,Health:200f}", "{Invul:100,Health:200f}"} {
			b.ears.calls = nil
			e := b.summon("wither", at(0.5, 70, 0.5), data)
			for id := range b.data.Effects {
				if b.ents.AddEffect(e, entities.Effect{ID: registry.ID(id), Ticks: 1000}, entities.ByOrder, nil) {
					b.t.Errorf("%s takes %s", data, b.data.Reg[effectTypes].Key(registry.ID(id)))
				}
			}
			if b.pass(1); len(entities.LivingOf(e).Effects()) != 0 || b.ears.count("Afflicting") != 0 {
				b.t.Errorf("%s: effects %v, %v", data, entities.LivingOf(e).Effects(), b.ears.calls)
			}
			b.ents.Erase(e, entities.Erased)
		}
		for kind, health := range map[string]float32{"healing": 194, "harming": 204} { // it is undead
			e := b.summon("wither", at(0.5, 70, 0.5), "{NoAI:1b,Health:200f}")
			b.summon("splash_potion", at(0.5, 74, 0.5), `{Item:{id:"minecraft:splash_potion",count:1,components:{"minecraft:potion_contents":{potion:"minecraft:`+kind+`"}}},Motion:[0d,-0.5d,0d]}`)
			if b.pass(5); entities.LivingOf(e).Health != health {
				b.t.Errorf("a potion of %s leaves %v health", kind, entities.LivingOf(e).Health)
			}
			b.ents.Erase(e, entities.Erased)
		}
		e := b.summon("wither", at(0.5, 70, 0.5), `{active_effects:[{id:"minecraft:speed",duration:100,amplifier:1b}]}`)
		if b.pass(5); len(entities.LivingOf(e).Effects()) != 1 {
			b.t.Error("it loses what it was saved with")
		}
	})
}

// TestStrollsOfWithers is about withers without a target, on their own floors.
func TestStrollsOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching")
		b.fill(-40, 63, -40, 40, 63, 40, "stone")
		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
		m, ticks := b.land.withers.mind(e), 20000
		strolls, nodded, high := 0, 0, [witherLow + 1]int{}
		for range ticks {
			was, busy := e.Body, len(m.way.places) > 0
			if b.pass(1); max(math.Abs(e.Body.Pos.X), math.Abs(e.Body.Pos.Z)) > 30 {
				b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(0.5, 64, 0.5)})
				m.way.stop()
				e.Body.Vel = geom.Vec3{}
				continue
			}
			goes := len(m.way.places) > 0
			if nods := math.Abs(math.Remainder(float64(e.Body.HeadYaw-was.HeadYaw), 360)); !goes && !busy && nods > witherGlances+0.01 {
				b.t.Fatalf("its head turns by %.1f degrees in a tick", nods)
			} else if nods > 0 {
				nodded++
			}
			if floats, _ := e.Meta[b.s.known.weightless].(bool); floats != goes {
				b.t.Fatalf("on a way: %t, without weight: %t", goes, floats)
			}
			if !goes || busy {
				continue
			}
			strolls++
			end := m.way.end
			if far := max(math.Abs(float64(end.X)+0.5-was.Pos.X), math.Abs(float64(end.Z)+0.5-was.Pos.Z)); far > witherWide+1 {
				b.t.Fatalf("it goes %.1f blocks to a side", far)
			}
			if up := e.Body.Pos.Y - was.Pos.Y; was.OnGround && math.Abs(up-0.31296) > 1e-5 && end.Y > 64 { // 0.36 - 0.6*0.0784
				b.t.Fatalf("it leaves the ground with %.2f blocks per tick", up)
			}
			if was.OnGround {
				high[end.Y-64]++
			}
		}
		if strolls < ticks/300 || strolls > ticks/100 || high[0] > strolls/3 || min(high[1], high[2], high[3]) < strolls/10 {
			b.t.Errorf("%d strolls in %d ticks, %v of them so many blocks above the ground", strolls, ticks, high)
		}
		if len(b.sounds("block.stone.step")) == 0 || nodded < ticks/100 {
			b.t.Errorf("no steps are heard, or it looks around too seldom: in %d ticks", nodded)
		}
	})
}

// TestTurnsOfWithers shows that the body looks at once where it flies, and that the head follows a target.
func TestTurnsOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching", "Hurting cow")
		b.witherLure(at(20.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
		b.pass(1)
		for i := 1; i <= 4; i++ {
			if want := float32(max(-90, -30*i)); e.Body.HeadYaw != want && e.Body.HeadYaw != want+360 {
				b.t.Errorf("after %d ticks its head looks to %v instead of %v", i, e.Body.HeadYaw, want)
			}
			if b.pass(1); e.Body.Rot.Yaw != 270 && e.Body.Rot.Yaw != -90 {
				b.t.Errorf("it looks to %v after a quarter turn", e.Body.Rot.Yaw)
			}
		}
	})
}

// TestWaysOfWithers puts a roof above a target: a wither lands on it and stays above the target.
func TestWaysOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching", "Hurting cow")
		b.fill(12, 68, -8, 28, 68, 8, "obsidian")
		b.witherLure(at(20.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
		m, hunts := b.land.withers.mind(e), 0
		for range 600 {
			if b.pass(1); m.way.hunts {
				hunts++
			}
		}
		if e.Body.Pos.Y != 69 || math.Hypot(e.Body.Pos.X-20.5, e.Body.Pos.Z-0.5) > 4 || hunts == 0 {
			b.t.Errorf("it is at %v after %d ticks on a way", e.Body.Pos, hunts)
		}
		if entities.TargetOf(e) != b.all("cow")[0].ID {
			b.t.Error("nobody else knows its target")
		}
		b.ents.Erase(b.all("cow")[0], entities.Erased)
		if b.pass(2); m.way.hunts {
			b.t.Error("it still follows somebody who is gone")
		}
	})
}

// TestWhereWaysBegin puts withers in the upper and in the lower half of a block, whose way to a target begins in different blocks.
func TestWhereWaysBegin(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.witherLure(at(25.5, 64, 0.5))
		for y, want := range map[float64]int32{66.4: 66, 66.6: 67} {
			e := b.summon("wither", at(0.5, y, 0.5), "{}")
			if b.pass(1); b.land.withers.mind(e).way.whole[0].Y != want {
				b.t.Errorf("from %v it goes to %v", y, b.land.withers.mind(e).way.whole)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// TestNoWayTwice lets a wither look again for a way that it has just gone, which it takes only when it has given it up.
func TestNoWayTwice(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e, m := b.summon("wither", at(0.5, 70, 0.5), "{}"), &witherMind{}
		finds := func() int {
			b.s.witherFinds(b.land, e, m, geom.BlockPos{X: 6, Y: 72}, 0, 40)
			return len(m.way.places)
		}
		if n := finds(); n == 0 {
			b.t.Fatal("there is no way")
		}
		m.way.places = nil // it has come to the end
		if n := finds(); n != 0 {
			b.t.Errorf("it goes the same %d steps again", n)
		}
		if m.way.stop(); finds() == 0 {
			b.t.Error("it does not try again after it has given up")
		}
	})
}

// speeds counts how often clients have heard of the speed of somebody.
func (b *lab) speeds(e *entity.Entity) (n int) {
	for _, x := range b.news {
		if m, ok := x.message.(*out.EntityVelocity); ok && m.ID == int32(e.ID) {
			n++
		}
	}
	return n
}

// TestWithersStartLow lets one go to a target beside it: it stays on the ground until it has seen that for some ticks, and shoots
// later still.
func TestWithersStartLow(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		b.ears.refuse = only("Launching", "Hurting cow")
		b.witherLure(at(0.5, 64, 2))
		waits := map[int]bool{}
		for i := 0; i < 30 && len(waits) < 2; i++ { // one of two begins a tick later
			e, n := b.summon("wither", at(0.5, 64, 0.5), "{Invul:5}"), 0
			for b.pass(5); e.Body.Pos.Z == 0.5 && n < 9; n++ {
				if b.pass(1); e.Body.Pos.Z == 0.5 && e.Body.Rot.Pitch != 0 {
					b.t.Error("it looks at a target too early")
				}
			}
			if e.Body.Pos.Y != 64 || math.Abs(e.Body.Pos.Z-0.86) > 1e-5 {
				b.t.Fatalf("it starts to %v after %d ticks", e.Body.Pos, n)
			}
			if b.pass(1); e.Body.Pos.Y != 64 || math.Abs(e.Body.Pos.Z-1.41656) > 1e-5 {
				b.t.Fatalf("it goes on to %v", e.Body.Pos)
			}
			if b.pass(1); math.Abs(e.Body.Pos.Y-64.3) > 1e-5 {
				b.t.Errorf("it does not rise: %v", e.Body.Pos)
			}
			b.land.withers.mind(e).heads[1].next, b.land.withers.mind(e).heads[2].next = 1<<40, 1<<40
			b.pass(37)
			was := b.ears.count("Launching wither_skull")
			if b.pass(1); b.ears.count("Launching wither_skull") != was+1 {
				b.t.Errorf("the middle head does not shoot 40 ticks after it has begun")
			}
			waits[n] = true
			b.ents.Erase(e, entities.Erased)
		}
		if !waits[1] || !waits[2] {
			b.t.Errorf("they begin after %v ticks", waits)
		}
	})
}

// TestWithersArePushed puts a cow into a wither, which moves away from it.
func TestWithersArePushed(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, alone := range []bool{true, false} {
			e := b.summon("wither", at(0.5, 64, 0.5), "{Invul:100}")
			e.Body.Vel.X = 0.0029 // slower than 0.003 is no speed at all
			if !alone {
				b.summon("cow", at(0.5, 64, 1), "{NoAI:1b}")
			}
			b.pass(1)
			if e.Body.Vel.X != 0 {
				b.t.Errorf("it slides with %v", e.Body.Vel.X)
			}
			if v, want := e.Body.Vel.Z, -0.0707107; alone && v != 0 || !alone && math.Abs(v-want) > 1e-6 {
				b.t.Errorf("alone %t: it is as fast as %v", alone, e.Body.Vel)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// TestStepsOfWithers lets one follow a cow close above the ground.
func TestStepsOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, c := range []struct {
			name, more string
			heard      bool
		}{{"low", ",Health:100f", true}, {"high", "", false}, {"low and silent", ",Health:100f,Silent:1b", false}} {
			b.ears.refuse, b.news = only("Launching", "Hurting cow"), nil
			b.fill(-1, 63, -1, 40, 63, 1, "stone")
			e, cow := b.summon("wither", at(0.5, 64, 0.5), "{NoGravity:1b"+c.more+"}"), b.witherLure(at(20.4, 64, 0.5))
			b.pass(60)
			went, steps := e.Body.Pos.X-0.5, len(b.sounds("block.stone.step"))
			if want := int(went * 0.6); went < 12 || (steps > 0) != c.heard || c.heard && (steps < want-1 || steps > want+1) {
				b.t.Errorf("%s: %d steps for %.1f blocks", c.name, steps, went)
			}
			for _, x := range b.sounds("block.stone.step") {
				if m := x.message.(*out.Sound); m.Volume != 0.15 || m.Pitch != 1 {
					b.t.Errorf("%s: %+v", c.name, m)
				}
			}
			b.ents.Erase(e, entities.Erased)
			b.ents.Erase(cow, entities.Erased)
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
			hurts("the void by a cow", "out_of_world", cow, nil, true)
			hurts("the void by a zombie", "out_of_world", zombie, nil, false)
			hurts("the void by another wither", "out_of_world", other, nil, false)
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
		if m.heads[0].idle != 0 || m.heads[1].idle != 3 || m.heads[2].idle != 3 || m.foe != p.ID || m.breaks != 20 {
			b.t.Errorf("after a hit it knows %+v", m)
		}
		if b.pass(1); len(b.sounds("entity.wither.hurt")) != 1 {
			b.t.Error("nobody hears that it is hurt")
		}
		if n := b.speeds(e); n != 1 {
			b.t.Errorf("clients hear %d times how fast it is", n)
		}
		b.ears.refuse = only("Hurting")
		entities.LivingOf(e).SetPause(0)
		idle := m.heads[1].idle
		b.hit(p, e, 5)
		if b.pass(1); m.heads[1].idle > idle || len(b.sounds("entity.wither.hurt")) != 1 {
			b.t.Errorf("after a refused hit it knows %+v", m)
		}
		b.ears.refuse, b.ears.calls = nil, nil
		b.hit(p, e, 5)
		m.heads[1].idle, m.breaks, m.foe = 0, 0, 0
		cow := b.witherLure(at(20.5, 64, 0.5))
		for i, by := range []*entity.Entity{p.Entity, cow, nil, b.summon("zombie", at(20.5, 64, 9.5), "{NoAI:1b}"), e} {
			b.ents.Hurt(e, entities.Source{Type: b.ents.Damage("minecraft:mob_attack").Type, By: by}, 5)
			if want := min(int32(i+1), 3) * 3; m.heads[1].idle != want || m.breaks != 20 || m.foe != 0 {
				b.t.Errorf("after hit %d in the pause of another one it knows %+v", i, m)
			}
		}
		if b.ears.count("Hurting wither") != 1 {
			b.t.Errorf("others hear of hits that hurt nobody: %v", b.ears.calls)
		}
		if b.pass(1); len(b.sounds("entity.wither.hurt")) != 2 {
			b.t.Error("nobody hears the second hit")
		}
		if b.hit(p, e, 9); b.ears.count("Hurting wither") != 2 {
			b.t.Error("a harder hit in the pause of another one does not hurt")
		}
		if b.pass(1); len(b.sounds("entity.wither.hurt")) != 2 {
			b.t.Error("a harder hit in the pause of another one is heard")
		}
	})
}

// TestHitsMakeWithersAngryElsewhere sends a wither to another world, as a plugin does.
func TestHitsMakeWithersAngryElsewhere(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 70, 0.5), "{NoAI:1b}")
		b.pass(1)
		e = b.ents.Move(e, entities.Place{Level: b.in(nether).Level, Pos: at(0.5, 70, 0.5)})
		b.pass(1)
		b.hit(nil, e, 5)
		m := b.in(nether).withers.mind(e)
		m.heads[1].idle, m.breaks = 0, 0
		if b.hit(nil, e, 5); m.heads[1].idle != 3 || m.breaks != 20 {
			b.t.Errorf("after a hit in the pause of another one it knows %+v", m)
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
		b.ears.refuse = only("Launching")
		b.fill(-2, 64, -2, 2, 70, 2, "stone")
		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
		b.pass(25)
		if x := entities.LivingOf(e); b.name(0, 66, 0) != "air" || x.Health >= 300 || x.Health < 290 {
			b.t.Errorf("%s around its eyes, health %v", b.name(0, 66, 0), x.Health)
		}
		b.ents.Erase(e, entities.Erased)
		b.fill(-2, 64, -2, 2, 70, 2, "stone")
		b.witherLure(at(5.5, 64, 0.5))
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
		b.ears.refuse = nil
		for offset := range 3 { // its own age counts, not the time of the server
			b.pass(7 + offset)
			for _, c := range []struct {
				data   string
				ticks  int
				health float32
			}{{"{Health:100f}", 19, 100}, {"{Health:100f}", 20, 101}, {"{Health:100f,Invul:17}", 9, 100}, {"{Health:100f,Invul:17}", 10, 110}} {
				e := b.summon("wither", at(0.5, 80, 0.5), c.data)
				if b.pass(c.ticks); entities.LivingOf(e).Health != c.health {
					b.t.Errorf("%s has %v health after %d ticks", c.data, entities.LivingOf(e).Health, c.ticks)
				}
				b.ents.Erase(e, entities.Erased)
			}
		}
	})
}

// TestVoiceOfWithers is also about withers that do nothing else.
func TestVoiceOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching")
		for _, data := range []string{"{NoAI:1b}", "{Invul:30000}", "{NoGravity:1b}"} {
			e, last, n := b.summon("wither", at(0.5, 64, 0.5), data), -witherRests, 0
			for tick := range 12000 {
				if b.news = nil; tick%200 == 0 { // it stays where it is loaded
					b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(0.5, 64, 0.5)})
				}
				if b.pass(1); len(b.sounds("entity.wither.ambient")) == 0 {
					continue
				}
				if n++; tick-last <= witherRests {
					b.t.Fatalf("%s: it talks again after %d ticks", data, tick-last)
				}
				last = tick
			}
			if n < 80 || n > 120 {
				b.t.Errorf("%s: it talks %d times, not about 100 times", data, n)
			}
			b.ents.Erase(e, entities.Erased)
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
		if n := len(b.events(b.s.known.witherBreaks)); (n > 0) != (b.data.Version.Name != "26.4.1") {
			b.t.Errorf("it is heard %d times when it breaks blocks", n)
		}
	})
}

func TestWhatWithersLeave(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 60.5))
		cow := b.witherLure(at(60.5, 64, 0.5))
		wolf := b.summon("wolf", at(60.5, 64, 9.5), "{NoAI:1b,Invulnerable:1b}")
		if err := b.ents.Rewrite(wolf, b.ents.Save(wolf).Put("Owner", p.UUID.Ints())); err != nil {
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
			{"a command after a player", func(e *entity.Entity) { b.hit(p, e, 1); b.pass(99); b.ents.Kill(e) }, 1, 50},
			{"a command long after a player", func(e *entity.Entity) { b.hit(p, e, 1); b.pass(100); b.ents.Kill(e) }, 1, 0},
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
			if len(b.bars(p)) != 1 || b.bars(p)[0].Value != 1 || !b.s.here(b.land, e) {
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
			if tick == 3 && (b.ears.count("Priming wither") != 1 || b.witherHealth() != 280) { // its age is not saved
				b.t.Errorf("%d explosions, %v health", b.ears.count("Priming wither"), b.witherHealth())
			}
			if tick >= 3 && b.ears.count("Dying") == 0 {
				b.hit(p, b.theWither(), 80)
			}
			b.pass(1)
			b.restart()
			p = b.people["Anna"]
		}
		b.pass(20)
		if b.ears.count("Priming wither") != 1 || b.ears.count("Dying wither") != 1 || len(b.sounds("entity.wither.death")) != 1 || len(b.all("wither")) != 0 {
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
		first := b.summon("wither", at(5.5, 64, 0.5), `{Health:50f,attributes:[{id:"minecraft:max_health",base:100d}]}`)
		b.pass(1)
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
		if name := fmt.Sprint(half.Title.Value); name != fmt.Sprint(command.Translate("entity.minecraft.wither").Value) || fmt.Sprint(full.Title.Value) != fmt.Sprint(text.Plain("Berta").Value) {
			b.t.Errorf("titles %v and %v", half.Title.Value, full.Title.Value)
		}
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

// TestWhoSeesTheBarOfAWither is about everybody whose client knows the wither.
func TestWhoSeesTheBarOfAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
		for _, c := range []struct {
			at   geom.Vec3
			want int
		}{{at(160, 64, 0.5), 1}, {at(161, 64, 0.5), 0}, {at(0.5, 300, 0.5), 1}, {at(120.5, 64, 120.5), 0}, {at(100.5, 64, 100.5), 1}} {
			b.carry(p, b.land, c.at)
			if b.pass(1); len(b.bars(p)) != c.want {
				b.t.Errorf("%d bars at %v", len(b.bars(p)), c.at)
			}
		}
		for _, knows := range []bool{false, true, false} {
			b.s.env.Watchers = func(_ *entity.Entity, f func(entity.ID)) {
				if f(p.ID + 1000); knows {
					f(p.ID)
				}
			}
			if b.pass(1); len(b.bars(p)) == 1 != knows {
				b.t.Errorf("%d bars, but the client knows the wither: %t", len(b.bars(p)), knows)
			}
		}
	})
}

// TestValuesOfTheBarOfAWither shows that a bar changes only while its wither does something by itself.
func TestValuesOfTheBarOfAWither(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 80.5))
		see := func(when string, want ...float32) {
			b.t.Helper()
			for i, want := range want {
				if b.pass(1); len(b.bars(p)) != 1 || max(b.bars(p)[0].Value-want, want-b.bars(p)[0].Value) > 1e-6 {
					b.t.Fatalf("%s, tick %d: the bars are %+v instead of %v", when, i, b.bars(p)[0], want)
				}
			}
		}
		e := b.summon("wither", at(0.5, 64, 9.5), "{Invul:3}")
		see("in the first tick", 1-2.0/220)
		if n := p.Client.(*client).told; n != 2 {
			b.t.Errorf("%d operations in the first tick, a new bar is full and then changes", n)
		}
		b.ents.Erase(e, entities.Erased)
		b.pass(1)
		e = b.summon("wither", at(0.5, 64, 9.5), "{NoAI:1b,Health:100f,Invul:3}")
		see("without a will", 1, 1)
		b.rewrite(e, "NoAI", int8(0))
		see("in its charge", 1-2.0/220, 1-1.0/220, 1, 1.0/3)
		b.rewrite(e, "NoAI", int8(1))
		b.rewrite(e, "Health", float32(50))
		see("hurt without a will", 1.0/3, 1.0/3)
		b.rewrite(e, "NoAI", int8(0))
		see("with a will again", 1.0/6)
		b.hit(p, e, 1000)
		see("dying", 1.0/6, 1.0/6)
	})
}

// Every bar is looked at in every tick, so a crowd around several withers must not make garbage.
func TestBarsOfACrowdDoNotAllocate(t *testing.T) {
	newLab(t, loadPack(t, versions[len(versions)-1]), overworld).run(func(b *lab) {
		e := b.summon("wither", at(0.5, 70, 0.5), "{NoAI:1b}")
		b.join("Anna", at(3.5, 64, 0.5))
		b.pass(5)
		few := testing.AllocsPerRun(20, func() { b.s.showWithers(b.land) })
		for i := range 200 {
			b.join(fmt.Sprint(i), at(3.5, 64, 0.5))
		}
		b.pass(5)
		if n := len(b.land.witherBar(e).viewers); n != 201 {
			b.t.Fatalf("%d players see the bar", n)
		}
		if many := testing.AllocsPerRun(20, func() { b.s.showWithers(b.land) }); many > few {
			b.t.Errorf("the bar takes %v allocations for one player and %v for 201", few, many)
		}
	})
}

// TestWithersGiveUp puts a wall with a window between a wither and its target. It gives up a place that it has not come to in
// 101 ticks, unless it has flown 9 blocks in that time. Up to 26.3 it has 100 ticks for each block to that place.
// swift is the data of a wither with these speeds in the air and on the ground.
func swift(flies, walks string) string {
	return `{attributes:[{id:"minecraft:flying_speed",base:` + flies + `d},{id:"minecraft:movement_speed",base:` + walks + `d}]}`
}

// TestWithersGiveUp lets withers fly at walls with a window, behind which their target is so many blocks away. The ticks are those of
// official ones.
func TestWithersGiveUp(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		b.ears.refuse = only("Launching")
		for _, c := range []struct {
			speed            string
			wall, behind     int32
			patient, watches int // up to 26.3 and after that, 0 for not at all
		}{{"0.6", 12, 13, 269, 109}, {"0.6", 13, 13, 269, 210}, {"0.3", 6, 5, 0, 211}, {"0.9", 14, 5, 165, 114}, {"0.9", 24, 5, 201, 201}, {"1.2", 12, 5, 126, 114}, {"1.2", 22, 5, 152, 108}} {
			want := c.watches
			if b.s.data.Version.Data <= version263 {
				want = c.patient
			}
			b.fill(c.wall, 64, -10, c.wall, 73, 10, "stone")
			b.fill(c.wall, 65, 0, c.wall, 66, 0, "air")
			pig := b.summon("pig", at(float64(c.wall+c.behind)+0.5, 64, 0.5), "{NoAI:1b,PersistenceRequired:1b}")
			e := b.summon("wither", at(0.5, 64, 0.5), swift(c.speed, "0.6"))
			n, weightless := 30, func() bool { is, _ := e.Meta[b.s.known.weightless].(bool); return is }
			for b.pass(n); weightless() && n < 300; n++ { // before that it needs no way while it sees the target
				b.pass(1)
			}
			if n != want && (want != 0 || n < 300) {
				b.t.Errorf("behind the wall at %d with speed %s it gives up after %d ticks, want %d", c.wall, c.speed, n, want)
			}
			if b.pass(1); !weightless() {
				b.t.Error("it does not try again at once")
			}
			b.ents.Erase(pig, entities.Erased)
			b.ents.Erase(e, entities.Erased)
			b.fill(c.wall, 64, -10, c.wall, 73, 10, "air")
		}
	})
}

// TestForceOfWithers compares the force of withers on a way, which their attributes decide.
func TestForceOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, c := range []struct {
			flies, walks string
			air, ground  float64
		}{{"0.6", "0.6", 0.012, 0.36}, {"0.3", "0.6", 0.006, 0.36}, {"1.2", "0.6", 0.01414, 0.36}, {"0.6", "0.3", 0.012, 0.09}, {"0.6", "1.2", 0.012, 0.84853}} {
			e := b.summon("wither", at(0.5, 70, 0.5), swift(c.flies, c.walks))
			if air, ground := b.s.witherDrives(e, false), b.s.witherDrives(e, true); math.Abs(air-c.air) > 1e-5 || math.Abs(ground-c.ground) > 1e-5 {
				b.t.Errorf("speeds %s and %s give %v in the air and %v from the ground", c.flies, c.walks, air, ground)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// TestWithersStayAtWalls puts a target close behind a high wall: official withers never get over it.
func TestWithersStayAtWalls(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		b.ears.refuse = only("Launching")
		b.fill(12, 64, -10, 12, 73, 10, "stone")
		b.fill(12, 65, 0, 12, 66, 0, "air")
		b.witherLure(at(17.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 64, 0.5), "{}")
		for n := range 600 {
			if b.pass(1); e.Body.Pos.Y > 70 || e.Body.Pos.X > 12 {
				b.t.Fatalf("after %d ticks it is at %v", n+1, e.Body.Pos)
			}
		}
	})
}

// TestWithersRest counts the places at which a wither looks that has come to the end of its way: none until something changes.
func TestWithersRest(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		b.ears.refuse = only("Launching")
		b.fill(8, 68, -6, 36, 68, 6, "stone")
		b.witherLure(at(30.5, 64, 0.5))
		b.summon("wither", at(0.5, 64, 0.5), "{}")
		looked := func(ticks int) int {
			b.land.paths.Looked = 0
			b.pass(ticks)
			return b.land.paths.Looked
		}
		b.pass(600)
		if n := looked(100); n != 0 {
			b.t.Errorf("it looks at %d places while it rests", n)
		}
		b.fill(20, 80, 0, 20, 80, 0, "stone")
		if n := looked(1); n == 0 {
			b.t.Error("it does not look again when a block has changed")
		}
	})
}

// TestWithersShootFromWhereTheyWere looks at the skulls of one that flies past: they leave its head before it moves, and look
// where it has looked.
func TestWithersShootFromWhereTheyWere(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		b.fill(-1, 63, -1, 25, 63, 1, "stone")
		b.witherLure(at(20.5, 64, 0.5))
		e, shots := b.summon("wither", at(0.5, 64, 0.5), "{Health:100f}"), 0
		for range 45 {
			was, seen := e.Body, len(b.all("wither_skull"))
			b.pass(1)
			list := b.all("wither_skull")
			if len(list) <= seen {
				continue
			}
			skull := list[len(list)-1]
			for _, o := range list {
				if o.Age < skull.Age {
					skull = o
				}
			}
			head, near := skull.Body.Pos, false
			for i := range 3 {
				near = near || length(head.Minus(skullStart(&entity.Entity{Body: was}, i))) < 1e-6
			}
			if shots++; !near || skull.Body.Rot != was.Rot {
				b.t.Fatalf("a skull starts at %v and looks to %v, the wither was at %v and looked to %v", head, skull.Body.Rot, was.Pos, was.Rot)
			}
		}
		if shots == 0 {
			b.t.Error("it does not shoot")
		}
	})
}

// TestBlastsReachWithersLate lets a skull explode beside a wither: that moves it only in the next tick.
func TestBlastsReachWithersLate(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		b.ears.refuse = only("Launching")
		b.fill(2, 121, 0, 2, 122, 0, "obsidian")
		e, other := b.summon("wither", at(0.5, 122, 0.5), "{}"), b.summon("wither", at(-60.5, 122, 0.5), "{}")
		b.land.withers.mind(e).starts, b.land.withers.mind(other).starts = 1<<40, 1<<40 // they only fall
		b.summon("wither_skull", at(1.5, 121.8, 0.5), "{Motion:[0.3d,0d,0d],acceleration_power:0d}")
		b.until("the skull explodes", 20, func() bool { return b.ears.count("Priming wither_skull") > 0 })
		off := geom.Vec3{X: 61}
		if d := e.Body.Pos.Minus(other.Body.Pos).Minus(off); length(d) > 1e-9 || length(e.Body.Vel.Minus(other.Body.Vel)) < 0.01 {
			b.t.Errorf("in the same tick it has moved by %v and is as fast as %v, another one %v", d, e.Body.Vel, other.Body.Vel)
		}
		if b.pass(1); length(e.Body.Pos.Minus(other.Body.Pos).Minus(off)) < 0.005 {
			b.t.Error("it has not moved after the next one")
		}
	})
}

// TestWithersSaveTheirCharge looks at one that never had any, and lowers its greatest health.
func TestWithersSaveTheirCharge(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
		b.pass(1)
		if left, ok := b.ents.Save(e).Int32(witherChargeKey); left != 0 || !ok {
			b.t.Error("it does not save how long it charges")
		}
		entities.LivingOf(e).SetBase(b.s.known.maxHealth, 100)
		if b.pass(1); entities.LivingOf(e).Health != 100 {
			b.t.Errorf("it has %v of 100 health", entities.LivingOf(e).Health)
		}
	})
}
