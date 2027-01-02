package weather

import "math"

// numbers are those of java.util.Random, as its documentation describes them.
type numbers uint64

const (
	factor = 0x5DEECE66D
	mask   = 1<<48 - 1
)

func newNumbers(seed int64) *numbers {
	n := numbers((uint64(seed) ^ factor) & mask)
	return &n
}

func (n *numbers) bits(count uint) int32 {
	*n = (*n*factor + 0xB) & mask
	return int32(*n >> (48 - count))
}

func (n *numbers) below(bound int32) int32 {
	if bound&(bound-1) == 0 {
		return int32(int64(bound) * int64(n.bits(31)) >> 31)
	}
	for {
		v := n.bits(31)
		if x := v % bound; v-x+(bound-1) >= 0 {
			return x
		}
	}
}

// noise is the simplex noise of two dimensions that S. Gustavson describes in "Simplex noise demystified" (2005). Only how the numbers make its
// table is not in the paper: each place from the front on is exchanged with one that is not behind it. Of eight ways only this one gives the
// 10,000 values of the game that were asked.
type noise [256]uint8

func newNoise(r *numbers) *noise {
	for range 3 * 2 { // three offsets of 53 bits each, which this noise does not use
		r.bits(26)
	}
	n := &noise{}
	for i := range n {
		n[i] = uint8(i)
	}
	for i := range n {
		j := i + int(r.below(int32(len(n)-i)))
		n[i], n[j] = n[j], n[i]
	}
	return n
}

// slopes are the directions in which the noise rises from the corners of its triangles.
var slopes = [12][2]float64{{1, 1}, {-1, 1}, {1, -1}, {-1, -1}, {1, 0}, {-1, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}, {0, 1}, {0, -1}}

var (
	skew   = 0.5 * (math.Sqrt(3) - 1)
	unskew = (3 - math.Sqrt(3)) / 6
)

func (n *noise) at(x, y float64) float64 {
	k := float64((x + y) * skew)
	i, j := math.Floor(x+k), math.Floor(y+k)
	t := float64((i + j) * unskew)
	x0, y0 := x-(i-t), y-(j-t)
	east, south := 0, 1
	if x0 > y0 {
		east, south = 1, 0
	}
	a, b := int(i)&255, int(j)&255
	hash := func(x, y int) uint8 { return n[(a+x+int(n[(b+y)&255]))&255] }
	return 70 * (corner(hash(0, 0), x0, y0) +
		corner(hash(east, south), x0-float64(east)+unskew, y0-float64(south)+unskew) +
		corner(hash(1, 1), x0-1+float64(2*unskew), y0-1+float64(2*unskew)))
}

func corner(hash uint8, x, y float64) float64 {
	d := 0.5 - float64(x*x) - float64(y*y)
	if d < 0 {
		return 0
	}
	d *= d
	d *= d
	s := &slopes[hash%12]
	return float64(d * (float64(s[0]*x) + float64(s[1]*y)))
}
