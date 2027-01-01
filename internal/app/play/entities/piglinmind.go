package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	piglinAngry   = 600 // ticks
	piglinShy     = 6.0 // blocks to the undead
	piglinShyFor  = 100 // ticks that it remembers them, however far away it is, at least
	piglinShyMore = 41  // more of them, at random

	piglinFlight, piglinStrolls int8 = 1, 7 // ranks of these goals

	piglinRepelled = 8    // blocks to the sides
	piglinGold     = 9.0  // blocks to gold that it goes for
	piglinFears    = 12.0 // blocks from a wither skeleton to a baby that runs, and to whomever it runs from
	piglinPause    = 21   // ticks from one hit to the next, also of brutes

	piglinLeastRest = 30 * perSecond
	piglinRestMore  = 90 * perSecond // at random
	piglinFeastFor  = 300            // ticks
	piglinDances    = 0.1            // share of the times in which they do
	piglinSpell     = 4 * 60 * perSecond
	piglinGathering = 2.0 // blocks to the place of a feast
	piglinAmbles    = 8   // one of so many times it takes some steps there

	piglinLast = 4671 // the last version of data in which none began a hunt beside others

	piglinMounts    = 1.5
	piglinStack     = 3    // of them ride on one at most
	piglinRidesFor  = 100  // ticks
	piglinRidesMore = 400  // at random
	piglinWaits     = 200  // ticks until it rides for the first time, and again
	piglinWaitsMore = 2600 // at random, for the first time
	piglinRestsMore = 800
)

// piglinView is what a piglin saw when it last looked around.
type piglinView struct {
	wither, undead, hoglin, colt entity.ID // the closest, 0 for none
	hoglins, piglins             int32     // grown ones, with itself
	envies                       bool      // a player close by has gold
	dread                        geom.BlockPos
	dreads                       bool // there is something that it cannot stand
}

// looksForGold finds the closest thing on the ground that a piglin loves, sees and would take.
func (x *Piglin) looksForGold(t *thought) {
	most := math.Inf(1)
	x.gold = 0
	t.w.room.ents.Around(entity.Grow(t.b.Box(), netherSight, netherSight, netherSight), func(o *entity.Entity) bool {
		if l, ok := o.Logic.(*Item); ok && !guarded(o) && t.w.s.piglinLoves(l.Stack) && x.takes(t.w.s, t.e, t.m, l.Stack, t.w.room.difficulty) {
			if d := between(o.Body.Pos, t.b.Pos); d < most && t.sees(o) {
				x.gold, most = o.ID, d
			}
		}
		return true
	})
}

func (x *Piglin) looksAround(t *thought, lore *netherLore) {
	s, v := t.w.s, piglinView{}
	if !t.m.Baby() {
		v.piglins = 1
	}
	closest := func(id *entity.ID, most *float64, o *entity.Entity) {
		if d := between(o.Body.Pos, t.b.Pos); d < *most && d <= netherSight*netherSight {
			*id, *most = o.ID, d
		}
	}
	wither, undead, hoglin, colt := math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)
	t.w.room.ents.Around(entity.Grow(t.b.Box(), netherSight, netherSight, netherSight), func(o *entity.Entity) bool {
		l, ok := o.Logic.(*Mob)
		if !ok || o == t.e || l.Dead() {
			return true
		}
		switch s.data.Entities[o.Type].Class {
		case "WitherSkeleton", "WitherBoss":
			closest(&v.wither, &wither, o)
		case "ZombifiedPiglin", "Zoglin":
			closest(&v.undead, &undead, o)
		case "Piglin", "PiglinBrute":
			if !l.Baby() {
				v.piglins++
			}
		case "Hoglin":
			if !l.Baby() {
				v.hoglins++
				if h, ok := l.Nature.(*Hoglin); !ok || !h.CannotBeHunted {
					closest(&v.hoglin, &hoglin, o)
				}
			} else {
				closest(&v.colt, &colt, o)
			}
		}
		return true
	})
	for _, g := range t.w.humans(netherSight) {
		if p := t.w.room.players[g.who]; between(g.at, t.b.Pos) <= netherSight*netherSight && (s.piglinLoves(p.Gear[MainHand]) || s.piglinLoves(p.Gear[OffHand])) {
			v.envies = true
		}
	}
	v.dread, v.dreads = t.seek(piglinRepelled, 4, lore.piglinDreads)
	x.view, x.knows = v, true
}

