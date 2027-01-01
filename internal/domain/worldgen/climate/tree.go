// Package climate finds the biome of a climate as Minecraft 26.4.1 does, also
// when several climates are equally near, and the cell of four blocks whose
// biome a block has.
package climate

import (
	"cmp"
	"math"
	"slices"
)

// dims is the number of a target: six spans and the offset.
const dims = 7

// How many the kids of a node are at most, by version. For 6 and 19 all of 1.2 million biomes of 26.2 and of 26.3 are right, and for no other number below 41.
const (
	maxKids     = 19
	maxKidsOnce = 6 // 1.21.11 to 26.2
)

// Point is one climate: the six spans and the offset, as min and max.
type Point struct {
	Min, Max [7]int64
}

// Tree is the shape of a list of climates: every node is in nodes, the kids of
// a node are in kids between first and first+count, and a node without kids is
// the point of its index.
type Tree struct {
	nodes []node
	kids  []int
	root  int
	most  int // kids of a node
}

// node is one node of a tree.
type node struct {
	bounds
	first, count int32
}

// bounds is the smallest box that holds the points of a node.
type bounds struct {
	min, max [7]int64
}

// span is a group of points of one dimension, with the points themselves.
type span struct {
	bounds
	ids []int
}

// NewTree builds the tree that Find walks. One point works, an empty list has
// no root: Find must not be called on it.
func NewTree(points []Point) *Tree { return newTree(points, maxKids) }

func newTree(points []Point, most int) *Tree {
	t := &Tree{nodes: make([]node, len(points)), most: most}
	for i, p := range points {
		t.nodes[i] = node{bounds: bounds{min: p.Min, max: p.Max}}
	}
	list := make([]int, len(points))
	for i := range list {
		list[i] = i
	}
	t.root = t.build(list)
	return t
}

// includeEnds makes the ends of all spans belong to them, as they did before 26.4. The shape of the tree, which decides between equally near points, comes from the spans as they
// are written, so this has to be last.
func (t *Tree) includeEnds() {
	for i := range t.nodes {
		for d := range t.nodes[i].max {
			t.nodes[i].max[d]++
		}
	}
}

// build makes the node of every point of list and returns it.
func (t *Tree) build(list []int) int {
	if len(list) == 1 {
		return list[0]
	}
	if len(list) <= t.most {
		t.bySize(list)
		return t.grow(list)
	}

	// The dimension whose split costs the least, ties going to the first one.
	var best []span
	least, by := int64(math.MaxInt64), 0
	for d := range dims {
		t.order(list, d, false)
		parts := t.split(list)
		var cost int64
		for _, p := range parts {
			for i := range dims {
				cost += p.max[i] - p.min[i]
			}
		}
		if cost < least {
			least, best, by = cost, parts, d
		}
	}

	t.orderSpans(best, by, true)
	kids := make([]int, len(best))
	for i, p := range best {
		kids[i] = t.build(p.ids)
	}
	return t.grow(kids)
}

// grow makes the node of the points or of the nodes given and returns it.
func (t *Tree) grow(ids []int) int {
	n := node{bounds: widest(), first: int32(len(t.kids)), count: int32(len(ids))}
	for _, id := range ids {
		t.kids = append(t.kids, id)
		b := t.nodes[id].bounds
		for i := range dims {
			n.min[i], n.max[i] = min(n.min[i], b.min[i]), max(n.max[i], b.max[i])
		}
	}
	t.nodes = append(t.nodes, n)
	return len(t.nodes) - 1
}

// bySize puts the points by the size of the box of the whole climate, which is
// what the game sorts a group of at most so many points by.
func (t *Tree) bySize(l []int) {
	slices.SortStableFunc(l, func(a, b int) int {
		var x, y int64
		for d := range dims {
			x += center(t.nodes[a].bounds, d, true)
			y += center(t.nodes[b].bounds, d, true)
		}
		return cmp.Compare(x, y)
	})
}

// widest is the box that holds nothing, so that growing it gives the first box.
func widest() bounds {
	var b bounds
	for i := range b.min {
		b.min[i], b.max[i] = math.MaxInt64, math.MinInt64
	}
	return b
}

// order puts the points in the order of the game: by the centers, starting at
// the dimension d, rotating.
func (t *Tree) order(l []int, d int, size bool) {
	slices.SortStableFunc(l, func(a, b int) int {
		return byCenter(t.nodes[a].bounds, t.nodes[b].bounds, d, size)
	})
}

// orderSpans is order over groups of points.
func (t *Tree) orderSpans(l []span, d int, size bool) {
	slices.SortStableFunc(l, func(a, b span) int {
		return byCenter(a.bounds, b.bounds, d, size)
	})
}

// byCenter compares two boxes by their centers, starting at the dimension d.
func byCenter(a, b bounds, d int, size bool) int {
	for i := range dims {
		k := (d + i) % dims
		if c := cmp.Compare(center(a, k, size), center(b, k, size)); c != 0 {
			return c
		}
	}
	return 0
}

// center is the middle of a box, of one dimension, made a size when asked.
func center(b bounds, d int, size bool) int64 {
	c := (b.min[d] + b.max[d]) / 2
	if size && c < 0 {
		c = -c
	}
	return c
}

// split cuts the points into groups of the size the game uses, in order, each
// group with the box that holds it.
func (t *Tree) split(l []int) []span {
	size := int(math.Pow(float64(t.most), math.Floor(math.Log(float64(len(l))-0.01)/math.Log(float64(t.most)))))
	var out []span
	for len(l) > 0 {
		n := min(size, len(l))
		s := span{bounds: widest(), ids: slices.Clone(l[:n])}
		for _, id := range s.ids {
			b := t.nodes[id].bounds
			for i := range dims {
				s.min[i], s.max[i] = min(s.min[i], b.min[i]), max(s.max[i], b.max[i])
			}
		}
		l = l[n:]
		out = append(out, s)
	}
	return out
}

// Find returns the index of the point nearest to target. last is the index the
// search before this one returned, or -1.
func (t *Tree) Find(target *[6]int64, last int) int {
	best := int64(math.MaxInt64)
	if last >= 0 {
		best = t.far(last, target, math.MaxInt64)
	}
	return t.find(t.root, target, best, last)
}

// find walks one node and returns the index of the point it ends at, remembering
// how far that is and the point of the search before this one.
func (t *Tree) find(n int, target *[6]int64, best int64, last int) int {
	nd := &t.nodes[n]
	if nd.count == 0 {
		return n
	}
	for i := int(nd.first); i < int(nd.first)+int(nd.count); i++ {
		id := t.kids[i]
		d := t.far(id, target, best)
		if best <= d {
			continue
		}
		f := t.find(id, target, best, last)
		if f != id {
			d = t.far(f, target, math.MaxInt64)
		}
		if best > d {
			best, last = d, f
		}
	}
	return last
}

// far is the squared distance of a point to a target: every span that the
// target is outside of adds the square of how far outside it is, and the offset
// adds the square of its own min. The sum stops as soon as it is not smaller
// than best, in which case best comes back.
func (t *Tree) far(n int, target *[6]int64, best int64) int64 {
	b := &t.nodes[n]
	sum := int64(0)
	for i, v := range *target {
		if v >= b.max[i] {
			d := v - b.max[i] + 1
			sum += d * d
			if sum >= best {
				return best
			}
		} else if v < b.min[i] {
			d := b.min[i] - v
			sum += d * d
			if sum >= best {
				return best
			}
		}
	}
	return sum + b.min[6]*b.min[6]
}
