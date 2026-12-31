package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	patrolRests = 120  // one of so many thoughts makes an iron golem walk
	patrolHomes = 0.59 // share of these walks that lead towards a bed, bell or job block of its village, if there is one
	patrolReach = 2    // sections to it

	homeRise   = 7  // blocks
	homeLooks  = 20 // ticks between two looks of a villager whether it is outside of its village
	homingPace = 0.5
)

// homing is how somebody strolls back to a village.
type homing struct {
	reach int32 // sections to it
	ahead int32 // sections to the one that it heads for
	side  int32 // blocks of a walk along each axis
	tries int32 // of so many places it takes the one that is closest to the village
	odds  int32 // of so many thoughts one makes it set out
}

var (
	golemHoming  = homing{reach: 7, ahead: 2, side: 10, tries: 1, odds: 15}
	folkHoming   = homing{reach: 7, ahead: 2, side: 10, tries: 1, odds: 85}
	nightsHoming = homing{reach: 6, ahead: 1, side: 13, tries: 4, odds: 25} // of villagers without a bed
)

// ironGolemReturns brings an iron golem back to a village.
func ironGolemReturns(rank int8, pace float64) goal {
	return goal{name: "move_back_to_village", rank: rank, uses: walks, begin: func(t *thought) bool {
		return len(t.e.Riders) == 0 && t.homewards(&golemHoming, pace)
	}, stay: walking, end: halts}
}

// ironGolemPatrols takes an iron golem through its village, mostly from one bed, bell or job block to another.
func ironGolemPatrols(rank int8, pace float64) goal {
	goes := func(t *thought, to geom.Vec3) bool { // it stops everything else, even if it gets nowhere
		t.leave(to, pace)
		return t.looked
	}
	return goal{name: "golem_random_stroll_in_village", rank: rank, uses: walks, begin: func(t *thought) bool {
		dice := &t.m.mind.dice
		if len(t.e.Riders) > 0 || t.m.fluids.Water > 0 || dice.below(patrolRests) != 0 || !t.mayLook() {
			return false
		}
		if dice.share() < patrolHomes {
			if at, ok := t.w.room.places.Home(blockAt(t.b.Pos), patrolReach, dice.below); ok {
				to, ok := t.towards(at, golemHoming.side)
				return ok && goes(t, to)
			}
		}
		to, ok := t.place(golemHoming.side, homeRise, nil)
		return ok && goes(t, to)
	}, stay: walking, end: halts}
}

// villagerReturns lets a villager with nothing to do walk back to its village. Between two walks it waits, so that it does not stroll away.
func villagerReturns(rank int8) goal {
	how := func(t *thought) *homing {
		switch x := t.villager(); {
		case x.day.now == Idle || x.day.now == Play:
			return &folkHoming
		case x.day.now == Rest && x.Mind.Home.Dim != t.w.room.Dim.Key:
			return &nightsHoming
		}
		return nil
	}
	strays := func(t *thought) bool {
		h := how(t)
		if h == nil {
			return false
		}
		far := t.w.room.places.Steps(blockAt(t.b.Pos), h.reach)
		return far > 1 && far <= h.reach
	}
	looks := func(t *thought) bool { return (t.e.Age+int32(t.e.ID))%homeLooks == 0 }
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool { return looks(t) && len(t.e.Riders) == 0 && strays(t) },
		stay: func(t *thought) bool { return t.walking() || how(t) != nil && (!looks(t) || strays(t)) },
		run: func(t *thought) {
			if h := how(t); h != nil && !t.walking() {
				t.homewards(h, homingPace)
			}
		}, end: halts}
}

// homewards lets a being set out now and then for a section that is closer to the next village.
func (t *thought) homewards(h *homing, pace float64) bool {
	dice, known := &t.m.mind.dice, t.w.room.places
	if dice.below(h.odds) != 0 || !t.mayLook() {
		return false
	}
	to, ok := known.Nearer(blockAt(t.b.Pos), h.ahead, h.reach, dice.below)
	if !ok {
		return false
	}
	var best geom.Vec3
	least := int32(math.MaxInt32)
	for range h.tries {
		if spot, ok := t.towards(to, h.side); ok {
			if far := known.Steps(blockAt(spot), h.reach); far < least {
				best, least = spot, far
			}
		}
	}
	return least < math.MaxInt32 && t.leave(best, pace)
}

// towards finds a place to stroll to, roughly in the direction of a block.
func (t *thought) towards(to geom.BlockPos, side int32) (geom.Vec3, bool) {
	at := middle(to)
	return t.place(side, homeRise, &geom.Vec3{X: 2*t.b.Pos.X - at.X, Z: 2*t.b.Pos.Z - at.Z})
}