func (s *Entities) piglinLoves(st item.Stack) bool {
	return st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:piglin_loved", st.Item)
}

func (s *Entities) piglinEats(st item.Stack) bool {
	return s.data.Tagged(itemTypes, "minecraft:piglin_food", st.Item)
}

// takesFright decides whether a piglin runs from what it has seen.
func (x *Piglin) takesFright(t *thought) {
	ents := t.w.room.ents
	if o := ents.ByID(x.view.wither); t.m.Baby() && o != nil && between(o.Body.Pos, t.b.Pos) <= piglinFears*piglinFears && t.sees(o) {
		x.runsFrom(o, 2*brainLooks, piglinFears)
	}
	if o := ents.ByID(x.view.undead); o != nil && between(o.Body.Pos, t.b.Pos) < piglinShy*piglinShy && t.m.mind.target == 0 && x.admires == 0 {
		if x.runs == 0 {
			x.runsFrom(o, piglinShyFor+t.m.mind.dice.below(piglinShyMore), piglinFears)
			x.lag, x.leaves = netherLag+1, netherLag+1
		}
	}
}

// setsOut makes a piglin that has paid or taken fright run away or take a stroll soon after, though it may look at the next ingot by then.
func (x *Piglin) setsOut(t *thought) {
	if x.paid {
		x.lag, x.leaves = netherLag+1, netherLag
		return
	}
	if x.leaves == 0 {
		return
	}
	if x.leaves--; x.leaves > 0 {
		return
	}
	switch x.lag = 0; {
	case x.feasts > 0 || t.m.mind.target != 0:
	case x.runs > 0:
		if t.netherMayWalk(piglinFlight) {
			t.netherRunsAway(1)
		}
	case t.netherMayWalk(piglinStrolls):
		t.netherRoves(0.6)
	}
}

// calms reports whether whom a piglin fears is out of its way already, so that nobody hears its fear.
func (x *Piglin) calms(s *Entities, e *entity.Entity) bool {
	o := s.roomOf(e).ents.ByID(x.from)
	return o == nil || between(o.Body.Pos, e.Body.Pos) >= x.far*x.far
}

// --- anger --------------------------------------------------------------------------------------------------------------

// piglinGrudge is the anger of a piglin. Natures embed it.
type piglinGrudge struct {
	at    entity.ID
	who   entity.UUID // the same one, for the file
	ticks int32
	why   Aim
}

func (x *piglinGrudge) grudge() *piglinGrudge { return x }

// own reports whether it was hurt itself.
func (x *piglinGrudge) own() bool { return x.ticks > 0 && x.why == AtAttacker }

// bears makes it angry at somebody. One that was hurt cares for nothing else.
func (x *piglinGrudge) bears(o *entity.Entity, why Aim) {
	if why == AtAttacker || !x.own() {
		x.at, x.who, x.why, x.ticks = o.ID, o.UUID, why, piglinAngry
	}
}

const piglinHates = "minecraft:angry_at"

func (x *piglinGrudge) load(c *nbt.Compound) {
	memory := farmMemory(c, piglinHates)
	v, _ := memory.Get("value")
	if who, ok := entity.ReadUUID(v); ok {
		x.at, x.who, x.why, x.ticks = 0, who, ForOthers, number(memory, "ttl", 0)
	}
}

func (x *piglinGrudge) save(c *nbt.Compound) {
	var memory *nbt.Compound
	if x.ticks > 0 {
		memory = nbt.NewCompound().Put("value", uuidInts(x.who)).Put("ttl", int64(x.ticks))
	}
	farmRemembers(c, piglinHates, memory)
}

// takes changes whom it is angry at. It still knows why when that is the same one.
func (x *piglinGrudge) takes(fresh *piglinGrudge) {
	if x.who == fresh.who {
		x.ticks = fresh.ticks
	} else {
		*x = *fresh
	}
}

// foe returns whom it is angry at, when that one is around and may be attacked.
func (x *piglinGrudge) foe(t *thought) *entity.Entity {
	if x.ticks <= 0 {
		return nil
	}
	if x.at == 0 { // it was saved
		x.at = idOf(t.w.room.ents.ByUUID(x.who))
	}
	if o := t.known(x.at); o != nil && t.notices(o) {
		return o
	}
	return nil
}

type piglinKin interface{ grudge() *piglinGrudge }

