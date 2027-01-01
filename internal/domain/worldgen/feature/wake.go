package feature

// Measured with src/measure/leafticks.py of the oracle: 750 000 leaves of 21 kinds of trees.

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// adorn sets a block that belongs to a tree without being wood or leaves.
func (a *Area) adorn(x, y, z int32, s State) {
	a.Set(x, y, z, s)
	a.grown.dressed = append(a.grown.dressed, [3]int32{x, y, z})
}

// mark notes which places belong to the tree, in a box that is one block larger on each side than the tree.
func (g *grown) mark() {
	low, high := [3]int32{1 << 30, 1 << 30, 1 << 30}, [3]int32{-1 << 30, -1 << 30, -1 << 30}
	for _, l := range g.parts() {
		for _, p := range l {
			for i, v := range p {
				low[i], high[i] = min(low[i], v), max(high[i], v)
			}
		}
	}
	for i := range low {
		g.corner[i] = low[i] - 1
		g.size[i] = high[i] - low[i] + 3
	}
	words := (int(g.size[0])*int(g.size[1])*int(g.size[2]) + 63) >> 6
	g.own = slices.Grow(g.own[:0], words)[:words]
	clear(g.own)
	for k, l := range g.parts() {
		if g.old && k == 1 {
			continue // settle adds those that were counted: leaves that the count does not reach are no part of an older tree (287 leaves in old_twob, 345 in old_soil of the oracle)
		}
		for _, p := range l {
			i := g.at(p[0], p[1], p[2])
			g.own[i>>6] |= 1 << (i & 63)
		}
	}
}

func (g *grown) parts() [3][][3]int32 { return [3][][3]int32{g.logs, g.leaves, g.dressed} }

func (g *grown) at(x, y, z int32) int {
	return int(((y-g.corner[1])*g.size[2]+z-g.corner[2])*g.size[0] + x - g.corner[0])
}

// owns says whether a place belongs to the tree. It has to be one of the tree or beside it.
func (g *grown) owns(x, y, z int32) bool {
	i := g.at(x, y, z)
	return g.own[i>>6]>>(i&63)&1 != 0
}

// boxed says whether a place lies in the box that the tree fills.
func (g *grown) boxed(x, y, z int32) bool {
	return uint32(x-g.corner[0]-1) < uint32(g.size[0]-2) && uint32(y-g.corner[1]-1) < uint32(g.size[1]-2) && uint32(z-g.corner[2]-1) < uint32(g.size[2]-2)
}

// settle lets the tree and what lies beside it look at each other. Leaves of other trees that the count went through belong to the tree here.
// The sides are visited along z, then along y and then along x, and each time both blocks see what is there by then: a vine that hung
// from one that has just fallen off falls as well when its turn comes later, and stays when it was before.
func (a *Area) settle() {
	g := &a.grown
	for i, w := range g.seen {
		g.own[i] |= w
	}
	for _, axis := range [3]int{2, 1, 0} {
		u, v := (axis+1)%3, (axis+2)%3
		var p [3]int32
		low, high := geom.Face([3]int{4, 0, 2}[axis]), geom.Face([3]int{5, 1, 3}[axis])
		for p[u] = g.corner[u] + 1; p[u] < g.corner[u]+g.size[u]-1; p[u]++ {
			for p[v] = g.corner[v] + 1; p[v] < g.corner[v]+g.size[v]-1; p[v]++ {
				inside := false
				for p[axis] = g.corner[axis] + 1; p[axis] < g.corner[axis]+g.size[axis]; p[axis]++ {
					now := g.owns(p[0], p[1], p[2])
					if now == inside {
						continue
					}
					inside = now
					q := p
					q[axis]--
					if now {
						a.refit(p[0], p[1], p[2], low)
						a.refit(q[0], q[1], q[2], high)
					} else {
						a.refit(q[0], q[1], q[2], high)
						a.refit(p[0], p[1], p[2], low)
					}
				}
			}
		}
	}
}

// refit gives a block the form that one of its sides asks for, and wakes it when it is of a kind that looks around by itself.
func (a *Area) refit(x, y, z int32, side geom.Face) {
	s := a.Get(x, y, z)
	// Vines do not mind what is below them, and cocoa only minds the side that it hangs on: a pod beside the soil below a trunk stays, as both belong to the tree.
	if (a.needs[a.Block(s)] != nil || a.forms.some.Has(s)) && !(side == geom.Down && a.forms.vines.Has(s)) && !(a.forms.pods.Has(s) && side != a.facing(s)) {
		if to := a.FitSide(s, x, y, z, side); to != s {
			a.Set(x, y, z, to)
			s = to
		}
	}
	if a.carpet != nil {
		if to := a.carpet.fit(a, s, x, y, z); to != s {
			a.Set(x, y, z, to)
			s = to
		}
	}
	// Leaves that have their distance from that side know it. Before 26.4 that holds beside wood only: with the rule of 26.4 the lab old_twob of 26.2 misses 279 leaves and
	// ten places of 26.3 miss 364, and none with this one. The same ten places of 26.4.1 have 82 too many with it (old_tick3.py of the oracle).
	if own := a.steps.of[s]; own > 0 && (own != a.stepsOf(a.near(x, y, z, side))+1 || a.Older && own > 1) {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	if a.heart.Has(s) { // 3247 hearts with something else at one side or more wake up, 785 with their own tree on all sides do not (pale_heart4.py)
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	// World jigwait, jig53.py: 8,100 blocks of five kinds that fall beside leaves, logs and the dirt under them all wake up, and so do 1,500 paths
	// with leaves or dirt above. Not measured: other parts of trees above a path.
	if a.falls.Has(s) || side == geom.Up && a.paths.Has(s) && a.Is(a.near(x, y, z, side), registry.FullCollision) {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	if a.Fluid(s).Amount > 0 && !a.forms.sunken.Has(s) {
		a.wakeUp(x, y, z, s)
	}
}

// stepsOf is how far a block is from a log as the leaves beside it see it.
func (a *Area) stepsOf(s State) uint8 {
	if a.steps.logs.Has(s) {
		return 0
	}
	if d := a.steps.of[s]; d > 0 {
		return d
	}
	return 7
}
