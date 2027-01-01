package building

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// value is a number that the game has at a place.
type value struct {
	x, y, z int32
	v       float64
}

// readBeards are numbers that were read from the game with jig_beard.py of the oracle, to one part in four million. All places count from the
// lowest corner of the first piece.
var readBeards = []struct {
	shape  string
	pieces []Piece
	values []value
}{
	{"beard_thin", []Piece{stiff(Box{0, 0, 0, 4, 3, 2})}, []value{{-2, -1, 9, 0.003607392}, {6, -4, 9, 0.003051877}, {-5, 4, -6, -0.002373815}, {-4, 7, -4, -0.00411284}, {5, -5, -6, 0.005668044}, {3, -8, 4, 0.004683137}, {-1, 6, 8, -0.005668044}}},
	{"beard_thin", []Piece{stiff(Box{0, 0, 0, 11, 19, 8})}, []value{{13, 0, -1, 0.08875787}, {8, 9, 8, -0.006179452}, {6, -1, 4, 0.4914252}, {7, -2, 0, 0.3825845}, {7, 6, 6, -0.08525956}, {7, 9, 0, -0.006179452}}},
	{"beard_thin", joined(), []value{{6, 7, 4, -0.01903641}, {2, 5, -5, -0.06467497}, {7, -3, 1, 0.1776823}, {4, -1, 7, 0.01245677}, {-4, -3, 2, 0.0578264}, {2, 4, 7, -0.01593578}, {-1, -8, 1, 0.009808898}}},
	{"beard_box", []Piece{stiff(Box{0, 0, 0, 2, 3, 4})}, []value{{3, -4, -7, 0.002012849}, {-4, -2, 9, 0.007368207}, {3, -5, -2, 0.02733576}, {-5, 3, -1, -0.04820335}, {5, -6, 5, 0.008081555}, {6, 2, 1, -0.0718478}, {1, 7, 4, -0.1594788}}},
	{"beard_box", []Piece{stiff(Box{0, 0, 0, 11, 19, 8})}, []value{{6, 20, -3, -0.2765745}, {11, 26, -2, -0.01305354}, {8, 20, 1, -0.4909989}, {-4, 26, 12, -0.00222075}, {13, 0, 4, 0.09276974}, {11, 13, 9, -0.5214616}, {5, -1, 1, 0.3827223}}},
	{"beard_box", joined(), []value{{2, -4, -7, 0.00806725}, {0, -2, 2, 0.3514379}, {4, 5, 0, -0.2757612}, {10, -1, 5, 0.002385974}, {8, 0, 1, 0.03202689}, {11, 4, 3, -0.002656579}, {4, 3, 1, -0.6236948}}},
	{"bury", []Piece{stiff(Box{0, 0, 0, 4, 3, 2})}, []value{{3, 8, -1, 0.3933243}, {8, 3, 0, 0.3128158}, {-3, -3, 0, 0.3990749}, {-2, -1, 5, 0.3763903}, {-2, 1, -3, 0.3990749}, {5, 2, -4, 0.3077813}, {-4, -3, -3, 0.1024727}}},
	{"bury", []Piece{stiff(Box{0, 0, 0, 8, 19, 11})}, []value{{5, -1, 6, 0.8333334}, {-2, 3, 2, 0.6273218}, {6, -2, 12, 0.6995374}, {1, 2, 6, 0.9166666}, {12, 3, 6, 0.3128158}, {12, -1, 15, 0.04257286}}},
	{"encapsulate", []Piece{stiff(Box{0, 0, 0, 2, 3, 4})}, []value{{7, 13, -1, 0.05166852}, {7, -4, 2, 0.3731252}, {-3, 13, 3, 0.1039795}, {-2, 1, -6, 0.378363}, {-10, 7, -3, 0.05464399}, {-7, 8, -5, 0.136675}, {6, 8, -8, 0.1168698}}},
	{"encapsulate", joined(), []value{{-4, 0, -2, 0.8190118}, {10, 0, 9, 0.07889473}, {-7, -5, 7, 0.06063807}, {1, -7, 0, 0.6621355}, {0, 7, 3, 0.533296}, {2, 7, 4, 0.5087198}, {-10, -6, 1, 0.01968777}}},
}

