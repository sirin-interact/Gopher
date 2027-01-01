package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	deadPiglinGroup  = 4
	deadPiglinSwords = 0.95 // the rest have spears
	deadPiglinLift   = 1.8  // of its voice when it gets angry

	deadPiglinRage      = 20 * perSecond
	deadPiglinRageMore  = 19*perSecond + 1 // at random
	deadPiglinSulks     = 4671             // the last version of data in which it stays angry at one who turns creative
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
	blames entity.ID // who hit it, while it hunts them
	lance
	anyone bool // it is angry at all players
}

func deadPiglins() *species {
	told := netherHolds(2) // gives way to striking back at others, and otherwise lasts for good
	told.stay = func(t *thought) bool { return t.prey() != nil }
	k := monster("zombified_piglin", []goal{told, deadPiglinStrikesBack(1), deadPiglinRages(2)}, []goal{
		swipes(2, lanceless, strikePause), charges(2, true), stroll(7, 1), battersAtOnce(1),
	})
	k.gills = true
	k.costs[path.Lava] = lavaDared
	k.nature = func() nature { return &DeadPiglin{Fury: Fury{Until: calm}} }
	k.act = livesAsDeadPiglin
	k.hooks = hooks{
		spawns: netherGround(netherLamps), flock: deadPiglinGroup, born: deadPiglinBorn, hurry: babySpeed, wounded: zombieCallsAnother,
		sound: func(m *Mob, sound string) (key.Key, float32, float32) {
			name, volume, lift := deadPiglinVoice(m, sound)
			if sound == "angry" {
				volume, lift = 2, deadPiglinLift
			}
			return name, volume, lift
		},
	}
	breaksThrough(k)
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
			x.At, _ = entity.ReadUUID(v)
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

func (x *DeadPiglin) takesOver(_ *Entities, was nature) {
	if old, ok := was.(*DeadPiglin); ok {
		x.target, x.calls, x.growls, x.fast, x.blames, x.lance, x.anyone = old.target, old.calls, old.growls, old.fast, old.blames, old.lance, old.anyone
	}
}

func (*DeadPiglin) show(*Entities, *entity.Entity) {}

func deadPiglinBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	if b.why == StruckByLightning {
		s.SetGrowth(e, 0) // the pig says how old it is
	}
	if s.rand.Float64() >= deadPiglinSwords {
		m.Gear[MainHand] = s.one("minecraft:golden_spear")
	}
	s.charms(m, b.hard)
	zombieGains(s, e, m, b)
}

func livesAsDeadPiglin(t *thought) {
	x, m := t.m.Nature.(*DeadPiglin), &t.m.mind
	now := t.w.s.now(t.w.room.Level, t.e)
	if x.older > 0 {
		x.Until, x.older = now+int64(x.older), 0
	}
	zombieActs(t)
	o := t.prey()
	if o != nil && (!x.raging(now) || x.At != o.UUID) {
		t.plan(deed{do: deadPiglinRagesAt, other: o.ID})
	} else if o != nil && t.found == 0 {
		x.rages(now, deadPiglinRage+m.dice.below(deadPiglinRageMore), o)
	}
	raging := x.raging(now)
	if raging != x.fast {
		t.plan(deed{do: deadPiglinHurries})
	}
	if raging && o != nil {
		if x.calls--; x.calls <= 0 && t.sees(o) {
			x.calls = deadPiglinCalls + m.dice.below(deadPiglinCallsMore)
			t.plan(deed{do: callsForHelp, other: o.ID, at: t.b.Pos})
		}
	}
	if raging && o == nil {
		x.forgets(t)
	}
	if x.growls > 0 {
		if x.growls--; x.growls == 0 {
			t.plan(deed{do: callsOut, name: "angry"})
		}
	}
	if x.Until != calm && !raging {
		x.calmsDown()
	}
}

// forgets ends the anger at somebody who is dead, or out of reach for good. For dead players that depends on a rule.
func (x *DeadPiglin) forgets(t *thought) {
	o := t.w.room.ents.ByUUID(x.At)
	if p, ok := entityLogic[*Player](o); ok && !p.Dead() && p.Abilities.Invulnerable && t.w.s.data.Version.Data > deadPiglinSulks {
		x.calmsDown()
		return
	}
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

// deadPiglinStrikesBack makes one hunt whoever hit it, for 15 seconds also without seeing them, and call all others.
func deadPiglinStrikesBack(rank int8) goal {
	g := strikesBack(rank, true)
	begin := g.begin
	g.begin = func(t *thought) bool {
		if !begin(t) {
			return false
		}
		t.m.Nature.(*DeadPiglin).blames = t.m.mind.target
		return true
	}
	g.stay = func(t *thought) bool {
		return t.m.mind.target == t.m.Nature.(*DeadPiglin).blames && keepsLong(t)
	}
	g.end = func(t *thought) {
		if t.m.mind.target == t.m.Nature.(*DeadPiglin).blames { // not when somebody has told it of another one
			gives(t)
		}
	}
	return g
}

// deadPiglinRages makes one hunt whom it is angry at as soon as it sees them again.
func deadPiglinRages(rank int8) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*DeadPiglin)
		if t.m.mind.dice.below(huntOdds) != 0 || !x.raging(t.w.s.now(t.w.room.Level, t.e)) {
			return false
		}
		near := func(o *entity.Entity) bool {
			return t.chooses(o) != nil && between(o.Body.Pos, t.b.Pos) <= t.sight()*t.sight() && t.sees(o)
		}
		if o := t.w.room.owner(&x.target, x.At); near(o) {
			t.aim(o, AtAttacker)
			return true
		}
		if !x.anyone {
			return false
		}
		for _, g := range t.w.humans(t.sight()) {
			if p := t.w.room.players[g.who]; near(p.Entity) {
				t.aim(p.Entity, AtPlayer)
				return true
			}
		}
		return false
	}, stay: keeps, end: gives}
}
