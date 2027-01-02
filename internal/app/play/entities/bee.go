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
	beeAngry               = 400 // ticks, at least
	beeAngrier             = 380 // more at most
	beeHelpSide            = 16  // blocks to the side in which others hear of a hit
	beeHelpUp              = 10  // the same up and down
	beeVenom               = 10  // seconds of poison
	beeVenomTop            = 18  // the same in hard worlds
	beeNectar              = 400
	beeFertile             = 10   // plants that one load of nectar is enough for
	beeFeeds               = 6    // of 100 looks at the plant below it feeds it
	beeSings               = 20   // one of so many ticks it is heard at a flower
	beeWet                 = 20   // ticks in water that do not hurt
	beeSoaks               = 10   // ticks between two hits of the water
	beePaddle              = 0.01 // speed upwards that it gains in water
	beeWiltRose            = 40
	beeWiltBlossom         = 25

	beeMusters = 20   // ticks between two looks whether it can attack
	beeRolls   = 2.0  // blocks to its victim
	beeLives   = 1200 // ticks after it has stung
	beeFierce  = 4671 // the last version of data in which it stays angry for as long as it sees its victim
	beeWeakens = 5    // ticks between two chances to die of it
	beeFlowers = 5    // blocks
	beeLooks   = 10   // one of so many times it sets out for a flower that it knows
	beeWaits   = 20   // ticks between two looks for a flower, at least
	beeWaitsOn = 40   // more at most
	beeNods    = 20   // degrees per tick
	beeHover   = 0.6  // blocks above the ground of a flower
	beeSways   = 0.66
	beeSway    = 25   // one of so many ticks it moves while it hovers
	beeSlow    = 0.35 // pace at a flower
	beeThere   = 0.1  // blocks
	beeGivesUp = 600
	beePause   = 200 // ticks until it tries another flower
	beeHums    = 60  // ticks between two sounds
	beeChecks  = 20
	beeNears   = 2  // blocks to its hive at which its first way ends
	beeStrolls = 10 // one of so many times it goes elsewhere
	beeSide    = 8
	beeUp      = 7
	beeLow     = 3  // blocks above the ground
	beeLands   = 30 // of 100 flights end on the ground
	beeAnger   = 8.0
	beeAngerUp = 6.0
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
	Likes, Lives  bool           // it knows a flower, a hive
	Rolls         entity.Verdict // what a plugin decides instead of the bee

	foe     entity.ID // of the last look
	any     bool      // it is angry at every player
	rolls   bool
	gathers bool
	tries   int32 // ticks at a flower
	busy    int32 // those of them close to it
	pause   int32 // ticks until it cares about flowers again
	seeks   int32 // ticks until it looks around for a flower
	woke    bool
	hums    int32
	sway    geom.Vec3
	soaked  int32
	stung   int32 // ticks since then
	search  int32 // ticks until it looks for a hive
	travels int32 // ticks on its way home
	near    bool  // its way began in front of the hive
	recalls bool  // it was angry when it was saved, and hunts at once
	musters int32 // its age when it looks again whether it can attack
	shuns   []geom.BlockPos
}

// beeLore is what bees know about the blocks and levels of a version.
type beeLore struct {
	flowers, hives []registry.State
	bitter         registry.ID // flower with poison
}

func (x *beeLore) learn(s *Entities) {
	d := s.data
	x.flowers = nil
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
}

func beeKind(lore *beeLore) *species {
	k := &species{
		hunts: []goal{beeStrikesBack(1), beeRages(2)},
		goals: []goal{
			beeStings(0, 1.4), beeEnters(1, lore), breeds(2, 1), tempted(3, 1.25), beePollinates(4, lore), followsParent(5, 1.25),
			beeSettles(5, lore), returnsHome(5, 1), beeReturns(5, 1, lore), beeVisits(6, 1, lore), beeWanders(8, 1), beeFloats(9),
		},
		costs: path.Airy, voice: "bee", loud: beeLoud, worth: 1, breeds: true, diet: "minecraft:bee_food",
		nature: func() nature { return &Bee{Fury: Fury{Until: calm}} },
		act:    beeActs(lore),
	}
	k.costs[path.Fire], k.costs[path.NearWater] = -1, 16
	k.roams, k.wings = flies, &wings{push: airPace, feet: true}
	k.uses, k.wards, k.wounded, k.slips, k.nods = beeUses, beeWards, beeHurt, true, beeNods
	return k
}

func (x *Bee) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fury.load(s, c)
	x.recalls = x.Until != calm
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

