package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const (
	piglinAngry = 600 // ticks
	piglinLooks = 20  // ticks between two looks around
	piglinShy   = 6.0 // blocks to the undead
	piglinGold  = 9.0

	piglinLeastRest = 30 * perSecond
	piglinRestMore  = 90 * perSecond // at random
	piglinFeastFor  = 300            // ticks
	piglinDances    = 0.1
	piglinGathering = 3.0 // blocks to the place of a feast

	piglinLast        = 4671           // the last version of data in which groups put off their first hunt
	piglinLingers     = 10 * perSecond // that they do
	piglinLingersMore = 80 * perSecond // at random

	piglinPlays     = 8.0 // blocks to a young hoglin
	piglinPlaysNear = 2.0
	piglinMounts    = 1.5
	piglinStack     = 3   // of them ride on one at most
	piglinRidesFor  = 200 // ticks
	piglinRidesMore = 300 // at random
	piglinRidesRest = 1200
)

// piglinView is what a piglin saw when it last looked around.
type piglinView struct {
	foe, undead, hoglin, gold, colt entity.ID // the closest, 0 for none
	hoglins, piglins                int32     // grown ones, with itself
	envies                          bool      // a player close by has gold
}

func (x *Piglin) looksAround(t *thought) {
	s, v := t.w.s, piglinView{}
	if !t.m.Baby() {
		v.piglins = 1
	}
	closest := func(id *entity.ID, most *float64, o *entity.Entity, reach float64) {
		if d := between(o.Body.Pos, t.b.Pos); d < *most && d <= reach*reach {
			*id, *most = o.ID, d
		}
	}
	foe, undead, hoglin, gold, colt := math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)
	t.w.room.ents.Around(entity.Grow(t.b.Box(), netherSight, netherSight, netherSight), func(o *entity.Entity) bool {
		switch l := o.Logic.(type) {
		case *Item:
			if !guarded(o) && s.piglinLoves(l.Stack) && x.takes(s, t.e, t.m, l.Stack, t.w.room.difficulty) {
				closest(&v.gold, &gold, o, piglinGold)
			}
		case *Mob:
			if o == t.e || l.Dead() {
				return true
			}
			switch s.data.Entities[o.Type].Class {
			case "WitherSkeleton", "WitherBoss":
				closest(&v.foe, &foe, o, netherSight)
			case "ZombifiedPiglin", "Zoglin":
				if !l.Baby() {
					closest(&v.undead, &undead, o, piglinShy)
				}
			case "Piglin", "PiglinBrute":
				if !l.Baby() {
					v.piglins++
				}
			case "Hoglin":
				if !l.Baby() {
					v.hoglins++
					if h, ok := l.Nature.(*Hoglin); !ok || !h.CannotBeHunted {
						closest(&v.hoglin, &hoglin, o, netherSight)
					}
				} else {
					closest(&v.colt, &colt, o, piglinPlays)
				}
			}
		}
		return true
	})
	for _, p := range t.w.room.players {
		if p.Mode != Spectator && !p.Dead() && between(p.Body.Pos, t.b.Pos) <= netherSight*netherSight && (s.piglinLoves(p.Gear[MainHand]) || s.piglinLoves(p.Gear[OffHand])) {
			v.envies = true
		}
	}
	x.view = v
	x.takesFright(t)
}

func (s *Entities) piglinLoves(st item.Stack) bool {
	return st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:piglin_loved", st.Item)
}

func (s *Entities) piglinEats(st item.Stack) bool {
	return s.data.Tagged(itemTypes, "minecraft:piglin_food", st.Item)
}

// takesFright decides whether a piglin runs from what it has just seen.
func (x *Piglin) takesFright(t *thought) {
	ents := t.w.room.ents
	if o := ents.ByID(x.view.foe); t.m.Baby() && o != nil && t.sees(o) {
		x.runsFrom(o, 2*piglinLooks)
	}
	target := ents.ByID(t.m.mind.target)
	if o := ents.ByID(x.view.undead); o != nil && target == nil && x.runs == 0 && x.admires == 0 {
		x.runsFrom(o, piglinLooks)
	}
	if target != nil && t.w.s.data.Entities[target.Type].Class == "Hoglin" && x.view.hoglins > x.view.piglins {
		x.runsFrom(target, netherLeastRun+t.m.mind.dice.below(netherRunMore))
		t.plan(deed{do: netherCalls, name: "retreat"})
	}
}

// --- anger --------------------------------------------------------------------------------------------------------------

// piglinGrudge is the anger of a piglin. Natures embed it.
type piglinGrudge struct {
	at    entity.ID
	ticks int32
	own   bool // it was hurt itself
}

