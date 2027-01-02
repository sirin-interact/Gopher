package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	netherPatience    = 200 // ticks without a way until a being lets its target go
	netherAnswers     = 201 // ticks that hoglins and zoglins are after somebody for a blow
	netherLoyal       = 4.0 // blocks, squared on top of the squared distance to its target, from which it turns to nobody else
	netherPauses      = 32  // ticks of a rest, at least
	netherPausesMore  = 31  // more of them, at random
	netherGivesUp     = 150 // ticks after which it gives up a stroll that is not over, at least
	netherGivesUpMore = 100 // more of them, at random
	netherLag         = 2   // ticks from a decision to the first step
	netherGazes       = 45  // ticks that it looks at somebody, at least
	netherGazesMore   = 46  // more of them, at random
	netherGazeReach   = 8.0 // blocks

	busyFighting  key.Key = "angry"
	busyAdmiring  key.Key = "admiring_item"
	busyFleeing   key.Key = "retreat"
	busyFeasting  key.Key = "celebrate"
	netherWaiting key.Key = "ambient"
)

// netherBrain is how those of the Nether find somebody to attack. Each looks around at times of its own, and knows nothing of what
// comes in between. Natures embed it.
type netherBrain struct {
	awake   bool
	began   bool      // it has looked at the beings around it once
	there   bool      // it reached its target in the tick before
	knows   bool      // it has also noticed its own kind among them, and calls it when it is hurt
	looks   [2]int32  // ticks until the next look at the beings around it, and at what only its own kind cares for
	near    entity.ID // the closest one that it saw and would hunt, 0 for none
	chosen  entity.ID // the target that it has chosen itself
	fresh   bool      // it has done so in this tick
	waits   bool      // until its next look, because somebody has objected to its target
	stuck   int32     // ticks without a way to its target
	pauses  int32     // ticks until it thinks of a stroll again
	tires   int32     // its age at which it gives up its stroll
	lag     int32     // ticks until its legs follow what it has decided
	answers int32     // ticks that it is still after somebody for a blow, 0 for as long as it likes
	gaze    entity.ID // whom it looks at while it has nothing else to do
	gazes   int32     // ticks that it still does
	blinks  int32     // ticks until it looks for somebody else
	busy    key.Key   // with what it was in the last tick, named like the sound for it, "" for nothing
}

func (x *netherBrain) mind() *netherBrain { return x }

type netherMinded interface {
	mind() *netherBrain
	does(m *Mob) key.Key // with what it is busy
}

// wakes tells which of its looks a being takes in this tick.
func (x *netherBrain) wakes(t *thought) (around, apart bool) {
	if !x.awake {
		x.awake, x.looks = true, [2]int32{t.m.mind.dice.below(brainLooks), t.m.mind.dice.below(brainLooks)}
		x.blinks = netherPauses + t.m.mind.dice.below(netherPausesMore)
	}
	for i := range x.looks {
		x.looks[i]--
	}
	if around = x.looks[0] <= 0; around {
		x.looks[0], x.began = brainLooks, true
	}
	if apart = x.looks[1] <= 0; apart {
		x.looks[1] = brainLooks
	}
	x.waits, x.lag, x.gazes, x.blinks = x.waits && !around && !apart, max(x.lag-1, 0), max(x.gazes-1, 0), max(x.blinks-1, 0)
	x.ponders(t)
	return around, apart
}

// ponders counts the ticks until a being thinks of a stroll again. It does so all the time, also on its way, but not while it is busy.
func (x *netherBrain) ponders(t *thought) {
	x.pauses = max(x.pauses-1, 0)
	switch t.m.Nature.(netherMinded).does(t.m) {
	case "", busyFleeing:
		if x.pauses == 0 && t.walking() {
			x.pauses = netherPauses + t.m.mind.dice.below(netherPausesMore)
		}
	default:
		x.pauses = 0
	}
}

