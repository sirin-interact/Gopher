package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	ironGolemIngot     = 25  // health that an ingot gives back
	ironGolemLift      = 0.4 // blocks per tick
	ironGolemBumpOdds  = 20  // one of so many ticks next to a monster
	ironGolemGiftOdds  = 8000
	ironGolemGiftTicks = 400
	ironGolemGiftSide  = 6
	ironGolemGiftUp    = 2
	ironGolemRage      = 400 // ticks, at least
	ironGolemRageMore  = 400
	ironGolemBuilt     = 1    // bit of its flags
	ironGolemSide      = 10.0 // blocks in which it looks after villagers and hunts their enemies
	ironGolemUp        = 8.0
	ironGolemNotices   = 64.0  // blocks from which it would notice their enemies, who are never that far away
	ironGolemEnemy     = -100  // reputation
	ironGolemRests     = 60    // one of so many looks makes it walk
	ironGolemSenses    = 128.0 // blocks to a village to which it goes

	ironGolemBumped  Aim = "COLLISION"
	ironGolemDefends Aim = "DEFEND_VILLAGE"
)

// IronGolem is what only iron golems have.
type IronGolem struct {
	Fury
	Built bool // by a player

	cracks int       // that one can see
	friend entity.ID // who may get a poppy
	offers int32     // ticks that it still holds out a poppy
}

func ironGolem(prey *[]registry.ID) *species {
	return &species{
		goals: []goal{fights(1, 1, nil), heels(4, 1), ironGolemPatrols(5, 0.6), ironGolemGives(5), watches(7, 6), glances(8)},
		hunts: []goal{ironGolemAvenges(1), strikesBack(2, false), ironGolemRages(3), remembers(huntsAny(3, huntOdds, prey, nil))},
		costs: path.Plain, voice: "iron_golem", loud: 1, gills: true,
		nature: func() nature { return &IronGolem{Fury: Fury{Until: calm}} },
		act:    ironGolemActs(prey), hit: ironGolemLifts,
		hooks: hooks{shuns: true, spares: ironGolemSpares, uses: ironGolemMends, wounded: ironGolemSuffers, blow: ironGolemStrikes},
	}
}

func (x *IronGolem) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fury.load(s, c)
	x.Built, _ = c.Bool("PlayerCreated")
}

func (x *IronGolem) save(_ *Entities, c *nbt.Compound) {
	x.Fury.save(c)
	c.PutBool("PlayerCreated", x.Built)
}

func (x *IronGolem) show(s *Entities, e *entity.Entity) {
	x.cracks = ironGolemCracks(s, e.Logic.(*Mob))
	bits := int8(0)
	if x.Built {
		bits = ironGolemBuilt
	}
	s.mark(e, "IronGolem", "DATA_FLAGS_ID", bits)
}

// ironGolemSpares keeps iron golems from creepers, and from players who have built them.
func ironGolemSpares(t *thought, o *entity.Entity) bool {
	return t.m.Nature.(*IronGolem).Built && isPlayer(o) || contains(t.w.s.classes["Creeper"], o.Type)
}

// ironGolemCracks counts the cracks in the skin of an iron golem.
func ironGolemCracks(s *Entities, m *Mob) int {
	return max(3-int(4*float64(m.Health)/m.Value(s.known.maxHealth)), 0)
}

func ironGolemActs(prey *[]registry.ID) func(*thought) {
	return func(t *thought) {
		x, m := t.m.Nature.(*IronGolem), &t.m.mind
		x.cracks = ironGolemCracks(t.w.s, t.m)
		if o := t.prey(); o != nil {
			x.ragesOn(t, t.w.s.now(t.w.room.Level, t.e), ironGolemRage+m.dice.below(ironGolemRageMore+1), o)
		}
		if m.target != 0 || m.dice.below(ironGolemBumpOdds) != 0 {
			return
		}
		t.w.room.ents.Around(t.b.Box(), func(o *entity.Entity) bool {
			if !contains(*prey, o.Type) || t.fair(o) == nil {
				return true
			}
			t.plan(deed{do: ironGolemBumps, other: o.ID})
			return false
		})
	}
}

