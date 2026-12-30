package entities

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	beeSting       key.Key = "minecraft:sting"
	beeStuck               = "DATA_STINGER_COUNT_ID"
	beePlants      key.Key = "minecraft:bee_growables"
	beeLoud                = 0.4
	beeAngry               = 20 // seconds, at least
	beeAngrier             = 20 // more at most
	beeHelpUp              = 10 // blocks up and down in which others hear of a hit
	beeVenom               = 10 // seconds of poison
	beeVenomTop            = 18 // the same in hard worlds
	beeNectar              = 400
	beeFertile             = 10 // plants that one load of nectar is enough for
	beeFeeds               = 20 // one of so many ticks it feeds a plant
	beeWet                 = 20 // ticks in water that do not hurt
	beeSoaks               = 10 // ticks between two hits of the water
	beeWiltRose            = 40
	beeWiltBlossom         = 25

	beeCruise  = 0.8
	beeRolls   = 2.0  // blocks to its victim
	beeLives   = 1200 // ticks after it has stung
	beeFierce  = 4671 // the last version of data in which it stays angry for as long as it sees its victim
	beeWeakens = 5    // ticks between two chances to die of it
	beeFlowers = 5    // blocks
	beeLooks   = 10   // one of so many times it looks for a flower
	beeHover   = 0.6  // blocks above the ground of a flower
	beeSways   = 0.66
	beeSway    = 25 // ticks
	beeGivesUp = 600
	beePause   = 200 // ticks until it tries another flower
	beeHums    = 60  // ticks between two sounds
	beeChecks  = 20
	beeStrolls = 10 // one of so many times it goes elsewhere
	beeSide    = 8
	beeUp      = 4
	beeLow     = 3 // blocks above the ground
	beeAnger   = 8.0
	beeAngerUp = 6.0
	beeStinger = 30
	beeRolling = 2 // first bit of its flags
)

// Bee is what only bees have.
type Bee struct {
	Fury
	Nectar, Stung bool
	Fed           int32 // ticks since it had nectar
	Barred        int32 // ticks until it may enter a hive
	Grown         int32 // plants that it has fed with its nectar
	Flower, Hive  geom.BlockPos
	Likes, Lives  bool // it knows a flower, a hive

	foe     entity.ID // of the last look
	any     bool      // it is angry at every player
	rolls   bool
	gathers bool
	tries   int32 // ticks at a flower
	busy    int32 // those of them close to it
	pause   int32
	hums    int32
	sway    geom.Vec3
	soaked  int32
	stung   int32 // ticks since then
	search  int32 // ticks until it looks for a hive
	travels int32 // ticks on its way home
	shuns   []geom.BlockPos
}

// beeLore is what bees know about the blocks and levels of a version.
type beeLore struct {
	flowers, hives []registry.State
	days           []registry.ID // dimension types
	bitter         registry.ID   // flower with poison
}

func (x *beeLore) learn(s *Entities) {
	d := s.data
	x.flowers, x.days = nil, nil
	sunflower := d.ID(blocks, "minecraft:sunflower")
	x.hives = s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Class == "BeehiveBlock" })
	for _, state := range s.statesOf(func(_ *registry.Block, id registry.ID) bool { return d.Tagged(blocks, "minecraft:bee_attractive", id) }) {
		half, _ := d.BlockOf(state).Value(state, "half")
		wet, _ := d.BlockOf(state).Value(state, "waterlogged")
		if (half != "lower" || d.States[state].Block != sunflower) && wet != "true" {
			x.flowers = append(x.flowers, state)
		}
	}
	x.bitter = d.ID(blocks, "minecraft:open_eyeblossom")
	day, types := d.ID("minecraft:timeline", "minecraft:day"), d.Reg["minecraft:dimension_type"]
	for i, c := range types.Values {
		if tag, _ := c.String("timelines"); len(tag) > 1 && d.Tagged("minecraft:timeline", key.Key(tag[1:]), day) {
			x.days = append(x.days, registry.ID(i))
		}
	}
}

func beeKind(lore *beeLore) *species {
	k := &species{
		hunts: []goal{beeStrikesBack(1), beeRages(2)},
		goals: []goal{
			beeStings(0, 1.4), beeEnters(1, lore), breeds(2, 1), tempted(3, 1.25), beePollinates(4, 1, lore), heels(4, 1), followsParent(5, 1.25),
			beeSettles(5, lore), beeReturns(5, 1, lore), beeVisits(6, 1, lore), beeWanders(8, 1), staysAfloat(9),
		},
		costs: path.Airy, voice: "bee", loud: beeLoud, worth: 1, breeds: true, diet: "minecraft:bee_food",
		nature: func() nature { return &Bee{Fury: Fury{Until: calm}} },
		act:    beeActs(lore),
	}
	k.costs[path.Fire], k.costs[path.NearWater] = -1, 16
	k.roams, k.cruise = flies, beeCruise
	k.uses, k.wards, k.wounded = beeUses, beeWards, beeHurt
	return k
}