// hunts lets go of a target, or finds a new one. finds is asked for whom a being would hunt now, and stays whether it goes on.
func (x *netherBrain) hunts(t *thought, finds func(*thought) (*entity.Entity, Aim), stays func(*thought) bool) {
	m := &t.m.mind
	x.fresh = false
	if m.target == 0 {
		if x.chosen != 0 {
			x.chosen, x.waits = 0, true
		}
		x.stuck, x.answers = 0, 0
		if x.waits || !t.m.netherMay(netherFinds) {
			return
		}
		if o, why := finds(t); o != nil {
			x.goesFor(t, o, why)
		}
		return
	}
	if x.stuck++; m.failed == 0 || m.rest > 0 {
		x.stuck = 0
	}
	why := netherAnswering
	if m.target == x.chosen && x.answers == 0 {
		why = netherFinds
	}
	over := x.answers == 1 || x.stuck > netherPatience || t.prey() == nil || !t.m.netherMay(why)
	x.answers = max(x.answers-1, 0)
	if !over && m.target != x.chosen { // others have chosen it
		over = !t.odd() && !keeps(t)
	} else if !over {
		over = !stays(t)
	}
	if over {
		tired := Aim("")
		if x.stuck > netherPatience {
			tired = Forgotten
		}
		x.chosen, x.stuck, x.answers, m.failed = 0, 0, 0, 0
		if !t.aimed {
			t.forgetsAs(tired)
		}
		t.plan(deed{do: threatens})
	}
}

func (x *netherBrain) goesFor(t *thought, o *entity.Entity, why Aim) {
	x.chosen, x.fresh, x.stuck, x.answers, x.lag, t.m.mind.failed = o.ID, true, 0, 0, netherLag, 0
	t.aim(o, why)
	t.plan(deed{do: threatens, other: o.ID, n: 1})
}

// strikesBack makes a hoglin or zoglin go for who has struck it, for some time after each blow. It reports whether there was one.
func (x *netherBrain) strikesBack(t *thought) bool {
	m := t.m
	if m.attacker == 0 || m.blamedAt == m.mind.noted {
		return false
	}
	m.mind.noted = m.blamedAt
	if !m.netherMay(netherAnswering) {
		return false
	}
	o := t.chooses(t.w.room.ents.ByID(m.attacker))
	if o == nil || o.Type == t.e.Type || !t.mayAnswer(o) || !t.notices(o) || !t.sees(o) {
		return false
	}
	if t.w.room.netherClings(t.e, m, o) {
		return false
	}
	if m.mind.target != o.ID {
		x.goesFor(t, o, AtAttacker)
	}
	x.chosen, x.answers = o.ID, netherAnswers
	return true
}

// netherClings reports whether a being stays after its target although somebody else has struck it, from much farther away.
func (r *room) netherClings(e *entity.Entity, m *Mob, by *entity.Entity) bool {
	o := r.ents.ByID(m.mind.target)
	return o != nil && o != by && alive(o) && between(by.Body.Pos, e.Body.Pos) > between(o.Body.Pos, e.Body.Pos)+netherLoyal*netherLoyal
}

// netherPrefers reports whether a being is closer to whom it is after than to somebody whom others point out to it.
func (r *room) netherPrefers(e, foe *entity.Entity, now entity.ID) bool {
	o := r.ents.ByID(now)
	return o != nil && alive(o) && (o == foe || between(o.Body.Pos, e.Body.Pos) < between(foe.Body.Pos, e.Body.Pos))
}

// netherClosesIn is fights for those that stand still in the tick after they have reached their target.
func netherClosesIn(rank int8, pause int32, when func(*thought) bool) goal {
	g := fightsWith(rank, 1, func(t *thought) bool {
		return t.m.Nature.(netherMinded).mind().lag == 0 && (when == nil || when(t))
	}, fighting{pause: strikePause, hit: strikes, ready: true})
	run := g.run
	g.run = func(t *thought) {
		m := &t.m.mind
		if !t.legs().OnGround {
			m.pursuit.wait, m.pursuit.tried, m.failed = 2, false, 0 // it looks for a way as soon as it has come down
		}
		was := m.rest
		if run(t); m.rest > was {
			m.rest = pause
		}
		x, o := t.m.Nature.(netherMinded).mind(), t.prey()
		there := o != nil && t.reaches(o)
		if there && x.there {
			t.halt()
		}
		x.there = there
	}
	return g
}