func ironGolemBumps(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.SetTarget(e, o, ironGolemBumped)
	}
}

// ironGolemStrikes returns half of its strength and up to as much again.
func ironGolemStrikes(s *Entities, e *entity.Entity, m *Mob, _ *entity.Entity) float32 {
	s.emit(e, "START_ATTACKING")
	s.play(e, "minecraft:entity.iron_golem.attack", 1, 1, true)
	power := float32(m.Value(s.known.attackDamage))
	if power < 1 {
		return power
	}
	return power/2 + float32(s.rand.Int32N(int32(power)))
}

func ironGolemLifts(s *Entities, e *entity.Entity, _ *Mob, victim *entity.Entity) {
	if up := ironGolemLift * (1 - LivingOf(victim).Value(s.known.steadiness)); up > 0 {
		s.Fling(victim, e, ShovedByHit, up, geom.Vec3{Y: up})
	}
}

func ironGolemSuffers(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	x, was := m.Nature.(*IronGolem), 0
	if was, x.cracks = x.cracks, ironGolemCracks(s, m); x.cracks > was {
		s.play(e, "minecraft:entity.iron_golem.damage", 1, 1, true)
	}
}

// ironGolemPatrols takes an iron golem through its village, or to one from outside, even when no player is close by.
func ironGolemPatrols(rank int8, pace float64) goal {
	return goal{name: "golem_random_stroll_in_village", rank: rank, uses: walks, begin: func(t *thought) bool {
		if len(t.e.Riders) > 0 || t.m.mind.dice.below(ironGolemRests) != 0 || !t.mayLook() {
			return false
		}
		to, ok := t.place(10, 7, nil)
		if home, in := t.village(blockAt(to)); home != nil && !in {
			to, ok = t.place(10, 7, &geom.Vec3{X: 2*t.b.Pos.X - home.X, Z: 2*t.b.Pos.Z - home.Z}) // not to the other side
		}
		return ok && t.leave(to, pace)
	}, stay: walking, end: halts}
}

// village returns the place closest to an iron golem that a villager has claimed, and whether another place is in a village:
// in a section with such a claim or next to one.
func (t *thought) village(at geom.BlockPos) (home *geom.Vec3, in bool) {
	near := func(a, b int32) bool { return max(a>>4-b>>4, b>>4-a>>4) <= 1 }
	closest := ironGolemSenses * ironGolemSenses
	t.w.room.ents.InBox(entity.Grow(t.b.Box(), ironGolemSenses, ironGolemSenses, ironGolemSenses), func(o *entity.Entity) bool {
		for _, claim := range ClaimsOf(o) {
			p := claim.Pos
			if claim.Dim != t.w.room.Dim.Key || LivingOf(o).Dead() {
				continue
			}
			in = in || near(p.X, at.X) && near(p.Y, at.Y) && near(p.Z, at.Z)
			if m := middle(p); between(m, t.b.Pos) < closest {
				home, closest = &m, between(m, t.b.Pos)
			}
		}
		return !in
	})
	return home, in
}

// ironGolemAvenges makes an iron golem that nobody has built hunt players of whom a villager around it thinks badly.
func ironGolemAvenges(rank int8) goal {
	return goal{name: "iron_golem_defend_village", rank: rank, uses: aims, begin: func(t *thought) bool {
		if t.m.Nature.(*IronGolem).Built || len(t.w.room.players) == 0 {
			return false
		}
		box, near := entity.Grow(t.b.Box(), ironGolemSide, ironGolemUp, ironGolemSide), []*Player(nil)
		for _, p := range t.w.room.players {
			at := p.Body.Pos
			if !entity.Overlap(box, geom.AABB{Min: at, Max: at}) || t.fair(p.Entity) == nil {
				continue
			}
			if reach := max(ironGolemNotices*t.visible(p), leastSight); between(at, t.b.Pos) <= reach*reach {
				near = append(near, p)
			}
		}
		if len(near) == 0 {
			return false
		}
		foe := -1
		t.w.room.ents.Around(box, func(o *entity.Entity) bool {
			if x := villagerIn(o); x != nil && x.Trader.Villager && !LivingOf(o).Dead() {
				foe = slices.IndexFunc(near, func(p *Player) bool { return x.reputation(p.UUID) <= ironGolemEnemy && t.sees(p.Entity) })
				if foe >= 0 && !t.sees(o) {
					foe = -1
				}
			}
			return foe < 0
		})
		if foe >= 0 {
			t.aim(near[foe].Entity, ironGolemDefends)
		}
		return foe >= 0
	}, stay: func(t *thought) bool { return t.prey() != nil }, end: gives}
}