func (x *Bee) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fury.load(s, c)
	x.Nectar, _ = c.Bool("HasNectar")
	x.Stung, _ = c.Bool("HasStung")
	x.Fed, x.Barred = number(c, "TicksSincePollination", 0), number(c, "CannotEnterHiveTicks", 0)
	x.Grown = number(c, "CropsGrownSincePollination", 0)
	x.Flower, x.Likes = skySpot(c, "flower_pos")
	x.Hive, x.Lives = skySpot(c, "hive_pos")
}

func (x *Bee) save(_ *Entities, c *nbt.Compound) {
	x.Fury.save(c)
	note(c, "HasNectar", switched(x.Nectar), !x.Nectar)
	note(c, "HasStung", switched(x.Stung), !x.Stung)
	note(c, "TicksSincePollination", x.Fed, x.Fed == 0)
	note(c, "CannotEnterHiveTicks", x.Barred, x.Barred == 0)
	note(c, "CropsGrownSincePollination", x.Grown, x.Grown == 0)
	skyNote(c, "flower_pos", x.Flower, x.Likes)
	skyNote(c, "hive_pos", x.Hive, x.Lives)
}

func (x *Bee) show(s *Entities, e *entity.Entity) {
	bits := int8(0)
	for i, on := range [...]bool{x.rolls, x.Stung, x.Nectar} {
		if on {
			bits |= beeRolling << i
		}
	}
	s.mark(e, "Bee", "DATA_FLAGS_ID", bits)
	s.mark(e, "Bee", "DATA_ANGER_END_TIME", x.Until)
}

func beeUses(s *Entities, c *click) (done, swings bool) {
	bane := Effect{ID: s.data.ID("minecraft:mob_effect", "minecraft:wither"), Ticks: beeWiltRose, Flags: Visible | Icon}
	switch {
	case s.isItem(c.st, "minecraft:wither_rose"):
	case s.isItem(c.st, "minecraft:open_eyeblossom"):
		bane.ID, bane.Ticks = s.known.poison, beeWiltBlossom
	default:
		return false, false
	}
	if s.takeOne(c) {
		s.munches(c.e, c.m)
		s.AddEffect(c.e, bane, ByFood, c.p.Entity)
	}
	return true, true
}

func beeWards(s *Entities, _ *entity.Entity, _ *Mob, h *Hit) bool {
	return h.Type == s.Damage(berryBush).Type
}

// --- anger --------------------------------------------------------------------------------------------------------------

// beeHurt angers a bee and those around it, unless the hit has killed it.
func beeHurt(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	m.Nature.(*Bee).pause = beePause
	if by := h.By; !m.Dead() && by != nil && by != e && LivingOf(by) != nil && s.angers(e, h.Type) {
		reach := m.Value(s.known.followRange)
		for _, o := range s.beesIn(s.roomOf(e), e.Body.Pos, reach, beeHelpUp) {
			s.beeProvoked(o, by)
		}
	}
}

// beeOf returns nil for what is no bee.
func beeOf(e *entity.Entity) *Bee {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return nil
	}
	x, _ := m.Nature.(*Bee)
	return x
}

func (s *Entities) beesIn(r *room, at geom.Vec3, side, up float64) (list []*entity.Entity) {
	r.ents.InBox(entity.Grow(entity.Size{Width: 1, Height: 1}.At(at), side, up, side), func(o *entity.Entity) bool {
		if beeOf(o) != nil && !LivingOf(o).Dead() {
			list = append(list, o)
		}
		return true
	})
	return list
}

func (s *Entities) beeProvoked(e, by *entity.Entity) {
	x, l := beeOf(e), s.Level(e)
	if p, ok := s.playerOf(by); x.Stung || ok && p.Abilities.Invulnerable {
		return
	}
	x.rages(s.now(l, e), (beeAngry+s.rand.Int32N(beeAngrier))*perSecond, by)
	x.foe, x.any = by.ID, s.rule(l, "minecraft:universal_anger")
	x.show(s, e)
}