// netherWatches makes a being look at somebody close by while it has nothing to do. The sociable ones look at their own kind as often as at
// anybody else, and now and then at nobody.
func netherWatches(rank int8, sociable bool) goal {
	idle := func(t *thought) bool { return t.m.Nature.(netherMinded).does(t.m) == "" }
	return goal{name: "look_at_player", rank: rank, uses: looks, each: true, begin: idle, stay: idle, run: func(t *thought) {
		x, dice := t.m.Nature.(netherMinded).mind(), &t.m.mind.dice
		if x.blinks == 0 && x.gazes == 0 {
			x.finds(t, sociable)
		}
		if x.blinks == 0 {
			x.blinks = netherPauses + dice.below(netherPausesMore)
		}
		if x.gazes == 0 {
			return
		}
		if o := t.w.room.ents.ByID(x.gaze); alive(o) {
			t.lookAtEntity(o, headTurn)
		} else {
			x.gazes = 0
		}
	}}
}

// finds chooses whom a being looks at next, or nobody.
func (x *netherBrain) finds(t *thought, sociable bool) {
	var o *entity.Entity
	if !sociable {
		o = t.netherClosest(false)
	} else if way := t.m.mind.dice.below(3); way > 0 {
		if o = t.netherClosest(way == 1); o == nil && way == 1 && t.m.mind.dice.below(2) == 0 {
			o = t.netherClosest(false)
		}
	}
	if o != nil {
		x.gaze, x.gazes = o.ID, netherGazes+t.m.mind.dice.below(netherGazesMore)
	}
}

// netherClosest returns the closest living being nearby that somebody sees, of its own kind or of any.
func (t *thought) netherClosest(own bool) (best *entity.Entity) {
	most := netherGazeReach * netherGazeReach
	t.w.room.ents.Around(entity.Grow(t.b.Box(), netherGazeReach, netherGazeReach, netherGazeReach), func(o *entity.Entity) bool {
		if o == t.e || own && o.Type != t.e.Type || !alive(o) || LivingOf(o) == nil {
			return true
		}
		if p, ok := o.Logic.(*Player); ok && p.Mode == Spectator {
			return true
		}
		if d := between(o.Body.Pos, t.b.Pos); d < most && t.notices(o) && t.sees(o) {
			best, most = o, d
		}
		return true
	})
	return best
}

// The goals of netherTold.
const (
	netherAnswering = iota // somebody has struck it, or others have chosen its target
	netherFinds            // it has seen somebody
)

// netherTold stands for its hunts among its goals, so that plugins can take them away. None of them ever begins.
func netherTold() []goal {
	never := func(*thought) bool { return false }
	return []goal{
		netherAnswering: {name: "hurt_by", rank: 1, uses: aims, begin: never, stay: never},
		netherFinds:     {name: "nearest_attackable", rank: 2, uses: aims, begin: never, stay: never},
	}
}

// netherMay reports whether plugins leave one of its hunts to a being.
func (m *Mob) netherMay(i int) bool {
	x := m.mind.rule
	return x == nil || x.hunts>>i&1 == 0 && x.allows(&m.kind.hunts[i])
}

// netherMayWalk reports whether plugins leave it to a being to walk for a goal of some rank.
func (t *thought) netherMayWalk(rank int8) bool {
	x := t.m.mind.rule
	return !x.lame() && x.allows(&goal{rank: rank, uses: walks})
}

// netherChanges lets others hear that a being turns to something else.
func (t *thought) netherChanges() {
	if x := t.m.Nature.(netherMinded); x.mind().busy != x.does(t.m) || len(t.m.deeds) > 0 {
		t.plan(deed{do: netherAnnounces})
	}
}

