package climate

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// TestLayers compares the search by layers with that through the whole tree, in climates where many points are equally near.
func TestLayers(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	spans := [][2]int64{{0, 0}, {2000, 9000}, {10000, 10000}, {11000, 11000}, {-3000, 1000}}
	ties := 0
	for round := range 60 {
		points := make([]Point, 1+r.IntN(500))
		for i := range points {
			for d := range 6 {
				lo, hi := int64(r.IntN(8)-4)*2000, int64(r.IntN(8)-4)*2000
				points[i].Min[d], points[i].Max[d] = min(lo, hi), max(lo, hi)
			}
			s := spans[r.IntN(1+round%len(spans))]
			points[i].Min[depth], points[i].Max[depth] = s[0], s[1]
			if r.IntN(4) == 0 {
				points[i].Min[6] = int64(r.IntN(3)) * 1000
				points[i].Max[6] = points[i].Min[6]
			}
		}
		tree := newTree(points, [2]int{maxKids, maxKidsOnce}[round%2])
		if round%3 == 0 {
			tree.includeEnds()
		}
		layers, order := tree.layers()
		if layers == nil {
			t.Fatal("the points do not fit")
		}
		v := noise.Volume{SX: 4, SY: 96, SZ: 4}
		var values [6][]float32
		for k := range values {
			values[k] = make([]float32, 16)
			if k == depth {
				values[k] = make([]float32, v.Len())
			}
			for i := range values[k] {
				values[k][i] = float32(r.IntN(40)-20) / 10
			}
		}
		one := &search{part: make([]int64, len(tree.nodes)), column: make([]uint32, len(tree.nodes))}
		one.columns(tree, &values, &v)
		two := &search{}
		two.byLayers(layers, order, &values, 16, 96)
		for i, want := range one.found {
			if two.found[i] != want {
				t.Fatalf("round %d, cell %d: %v, want %v", round, i, two.found[i], want)
			}
			for p := range points {
				if int32(p) != want.point && one.far(tree, &values, i, p) == want.far {
					ties++
					break
				}
			}
		}
	}
	if ties < 5000 {
		t.Errorf("only %d cells with equally near points", ties)
	}
	tree := NewTree([]Point{{}, {Min: [7]int64{6: -1}, Max: [7]int64{6: -1}}})
	if layers, _ := tree.layers(); layers != nil {
		t.Error("an offset below zero has layers")
	}
}