// AngerBees sets the bees around a hive on players close by, because somebody has broken or robbed it.
func (s *Entities) AngerBees(l *tick.Level, at geom.BlockPos) {
	r := s.rooms[l.Index]
	var victims []*entity.Entity
	area := entity.Grow(entity.Size{Width: 1, Height: 1}.At(middle(at)), beeAnger, beeAngerUp, beeAnger)
	for _, p := range r.players {
		if !p.Dead() && p.Mode != Spectator && entity.Overlap(area, p.Body.Box()) {
			victims = append(victims, p.Entity)
		}
	}
	if len(victims) == 0 {
		return
	}
	for _, e := range s.beesIn(r, middle(at), beeAnger, beeAngerUp) {
		s.beeProvoked(e, victims[s.rand.IntN(len(victims))])
	}
}

// beeStrikesBack is strikesBack for as long as a bee can sting.
func beeStrikesBack(rank int8) goal {
	g := strikesBack(rank, false)
	g.name = "bee_hurt_by_other"
	hurt := g.begin
	g.begin = func(t *thought) bool { return !t.m.Nature.(*Bee).Stung && hurt(t) }
	return g
}

// beeRages makes a bee hunt whom it is angry at.
func beeRages(rank int8) goal {
	return goal{name: "bee_become_angry", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		if x.Stung || !x.raging(t.w.s.now(t.w.room.Level, t.e)) || t.m.mind.dice.below(huntOdds) != 0 {
			return false
		}
		reach := t.sight()
		best := t.fair(t.w.room.owner(&x.foe, x.At))
		if best != nil && (between(best.Body.Pos, t.b.Pos) > reach*reach || !t.sees(best)) {
			best = nil
		}
		if best == nil && x.any {
			most := reach * reach
			for _, p := range t.w.room.players {
				if far := between(p.Body.Pos, t.b.Pos); far < most && t.fair(p.Entity) != nil && t.sees(p.Entity) {
					best, most = p.Entity, far
				}
			}
		}
		if best == nil {
			return false
		}
		t.aim(best, AtAttacker)
		return true
	}, stay: func(t *thought) bool { return !t.m.Nature.(*Bee).Stung && keeps(t) }, end: gives}
}

func beeStings(rank int8, pace float64) goal {
	wants := func(t *thought) bool { return t.prey() != nil && !t.m.Nature.(*Bee).Stung }
	return goal{name: "bee_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return wants(t)
	}, stay: wants, run: func(t *thought) {
		x, m, o := t.m.Nature.(*Bee), &t.m.mind, t.prey()
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if close := between(o.Body.Pos, t.b.Pos) < beeRolls*beeRolls; close != x.rolls {
			t.plan(deed{do: beeTurns, n: float32(switched(close))})
		}
		if !t.odd() {
			t.chase(o, pace, 0)
		}
		if m.rest == 0 && t.reaches(o) && t.sees(o) {
			m.rest = strikePause
			t.plan(deed{do: beeStrikes, other: o.ID})
		}
	}, end: func(t *thought) {
		t.halt()
		if t.m.Nature.(*Bee).rolls {
			t.plan(deed{do: beeTurns})
		}
	}}
}

func beeTurns(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Bee)
	x.rolls = d.n > 0
	x.show(s, e)
}

// beeStrikes is the only hit of a bee. One that a shield takes does not count.
func beeStrikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, x := s.roomOf(e), m.Nature.(*Bee)
	o := r.ents.ByID(d.other)
	if !alive(o) || x.Stung || !s.Hurt(o, Source{Type: s.Damage(beeSting).Type, By: e}, s.hitsFor(e, m, o)) {
		return
	}
	x.Stung, x.rolls, x.stung, m.mind.target = true, false, 0, 0
	x.calmsDown()
	x.show(s, e)
	if s.in(r, e) {
		s.play(e, "minecraft:entity.bee.sting", 1, 1, true)
	}
	l := LivingOf(o)
	if !s.in(r, o) || l == nil || l.Dead() {
		return
	}
	slot := s.Types.Slot("LivingEntity", beeStuck)
	o.SetInt(slot, beeStingers(o, slot)+1)
	seconds := int32(0)
	switch s.env.Rules.Difficulty(r.Level) {
	case normal:
		seconds = beeVenom
	case hard:
		seconds = beeVenomTop
	}
	if seconds > 0 {
		s.AddEffect(o, Effect{ID: s.known.poison, Ticks: seconds * perSecond, Flags: Visible | Icon}, ByHit, e)
	}
}

func beeStingers(e *entity.Entity, slot entity.Slot) int32 {
	if int(slot) >= len(e.Meta) {
		return 0
	}
	n, _ := e.Meta[slot].(int32)
	return n
}