func netherAnnounces(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(netherMinded)
	was, now := x.mind().busy, x.does(m)
	if x.mind().busy = now; was == now {
		return
	}
	turns, ok := x.(interface{ turning() bool })
	fears, _ := x.(interface {
		calms(*Entities, *entity.Entity) bool
	})
	switch {
	case now == busyFleeing && fears != nil && fears.calms(s, e):
		s.call(e, netherRelief)
	case now != "" && ok && turns.turning():
		s.call(e, string(busyFleeing))
	case now != "":
		s.call(e, string(now))
	case was != busyFleeing && netherSighs(x):
		s.call(e, string(netherWaiting))
	}
}

// netherSighs reports whether others hear that a being has nothing to do any more. Brutes and zoglins calm down quietly.
func netherSighs(x netherMinded) bool {
	switch x.(type) {
	case *Brute, *Zoglin:
		return false
	}
	return true
}

// netherPlayer returns the closest player that a being sees and that fits, or nil. fits may be nil.
func (t *thought) netherPlayer(fits func(*thought, *Player) bool) (best *entity.Entity) {
	most := math.Inf(1)
	for _, g := range t.w.humans(t.sight()) {
		p := t.w.room.players[g.who]
		if d := between(g.at, t.b.Pos); d < most && t.chooses(p.Entity) != nil && t.notices(p.Entity) && (fits == nil || fits(t, p)) && t.sees(p.Entity) {
			best, most = p.Entity, d
		}
	}
	return best
}

// netherBeing returns the closest one of some types that a being sees and that fits. kinds is filled at the start. Piglins hunt withers
// of their own team, too.
func (t *thought) netherBeing(kinds *[]registry.ID, reach float64, fits func(*entity.Entity) *entity.Entity) (best *entity.Entity) {
	if !t.w.room.has(*kinds) {
		return nil
	}
	set, most := entity.KindsOf(*kinds), reach*reach
	t.w.room.ents.AroundOf(&set, entity.Grow(t.b.Box(), reach, reach, reach), func(o *entity.Entity) bool {
		if d := between(o.Body.Pos, t.b.Pos); d < most && fits(o) != nil && d < t.netherShown(o, reach) && t.sees(o) {
			best, most = o, d
		}
		return true
	})
	return best
}

// netherShown is the squared distance from which a being notices somebody, who may be hard to see.
func (t *thought) netherShown(o *entity.Entity, reach float64) float64 {
	reach = max(reach*t.shows(o, LivingOf(o)), min(reach, leastSight))
	return reach * reach
}

// known returns somebody whom a being has seen, as long as it may attack them.
func (t *thought) known(id entity.ID) *entity.Entity {
	if id == 0 {
		return nil
	}
	return t.fair(t.w.room.ents.ByID(id))
}

func idOf(e *entity.Entity) entity.ID {
	if e == nil {
		return 0
	}
	return e.ID
}

// calledUpon makes a hoglin go for somebody who has struck it or another one, unless it has just seen something that it cannot stand. One that
// runs away turns back. When somebody objects it asks for nobody before its next look.
func (s *Entities) calledUpon(e, by *entity.Entity, why Aim) {
	m := e.Logic.(*Mob)
	x := m.Nature.(*Hoglin)
	if !s.roomOf(e).hoglinAnswers(e, by) {
		return
	}
	if m.mind.target != by.ID && (!s.SetTarget(e, by, why) || m.mind.target != by.ID) {
		if x.waits = true; why == AtAttacker {
			m.mind.noted = m.blamedAt
		}
		return
	}
	if x.chosen, x.stuck, x.answers, x.runs = by.ID, 0, netherAnswers, 0; m.Dull {
		return
	}
	e.SetFlag(s.known.mobFlags, mobAngry, true)
	if x.busy != busyFighting {
		x.busy = busyFighting
		s.call(e, string(busyFighting))
	}
}
