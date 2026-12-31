package encounters

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// once lets a listener do something at the first call that starts with what. asked tells of the calls after it.
func (b *lab) once(what string, act func(e *entity.Entity), asked func(call string, e *entity.Entity)) (done *bool) {
	done = new(bool)
	b.ears.meddle = func(call string, e *entity.Entity, _ any) {
		switch {
		case !*done && strings.HasPrefix(call, what):
			act(e)
			*done = true
		case *done && asked != nil:
			asked(call, e)
		}
	}
	return done
}

// shut takes all chunks of the land away, as when a plugin unloads a world that nobody is in.
func (b *lab) shut() {
	for _, p := range slices.Clone(b.ents.Players()) {
		b.carry(p, b.in(nether), at(0.5, 64, 0.5))
	}
	b.ents.Empty(b.land.Level)
	w := b.world[b.land.Dim.Key]
	for _, c := range slices.Collect(w.All()) {
		w.Remove(c.Pos)
	}
}

func (b *lab) sendAway(e *entity.Entity) {
	b.ents.Move(e, entities.Place{Level: b.in(nether).Level, Pos: at(0.5, 100, 0.5)})
}

// judge writes down who the heroes of raids are.
type judge struct {
	silent
	heroes []*entities.Player
	calls  int
}

func (j *judge) Decided(_ *tick.Level, _ Raid, heroes []*entities.Player) {
	j.heroes, j.calls = heroes, j.calls+1
}

func TestHeroesWhoLeaveWhenTheyAreHonored(t *testing.T) {
	leaves := func(b *lab, p *entities.Player) { b.leave(p) }
	eachVersion(t, func(b *lab) {
		for _, x := range []struct {
			does func(b *lab, p *entities.Player)
			who  string
			want []string
		}{
			{leaves, "Anna", []string{"Berta"}},
			{leaves, "Berta", []string{"Anna"}},
			{func(b *lab, p *entities.Player) { b.sendAway(p.Entity) }, "Berta", []string{"Anna", "Berta"}},
		} {
			j := &judge{}
			b.s.herald, b.stats, b.deeds = j, map[string]int{}, nil
			anna, berta := b.join("Anna", at(6.5, 64, 6.5)), b.join("Berta", at(7.5, 64, 6.5))
			who := b.people[x.who]
			r := newRaid(1, 1, pos(0, 64, 0))
			r.heroes = []entity.UUID{anna.UUID, berta.UUID}
			b.ears.meddle = func(_ string, e *entity.Entity, about any) {
				if fx, ok := about.(entities.Effect); ok && fx.ID == b.s.known.hero && e == who.Entity {
					x.does(b, who)
				}
			}
			b.s.winRaid(b.land, r)
			b.ears.meddle = nil
			var names []string
			for _, p := range j.heroes {
				if p == nil {
					b.t.Fatalf("%s goes: nobody is a hero", x.who)
				}
				names = append(names, p.Name)
			}
			if !slices.Equal(names, x.want) || j.calls != 1 {
				b.t.Errorf("%s goes: the heroes are %v", x.who, names)
			}
			for _, name := range []string{"Anna", "Berta"} {
				if won := b.stats[name+" minecraft:raid_win"]; (won == 1) != slices.Contains(x.want, name) || slices.Contains(b.deeds, name+" minecraft:hero_of_the_village") != (won == 1) {
					b.t.Errorf("%s goes: %s has won %d times, deeds %v", x.who, name, won, b.deeds)
				}
			}
			for _, p := range slices.Clone(b.ents.Players()) {
				b.leave(p)
			}
		}
	})
}