// beeHeals lets the stingers fall off that are stuck in a player, the more of them the faster.
func beeHeals(p *Player, slot entity.Slot) {
	switch n := beeStingers(p.Entity, slot); {
	case n <= 0:
	case p.Dead():
		p.SetInt(slot, 0)
	case p.Age%(perSecond*max(beeStinger-n, 1)) == 0:
		p.SetInt(slot, n-1)
	}
}

// --- every tick ---------------------------------------------------------------------------------------------------------

func beeActs(lore *beeLore) func(*thought) {
	return func(t *thought) {
		x, d := t.m.Nature.(*Bee), &t.m.mind.dice
		x.Barred, x.pause, x.search = max(x.Barred-1, 0), max(x.pause-1, 0), max(x.search-1, 0)
		if !x.Nectar && x.Fed < math.MaxInt32 {
			x.Fed++
		}
		if x.soaked++; t.m.fluids.Water <= 0 {
			x.soaked = 0
		} else if x.soaked > beeWet && x.soaked%beeSoaks == 0 {
			t.hurt(drowning, 1)
		}
		if x.Stung {
			if x.stung++; x.stung%beeWeakens == 0 && d.below(max(beeLives-x.stung, 1)) == 0 {
				t.hurt(anything, t.m.Health)
			}
		}
		if x.Until != calm {
			if t.m.mind.target != 0 && t.w.s.data.Version.Data <= beeFierce && t.e.Age%perSecond == 0 {
				t.plan(deed{do: beeInsists})
			} else if !x.raging(t.w.s.now(t.w.room.Level, t.e)) {
				t.plan(deed{do: beeCalms, n: 1})
			} else if p, ok := t.w.s.playerOf(t.w.room.owner(&x.foe, x.At)); ok && p.Dead() {
				t.plan(deed{do: beeCalms})
			}
		}
		if x.Nectar && x.Lives && x.Grown < beeFertile && d.below(beeFeeds) == 0 {
			t.beeFeeds()
		}
		if (t.e.Age+int32(t.e.ID))%beeChecks == 0 {
			t.beeChecks(x, lore)
		}
	}
}

// beeChecks forgets what is no longer there.
func (t *thought) beeChecks(x *Bee, lore *beeLore) {
	if state, ok := t.w.room.Blocks.Get(x.Flower); ok && !isOne(lore.flowers, state) {
		x.Likes = false
	}
	if state, ok := t.w.room.Blocks.Get(x.Hive); ok && !isOne(lore.hives, state) {
		x.Lives = false
	}
}

func beeInsists(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if o := s.roomOf(e).ents.ByID(m.mind.target); alive(o) {
		s.beeProvoked(e, o)
	}
}

// beeCalms ends its anger, because it is over or because whom it was angry at is dead.
func beeCalms(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, l := m.Nature.(*Bee), s.Level(e)
	if d.n == 0 && !s.rule(l, "minecraft:forgive_dead_players") || d.n > 0 && x.raging(s.now(l, e)) {
		return
	}
	x.calmsDown()
	x.any, m.mind.target = false, 0
	x.show(s, e)
}

func (t *thought) beeFeeds() {
	at := blockAt(t.b.Pos)
	for range 2 {
		at.Y--
		state, _ := t.w.room.Blocks.Get(at)
		if _, ok := t.w.s.beeGrown(state); ok {
			t.plan(deed{do: beeGrows, at: middle(at)})
			return
		}
	}
}

func beeGrows(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	at, r := blockAt(d.at), s.roomOf(e)
	state, _ := r.Blocks.Get(at)
	if next, ok := s.beeGrown(state); ok && s.change(e, at, next) {
		m.Nature.(*Bee).Grown++
		s.happen(r.Level, at, "PARTICLES_BEE_GROWTH", 15)
	}
}

// beeGrown returns the next stage of a plant that bees feed. Pitcher crops are in the tag, but nothing happens to them.
func (s *Entities) beeGrown(state registry.State) (registry.State, bool) {
	b := s.data.BlockOf(state)
	if !s.data.Tagged(blocks, beePlants, s.data.States[state].Block) || b.Class == "PitcherCropBlock" {
		return 0, false
	}
	if has, ok := b.Value(state, "berries"); ok {
		next, _ := b.With(state, "berries", "true")
		return next, has == "false"
	}
	age, _ := b.Value(state, "age")
	n, err := strconv.Atoi(age)
	if err != nil {
		return 0, false
	}
	if next, ok := b.With(state, "age", strconv.Itoa(n+1)); ok {
		return next, true
	}
	grown := s.data.ID(blocks, "minecraft:torchflower")
	if b.Class != "TorchflowerCropBlock" || grown == registry.None {
		return 0, false
	}
	return s.data.Blocks[grown].Default, true
}