// piglinPicks chooses whom a piglin hunts.
func piglinPicks(t *thought, lore *netherLore) {
	x := t.m.Nature.(*Piglin)
	if !x.awake {
		x.rests = piglinWaits + t.m.mind.dice.below(piglinWaitsMore)
	}
	around, apart := x.wakes(t)
	hunted := entity.ID(0)
	if around {
		x.looksForGold(t)
	}
	if apart && x.began {
		x.looksAround(t, lore)
		hunted, x.bare = x.huntsHoglin(t), idOf(t.netherPlayer(piglinSpurns))
	}
	x.hunts(t, piglinFinds, piglinStays)
	if hunted != 0 && x.fresh && x.chosen == hunted {
		t.plan(deed{do: piglinsJoin, other: hunted})
	}
}

// piglinFinds returns whom a piglin would hunt now: who has made it angry, then withers, then players without gold. Gold that it
// sees makes it forget all but its own wounds. In the tick after it has paid, or lost an ingot by a blow, it remembers them also with the
// next one in its hand.
func piglinFinds(t *thought) (*entity.Entity, Aim) {
	x := t.m.Nature.(*Piglin)
	if x.admires > 0 && !x.paid && x.again == 0 || x.again > 1 || x.runs > 0 {
		return nil, ""
	}
	_, near := x.sees(t)
	tempted := near && x.ignores == 0
	if o := x.foe(t); o != nil && (x.own() || !tempted) {
		return o, x.why
	}
	if !x.began {
		return nil, ""
	}
	if o := t.known(x.view.wither); o != nil {
		return o, AtPrey
	}
	if o := t.known(x.bare); o != nil && !tempted && t.notices(o) && t.sees(o) {
		return o, AtPlayer
	}
	return nil, ""
}

// piglinStays reports whether a piglin would choose its target again.
func piglinStays(t *thought) bool {
	if t.m.Nature.(*Piglin).holds(t.w.s, t.m) {
		return true
	}
	o, _ := piglinFinds(t)
	return o != nil && o.ID == t.m.mind.target
}

// piglinSpurns reports whether a player wears no gold.
func piglinSpurns(t *thought, p *Player) bool {
	for _, st := range p.Gear[Feet : Head+1] {
		if st.Count > 0 && t.w.s.data.Tagged(itemTypes, "minecraft:piglin_safe_armor", st.Item) {
			return false
		}
	}
	return true
}

// AngerPiglins makes piglins angry at a player who opens or breaks what they guard, also those behind a wall. They are looked for
// around the player.
func (s *Entities) AngerPiglins(p *Player, _ geom.BlockPos, _ bool) {
	r := s.roomOf(p.Entity)
	if r == nil || r.set.PiglinsShare {
		return
	}
	for _, o := range s.netherGrown(p.Entity, func(o *entity.Entity, m *Mob, class string) bool {
		return class == "Piglin" && s.netherNotices(o, m, p.Entity)
	}) {
		piglinTakesSides(o.Logic.(*Mob), p.Entity)
	}
}

// piglinTakesSides makes a piglin angry for others.
func piglinTakesSides(m *Mob, foe *entity.Entity) {
	m.Nature.(piglinKin).grudge().bears(foe, ForOthers)
}

// netherNotices is notices for the tick goroutine.
func (s *Entities) netherNotices(e *entity.Entity, m *Mob, o *entity.Entity) bool {
	reach := m.Value(s.known.followRange)
	if p, ok := entityLogic[*Player](o); ok {
		reach = max(reach*s.Shows(o, m.kind.keen)*s.disguise(&p.Living, e.Type, m.kind.fooled), leastSight)
	}
	return between(o.Body.Pos, e.Body.Pos) < reach*reach
}

// piglinProvoked makes a piglin that was hurt angry, unless it is a baby, and the others that it has seen around it.
func (s *Entities) piglinProvoked(e *entity.Entity, m *Mob, by *entity.Entity) {
	r := s.roomOf(e)
	if !s.netherNotices(e, m, by) || r.netherClings(e, m, by) {
		return
	}
	if isPlayer(by) && s.rule(r.Level, "minecraft:universal_anger") {
		by = s.piglinBlames(r, e, m, by)
	}
	if !m.Dead() && !m.Baby() && !s.Allied(e, by) {
		m.Nature.(piglinKin).grudge().bears(by, AtAttacker)
	}
	if !m.Nature.(netherMinded).mind().knows {
		return
	}
	for _, o := range s.netherWithin(e, m.Value(s.known.followRange), func(o *entity.Entity, l *Mob, _ string) bool {
		if !s.isPiglin(o) || s.Allied(o, by) || !s.netherNotices(o, l, by) {
			return false
		}
		x := l.Nature.(piglinKin).grudge()
		return x.ticks <= 0 || !r.netherPrefers(o, by, x.at)
	}) {
		piglinTakesSides(o.Logic.(*Mob), by)
	}
}