// ironGolemRages makes an iron golem hunt again whom it is still angry at.
func ironGolemRages(rank int8) goal {
	return goal{name: "iron_golem_defend_village", rank: rank, uses: aims, begin: func(t *thought) bool {
		x, l := t.m.Nature.(*IronGolem), t.w.room.Level
		if x.Until == calm {
			return false
		}
		o := t.w.room.ents.ByUUID(x.At)
		hated := LivingOf(o)
		if !x.raging(t.w.s.now(l, t.e)) || hated != nil && hated.Dead() && t.w.s.rule(l, "minecraft:forgive_dead_players") {
			x.calmsDown()
			return false
		}
		if p, _ := t.nearest(); p != nil && t.w.s.rule(l, "minecraft:universal_anger") {
			o = p.Entity
		}
		if reach := t.sight(); t.fair(o) == nil || between(o.Body.Pos, t.b.Pos) > reach*reach || !t.sees(o) {
			return false
		}
		t.aim(o, AtAttacker)
		return true
	}, stay: keeps, end: gives}
}

func ironGolemMends(s *Entities, c *click) (done, swings bool) {
	was := c.m.Health
	if !s.isItem(c.st, "minecraft:iron_ingot") || was >= float32(c.m.Value(s.known.maxHealth)) {
		return false, false
	}
	if s.Heal(c.e, ironGolemIngot, ByCommand); c.m.Health == was {
		return true, false
	}
	s.takeOne(c)
	s.play(c.e, "minecraft:entity.iron_golem.repair", 1, s.voice(), true)
	return true, true
}

// ironGolemGives makes an iron golem hold out a poppy to somebody by day.
func ironGolemGives(rank int8) goal {
	peaceful := func(t *thought) bool { return t.m.mind.target == 0 && t.m.pause == 0 }
	return goal{name: "iron_golem_offer_flower", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if t.m.mind.dice.below(ironGolemGiftOdds) != 0 || !t.w.room.Dim.SkyLight || t.w.room.darkness >= sunset || !peaceful(t) {
			return false
		}
		o := t.closest(ironGolemGiftSide, ironGolemGiftUp, func(o *entity.Entity, m *Mob) bool {
			return !m.Baby() && t.w.s.data.Tagged(entityTypes, "minecraft:candidate_for_iron_golem_gift", o.Type)
		})
		if o == nil {
			return false
		}
		x := t.m.Nature.(*IronGolem)
		x.friend, x.offers = o.ID, ironGolemGiftTicks
		t.plan(deed{do: ironGolemOffers})
		return true
	}, stay: func(t *thought) bool {
		o, _ := t.mob(t.m.Nature.(*IronGolem).friend)
		return o != nil && t.m.Nature.(*IronGolem).offers > 0 && peaceful(t)
	}, run: func(t *thought) {
		x := t.m.Nature.(*IronGolem)
		x.offers--
		if o, _ := t.mob(x.friend); o != nil {
			t.lookAtEntity(o, headTurn)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*IronGolem)
		stops := deed{do: ironGolemStops}
		if x.offers <= 0 {
			stops.other = x.friend
		}
		x.offers = 0
		t.plan(stops)
	}}
}

func ironGolemOffers(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "OFFER_FLOWER") }

// ironGolemStops ends an offer. A friend who has waited long enough and has room for it gets the poppy.
func ironGolemStops(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.emit(e, "STOP_OFFER_FLOWER")
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || !s.data.Tagged(entityTypes, "minecraft:accepts_iron_golem_gift", o.Type) {
		return
	}
	if m, ok := o.Logic.(*Mob); ok && !m.Dead() && m.Gear[Saddle].Count <= 0 {
		s.equip(o, m, Saddle, s.one("minecraft:poppy"))
	}
}
