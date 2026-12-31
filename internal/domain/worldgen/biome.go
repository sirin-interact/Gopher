package worldgen

import "math"

// ---------------------------------------------------------------------------
// Climate quantization
// ---------------------------------------------------------------------------

// QuantizeClimate converts a floating point climate coordinate into the fixed
// point integer representation used by the multi-noise R-Tree.
func QuantizeClimate(v float64) int64 { return int64(v * 10000.0) }

// ClimateInterval is a closed axis aligned interval in quantized climate space.
type ClimateInterval struct {
	Min, Max int64
}

// ClimateParam is the 6D climate box plus the (1D) offset coordinate that
// Minecraft uses to disambiguate otherwise identical climate points.
type ClimateParam struct {
	Temperature     ClimateInterval
	Humidity        ClimateInterval
	Continentalness ClimateInterval
	Erosion         ClimateInterval
	Depth           ClimateInterval
	Weirdness       ClimateInterval
	Offset          int64
}

// ClimateTarget is a single quantized query point in the 6D climate space.
type ClimateTarget struct {
	Temperature     int64
	Humidity        int64
	Continentalness int64
	Erosion         int64
	Depth           int64
	Weirdness       int64
}

// BiomeEntry pairs a climate parameter box with the biome it selects.
type BiomeEntry struct {
	Param   ClimateParam
	BiomeID uint16
}

// Interval builds a ClimateInterval from float bounds.
func Interval(min, max float64) ClimateInterval {
	return ClimateInterval{Min: QuantizeClimate(min), Max: QuantizeClimate(max)}
}

// PointInterval builds a degenerate ClimateInterval around v.
func PointInterval(v float64) ClimateInterval {
	q := QuantizeClimate(v)
	return ClimateInterval{Min: q, Max: q}
}

// NewClimateTarget quantizes all six climate coordinates.
func NewClimateTarget(temp, hum, cont, erosion, depth, weird float64) ClimateTarget {
	return ClimateTarget{
		Temperature:     QuantizeClimate(temp),
		Humidity:        QuantizeClimate(hum),
		Continentalness: QuantizeClimate(cont),
		Erosion:         QuantizeClimate(erosion),
		Depth:           QuantizeClimate(depth),
		Weirdness:       QuantizeClimate(weird),
	}
}

// ---------------------------------------------------------------------------
// Distance helpers (branchless-ish, no allocations)
// ---------------------------------------------------------------------------

// dimDistSq returns the squared distance from a scalar query value to a box.
func dimDistSq(b ClimateInterval, v int64) int64 {
	d := int64(0)
	if v > b.Max {
		d = v - b.Max
	} else if v < b.Min {
		d = b.Min - v
	}
	return d * d
}

// boxDistSq returns the exact 7D squared distance from q to the box b.
// b[6] is the offset axis; callers must keep it well formed.
func boxDistSq(b *[7]ClimateInterval, q *[7]int64) int64 {
	var sum int64
	for i := 0; i < 7; i++ {
		lo := b[i].Min
		hi := b[i].Max
		v := q[i]
		d := int64(0)
		if v > hi {
			d = v - hi
		} else if v < lo {
			d = lo - v
		}
		sum += d * d
	}
	return sum
}

// DistanceSq computes the exact 7D squared distance between the parameter box
// and a quantized target point (offset axis compared against 0).
func (p *ClimateParam) DistanceSq(t ClimateTarget) int64 {
	var sum int64
	sum += dimDistSq(p.Temperature, t.Temperature)
	sum += dimDistSq(p.Humidity, t.Humidity)
	sum += dimDistSq(p.Continentalness, t.Continentalness)
	sum += dimDistSq(p.Erosion, t.Erosion)
	sum += dimDistSq(p.Depth, t.Depth)
	sum += dimDistSq(p.Weirdness, t.Weirdness)
	sum += dimDistSq(ClimateInterval{Min: p.Offset, Max: p.Offset}, 0)
	return sum
}

// ---------------------------------------------------------------------------
// Flat-array R-Tree
// ---------------------------------------------------------------------------

const (
	// rtreeMaxChildren is the branching factor of the R-Tree.
	rtreeMaxChildren = 6
	// rtreeStackDepth bounds the branch-and-bound DFS stack. The tree is
	// balanced with a reduction factor of at least 3 per level, so 64 frames
	// cover any conceivable entry count.
	rtreeStackDepth = 64
)

