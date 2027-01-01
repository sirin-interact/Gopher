package climate

// layer holds the points of a tree that have the same span of depth. In a column of cells nothing but the depth changes, so the nearest point of a layer is the same for the whole column,
// and only the few layers have to be compared for each cell.
type layer struct {
	nodes     []flatNode // the root first. The kids of a node lie together, in the order of the tree
	low, high int64      // the span of depth
}

// flatNode is a node of a tree without the depth.
type flatNode struct {
	min, max     [dims - 2]int32
	offset       int64 // squared
	first, count int32 // the kids
	point        int32 // of a node without kids
}

// mostLayers is how many are worth it. The game has four for the overworld and one for the nether.
const mostLayers = 8

// layers takes the tree apart. It returns nil for points that do not fit.
func (t *Tree) layers() (all []layer, order []int32) {
	var spans [][2]int64
	var points []int
	order = make([]int32, len(t.nodes)) // in which the points come in the tree, which decides between equally near ones
	fits := true
	var walk func(n int)
	walk = func(n int) {
		nd := &t.nodes[n]
		for i := range nd.min {
			fits = fits && nd.min[i] >= -1<<30 && nd.max[i] <= 1<<30
		}
		if nd.count == 0 {
			order[n] = int32(len(points))
			points = append(points, n)
			fits = fits && nd.min[6] >= 0
			span := [2]int64{nd.min[depth], nd.max[depth]}
			for _, s := range spans {
				if s == span {
					return
				}
			}
			spans = append(spans, span)
			return
		}
		for _, id := range t.kids[nd.first : nd.first+nd.count] {
			walk(id)
		}
	}
	walk(t.root)
	if !fits || len(spans) > mostLayers {
		return nil, nil
	}
	for _, s := range spans {
		l := layer{low: s[0], high: s[1], nodes: make([]flatNode, 1)}
		t.flatten(&l, 0, t.root)
		all = append(all, l)
	}
	return all, order
}

// has reports whether a node has points of a layer.
func (t *Tree) has(l *layer, n int) bool {
	nd := &t.nodes[n]
	if nd.count == 0 {
		return nd.min[depth] == l.low && nd.max[depth] == l.high
	}
	for _, id := range t.kids[nd.first : nd.first+nd.count] {
		if t.has(l, id) {
			return true
		}
	}
	return false
}

// flatten writes a node to its place in the layer, with its kids that have points of it.
func (t *Tree) flatten(l *layer, at int32, n int) {
	nd := &t.nodes[n]
	var kids []int
	for nd.count > 0 { // a node with one kid is no help
		kids = kids[:0]
		for _, id := range t.kids[nd.first : nd.first+nd.count] {
			if t.has(l, id) {
				kids = append(kids, id)
			}
		}
		if len(kids) > 1 {
			break
		}
		n = kids[0]
		nd = &t.nodes[n]
	}
	if nd.count == 0 {
		f := flatNode{offset: nd.min[6] * nd.min[6], point: int32(n)}
		for i := range f.min {
			f.min[i], f.max[i] = int32(nd.min[flat[i]]), int32(nd.max[flat[i]])
		}
		l.nodes[at] = f
		return
	}
	first := int32(len(l.nodes))
	l.nodes = append(l.nodes, make([]flatNode, len(kids))...)
	for i, id := range kids {
		t.flatten(l, first+int32(i), id)
	}
	f := l.nodes[first] // the box around the kids
	for _, k := range l.nodes[first+1:][:len(kids)-1] {
		for i := range f.min {
			f.min[i], f.max[i] = min(f.min[i], k.min[i]), max(f.max[i], k.max[i])
		}
		f.offset = min(f.offset, k.offset)
	}
	f.first, f.count, f.point = first, int32(len(kids)), 0
	l.nodes[at] = f
}

// flat are the numbers of a climate without the depth.
var flat = [dims - 2]int{0, 1, 2, 3, 5}

// far returns the squared distance of a node from a target without the depth.
func (f *flatNode) far(target *[dims - 2]int64) int64 {
	sum := f.offset
	for i, v := range target {
		sum += square(v, int64(f.min[i]), int64(f.max[i]))
	}
	return sum
}

// first returns the first point below a node that is nearer than best, and nearer than all points after it.
func (l *layer) first(target *[dims - 2]int64, n int32, best int64, leaf int32) (int32, int64) {
	nd := &l.nodes[n]
	for id := nd.first; id < nd.first+nd.count; id++ {
		k := &l.nodes[id]
		if d := k.far(target); d < best {
			if k.count == 0 {
				leaf, best = id, d
			} else {
				leaf, best = l.first(target, id, best, leaf)
			}
		}
	}
	return leaf, best
}

// byLayers does what columns does.
func (s *search) byLayers(layers []layer, order []int32, values *[6][]float32, columns, tall int) {
	s.room(columns * tall)
	var leaf [mostLayers]int32 // the nearest point of each layer, which is often that of the column before
	for i := range columns {
		var target [dims - 2]int64
		for k, from := range flat {
			target[k] = quantize(values[from][i])
		}
		var part [mostLayers]int64
		for k := range layers {
			l := &layers[k]
			if len(l.nodes) == 1 {
				part[k] = l.nodes[0].far(&target)
				continue
			}
			if leaf[k] == 0 { // the root, so there is none yet
				leaf[k] = l.nodes[0].first
				for l.nodes[leaf[k]].count > 0 {
					leaf[k] = l.nodes[leaf[k]].first
				}
			}
			// One more than its distance, for a point that is as near but comes first.
			leaf[k], part[k] = l.first(&target, 0, l.nodes[leaf[k]].far(&target)+1, leaf[k])
		}
		found, depths := s.found[i*tall:][:tall], values[depth][i*tall:][:tall]
		for y := range found {
			d := quantize(depths[y])
			best := nearest{-1, 0}
			for k := range layers {
				l := &layers[k]
				far, p := part[k]+square(d, l.low, l.high), l.nodes[leaf[k]].point
				if best.point < 0 || far < best.far || far == best.far && order[p] < order[best.point] {
					best = nearest{p, far}
				}
			}
			found[y] = best
		}
	}
}