func (x *piglinGrudge) grudge() *piglinGrudge { return x }

func (x *piglinGrudge) bears(o *entity.Entity, own bool) {
	if x.ticks == 0 || own || !x.own {
		x.at, x.own = o.ID, own || x.own && x.ticks > 0 && x.at == o.ID
		x.ticks = piglinAngry
	}
}

type piglinKin interface{ grudge() *piglinGrudge }

// piglinTempted reports whether gold makes a piglin forget its anger for now.
func piglinTempted(t *thought) bool {
	x := t.m.Nature.(*Piglin)
	return x.view.gold != 0 && x.ignores == 0 && (x.ticks == 0 || !x.own)
}

// piglinHates makes a piglin hunt whom it is angry at. tempted may be nil.
func piglinHates(rank int8, tempted func(*thought) bool) goal {
	stays := func(t *thought) bool {
		return t.m.Nature.(piglinKin).grudge().ticks > 0 && (tempted == nil || !tempted(t))
	}
	return goal{rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(piglinKin).grudge()
		if fresh := x.ticks >= piglinAngry-2; !fresh && t.m.mind.dice.below(huntOdds) != 0 {
			return false
		}
		o := t.fair(t.w.room.ents.ByID(x.at))
		if o == nil || !stays(t) || !t.notices(o) {
			return false
		}
		why := ForOthers
		if x.own {
			why = AtAttacker
		}
		t.aim(o, why)
		return true
	}, stay: func(t *thought) bool {
		return stays(t) && keeps(t)
	}, end: gives}
}

// piglinHuntsPlayers is huntsPlayers for those who care about gold. who and tempted may be nil.
func piglinHuntsPlayers(rank int8, who func(t *thought, p *Player) bool, tempted func(*thought) bool) goal {
	fits := func(t *thought, p *Player) bool { return who == nil || who(t, p) }
	minds := func(t *thought) bool { return tempted == nil || !tempted(t) }
	begins := func(t *thought, p *Player) bool { return fits(t, p) && t.sees(p.Entity) }
	return goal{rank: rank, uses: aims, begin: func(t *thought) bool { return t.picksPlayer(t.sight(), minds, begins) }, stay: func(t *thought) bool {
		if o := t.prey(); o != nil {
			if p, ok := o.Logic.(*Player); ok && !fits(t, p) {
				return false
			}
		}
		return minds(t) && keeps(t)
	}, end: gives}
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

// AngerPiglins makes piglins angry at a player who opens (seen) or breaks what they guard. They are looked for around the player.
func (s *Entities) AngerPiglins(p *Player, _ geom.BlockPos, seen bool) {
	r := s.roomOf(p.Entity)
	if r == nil || r.set.PiglinsShare || p.Flag(s.known.flags, flagInvisible) {
		return
	}
	for _, o := range s.netherGrown(p.Entity, func(o *entity.Entity, m *Mob, class string) bool {
		return class == "Piglin" && (!seen || m.mind.target == 0 && s.netherSees(r, o, p.Entity))
	}) {
		piglinTakesSides(o.Logic.(*Mob), p.Entity)
	}
}

// piglinTakesSides makes a piglin angry for others, unless it hunts the same one already for a reason of its own.
func piglinTakesSides(m *Mob, foe *entity.Entity) {
	if x := m.Nature.(piglinKin).grudge(); x.ticks > 0 || m.mind.target != foe.ID {
		x.bears(foe, false)
	}
}

// netherSees is sees for the tick goroutine.
func (s *Entities) netherSees(r *room, e, o *entity.Entity) bool {
	from, to := e.Body.Pos, o.Body.Pos
	from.Y += float64(s.eye(e))
	to.Y += float64(s.eye(o))
	return r.space.Clear(from, to)
}

// piglinProvoked makes a piglin that was hurt angry, and others with it.
func (s *Entities) piglinProvoked(e *entity.Entity, m *Mob, by *entity.Entity) {
	if !m.Dead() {
		m.Nature.(piglinKin).grudge().bears(by, true)
	}
	for _, o := range s.netherGrown(e, func(o *entity.Entity, _ *Mob, _ string) bool { return s.isPiglin(o) }) {
		piglinTakesSides(o.Logic.(*Mob), by)
	}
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
	outnumbered := !m.Dead() && s.data.Entities[by.Type].Class == "Hoglin" && x.view.hoglins > x.view.piglins
	if outnumbered || m.Baby() && !m.Dead() {
		x.runsFrom(by, netherLeastRun+s.rand.Int32N(netherRunMore))
		s.call(e, "retreat")
	}
	if !outnumbered {
		s.piglinProvoked(e, m, by)
	}
}

// --- hunts --------------------------------------------------------------------------------------------------------------

// piglinHuntsHoglin makes a piglin hunt a hoglin that it sees, together with those close by, and then rest for a while.
func piglinHuntsHoglin(rank int8) goal {
	return goal{rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Piglin)
		o := t.fair(t.w.room.ents.ByID(x.view.hoglin))
		if x.CannotHunt || x.weary > 0 || o == nil || x.view.hoglins > x.view.piglins || !t.sees(o) {
			return false
		}
		if !x.lingers && x.view.piglins > 1 && t.w.s.data.Version.Data <= piglinLast {
			t.plan(deed{do: piglinsLinger})
			return false
		}
		x.weary = piglinLeastRest + t.m.mind.dice.below(piglinRestMore)
		t.aim(o, AtPrey)
		t.plan(deed{do: piglinsJoin, other: o.ID})
		return true
	}, stay: keeps, end: gives}
}

