package feature

// Measured with src/measure/leafticks.py of the oracle: 750 000 leaves of 21 kinds of trees.

import "slices"

// adorn sets a block that belongs to a tree without being wood or leaves.
func (a *Area) adorn(x, y, z int32, s State) {
	a.Set(x, y, z, s)
	a.grown.dressed = append(a.grown.dressed, [3]int32{x, y, z})
}

// wakeLeaves has the leaves at the outside of the tree looked at again, which are those with a side that is no part of the tree, and the
// water that touches the tree.
func (a *Area) wakeLeaves() {
	g := &a.grown
	parts := [3][][3]int32{g.logs, g.leaves, g.dressed}
	low, high := [3]int32{1 << 30, 1 << 30, 1 << 30}, [3]int32{-1 << 30, -1 << 30, -1 << 30}
	for _, l := range parts {
		for _, p := range l {
			for i, v := range p {
				low[i], high[i] = min(low[i], v), max(high[i], v)
			}
		}
	}
	// One more on each side, so that a place beside the box needs no look at its edges.
	var size [3]int32
	for i := range size {
		low[i]--
		size[i] = high[i] - low[i] + 2
	}
	at := func(p [3]int32) int { return int(((p[1]-low[1])*size[2]+p[2]-low[2])*size[0] + p[0] - low[0]) }
	words := (int(size[0])*int(size[1])*int(size[2]) + 63) >> 6
	g.own = slices.Grow(g.own[:0], words)[:words]
	clear(g.own)
	for _, l := range parts {
		for _, p := range l {
			i := at(p)
			g.own[i>>6] |= 1 << (i & 63)
		}
	}
	ways := [6]int{1, -1, int(size[0]), -int(size[0]), int(size[0] * size[2]), -int(size[0] * size[2])}
	steps := [6][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}, {0, 1, 0}, {0, -1, 0}}
	for _, l := range parts {
		for _, p := range l {
			i, open := at(p), false
			for k, w := range ways {
				if j := i + w; g.own[j>>6]>>(j&63)&1 == 0 {
					open = true
					a.wakeIfLeavesOrWater(p[0]+steps[k][0], p[1]+steps[k][1], p[2]+steps[k][2])
				}
			}
			if open {
				a.wakeIfLeavesOrWater(p[0], p[1], p[2])
			} else if s := a.Get(p[0], p[1], p[2]); a.Fluid(s).Amount > 0 {
				a.wakeUp(p[0], p[1], p[2], s)
			}
		}
	}
}

func (a *Area) wakeIfLeavesOrWater(x, y, z int32) {
	s := a.Get(x, y, z)
	if a.steps.of[s] > 0 {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	if a.Fluid(s).Amount > 0 {
		a.wakeUp(x, y, z, s)
	}
}