// TestTheEndGoesWhileItIsBuilt has listeners that take the land away when they hear of the first item that falls, or of a dragon.
func TestTheEndGoesWhileItIsBuilt(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		for what, begin := range map[string]func(){
			"Going ender_dragon": func() { // before anybody has looked for a podium
				b.s.env.Settings = func(*tick.Level) Settings { return Settings{NoStrays: true} }
				b.summon("ender_dragon", at(0.5, 100, 0.5), "{DragonPhase:0}")
				b.join("Anna", at(20.5, 64, 0.5))
				b.pass(fightCheck + 1)
			},
			"Appearing item": func() { // while the way home opens
				_, dragon := endBegins(b)
				b.set(0, b.land.fight.portal.Y+2, 0, "obsidian")
				endKill(b, dragon)
			},
		} {
			done := b.once(what, func(*entity.Entity) { b.shut() }, nil)
			begin()
			b.pass(2 * fightCheck)
			if !*done || b.holds != 0 && b.land.fight.arena.ready {
				b.t.Errorf("%s: heard %t, %d arenas are held", what, *done, b.holds)
			}
			for _, dim := range b.dims {
				if dim.Key == theEnd {
					b.world[theEnd] = b.flat(dim, "end_stone")
				}
			}
			b.boot(&disk{})
		}
	})
}

// TestDragonsPayOnceWhereverTheyGo sends dragons to another land in every tick in which their death pays something.
func TestDragonsPayOnceWhereverTheyGo(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for _, tick := range []int32{1, dragonPays, dragonPays + dragonPaysEvery, dragonFalls} {
			e := b.summon("ender_dragon", at(0.5, 90, 0.5), "{DragonPhase:9,Health:0f,NoAI:1b}")
			extra(e).Put(dragonRewardKey, int32(1000)).Put(dragonDeathKey, tick-1)
			b.ears.hears = entities.Moves
			done := b.once("Moving ender_dragon", b.sendAway, nil)
			b.pass(dragonFalls + 5)
			got, want := int32(0), int32(0)
			for i := tick; i <= dragonFalls; i++ {
				if i >= dragonPays && i%dragonPaysEvery == 0 {
					want += 80
				}
			}
			for l := range b.lands() {
				for o := range l.ents.All() {
					if x, ok := o.Logic.(*entities.Orb); ok {
						got += x.Value * x.Count
					}
				}
				for _, o := range slices.Collect(l.ents.All()) {
					b.ents.Erase(o, entities.Erased)
				}
			}
			if want += 200; !*done || got != want {
				b.t.Errorf("it goes in tick %d of its death: %d points instead of %d", tick, got, want)
			}
		}
	})
}

// TestNobodyAsksAboutBossesThatHaveGone takes a boss away in the middle of a tick, and listens to what is said about it afterwards.
func TestNobodyAsksAboutBossesThatHaveGone(t *testing.T) {
	type scene struct {
		what  string // the call in which it goes
		begin func(b *lab) *entity.Entity
	}
	leads := func(b *lab, at geom.Vec3, was, now int32) *entity.Entity {
		e := dragonIn(b, was, at, ",Health:50f")
		extra(e).Put(dragonPhaseKey, now)
		return e
	}
	scenes := map[string]scene{ // each of them takes a tick
		"a dragon that a plugin leads": {"Phasing ender_dragon", func(b *lab) *entity.Entity {
			e := dragonIn(b, dragonHovers, at(0.5, 90, 0.5), ",Health:50f")
			e.SetInt(b.s.known.phase, dragonCircles)
			return e
		}},
		"a dragon that breathes out": {"Going area_effect_cloud", func(b *lab) *entity.Entity {
			e := leads(b, at(0.5, 65, 0.5), dragonBreathes, dragonLooks)
			b.land.dragons.mind(e).cloud = b.s.leaveMist(b.land, at(0.5, 64, 9.5), e.UUID, dragonBreathed, anyMist).ID
			return e
		}},
		"a dragon that must not die": {"Dying ender_dragon", func(b *lab) *entity.Entity {
			b.ears.refuse = only("Dying")
			return leads(b, at(0.5, 65, 0.5), dragonHovers, dragonDying)
		}},
		"a wither that must not break anything": {"Changing wither", func(b *lab) *entity.Entity {
			b.fill(-1, 64, -1, 1, 67, 1, "stone")
			b.ears.refuse = only("Changing wither")
			e := b.summon("wither", at(0.5, 64, 0.5), "{Invul:0,NoGravity:1b}")
			b.pass(1)
			b.land.withers.mind(e).breaks = 1
			return e
		}},
	}
	goes := map[string]func(b *lab, e *entity.Entity){
		"is erased":    func(b *lab, e *entity.Entity) { b.ents.Erase(e, entities.Dropped) },
		"is sent away": (*lab).sendAway,
	}
	eachDragonLand(t, func(b *lab) {
		for name, x := range scenes {
			for how, act := range goes {
				b.until("a tick before which crystals heal", dragonFedEvery, func() bool { return (b.s.now+2)%dragonFedEvery == 0 })
				b.ears.hears = 0
				e := x.begin(b)
				b.summon("end_crystal", plus(e.Body.Pos, at(4, 0, 4)), "")
				b.ears.hears = entities.Moves
				done := b.once(x.what, func(*entity.Entity) { act(b, e) }, func(call string, o *entity.Entity) {
					if o == e {
						b.t.Errorf("%s that %s: somebody is asked %s", name, how, call)
					}
				})
				if b.pass(1); !*done {
					b.t.Errorf("%s that %s: nobody asked %s", name, how, x.what)
				}
				b.ears.meddle, b.ears.refuse = nil, nil
				for l := range b.lands() {
					for _, o := range slices.Collect(l.ents.All()) {
						b.ents.Erase(o, entities.Erased)
					}
				}
				b.fill(-1, 64, -1, 1, 67, 1, "air")
				b.pass(1)
			}
		}
	})
}