// piglinBlames returns the closest player that a piglin sees and may attack, in place of the one who has struck it.
func (s *Entities) piglinBlames(r *room, e *entity.Entity, m *Mob, by *entity.Entity) *entity.Entity {
	best, most := by, between(by.Body.Pos, e.Body.Pos)
	for _, p := range r.players {
		if far := between(p.Body.Pos, e.Body.Pos); far < most && r.mayBeHunted(p.Entity, false) && !s.Allied(e, p.Entity) && s.netherNotices(e, m, p.Entity) && s.netherSees(r, e, p.Entity) {
			best, most = p.Entity, far
		}
	}
	return best
}

// isPiglin reports whether an entity is a living piglin or brute.
func (s *Entities) isPiglin(e *entity.Entity) bool {
	return s.data.Entities[e.Type].Is("AbstractPiglin")
}

func piglinWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x, by := m.Nature.(*Piglin), h.By
	if by == nil || by == e || LivingOf(by) == nil || !alive(by) {
		return
	}
	if !m.Dead() {
		x.loses(s, e, m, isPlayer(by))
	}
	if !alive(e) || s.isPiglin(by) {
		return
	}
	if s.data.Entities[by.Type].Class == "Hoglin" && x.view.hoglins > x.view.piglins {
		x.scatters(s, by)
		for _, o := range s.netherGrown(e, func(_ *entity.Entity, _ *Mob, class string) bool { return class == "Piglin" }) {
			o.Logic.(*Mob).Nature.(*Piglin).scatters(s, by)
		}
		return
	}
	if m.Baby() && !m.Dead() {
		x.scatters(s, by)
	}
	s.piglinProvoked(e, m, by)
}

// scatters makes a piglin run, and forget whom it was angry at.
func (x *Piglin) scatters(s *Entities, by *entity.Entity) {
	x.ticks = 0
	x.runsFrom(by, netherLeastRun+s.rand.Int32N(netherRunMore), piglinFears)
	x.anew = true
}

// --- hunts --------------------------------------------------------------------------------------------------------------

// huntsHoglin makes a piglin angry at a hoglin that it sees, and returns that one. Afterwards it rests from hunts for a while. Up to 1.21.11
// no piglin began a hunt beside another one.
func (x *Piglin) huntsHoglin(t *thought) entity.ID {
	o := t.known(x.view.hoglin)
	if o == nil || t.m.mind.target != 0 || t.m.Baby() || x.CannotHunt || x.weary > 0 || x.admires > 0 || x.runs > 0 || x.ticks > 0 ||
		x.view.piglins > 1 && t.w.s.data.Version.Data <= piglinLast || !t.sees(o) {
		return 0
	}
	x.weary = piglinLeastRest + t.m.mind.dice.below(piglinRestMore)
	x.bears(o, AtPrey)
	return o.ID
}

func piglinsJoin(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	prey := s.roomOf(e).ents.ByID(d.other)
	if prey == nil {
		return
	}
	for _, o := range s.netherGrown(e, func(_ *entity.Entity, m *Mob, class string) bool { return class == "Piglin" && m.mind.target == 0 }) {
		if x := o.Logic.(*Mob).Nature.(*Piglin); !x.CannotHunt && x.weary == 0 && x.admires == 0 && x.runs == 0 {
			x.weary = piglinLeastRest + s.rand.Int32N(piglinRestMore)
			x.bears(prey, ForOthers)
		}
	}
}

// finishes notices that whom a piglin hunted is dead, which is a reason to celebrate.
func (x *Piglin) finishes(t *thought) {
	was := x.quarry
	if x.quarry = t.m.mind.target; was == 0 || was == x.quarry {
		return
	}
	o := t.w.room.ents.ByID(was)
	if l := LivingOf(o); l == nil || !l.Dead() {
		return
	}
	x.feasts, x.party = piglinFeastFor, o.Body.Pos
	x.dances = t.w.s.data.Entities[o.Type].Class == "Hoglin" && festive(t.w.s.now(t.w.room.Level, t.e))
}