func stiff(b Box, meets ...junction) *jigsawPiece {
	return &jigsawPiece{element: &element{rigid: true}, box: b, ground: 1, meets: meets}
}

// joined returns two pieces side by side, and where they meet.
func joined() []Piece {
	return []Piece{stiff(Box{0, 0, 0, 2, 0, 0}, junction{3, 1, 0, 0, true}), stiff(Box{3, 0, 0, 4, 0, 0}, junction{2, 1, 0, 0, true})}
}

// at asks a beard for one place, as part of the chunk in which the place lies.
func at(t *testing.T, shape string, pieces []Piece, x, y, z int32) float64 {
	t.Helper()
	var b Beard
	b.Set(x>>4, z>>4, []*Start{{Pieces: pieces, kind: &kind{adapts: shape}}})
	v := noise.Volume{X: x, Y: y, Z: z, SX: 1, SY: 1, SZ: 1, DX: 1, DY: 1, DZ: 1}
	out := []float32{7}
	b.Fill(&v, out)
	if out[0] != 0 && !b.Near(&v) {
		t.Errorf("%s at %d %d %d is %v, but nothing is near", shape, x, y, z, out[0])
	}
	return float64(out[0])
}

func TestBeard(t *testing.T) {
	for _, c := range readBeards {
		for _, w := range c.values {
			if got := at(t, c.shape, c.pieces, w.x, w.y, w.z); math.Abs(got-w.v) > 2.4e-7 {
				t.Errorf("%s around %v at %d %d %d is %.8g, want %.8g", c.shape, c.pieces[0].Box(), w.x, w.y, w.z, got, w.v)
			}
		}
	}
}

// TestBeardInVolumes fills whole volumes, with steps of one block and of more, and wants the same as for each place alone.
func TestBeardInVolumes(t *testing.T) {
	for _, shape := range []string{"beard_thin", "beard_box", "bury", "encapsulate"} {
		pieces := []Piece{stiff(Box{3, 60, 2, 7, 66, 9}, junction{8, 61, 4, 0, true}), stiff(Box{8, 60, 4, 12, 62, 6}, junction{7, 61, 4, 0, true})}
		for _, v := range []noise.Volume{{X: 0, Y: 40, Z: 0, SX: 16, SY: 48, SZ: 16, DX: 1, DY: 1, DZ: 1}, {X: -16, Y: 41, Z: -16, SX: 5, SY: 7, SZ: 5, DX: 3, DY: 8, DZ: 3}, {X: 16, Y: 80, Z: 16, SX: 2, SY: 2, SZ: 2, DX: 4, DY: 8, DZ: 4}} {
			var b Beard
			b.Set(v.X>>4, v.Z>>4, []*Start{{Pieces: pieces, kind: &kind{adapts: shape}}})
			out := make([]float32, v.Len())
			b.Fill(&v, out)
			for i := range v.SX {
				for k := range v.SZ {
					for j := range v.SY {
						x, y, z := v.X+i*v.DX, v.Y+j*v.DY, v.Z+k*v.DZ
						if got, want := float64(out[v.Index(i, j, k)]), at(t, shape, pieces, x, y, z); got != want {
							t.Fatalf("%s at %d %d %d is %v in a volume and %v alone", shape, x, y, z, got, want)
						}
					}
				}
			}
		}
	}
}

// TestBeardPassesOverFarJoints has a joint 11 and 12 blocks beside a chunk. The table of the game would reach the nearest column of the chunk
// from both, but the one that is 12 blocks away does not count.
func TestBeardPassesOverFarJoints(t *testing.T) {
	soft := func(x, z int32) []Piece {
		return []Piece{&jigsawPiece{element: &element{}, box: Box{x, 60, z, x, 60, z}, ground: 1, meets: []junction{{x, 61, z, 0, true}}}}
	}
	for _, c := range []struct {
		x, z  int32
		count bool
	}{{15 + 11, 8, true}, {15 + 12, 8, false}, {8, 15 + 11, true}, {8, 15 + 12, false}} {
		if got := at(t, "beard_thin", soft(c.x, c.z), min(c.x, 15), 60, min(c.z, 15)); (got != 0) != c.count {
			t.Errorf("a joint at %d %d gives %v at the edge of the chunk", c.x, c.z, got)
		}
	}
}
