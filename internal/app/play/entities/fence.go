package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const fenceReach = "home_radius"

// fence is the home that the maker of a map, or a monument, has given to a being. It goes beyond it after others and food, but not for a walk.
type fence struct {
	home  geom.BlockPos
	reach float64 // below 0 for none
	pull  int32   // one more than the blocks that a walk leads closer to it along each axis at most
	afar  bool    // it is so far away that its walks end anywhere
}

// homestead returns the home of a being, whether it is there or not. Some have rules of their own for it.
func (t *thought) homestead() fence {
	if x, ok := t.m.Nature.(*HappyGhast); ok && x.Lives { // which finds itself another one now and then
		return fence{home: x.Home, reach: t.happyReach()}
	} else if ok {
		return fence{reach: -1}
	}
	reach, said := t.e.Extra.Int32(fenceReach)
	if !said || reach < 0 || t.m.kind.keeps != nil {
		return fence{reach: -1}
	}
	home, _ := skySpot(t.e.Extra, "home_pos")
	return fence{home: home, reach: float64(reach)}
}

// fence returns the home of a being whose walks are up to so many blocks long.
func (t *thought) fence(side int32) fence {
	f := t.homestead()
	far := f.reach + float64(side) + 1
	f.pull, f.afar = side/2, between(middle(f.home), t.b.Pos) >= far*far
	return f
}

// pulls moves a place that a being has drawn towards its home, but never up or down.
func (f fence) pulls(t *thought, p geom.BlockPos) geom.BlockPos {
	if f.reach < 0 || f.pull <= 0 {
		return p
	}
	d := &t.m.mind.dice
	nearer := func(at float64, home, to int32) int32 {
		if at > float64(home) {
			return to - d.below(f.pull)
		}
		return to + d.below(f.pull)
	}
	p.X, p.Z = nearer(t.b.Pos.X, f.home.X, p.X), nearer(t.b.Pos.Z, f.home.Z, p.Z)
	return p
}

// shuts reports whether a place is outside. Flat leaves out how high it is.
func (f fence) shuts(p geom.BlockPos, flat bool) bool {
	if f.reach < 0 || f.afar {
		return false
	}
	if flat {
		p.Y = f.home.Y
	}
	return between(middle(f.home), middle(p)) >= f.reach*f.reach
}

const returnSide = 16

// returnsHome takes a being back to its home, from one place roughly in that direction to the next. Most beings do not do that.
func returnsHome(rank int8, pace float64) goal {
	return goal{name: "move_towards_restriction", rank: rank, uses: walks, begin: func(t *thought) bool {
		f := t.homestead()
		if !f.shuts(blockAt(t.b.Pos), false) || !t.mayLook() {
			return false
		}
		to, ok := t.towards(f.home, returnSide)
		return ok && t.leave(to, pace)
	}, stay: walking, end: halts}
}

const (
	headsLeast, headsMost = 10, 15 // blocks of a walk of a villager home
	homeSteps             = 8      // of so many walks that it could begin at home one is made
)

// villagerKeepsHome is how villagers stroll that have a home: straight there, and then a step to one side or the other.
func villagerKeepsHome(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		f, d, at := t.homestead(), &t.m.mind.dice, t.b.Pos
		if f.reach < 0 || len(t.e.Riders) > 0 || d.below(roamOdds) != 0 || !t.mayLook() {
			return false
		}
		to := middle(f.home)
		x, z := to.X-at.X, to.Z-at.Z
		if !f.shuts(blockAt(at), false) {
			if d.below(homeSteps) != 0 {
				return false
			}
			to.X, to.Z = to.X+float64(d.spread(1)), to.Z+float64(d.spread(1))
		} else if far := math.Hypot(x, z); far > headsMost {
			step, aside := float64(headsLeast+d.below(headsMost-headsLeast+1)), float64(d.spread(2))
			to = geom.Vec3{X: at.X + (x*step-z*aside)/far, Y: at.Y + (to.Y-at.Y)*step/far, Z: at.Z + (z*step+x*aside)/far}
		}
		return t.leave(middle(t.w.paths.Ground(blockAt(to), 2*homeRise)), roamPace)
	}, stay: walking, end: halts}
}