// festive reports whether those dance that kill a hoglin about now. For some minutes all of them do, or nobody does.
func festive(now int64) bool {
	d := dice(now / piglinSpell)
	return d.share() < piglinDances
}

// piglinFeasts makes piglins gather where they have killed somebody. They walk about there, and some of them dance.
func piglinFeasts(rank int8) goal {
	feasts := func(t *thought) bool { return t.m.Nature.(*Piglin).feasts > 0 && t.prey() == nil }
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if !feasts(t) {
			return false
		}
		t.m.mind.retry, t.m.Nature.(*Piglin).arrives = 0, false
		t.plan(deed{do: showsItself})
		return true
	}, stay: feasts, run: func(t *thought) {
		x := t.m.Nature.(*Piglin)
		if near := between(x.party, t.b.Pos) <= piglinGathering*piglinGathering; !x.arrives && !near {
			if t.m.mind.retry--; t.m.mind.retry <= 0 && !t.walking() && t.mayLook() {
				t.m.mind.retry = brainLooks
				t.walk(x.party, 1, 1)
			}
		} else if !x.arrives {
			x.arrives = true
			t.halt()
		} else if !t.walking() && t.m.mind.dice.below(piglinAmbles) == 0 && t.mayLook() {
			at := blockAt(x.party)
			t.walk(middle(geom.BlockPos{X: at.X + t.m.mind.dice.spread(1), Y: at.Y, Z: at.Z + t.m.mind.dice.spread(1)}), 0.6, 0)
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Piglin).dances = false
		t.halt()
		t.plan(deed{do: showsItself})
	}}
}

// --- games of babies ----------------------------------------------------------------------------------------------------

// piglinRides makes baby piglins run to baby hoglins now and then, and ride them.
func piglinRides(rank int8) goal {
	colt := func(t *thought) *entity.Entity {
		if !t.m.Baby() || t.e.Vehicle != 0 {
			return nil
		}
		if o, m := t.mob(t.m.Nature.(*Piglin).view.colt); o != nil && m.Baby() {
			return o
		}
		return nil
	}
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		return colt(t) != nil && t.m.Nature.(*Piglin).rests == 0
	}, stay: func(t *thought) bool {
		return colt(t) != nil && t.m.Nature.(*Piglin).rests == 0
	}, run: func(t *thought) {
		o := colt(t)
		if o == nil {
			return
		}
		if between(o.Body.Pos, t.b.Pos) < piglinMounts*piglinMounts {
			t.plan(deed{do: piglinMountsColt, other: o.ID})
			return
		}
		t.lookAtEntity(o, headTurn)
		t.chase(o, 0.8, 0)
	}, end: halts}
}

// piglinMountsColt puts a baby piglin on a baby hoglin, or on the baby piglin that rides it already.
func piglinMountsColt(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	m.Nature.(*Piglin).rests = brainLooks
	o := r.ents.ByID(d.other)
	for n := 0; alive(o); n++ {
		if n == piglinStack {
			return
		}
		if len(o.Riders) == 0 {
			s.Seat(e, o)
			return
		}
		if o = r.ents.ByID(o.Riders[0]); o == nil || o.Type != e.Type || !o.Logic.(*Mob).Baby() {
			return
		}
	}
}

// staysOn lets a baby get off after a while, or when there is no baby hoglin below it any longer.
func (x *Piglin) staysOn(t *thought) {
	if x.rides == 0 && (t.e.Vehicle == 0 || !t.m.Baby()) {
		return
	}
	below := t.e
	for range piglinStack {
		if o := t.w.room.ents.ByID(below.Vehicle); o != nil {
			below = o
		}
	}
	colt := false
	if m, ok := below.Logic.(*Mob); ok && m.Baby() {
		_, colt = m.Nature.(*Hoglin)
	}
	if x.rides == 0 {
		if colt {
			x.rides = piglinRidesFor + t.m.mind.dice.below(piglinRidesMore)
		}
		return
	}
	if x.rides--; x.rides == 0 || !colt {
		x.rides, x.rests = 0, piglinWaits+t.m.mind.dice.below(piglinRestsMore)
		t.plan(deed{do: netherGetsOff})
	}
}

func netherGetsOff(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.Dismount(e) }