// rtreeNode is a single internal or leaf node. childCount == 0 marks a leaf.
// Children always occupy the contiguous range
// nodes[firstChild : firstChild+childCount].
type rtreeNode struct {
	bounds     [7]ClimateInterval
	firstChild uint32
	childCount uint16
	biomeID    uint16
}

// BiomeRTree stores every node (internal and leaf) in one flat slice.
type BiomeRTree struct {
	nodes []rtreeNode
}

// rtreeChild is a candidate child plus its precomputed lower-bound distance.
type rtreeChild struct {
	idx  uint32
	dist int64
}

// rtreeFrame is one DFS stack frame holding the sorted child candidate list.
type rtreeFrame struct {
	node  uint32
	child uint16
	nkids uint16
	kids  [rtreeMaxChildren]rtreeChild
}

// NodeCount returns the total number of flattened nodes in the tree.
func (t *BiomeRTree) NodeCount() int {
	if t == nil {
		return 0
	}
	return len(t.nodes)
}

// Search performs an exact nearest-neighbour lookup in the 7D climate space.
func (t *BiomeRTree) Search(target ClimateTarget) uint16 {
	id, _ := t.SearchWithHint(target, -1)
	return id
}

// SearchWithHint performs an exact nearest-neighbour lookup, optionally seeded
// with the index of the leaf that satisfied the previous query (spatial
// coherence). It returns the winning biome id and the leaf node index.
//
// The result is bit-identical to a brute force scan over every entry and the
// routine performs zero heap allocations.
func (t *BiomeRTree) SearchWithHint(target ClimateTarget, lastLeaf int32) (uint16, int32) {
	if t == nil {
		return 0, -1
	}
	n := len(t.nodes)
	if n == 0 {
		return 0, -1
	}

	var q [7]int64
	q[0] = target.Temperature
	q[1] = target.Humidity
	q[2] = target.Continentalness
	q[3] = target.Erosion
	q[4] = target.Depth
	q[5] = target.Weirdness
	q[6] = 0

	bestDist := int64(math.MaxInt64)
	bestLeaf := int32(-1)

	if lastLeaf >= 0 && int(lastLeaf) < n && t.nodes[lastLeaf].childCount == 0 {
		bestDist = boxDistSq(&t.nodes[lastLeaf].bounds, &q)
		bestLeaf = lastLeaf
		if bestDist == 0 {
			return t.nodes[bestLeaf].biomeID, bestLeaf
		}
	}

	var stack [rtreeStackDepth]rtreeFrame

	sp := 0
	root := &stack[0]
	root.node = 0
	root.child = 0
	root.nkids = uint16(fillKids(t.nodes, 0, &q, &root.kids))
	if root.nkids == 0 {
		// Degenerate single-leaf tree.
		if bestLeaf < 0 {
			bestLeaf = 0
			bestDist = boxDistSq(&t.nodes[0].bounds, &q)
		}
		return t.nodes[bestLeaf].biomeID, bestLeaf
	}

	for sp >= 0 {
		f := &stack[sp]
		if f.child >= f.nkids {
			sp--
			continue
		}
		c := f.kids[f.child]
		f.child++

		// Prune: c.dist is a lower bound on every leaf beneath c.idx.
		if c.dist >= bestDist {
			continue
		}

		node := &t.nodes[c.idx]
		if node.childCount == 0 {
			// Strict improvement only (c.dist < bestDist guaranteed above).
			bestDist = c.dist
			bestLeaf = int32(c.idx)
			continue
		}

		if sp+1 >= rtreeStackDepth {
			continue
		}
		nf := &stack[sp+1]
		nf.node = c.idx
		nf.child = 0
		nf.nkids = uint16(fillKids(t.nodes, c.idx, &q, &nf.kids))
		sp++
	}

	if bestLeaf < 0 {
		return 0, -1
	}
	return t.nodes[bestLeaf].biomeID, bestLeaf
}

