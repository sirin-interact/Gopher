package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	deadPiglinGroup  = 4
	deadPiglinSwords = 0.95 // the rest have spears
	deadPiglinTakes  = 0.55 // chance to pick things up where the world is hardest
	deadPiglinLift   = 1.8  // of its voice when it gets angry
	deadPiglinRide   = 0.05 // of the babies, on a chicken close by, and as many of the others on a new one

	deadPiglinRage      = 20 * perSecond
	deadPiglinRageMore  = 19*perSecond + 1 // at random
	deadPiglinRenews    = 20               // ticks between two looks whether it goes on
	deadPiglinCalls     = 80               // ticks from one call for help to the next
	deadPiglinCallsMore = 41
	deadPiglinGrowls    = 20 // most ticks until one hears that it is angry
)

var deadPiglinHurry = out.Modifier{Key: hurriedKey, Amount: 0.05, Op: addValue}

// DeadPiglin is what only zombified piglins have.
type DeadPiglin struct {
	Fury
	target entity.ID // of the last look
	older  int32     // ticks of anger, as files up to 1.21.10 have it
	calls  int32     // ticks until it calls others again
	growls int32     // ticks until it is heard, 0 for never
	fast   bool
	anyone bool // it is angry at all players
	born   bool // it may still mount a chicken
}

func deadPiglins() *species {
	k := monster("zombified_piglin", []goal{strikesBack(1, true), deadPiglinRages(2)}, []goal{fights(2, 1, nil), stroll(7, 1)})
	k.gills = true
	k.nature = func() nature { return &DeadPiglin{Fury: Fury{Until: calm}} }
	k.act = livesAsDeadPiglin
	k.hooks = hooks{
		spawns: netherGround(netherLamps), flock: deadPiglinGroup, born: deadPiglinBorn, hurry: babySpeed,
		sound: func(m *Mob, sound string) (key.Key, float32, float32) {
			name, volume, lift := deadPiglinVoice(m, sound)
			if sound == "angry" {
				volume, lift = 2, deadPiglinLift
			}
			return name, volume, lift
		},
	}
	return k
}

var deadPiglinVoice = netherVoice("zombified_piglin", func(m *Mob) string {
	if m.Nature.(*DeadPiglin).fast {
		return "angry"
	}
	return "ambient"
}, "ambient", "angry", "hurt", "death")

func (x *DeadPiglin) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fury.load(s, c)
	if _, known := c.Get("anger_end_time"); !known {
		x.older = number(c, "AngerTime", 0)
		if v, ok := c.Get("AngryAt"); ok && x.older > 0 {
			x.At, _ = uuidOf(v)
		}
	}
}

func (x *DeadPiglin) save(_ *Entities, c *nbt.Compound) {
	if x.older > 0 {
		return // it has not thought since
	}
	c.Delete("AngerTime")
	c.Delete("AngryAt")
	x.Fury.save(c)
}

func (*DeadPiglin) show(*Entities, *entity.Entity) {}

func deadPiglinBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	if b.why == StruckByLightning {
		s.SetGrowth(e, 0) // the pig says how old it is
	}
	m.Nature.(*DeadPiglin).born = m.Baby()
	if s.rand.Float64() >= deadPiglinSwords {
		m.Gear[MainHand] = s.one("minecraft:golden_spear")
	}
	if s.rand.Float32() < deadPiglinTakes*b.hard {
		e.Extra.PutBool("CanPickUpLoot", true)
	}
}

func livesAsDeadPiglin(t *thought) {
	x, m := t.m.Nature.(*DeadPiglin), &t.m.mind
	now := t.w.s.now(t.w.room.Level, t.e)
	if x.older > 0 {
		x.Until, x.older = now+int64(x.older), 0
	}
	if x.born {
		x.born = false
		t.plan(deed{do: deadPiglinMounts})
	}
	o := t.prey()
	if o != nil && (!x.raging(now) || x.At != o.UUID) {
		t.plan(deed{do: deadPiglinRagesAt, other: o.ID})
	} else if o != nil && m.lost == 0 && (t.e.Age+int32(t.e.ID))%deadPiglinRenews == 0 {
		x.rages(now, deadPiglinRage+m.dice.below(deadPiglinRageMore), o)
	}
	raging := x.raging(now)
	if raging != x.fast {
		t.plan(deed{do: deadPiglinHurries})
	}
	if raging && o != nil && m.lost == 0 {
		if x.calls--; x.calls <= 0 {
			x.calls = deadPiglinCalls + m.dice.below(deadPiglinCallsMore)
			t.plan(deed{do: callsForHelp, other: o.ID})
		}
	}
	if raging && o == nil {
		x.forgets(t)
	}
	if x.growls > 0 {
		if x.growls--; x.growls == 0 {
			t.plan(deed{do: netherCalls, name: "angry"})
		}
	}
	if x.Until != calm && !raging {
		x.calmsDown()
	}
	if may, _ := t.e.Extra.Bool("CanPickUpLoot"); may {
		t.netherGathers(deadPiglinPicksUp, func(t *thought, st item.Stack) bool { return t.w.s.netherOutdoes(t.m, st, deadPiglinTaste) })
	}
}

