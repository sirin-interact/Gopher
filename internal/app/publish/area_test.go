package publish

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestRowDifference(t *testing.T) {
	var got, want []geom.ChunkPos
	check := func(a, b area) {
		got, want = got[:0], want[:0]
		scanArea(a, func(p geom.ChunkPos) {
			if !b.has(p) {
				want = append(want, p)
			}
		})
		a.outside(b, func(p geom.ChunkPos) { got = append(got, p) })
		if !slices.Equal(got, want) {
			t.Fatalf("wrong cells or order: %v minus %v", a, b)
		}
	}
	rng := rand.New(rand.NewPCG(481, 27))
	for r := int32(0); r <= maxView; r++ {
		for s := int32(0); s <= maxView; s++ {
			a := area{geom.ChunkPos{X: -157, Z: -29}, r}
			for _, d := range [][2]int32{{0, 0}, {1, 0}, {-1, 1}, {-65, 0}, {0, 200}, {rng.Int32N(131) - 65, rng.Int32N(131) - 65}} {
				check(a, area{geom.ChunkPos{X: a.center.X + d[0], Z: a.center.Z + d[1]}, s})
			}
		}
	}
}

var moveCount int

func BenchmarkMoveDifference(b *testing.B) {
	for _, r := range []int32{10, 32} {
		a, to := area{radius: r}, area{center: geom.ChunkPos{X: 1}, radius: r}
		for _, method := range []string{"scan", "spans"} {
			b.Run(fmt.Sprintf("r%d/%s", r, method), func(b *testing.B) {
				sum := 0
				record := func(p geom.ChunkPos) { sum += int(p.X) }
				for b.Loop() {
					if method == "scan" {
						scanArea(to, func(p geom.ChunkPos) {
							if !a.has(p) {
								record(p)
							}
						})
					} else {
						to.outside(a, record)
					}
				}
				moveCount = sum
			})
		}
	}
}

// scanArea is the original, independent square scan.
func scanArea(a area, visit func(geom.ChunkPos)) {
	for z := a.center.Z - a.radius; z <= a.center.Z+a.radius; z++ {
		for x := a.center.X - a.radius; x <= a.center.X+a.radius; x++ {
			if p := (geom.ChunkPos{X: x, Z: z}); a.has(p) {
				visit(p)
			}
		}
	}
}

func TestRowWidthsAndEdges(t *testing.T) {
	for r := int32(0); r <= maxView; r++ {
		a := area{geom.ChunkPos{X: -42, Z: 37}, r}
		var got, want []geom.ChunkPos
		a.each(func(p geom.ChunkPos) { got = append(got, p) })
		scanArea(a, func(p geom.ChunkPos) {
			want = append(want, p)
			edge := false
			for z := p.Z - 1; z <= p.Z+1; z++ {
				for x := p.X - 1; x <= p.X+1; x++ {
					edge = edge || !a.has(geom.ChunkPos{X: x, Z: z})
				}
			}
			if a.atEdge(p) != edge {
				t.Fatalf("radius %d, wrong edge at %v", r, p)
			}
		})
		if !slices.Equal(got, want) {
			t.Fatalf("wrong order at radius %d", r)
		}
	}
}
