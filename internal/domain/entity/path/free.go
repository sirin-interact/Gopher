package path

import "github.com/sirin-interact/gopher/internal/domain/geom"

// Wet are the costs of those that never leave the water, Airy of those that fly, who rather keep off the ground.
var (
	Wet  = only(Water, NearWater)
	Airy = Costs{
		Blocked: -1, Fence: -1, WoodenDoor: -1, IronDoor: -1, Leaves: -1, Rail: -1, Sticky: 8, Snow: -1, Water: -1, Lava: -1, Fire: 16, Thorns: -1,
		NearFire: 8, NearThorns: 8, Walkable: 1,
	}
)

func only(kinds ...Kind) (c Costs) {
	for k := range c {
		c[k] = -1
	}
	for _, k := range kinds {
		c[k] = 0
	}
	return c
}

// drift is spread for those that need no ground.
func (f *Finder) drift(i int32) {
	at := f.nodes[i].at
	if f.who.Dives {
		f.enter(i, up(at, 1), straightOn)
		f.enter(i, up(at, -1), straightOn)
	}
	var next [4]int32
	for k, w := range ways[:4] {
		next[k] = f.enter(i, geom.BlockPos{X: at.X + w[0], Y: at.Y, Z: at.Z + w[1]}, straightOn)
	}
	for k, c := range corners {
		if next[c[0]] == noNode || next[c[1]] == noNode {
			continue
		}
		w := ways[4+k]
		f.enter(i, geom.BlockPos{X: at.X + w[0], Y: at.Y, Z: at.Z + w[1]}, diagonal)
	}
	if f.who.Dives {
		return
	}
	for _, dy := range [...]int32{1, -1} {
		if f.enter(i, up(at, dy), straightOn) != noNode && f.who.Slants {
			f.slant(i, dy, next)
		}
	}
}

// slant enters the places above or below those beside a node, where next has the straight ones.
func (f *Finder) slant(i, dy int32, next [4]int32) {
	at := f.nodes[i].at
	for k, w := range ways[:4] {
		if next[k] != noNode {
			next[k] = f.enter(i, geom.BlockPos{X: at.X + w[0], Y: at.Y + dy, Z: at.Z + w[1]}, diagonal)
		}
	}
	for k, c := range corners {
		if w := ways[4+k]; next[c[0]] != noNode && next[c[1]] != noNode {
			f.enter(i, geom.BlockPos{X: at.X + w[0], Y: at.Y + dy, Z: at.Z + w[1]}, diagonal)
		}
	}
}

// enter goes from a node to a place next to it. It returns noNode when nobody can be there.
func (f *Finder) enter(from int32, p geom.BlockPos, far float32) int32 {
	n := f.look(p)
	if n == noNode || f.nodes[n].cost < 0 {
		return noNode
	}
	f.reached(from, n, far)
	return n
}