func TestBlueSkullsThatVanishBeforeTheyExplode(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(3, 64, 0, "stone")
		for how, act := range map[string]func(e *entity.Entity){
			"is erased":    func(e *entity.Entity) { b.ents.Erase(e, entities.Dropped) },
			"is sent away": b.sendAway,
		} {
			skull := b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.s.known.skull, At: at(0.5, 64.5, 0.5), Way: at(1, 0, 0), Force: 1, Dress: func(e *entity.Entity) {
				extra(e).PutBool(blueSkullKey, true)
			}})
			b.ears.calls = nil
			done := b.once("Priming wither_skull", act, nil)
			if b.until("the hit", 20, func() bool { return !b.s.here(b.land, skull) }); !*done || b.ears.count("Exploding") != 0 || b.name(3, 64, 0) != "stone" {
				b.t.Errorf("a skull that %s explodes: %v", how, b.ears.calls)
			}
		}
	})
}

// TestDragonsThatOnlyOneHearsOf has listeners that take somebody away when the first of two players hears of a new dragon.
func TestDragonsThatOnlyOneHearsOf(t *testing.T) {
	for what, act := range map[string]func(b *lab){
		"the other player leaves": func(b *lab) {
			for name, p := range b.people {
				if b.deeds[0] != name+" minecraft:summoned_entity" {
					b.leave(p)
				}
			}
		},
		"the dragon is erased": func(b *lab) {
			for _, e := range b.all("ender_dragon") {
				b.ents.Erase(e, entities.Dropped)
			}
		},
	} {
		t.Run(what, func(t *testing.T) {
			eachVersionIn(t, theEnd, func(b *lab) {
				b.join("Anna", at(20.5, 64, 0.5))
				b.join("Berta", at(21.5, 64, 0.5))
				b.until("the fight", 60, func() bool { return b.land.fight.settled })
				b.deeds = nil
				b.happened = func(feat.Feat) {
					if len(b.deeds) == 1 {
						act(b)
					}
				}
				if b.s.endRespawn(b.land, nil); len(b.deeds) != 1 {
					b.t.Errorf("deeds %v", b.deeds)
				}
			})
		})
	}
}

// TestWithersThatVanishBreakNothing has a listener that allows a wither to break a block, and takes it away.
func TestWithersThatVanishBreakNothing(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-1, 64, -1, 1, 67, 1, "stone")
		b.ears.refuse = only("Changing wither")
		e := b.summon("wither", at(0.5, 64, 0.5), "{Invul:0,NoGravity:1b}")
		b.pass(1)
		b.land.withers.mind(e).breaks, b.ears.refuse = 1, nil
		done := b.once("Changing wither", func(e *entity.Entity) { b.ents.Erase(e, entities.Dropped) }, nil)
		b.pass(1)
		for i := range int32(3 * 4 * 3) {
			if x, y, z := i%3-1, 64+i/9, i/3%3-1; !*done || b.name(x, y, z) != "stone" {
				b.t.Errorf("asked %t, %s at %d %d %d", *done, b.name(x, y, z), x, y, z)
			}
		}
	})
}
