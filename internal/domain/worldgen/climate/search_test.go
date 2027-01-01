package climate

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// somePoints makes climates at random. Many of their spans end at whole 500s, so that some are equally near to a target.
func somePoints(r *rand.Rand, n int) []Point {
	all := make([]Point, n)
	for i := range all {
		for d := range 6 {
			a, b := r.Int64N(40001)-20000, r.Int64N(40001)-20000
			if i%2 == 0 {
				a, b = a/500*500, b/500*500
			}
			if r.IntN(8) == 0 {
				b = a
			}
			all[i].Min[d], all[i].Max[d] = min(a, b), max(a, b)
		}
		all[i].Min[6] = r.Int64N(4) * 100
	}
	return all
}

// climates fills a volume with numbers of which only the depth changes in a column, or all.
func climates(r *rand.Rand, v *noise.Volume, all bool) *[6][]float32 {
	var l [6][]float32
	number := func() float32 {
		if r.IntN(3) == 0 {
			return float32(r.IntN(81)-40) / 20 // where spans end
		}
		return (r.Float32()*2 - 1) * float32(1+r.IntN(4))
	}
	for k := range l {
		l[k] = make([]float32, v.Len())
		if k != depth && !all {
			l[k] = l[k][:v.SX*v.SZ]
		}
		for i := range l[k] {
			if l[k][i] = number(); k == depth && i/int(v.SY)%2 == 0 {
				l[k][i] = 2.5 - float32(i%int(v.SY))*0.125 // as it goes down in real land
			}
		}
	}
	return &l
}

// TestSearchLikeLoop holds both ways of searching a volume against a loop over all points of the tree, whose spans are those of the version: the end belongs
// to none of them, or to all after includeEnds.
func TestSearchLikeLoop(t *testing.T) {
	v := noise.Volume{SX: 4, SY: 40, SZ: 4, DX: 4, DY: 4, DZ: 4}
	for _, n := range []int{1, 2, 7, 60, 700} {
		for round := range 12 {
			r := rand.New(rand.NewPCG(uint64(n), uint64(round)))
			most, ends := []int{maxKids, 6, 19}[round%3], round%2 == 1
			tree := newTree(somePoints(r, n), most)
			if ends {
				tree.includeEnds()
			}
			name := fmt.Sprintf("%d points, %d kids, ends %v, round %d", n, most, ends, round)
			used := &search{part: make([]int64, len(tree.nodes)), column: make([]uint32, len(tree.nodes))}
			for _, all := range []bool{false, true, false} { // with what the searches before have left
				values := climates(r, &v, all)
				fresh := &search{part: make([]int64, len(tree.nodes)), column: make([]uint32, len(tree.nodes))}
				for _, s := range []*search{used, fresh} {
					if all {
						s.cells(tree, values, &v)
					} else {
						s.columns(tree, values, &v)
					}
				}
				for i, got := range used.found {
					var target [6]int64
					for k := range target {
						at := i
						if len(values[k]) != v.Len() {
							at = i / int(v.SY)
						}
						target[k] = quantize(values[k][at])
					}
					far := func(p int) int64 {
						b := &tree.nodes[p]
						sum := b.min[6] * b.min[6]
						for k, x := range target {
							sum += square(x, b.min[k], b.max[k])
						}
						return sum
					}
					nearest := int64(math.MaxInt64)
					for p := range n {
						nearest = min(nearest, far(p))
					}
					if got.far != nearest || far(int(got.point)) != nearest {
						t.Fatalf("%s, all %v, cell %d: point %d as %d far, which is %d, and the nearest is %d", name, all, i, got.point, got.far, far(int(got.point)), nearest)
					}
					if fresh.found[i] != got {
						t.Fatalf("%s, all %v, cell %d: %v after other searches, and %v at first", name, all, i, got, fresh.found[i])
					}
				}
				if k := testing.AllocsPerRun(5, func() {
					if all {
						used.cells(tree, values, &v)
					} else {
						used.columns(tree, values, &v)
					}
				}); k > 0 {
					t.Errorf("%s: %v allocations", name, k)
				}
			}
		}
	}
}

// TestTreeHoldsItsKids checks the boxes that let a search leave out most of a tree.
func TestTreeHoldsItsKids(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	for _, n := range []int{1, 2, 6, 7, 43, 700} {
		for _, most := range []int{maxKids, 6} {
			tree, leaves := newTree(somePoints(r, n), most), map[int]int{}
			var walk func(id int)
			walk = func(id int) {
				nd := &tree.nodes[id]
				if nd.count == 0 {
					leaves[id]++
					return
				}
				if int(nd.count) > most {
					t.Errorf("%d points: a node has %d kids", n, nd.count)
				}
				for _, k := range tree.kids[nd.first : nd.first+nd.count] {
					for d := range nd.min {
						if b := &tree.nodes[k]; b.min[d] < nd.min[d] || b.max[d] > nd.max[d] {
							t.Fatalf("%d points: the box of node %d does not hold that of %d", n, id, k)
						}
					}
					walk(k)
				}
			}
			walk(tree.root)
			for p := range n {
				if leaves[p] != 1 {
					t.Errorf("%d points: point %d is there %d times", n, p, leaves[p])
				}
			}
			if len(leaves) != n {
				t.Errorf("%d points: %d leaves", n, len(leaves))
			}
		}
	}
}