// piglinsLinger keeps a whole group from its first hunt for a while.
func piglinsLinger(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	pause := piglinLingers + s.rand.Int32N(piglinLingersMore)
	for _, o := range append(s.netherGrown(e, func(_ *entity.Entity, _ *Mob, class string) bool { return class == "Piglin" }), e) {
		if x := o.Logic.(*Mob).Nature.(*Piglin); !x.lingers {
			x.lingers, x.weary = true, max(x.weary, pause)
		}
	}
}

func piglinsJoin(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r := s.roomOf(e)
	for _, o := range s.netherGrown(e, func(_ *entity.Entity, m *Mob, class string) bool { return class == "Piglin" && m.mind.target == 0 }) {
		prey := r.ents.ByID(d.other)
		if prey == nil || !s.in(r, o) {
			continue
		}
		if x := o.Logic.(*Mob).Nature.(*Piglin); !x.CannotHunt && x.weary == 0 && x.admires == 0 && x.runs == 0 && s.SetTarget(o, prey, ForOthers) {
			x.weary = piglinLeastRest + s.rand.Int32N(piglinRestMore)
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
	x.dances = t.w.s.data.Entities[o.Type].Class == "Hoglin" && t.m.mind.dice.share() < piglinDances
	t.plan(deed{do: netherCalls, name: "celebrate"})
}

// piglinFeasts makes piglins gather where they have killed somebody, and some of them dance there.
func piglinFeasts(rank int8) goal {
	feasts := func(t *thought) bool { return t.m.Nature.(*Piglin).feasts > 0 && t.prey() == nil }
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if !feasts(t) {
			return false
		}
		t.m.mind.retry = 0
		t.plan(deed{do: showsItself})
		return true
	}, stay: feasts, run: func(t *thought) {
		x := t.m.Nature.(*Piglin)
		if between(x.party, t.b.Pos) <= piglinGathering*piglinGathering {
			t.halt()
		} else if t.m.mind.retry--; t.m.mind.retry <= 0 && !t.walking() && t.mayLook() {
			t.m.mind.retry = piglinLooks
			t.walk(x.party, 1, 1)
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Piglin).dances = false
		t.halt()
		t.plan(deed{do: showsItself})
	}}
}

// --- games of babies ----------------------------------------------------------------------------------------------------

// piglinRides makes baby piglins run after baby hoglins and ride them now and then.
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
		o := colt(t)
		t.m.mind.retry = 0
		return o != nil && (t.m.Nature.(*Piglin).rests == 0 || between(o.Body.Pos, t.b.Pos) > 4*piglinPlaysNear*piglinPlaysNear)
	}, stay: func(t *thought) bool {
		o := colt(t)
		return o != nil && (t.m.Nature.(*Piglin).rests == 0 || between(o.Body.Pos, t.b.Pos) > piglinPlaysNear*piglinPlaysNear)
	}, run: func(t *thought) {
		o := colt(t)
		if o == nil {
			return
		}
		if t.m.Nature.(*Piglin).rests == 0 && between(o.Body.Pos, t.b.Pos) < piglinMounts*piglinMounts {
			t.plan(deed{do: piglinMountsColt, other: o.ID})
			return
		}
		t.lookAtEntity(o, headTurn)
		t.chase(o, 0.6, 0)
	}, end: halts}
}

// piglinMountsColt puts a baby piglin on a baby hoglin, or on the baby piglin that rides it already.
func piglinMountsColt(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	m.Nature.(*Piglin).rests = piglinLooks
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
		x.rides, x.rests = 0, perSecond+t.m.mind.dice.below(piglinRidesRest)
		t.plan(deed{do: netherGetsOff})
	}
}

func netherGetsOff(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.Dismount(e) }
