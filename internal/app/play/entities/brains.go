package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// Goats, armadillos, sniffers and camels look around only now and then, and do one thing after the other, however far away players are.

const (
	brainLooks    = 20  // ticks between two looks around
	brainMuses    = 30  // ticks of a pause, and at most as many again
	brainFear     = 100 // ticks that it runs from what has hurt it, and at most brainFearMore more
	brainFearMore = 20
	brainCourts   = 60 // ticks from the choice of a partner to the child, and at most brainCourtsUp more
	brainCourtsUp = 49
	brainSees     = 16.0 // blocks around it in which it finds others of its kind
	brainStrays   = 5.0  // blocks to a grown one from which on a child follows
	brainReach    = 4    // blocks from there at which it stops
	brainNear     = 3.0  // blocks between partners
)

const brainTries = 8 // Estimate. Places that it tries for one walk

// brain is what such a being keeps in mind, all times in ticks from now on.
type brain struct {
	muses  int32 // until it chooses what to do next
	blinks int32 // until it chooses where to look next
	fears  int32 // until it stops running
	blow   int32 // Mob.scared of the last hit that it has noticed
	bears  int32 // until it gives up on its child, which comes brainCourtsUp before that, or 0 without a partner
	asks   bool  // it has chosen its partner, and brings the child
	walks  int8  // tries to find a way for a walk that are left
	seen   entity.ID
}

// passes counts a tick. The age of the being would not do, because plugins may change that.
func (x *brain) passes() {
	x.muses, x.fears, x.bears = max(x.muses-1, -brainMuses), max(x.fears-1, 0), max(x.bears-1, 0)
}

// brained lets an animal think in this way. odds is the share of the pauses that end with a walk, and with rests a new one begins where each walk ends.
// Partners that are gap blocks from each other stop.
func (k *species) brained(odds float64, rests bool, sated float64, gap int32) {
	k.goals = slices.DeleteFunc(k.goals, func(g goal) bool { return g.name == "look_at_player" || g.name == "random_look_around" })
	for i := range k.goals {
		switch g := &k.goals[i]; g.name {
		case "panic":
			*g = brainFears(g.rank, 2)
		case "breed":
			*g = brainBreeds(g.rank, 1, gap)
		case "tempt":
			*g = brainTempted(g.rank, 1.25, sated)
		case "follow_parent":
			*g = brainFollows(g.rank, 1.25, false)
			k.rejoins = 1.25
		case "water_avoiding_random_stroll":
			*g = brainStrolls(g.rank, 1, rests, func(t *thought) bool { return t.m.mind.dice.share() < odds })
		}
	}
}

// brainLook reports whether a being looks around in this tick.
func (t *thought) brainLook() bool { return t.brainTurn() == 0 }

// brainTurn counts the ticks since a being has looked around. Each one has its own times for that, whoever came with it.
func (t *thought) brainTurn() int32 {
	return (t.e.Age + int32(t.e.ID) + 2*int32(uint32(t.e.ID)*2654435769>>16%(brainLooks/2))) % brainLooks
}

func (t *thought) brainPause() int32 { return brainMuses + t.m.mind.dice.below(brainMuses+1) }

// brainFrightened reports whether a being panics. It notices that something has hurt it when it looks around, and each blow once.
func (t *thought) brainFrightened() bool {
	x := &t.m.mind.brain
	if t.brainLook() && (t.e.Age < t.m.scared && x.blow != t.m.scared || t.m.Fire > 0) {
		x.fears, x.blow = brainFear+t.m.mind.dice.below(brainFearMore+1), t.m.scared
	}
	return x.fears > 0
}

// brainFears makes a being run without a rest for a while from what hurts it. Between two runs a child goes back to a grown one.
func brainFears(rank int8, pace float64) goal {
	alarmed := (*thought).brainFrightened
	return goal{name: "panic", rank: rank, uses: walks, begin: func(t *thought) bool {
		return alarmed(t) && t.bolts(pace)
	}, stay: func(t *thought) bool { return alarmed(t) || t.walking() }, run: func(t *thought) {
		if !t.walking() && !(t.m.Baby() && t.m.kind.rejoins > 0 && t.joins(t.brainElder(), t.m.kind.rejoins)) {
			t.bolts(pace)
		}
	}, end: halts}
}

// brainElder finds the closest grown one of its kind.
func (t *thought) brainElder() *entity.Entity {
	return t.closest(brainSees, brainSees, func(o *entity.Entity, m *Mob) bool { return o.Type == t.e.Type && !m.Baby() })
}