// fillKids computes the lower-bound distance of every child of node idx into
// out and insertion-sorts them by (dist, idx) ascending. Returns the count.
func fillKids(nodes []rtreeNode, idx uint32, q *[7]int64, out *[rtreeMaxChildren]rtreeChild) int {
	n := &nodes[idx]
	c := int(n.childCount)
	if c > rtreeMaxChildren {
		c = rtreeMaxChildren
	}
	base := n.firstChild
	for i := 0; i < c; i++ {
		ch := base + uint32(i)
		out[i].idx = ch
		out[i].dist = boxDistSq(&nodes[ch].bounds, q)
	}
	sortKids(out[:c])
	return c
}

// sortKids insertion-sorts at most 6 candidates by distance, ties by index.
func sortKids(k []rtreeChild) {
	for i := 1; i < len(k); i++ {
		v := k[i]
		j := i - 1
		for j >= 0 && (k[j].dist > v.dist || (k[j].dist == v.dist && k[j].idx > v.idx)) {
			k[j+1] = k[j]
			j--
		}
		k[j+1] = v
	}
}

// ---------------------------------------------------------------------------
// Construction
// ---------------------------------------------------------------------------

// sortRec is a (sort key, original index) pair used while choosing the
// cheapest split dimension at each level.
type sortRec struct {
	center int64
	idx    int32
}

func recLess(x, y sortRec) bool {
	if x.center != y.center {
		return x.center < y.center
	}
	return x.idx < y.idx
}

// sortRecs is a deterministic stable-by-index merge sort (insertion sort for
// small runs). It never allocates; scratch must be at least len(a) long.
func sortRecs(a []sortRec, scratch []sortRec) {
	n := len(a)
	if n < 2 {
		return
	}
	if n <= 24 {
		for i := 1; i < n; i++ {
			v := a[i]
			j := i - 1
			for j >= 0 && recLess(a[j], v) {
				a[j+1] = a[j]
				j--
			}
			a[j+1] = v
		}
		return
	}
	mid := n / 2
	sortRecs(a[:mid], scratch)
	sortRecs(a[mid:], scratch)
	if !recLess(a[mid], a[mid-1]) {
		return
	}
	copy(scratch[:n], a)
	i, j, k := 0, mid, 0
	for i < mid && j < n {
		if recLess(scratch[j], scratch[i]) {
			a[k] = scratch[j]
			j++
		} else {
			a[k] = scratch[i]
			i++
		}
		k++
	}
	for i < mid {
		a[k] = scratch[i]
		i++
		k++
	}
	for j < n {
		a[k] = scratch[j]
		j++
		k++
	}
}

func centerOf(nd *rtreeNode, dim int) int64 {
	b := &nd.bounds[dim]
	return b.Min + b.Max
}

// chunkPlan returns the number of clusters and the (balanced) chunk size for n
// items with a maximum of rtreeMaxChildren per cluster.
func chunkPlan(n int) (groups, per int) {
	groups = (n + rtreeMaxChildren - 1) / rtreeMaxChildren
	if groups < 1 {
		groups = 1
	}
	per = (n + groups - 1) / groups
	if per < 1 {
		per = 1
	}
	return
}

// clusterCost sums the bounding-box spans (all 7 dims) of every cluster formed
// by walking order in contiguous chunks.
func clusterCost(cur []rtreeNode, order []sortRec) int64 {
	n := len(cur)
	_, per := chunkPlan(n)
	var total int64
	for s := 0; s < n; s += per {
		e := s + per
		if e > n {
			e = n
		}
		first := &cur[order[s].idx]
		var lo, hi [7]int64
		for d := 0; d < 7; d++ {
			lo[d] = first.bounds[d].Min
			hi[d] = first.bounds[d].Max
		}
		for k := s + 1; k < e; k++ {
			b := &cur[order[k].idx].bounds
			for d := 0; d < 7; d++ {
				if b[d].Min < lo[d] {
					lo[d] = b[d].Min
				}
				if b[d].Max > hi[d] {
					hi[d] = b[d].Max
				}
			}
		}
		for d := 0; d < 7; d++ {
			total += hi[d] - lo[d]
		}
	}
	return total
}