// forgets ends the anger at somebody who is dead. For players that depends on a rule.
func (x *DeadPiglin) forgets(t *thought) {
	o := t.w.room.ents.ByUUID(x.At)
	if l := LivingOf(o); l == nil || !l.Dead() {
		return
	}
	if isPlayer(o) {
		t.plan(deed{do: deadPiglinForgives})
	} else {
		x.calmsDown()
	}
}

func deadPiglinForgives(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if s.rule(s.Level(e), "minecraft:forgive_dead_players") {
		m.Nature.(*DeadPiglin).calmsDown()
	}
}

// deadPiglinRagesAt starts the anger at somebody.
func deadPiglinRagesAt(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, o := m.Nature.(*DeadPiglin), s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	r, now, growls := s.roomOf(e), s.now(s.Level(e), e), x.growls
	if !x.raging(now) {
		growls = 1 + s.rand.Int32N(deadPiglinGrowls)
	}
	ticks := deadPiglinRage + s.rand.Int32N(deadPiglinRageMore)
	if !s.env.Listener.Raging(e, o, &ticks) || !alive(o) {
		m.mind.target, m.mind.lost = 0, 0
		return
	}
	if !s.still(r, e, m) {
		return
	}
	x.growls = growls
	x.rages(now, ticks, o)
	x.target, x.calls = o.ID, deadPiglinCalls+s.rand.Int32N(deadPiglinCallsMore)
	x.anyone = s.rule(s.Level(e), "minecraft:universal_anger")
}

// deadPiglinHurries makes one faster while it is angry.
func deadPiglinHurries(s *Entities, _ *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*DeadPiglin)
	if x.fast = !x.fast; x.fast {
		m.Modify(s.known.speed, deadPiglinHurry, true)
	} else {
		m.Unmodify(s.known.speed, hurriedKey)
	}
}

// deadPiglinRages makes one hunt whom it is angry at as soon as it sees them again.
func deadPiglinRages(rank int8) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*DeadPiglin)
		if t.m.mind.dice.below(huntOdds) != 0 || !x.raging(t.w.s.now(t.w.room.Level, t.e)) {
			return false
		}
		near := func(o *entity.Entity) bool {
			return t.fair(o) != nil && between(o.Body.Pos, t.b.Pos) <= t.sight()*t.sight() && t.sees(o)
		}
		if o := t.w.room.owner(&x.target, x.At); near(o) {
			t.aim(o, AtAttacker)
			return true
		}
		if !x.anyone {
			return false
		}
		for _, p := range t.w.room.players {
			if near(p.Entity) {
				t.aim(p.Entity, AtPlayer)
				return true
			}
		}
		return false
	}, stay: keeps, end: gives}
}

// deadPiglinMounts puts a new baby on a chicken now and then.
func deadPiglinMounts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r := s.roomOf(e)
	if e.Vehicle != 0 || !m.Baby() {
		return
	}
	var ride *entity.Entity
	if s.rand.Float64() < deadPiglinRide {
		r.ents.InBox(entity.Grow(e.Body.Box(), 5, 3, 5), func(o *entity.Entity) bool {
			if x, ok := o.Logic.(*Mob); ok && s.data.Entities[o.Type].Class == "Chicken" && !x.Dead() && len(o.Riders) == 0 && o.Vehicle == 0 {
				ride = o
			}
			return ride == nil
		})
	} else if s.rand.Float64() < deadPiglinRide {
		ride = s.Spawn(r.Level, s.Types.ID("minecraft:chicken"), e.Body.Pos, Jockey)
	}
	if ride == nil || !s.still(r, e, m) || !s.in(r, ride) {
		return
	}
	if x, ok := ride.Logic.(*Mob).Nature.(*Chicken); ok && s.Seat(e, ride) {
		x.Ridden = true
	}
}

func deadPiglinTaste(*Entities, item.Stack) int { return 0 }

// deadPiglinPicksUp takes better gear off the ground.
func deadPiglinPicksUp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	it, ok := entityLogic[*Item](o)
	if !ok || !alive(o) || !s.netherOutdoes(m, it.Stack, deadPiglinTaste) {
		return
	}
	slot, _ := s.netherGearPlace(it.Stack)
	if got := s.grab(e, m, o, it, 1); got.Count > 0 {
		s.equip(e, m, slot, got)
	}
}