// joins sends a child to a grown one that is too far away, but not out of sight.
func (t *thought) joins(o *entity.Entity, pace float64) bool {
	if o == nil {
		return false
	}
	if far := between(o.Body.Pos, t.b.Pos); far < brainStrays*brainStrays || far > brainSees*brainSees || !t.mayLook() {
		return false
	}
	t.after = o.ID
	t.walk(o.Body.Pos, pace, brainReach)
	t.after = 0
	return t.looked && t.walking()
}

// brainBreeds brings two of a kind together. The first one that looks around chooses for both.
func brainBreeds(rank int8, pace float64, gap int32) goal {
	paired := func(t *thought) bool {
		_, m := t.mob(t.m.mind.mate)
		return m != nil && m.ready() && t.m.ready() && t.m.mind.brain.bears > 0
	}
	return goal{name: "breed", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := &t.m.mind.brain
		if x.bears != 0 {
			if paired(t) {
				return true
			}
			x.bears = 0
		}
		if t.m.ready() && t.brainLook() {
			if o := t.closest(brainSees, brainSees, func(o *entity.Entity, m *Mob) bool { return couple(t.m, t.e, o) && m.ready() }); o != nil {
				t.plan(deed{do: brainPairs, other: o.ID, n: float32(brainCourts + t.m.mind.dice.below(brainCourtsUp+1))})
			}
		}
		return false
	}, stay: paired, run: func(t *thought) {
		o, _ := t.mob(t.m.mind.mate)
		t.lookAtEntity(o, headTurn)
		if steps(blockAt(t.b.Pos), blockAt(o.Body.Pos)) <= gap {
			t.halt()
		} else {
			t.chase(o, pace, max(gap, 1))
		}
		if t.m.mind.brain.asks && t.m.mind.brain.bears <= brainCourtsUp && between(o.Body.Pos, t.b.Pos) < brainNear*brainNear {
			t.plan(deed{do: givesBirth, other: o.ID})
		}
	}, end: func(t *thought) {
		x := &t.m.mind.brain
		x.bears, x.walks, x.muses = 0, 0, t.m.mind.dice.below(t.brainPause()+1) // it is in the middle of a pause
		t.halt()
	}}
}

func brainPairs(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	other, ok := o.Logic.(*Mob)
	if !ok || m.mind.brain.bears != 0 || other.mind.brain.bears != 0 {
		return
	}
	m.mind.mate, m.mind.brain.bears, m.mind.brain.asks = o.ID, int32(d.n)+brainCourtsUp, true
	other.mind.mate, other.mind.brain.bears, other.mind.brain.asks = e.ID, int32(d.n)+brainCourtsUp, false
}

// brainTempted makes a being notice food, and that it is gone, only when it looks around.
func brainTempted(rank int8, pace, near float64) goal {
	g := tempts(rank, pace, near)
	begin, stay := g.begin, g.stay
	g.begin = func(t *thought) bool { return (t.m.mind.calm > 0 || t.brainLook() || t.allowed()) && begin(t) }
	g.stay = func(t *thought) bool { return t.feeder() != nil && (!t.brainLook() || stay(t)) }
	return g
}

// brainFollows makes a child go to the closest grown one when that is too far away. Some do so as soon as their way has ended, but roam first.
func brainFollows(rank int8, pace float64, soon bool) goal {
	return goal{name: "follow_parent", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := &t.m.mind.brain
		if !t.m.Baby() {
			return false
		}
		if t.brainLook() {
			x.seen = 0
			if o := t.brainElder(); o != nil {
				x.seen = o.ID
			}
		}
		// The others think of whom they have seen at a time of their own.
		late := (t.brainTurn() + 2*(int32(t.e.ID)%(brainLooks/2))) % brainLooks
		if x.seen == 0 || soon && t.e.Age <= brainLooks || !soon && late != 0 || t.walking() {
			return false
		}
		o, _ := t.mob(x.seen)
		return t.joins(o, pace)
	}, stay: walking, end: halts}
}

// brainStrolls lets a being choose after each pause whether to go somewhere.
func brainStrolls(rank int8, pace float64, rests bool, goes func(*thought) bool) goal {
	goesOn := func(t *thought) { // choosing on its way
		if x := &t.m.mind.brain; x.muses < 0 {
			x.muses += t.brainPause()
		}
	}
	return goal{name: "water_avoiding_random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := &t.m.mind.brain
		if t.w.room.leadOf(t.e) != nil {
			return false
		}
		if x.walks <= 0 {
			if x.muses > 0 {
				return false
			}
			x.muses = t.brainPause()
			if !goes(t) {
				return false
			}
			x.walks = brainTries
		}
		if x.walks--; !t.saunters(pace) {
			return false
		}
		x.walks = 0
		return true
	}, stay: walking, run: goesOn, end: func(t *thought) {
		if goesOn(t); rests {
			t.m.mind.brain.muses = 0
		}
		t.halt()
	}}
}