// --- flowers ------------------------------------------------------------------------------------------------------------

// beeRests reports whether bees stay at home at this hour. That is the same time in which monsters do not burn.
func (t *thought) beeRests(lore *beeLore) bool {
	return !t.w.room.sunny && contains(lore.days, t.w.room.Dim.Type)
}

func beePollinates(rank int8, pace float64, lore *beeLore) goal {
	wants := func(t *thought, x *Bee) bool {
		return !x.Nectar && !x.Stung && x.pause == 0 && t.m.mind.target == 0 && !t.beeRests(lore)
	}
	return goal{name: "bee_pollinate", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		if !wants(t, x) || t.m.mind.dice.below(beeLooks) != 0 {
			return false
		}
		if !x.Likes || between(middle(x.Flower), t.b.Pos) > beeFlowers*beeFlowers {
			at, ok := t.seek(beeFlowers, beeFlowers, lore.flowers)
			if !ok {
				return false
			}
			x.Flower, x.Likes = at, true
		}
		x.gathers, x.tries, x.busy, x.hums, t.m.mind.retry = true, 0, 0, 0, 0
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		return x.Likes && wants(t, x)
	}, run: func(t *thought) {
		x, d := t.m.Nature.(*Bee), &t.m.mind.dice
		to := middle(x.Flower)
		to.Y += beeHover
		t.lookAt(to, 30)
		if x.tries++; x.tries > beeGivesUp {
			x.Likes, x.pause = false, beePause
			return
		}
		if between(to, t.b.Pos) > 1 {
			if t.m.mind.retry--; !t.walking() && t.m.mind.retry <= 0 && t.mayLook() {
				t.m.mind.retry = beeChecks
				t.walk(to, pace, 1)
			}
			return
		}
		t.halt()
		if x.busy%beeSway == 0 {
			x.sway = geom.Vec3{X: (d.share() - 0.5) * beeSways, Z: (d.share() - 0.5) * beeSways}
		}
		t.skyHeads(plus(to, x.sway), 0.1, 0.2)
		if x.hums++; x.hums > beeHums && d.below(beeFeeds) == 0 {
			x.hums = 0
			t.plan(deed{do: beeHumming})
		}
		if x.busy%beeChecks == 0 {
			if state, _ := t.w.room.Blocks.Get(x.Flower); t.w.s.data.States[state].Block == lore.bitter {
				t.plan(deed{do: beeSickens})
			}
		}
		if x.busy++; x.busy > beeNectar {
			t.plan(deed{do: beeLoads})
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Bee).gathers = false
		t.halt()
	}}
}

func beeHumming(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.bee.pollinate", 1, 1, true)
}

func beeSickens(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.AddEffect(e, Effect{ID: s.known.poison, Ticks: beeWiltBlossom, Flags: Visible | Icon}, ByUnknown, nil)
}

func beeLoads(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Bee)
	x.Nectar, x.Fed, x.Grown = true, 0, 0
	x.show(s, e)
}

// beeVisits takes a bee to a flower that it knows.
func beeVisits(rank int8, pace float64, lore *beeLore) goal {
	return goal{name: "bee_go_to_known_flower", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		return x.Likes && !x.Nectar && !x.Stung && x.pause == 0 && !t.beeRests(lore) && between(middle(x.Flower), t.b.Pos) > beeFlowers*beeFlowers &&
			t.m.mind.dice.below(beeLooks) == 0 && t.mayLook() && t.leave(middle(x.Flower), pace)
	}, stay: walking, end: halts}
}

// beeWanders takes a bee somewhere not far above the ground and not far from its home.
func beeWanders(rank int8, pace float64) goal {
	return goal{name: "bee_wander", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, d := t.m.Nature.(*Bee), &t.m.mind.dice
		if d.below(beeStrolls) != 0 || !t.mayLook() {
			return false
		}
		var from *geom.Vec3
		if home := middle(x.Hive); x.Lives && between(home, t.b.Pos) > beeRange*beeRange {
			from = &geom.Vec3{X: 2*t.b.Pos.X - home.X, Y: t.b.Pos.Y, Z: 2*t.b.Pos.Z - home.Z}
		}
		to, ok := t.place(beeSide, beeUp, from)
		return ok && t.leave(t.skyLow(to, beeLow), pace)
	}, stay: walking, end: halts}
}