// mergeRange builds the parent node covering cur[s:e].
func mergeRange(cur []rtreeNode, s, e int) rtreeNode {
	var nd rtreeNode
	first := &cur[s]
	for d := 0; d < 7; d++ {
		nd.bounds[d] = ClimateInterval{Min: first.bounds[d].Min, Max: first.bounds[d].Max}
	}
	for k := s + 1; k < e; k++ {
		b := &cur[k].bounds
		for d := 0; d < 7; d++ {
			if b[d].Min < nd.bounds[d].Min {
				nd.bounds[d].Min = b[d].Min
			}
			if b[d].Max > nd.bounds[d].Max {
				nd.bounds[d].Max = b[d].Max
			}
		}
	}
	nd.childCount = uint16(e - s)
	nd.firstChild = uint32(s)
	return nd
}

// groupLevel clusters one level into parents of at most rtreeMaxChildren
// children, choosing the sort dimension that minimises total bounding-box cost.
func groupLevel(cur []rtreeNode) []rtreeNode {
	n := len(cur)
	if n <= rtreeMaxChildren {
		return []rtreeNode{mergeRange(cur, 0, n)}
	}

	order := make([]sortRec, n)
	for i := range order {
		order[i] = sortRec{center: 0, idx: int32(i)}
	}
	scratch := make([]sortRec, n)

	bestDim := 0
	bestCost := int64(math.MaxInt64)
	for d := 0; d < 7; d++ {
		for i := range order {
			order[i].center = centerOf(&cur[i], d)
		}
		sortRecs(order, scratch)
		cost := clusterCost(cur, order)
		if cost < bestCost {
			bestCost = cost
			bestDim = d
		}
	}

	// Rebuild the winning order and physically permute the level so that every
	// cluster becomes a contiguous run (children stay cache-adjacent).
	for i := range order {
		order[i].center = centerOf(&cur[i], bestDim)
	}
	sortRecs(order, scratch)

	perm := make([]rtreeNode, n)
	for i := range order {
		perm[i] = cur[order[i].idx]
	}
	copy(cur, perm)

	_, per := chunkPlan(n)
	groups := (n + per - 1) / per
	out := make([]rtreeNode, groups)
	w := 0
	for s := 0; s < n; s += per {
		e := s + per
		if e > n {
			e = n
		}
		out[w] = mergeRange(cur, s, e)
		w++
	}
	return out[:w]
}

// BuildBiomeRTree constructs a balanced R-Tree (branching factor 6) over the
// given entries and flattens it into BFS/level-contiguous order with the root
// at index 0.
func BuildBiomeRTree(entries []BiomeEntry) *BiomeRTree {
	t := &BiomeRTree{}
	n := len(entries)
	if n == 0 {
		return t
	}

	cur := make([]rtreeNode, n)
	for i := range entries {
		e := &entries[i]
		var nd rtreeNode
		nd.bounds[0] = e.Param.Temperature
		nd.bounds[1] = e.Param.Humidity
		nd.bounds[2] = e.Param.Continentalness
		nd.bounds[3] = e.Param.Erosion
		nd.bounds[4] = e.Param.Depth
		nd.bounds[5] = e.Param.Weirdness
		nd.bounds[6] = ClimateInterval{Min: e.Param.Offset, Max: e.Param.Offset}
		nd.childCount = 0
		nd.biomeID = e.BiomeID
		cur[i] = nd
	}

	levels := make([][]rtreeNode, 0, 32)
	levels = append(levels, cur)
	for len(cur) > 1 {
		cur = groupLevel(cur)
		levels = append(levels, cur)
	}

	// Flatten top-down so that each level occupies one contiguous span and
	// every parent's children are exactly [firstChild:firstChild+childCount].
	total := 0
	for _, lv := range levels {
		total += len(lv)
	}
	nodes := make([]rtreeNode, total)

	offs := make([]int, len(levels))
	o := 0
	for l := len(levels) - 1; l >= 0; l-- {
		offs[l] = o
		o += len(levels[l])
	}
	for l := len(levels) - 1; l >= 0; l-- {
		base := offs[l]
		childBase := 0
		if l > 0 {
			childBase = offs[l-1]
		}
		src := levels[l]
		for i := range src {
			nd := src[i]
			if nd.childCount > 0 {
				nd.firstChild = uint32(childBase) + nd.firstChild
			}
			nodes[base+i] = nd
		}
	}

	t.nodes = nodes
	return t
}