func (x *Bee) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Bee)
	if x.Fury != f.Fury {
		x.Fury, x.foe, x.any, x.recalls = f.Fury, f.foe, f.any, f.recalls
	}
	x.Nectar, x.Stung, x.Fed, x.Barred, x.Grown = f.Nectar, f.Stung, f.Fed, f.Barred, f.Grown
	x.Flower, x.Hive, x.Likes, x.Lives = f.Flower, f.Hive, f.Likes, f.Lives
}

func (x *Bee) usual(put func(string, any)) {
	put("HasNectar", int8(0))
	put("HasStung", int8(0))
	put("TicksSincePollination", int32(0))
	put("CannotEnterHiveTicks", int32(0))
	put("CropsGrownSincePollination", int32(0))
}

func (x *Bee) show(s *Entities, e *entity.Entity) {
	bits := int8(0)
	for i, on := range [...]bool{x.rolls, x.Stung, x.Nectar} {
		if on {
			bits |= beeRolling << i
		}
	}
	s.hint(e, "Bee", "DATA_FLAGS_ID", bits, int8(0))
	s.hint(e, "Bee", "DATA_ANGER_END_TIME", x.Until, calm)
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
		for _, o := range s.beesIn(s.roomOf(e), e.Body.Pos, beeHelpSide, beeHelpUp) {
			if o != e || m.mind.noted != e.Age { // else it has just appeared
				s.beeProvoked(o, by)
			}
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
	x.rages(s.now(l, e), beeAngry+s.rand.Int32N(beeAngrier+1), by)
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
		if x.Stung || !x.raging(t.w.s.now(t.w.room.Level, t.e)) || !x.recalls && t.m.mind.dice.below(huntOdds) != 0 {
			return false
		}
		x.recalls = false
		reach := t.sight()
		best := t.chooses(t.w.room.owner(&x.foe, x.At))
		if best != nil && (x.any && isPlayer(best) || between(best.Body.Pos, t.b.Pos) > reach*reach || !t.sees(best)) {
			best = nil
		}
		if best == nil && x.any {
			best = t.closestPlayer()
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
		x := t.m.Nature.(*Bee)
		if left := x.musters - t.e.Age; left > 0 && left <= beeMusters { // plugins can make it younger
			return false
		}
		if x.musters = t.e.Age + beeMusters; !wants(t) {
			return false
		}
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: wants, run: func(t *thought) {
		x, m, o := t.m.Nature.(*Bee), &t.m.mind, t.prey()
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if close := between(o.Body.Pos, t.b.Pos) < beeRolls*beeRolls; close != x.rolls && x.Rolls == entity.Unsaid {
			t.plan(deed{do: beeTurns, n: float32(switched(close))})
		}
		t.chase(o, pace, 0)
		if m.rest == 0 && t.reaches(o) && t.sees(o) {
			m.rest = strikePause
			t.plan(deed{do: beeStrikes, other: o.ID})
		}
	}, end: func(t *thought) {
		standsDown(t)
		if x := t.m.Nature.(*Bee); x.rolls && x.Rolls == entity.Unsaid {
			t.plan(deed{do: beeTurns})
		}
	}}
}

func beeTurns(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Bee)
	x.rolls = d.n > 0
	x.show(s, e)
}

// SetRolling decides whether a bee rolls, whatever it does. It reports false for what is no bee.
func (s *Entities) SetRolling(e *entity.Entity, v entity.Verdict) bool {
	x := beeOf(e)
	if x == nil {
		return false
	}
	if x.Rolls = v; v != entity.Unsaid {
		x.rolls = v == entity.Always
		x.show(s, e)
	}
	return true
}

// Rolling returns what SetRolling has decided.
func Rolling(e *entity.Entity) (v entity.Verdict, ok bool) {
	x := beeOf(e)
	if x == nil {
		return v, false
	}
	return x.Rolls, true
}

// beeStrikes is the only hit of a bee. One that a shield takes does not count.
func beeStrikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, x := s.roomOf(e), m.Nature.(*Bee)
	o := r.ents.ByID(d.other)
	if !alive(o) || x.Stung {
		return
	}
	s.swing(e, m)
	if !s.Hurt(o, Source{Type: s.Damage(beeSting).Type, By: e}, s.hitsFor(e, m, o)) {
		return
	}
	x.Stung, x.rolls, x.stung, m.mind.target = true, x.Rolls == entity.Always, 0, 0
	x.calmsDown()
	x.show(s, e)
	if s.in(r, e) {
		s.play(e, "minecraft:entity.bee.sting", 1, 1, true)
	}
	l := LivingOf(o)
	if !s.in(r, o) || l == nil || l.Dead() {
		return
	}
	slot := s.known.stingers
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
	if p.Dead() {
		if beeStingers(p.Entity, slot) > 0 {
			p.SetInt(slot, 0)
		}
	} else if n := falling(p.Entity, slot, &p.StingerCooldown); n > 0 {
		p.SetInt(slot, n-1)
	}
}

// --- every tick ---------------------------------------------------------------------------------------------------------

func beeActs(lore *beeLore) func(*thought) {
	return func(t *thought) {
		x, d := t.m.Nature.(*Bee), &t.m.mind.dice
		if !x.woke {
			x.woke, x.seeks = true, beeWaits+d.below(beeWaitsOn+1)
		}
		x.Barred, x.pause, x.seeks, x.search = max(x.Barred-1, 0), max(x.pause-1, 0), max(x.seeks-1, 0), max(x.search-1, 0)
		if !x.Nectar && x.Fed < math.MaxInt32 {
			x.Fed++
		}
		if x.soaked++; t.m.fluids.Water <= 0 {
			x.soaked = 0
		} else if x.soaked > beeWet && (x.soaked-beeWet)%beeSoaks == 1 {
			t.hurt(drowning, 1)
		}
		if x.Stung {
			if x.stung++; x.stung%beeWeakens == 0 && d.below(max(beeLives-x.stung, 1)) == 0 {
				t.hurt(anything, t.m.Health)
			}
		}
		if x.rolls && x.Rolls == entity.Unsaid && (x.Stung || t.prey() == nil) { // a plugin has let it go
			t.plan(deed{do: beeTurns})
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
		if x.Nectar && x.Grown < beeFertile && !t.odd() && d.below(100) < beeFeeds {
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

// beeRests reports whether bees stay at home now.
func (t *thought) beeRests() bool { return t.grants(t.w.s.says.hives) }

func beePollinates(rank int8, lore *beeLore) goal {
	wants := func(t *thought, x *Bee) bool {
		return !x.Nectar && !x.Stung && x.woke && x.pause == 0 && t.m.mind.target == 0 && !t.beeRests()
	}
	return goal{name: "bee_pollinate", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		if x.seeks > 0 || !wants(t, x) {
			return false
		}
		if !x.Likes || between(middle(x.Flower), t.b.Pos) > beeFlowers*beeFlowers {
			at, ok := t.seek(beeFlowers, beeFlowers, lore.flowers)
			if !ok {
				x.seeks = beeWaits + t.m.mind.dice.below(beeWaitsOn+1)
				return false
			}
			x.Flower, x.Likes = at, true
		}
		x.gathers, x.tries, x.busy, x.hums, x.sway, x.Fed = true, 0, 0, 0, geom.Vec3{}, 0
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
		if x.busy > 0 {
			to = plus(to, x.sway)
		} else if between(to, t.b.Pos) > beeThere*beeThere {
			t.m.mind.want = steering{to: to, pace: beeSlow, on: true}
			return
		}
		if between(to, t.b.Pos) > beeThere*beeThere {
			t.m.mind.want = steering{to: to, pace: beeSlow, on: true}
		} else if d.below(beeSway) == 0 {
			x.sway = geom.Vec3{X: (d.share() - 0.5) * beeSways, Z: (d.share() - 0.5) * beeSways}
		}
		if x.hums++; x.hums > beeHums && d.below(beeSings) == 0 {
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
		return x.Likes && !x.Nectar && !x.Stung && x.pause == 0 && !t.beeRests() && between(middle(x.Flower), t.b.Pos) > beeFlowers*beeFlowers &&
			t.m.mind.dice.below(beeLooks) == 0 && t.mayLook() && t.leave(middle(x.Flower), pace)
	}, stay: walking, end: halts}
}

// beeFloats is staysAfloat for bees, which are bad at it.
func beeFloats(rank int8) goal {
	g := staysAfloat(rank)
	g.run = func(t *thought) {
		if t.m.mind.dice.share() < 0.8 {
			t.b.Vel.Y += beePaddle
		}
	}
	return g
}

// beeWanders takes a bee somewhere not far above the ground and not far from its home.
func beeWanders(rank int8, pace float64) goal {
	return goal{name: "bee_wander", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Bee)
		if t.m.mind.dice.below(beeStrolls) != 0 || !t.mayLook() {
			return false
		}
		yaw := t.b.Rot.Yaw
		if home := middle(x.Hive); x.Lives && between(home, t.b.Pos) > beeRange*beeRange {
			yaw = yawTo(geom.Vec3{X: home.X - t.b.Pos.X, Z: home.Z - t.b.Pos.Z})
		}
		to, ok := t.roost(beeSide, beeUp, float64(yaw), wingWide, func(p geom.BlockPos) geom.BlockPos { return t.perch(p, 2*deepest, beeLands, beeLow) })
		return ok && t.leave(to, pace)
	}, stay: walking, end: halts}
}
