package density

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// constant is a number of the JSON.
type constant float32

func (c constant) at(int32, int32, int32) float32 { return float32(c) }

// binary is a function of two other functions.
type binary struct {
	left, right node
}

type add struct{ binary }

func (n *add) at(x, y, z int32) float32 {
	return float32(n.left.at(x, y, z)) + float32(n.right.at(x, y, z))
}

type sub struct{ binary }

func (n *sub) at(x, y, z int32) float32 {
	return float32(n.left.at(x, y, z)) - float32(n.right.at(x, y, z))
}

type mul struct{ binary }

func (n *mul) at(x, y, z int32) float32 {
	return float32(n.left.at(x, y, z)) * float32(n.right.at(x, y, z))
}

// div divides, or, when the right side is a number, multiplies by its reciprocal.
type div struct{ binary }

func (n *div) at(x, y, z int32) float32 {
	return float32(n.left.at(x, y, z)) / float32(n.right.at(x, y, z))
}

type minN struct{ binary }

func (n *minN) at(x, y, z int32) float32 {
	return min(float32(n.left.at(x, y, z)), float32(n.right.at(x, y, z)))
}

type maxN struct{ binary }

func (n *maxN) at(x, y, z int32) float32 {
	return max(float32(n.left.at(x, y, z)), float32(n.right.at(x, y, z)))
}

// unary is a function of one other function.
type unary struct{ input node }

// absN, square, cube, negate, reciprocal, sqrt, sign.
type absN struct{ unary }

func (n *absN) at(x, y, z int32) float32 { return float32(math.Abs(float64(n.input.at(x, y, z)))) }

type square struct{ unary }

func (n *square) at(x, y, z int32) float32 {
	a := float32(n.input.at(x, y, z))
	return float32(a * a)
}

type cube struct{ unary }

func (n *cube) at(x, y, z int32) float32 {
	a := float32(n.input.at(x, y, z))
	return float32(float32(a*a) * a)
}

type negate struct{ unary }

func (n *negate) at(x, y, z int32) float32 { return -float32(n.input.at(x, y, z)) }

type reciprocal struct{ unary }

func (n *reciprocal) at(x, y, z int32) float32 { return 1 / float32(n.input.at(x, y, z)) }

type sqrt struct{ unary }

func (n *sqrt) at(x, y, z int32) float32 { return float32(math.Sqrt(float64(n.input.at(x, y, z)))) }

type log struct{ unary }

func (n *log) at(x, y, z int32) float32 { return float32(random.Log(float64(n.input.at(x, y, z)))) }

type sign struct{ unary }

func (n *sign) at(x, y, z int32) float32 {
	a := float32(n.input.at(x, y, z))
	switch {
	case a > 0:
		return 1
	case a < 0:
		return -1
	}
	return a
}

// halved keeps a positive value and takes half of a negative one, a quarter or a half.
type halved struct {
	unary
	factor float32
}

func (n *halved) at(x, y, z int32) float32 { return n.of(n.input.at(x, y, z)) }

func (n *halved) of(a float32) float32 {
	if a > 0 {
		return a
	}
	return float32(a * n.factor)
}

// squeeze is a smooth clamp.
type squeeze struct{ unary }

func (n *squeeze) at(x, y, z int32) float32 { return n.of(n.input.at(x, y, z)) }

func (n *squeeze) of(a float32) float32 {
	c := clamp(a, -1, 1)
	return c/2 - float32(c*c*c)/24
}

// clamp keeps a value between two others.
type clampN struct {
	unary
	low, high float32
	ends      [2]node // both as nodes, for where the input lies beyond them everywhere
}

func newClamp(in node, low, high float32) *clampN {
	return &clampN{unary{in}, low, high, [2]node{constant(low), constant(high)}}
}

func (n *clampN) at(x, y, z int32) float32 { return clamp(float32(n.input.at(x, y, z)), n.low, n.high) }

func clamp(v, low, high float32) float32 { return min(max(v, low), high) }

// lerp mixes two values by a weight that is not kept inside [0, 1].
type lerp struct {
	alpha, first, second node
}

func mixV(t, a, b float32) float32 { return a + float32(t*(b-a)) }

// lerpV gives exactly b for a weight of one, where the sum would be off by its last bit.
func lerpV(t, a, b float32) float32 {
	if t == 1 {
		return b
	}
	return mixV(t, a, b)
}

func (n *lerp) at(x, y, z int32) float32 {
	return lerpV(float32(n.alpha.at(x, y, z)), float32(n.first.at(x, y, z)), float32(n.second.at(x, y, z)))
}

// range_choice takes one of two functions, by whether a value is in a range.
type rangeChoice struct {
	input, inRange, outRange node
	low, high                float32
}

func (n *rangeChoice) at(x, y, z int32) float32 {
	v := float32(n.input.at(x, y, z))
	if n.low <= v && v < n.high {
		return float32(n.inRange.at(x, y, z))
	}
	return float32(n.outRange.at(x, y, z))
}

// interval_select picks a function by how many thresholds a value passes.
type intervalSelect struct {
	input      node
	thresholds []float32
	functions  []node
}

func (n *intervalSelect) at(x, y, z int32) float32 {
	v := float32(n.input.at(x, y, z))
	k := 0
	for _, t := range n.thresholds {
		if v < t {
			break
		}
		k++
	}
	return float32(n.functions[k].at(x, y, z))
}

// cache and blend_density are what their input is.
type cache struct{ input node }

func (n *cache) at(x, y, z int32) float32 { return float32(n.input.at(x, y, z)) }

type blendDensity struct{ input node }

func (n *blendDensity) at(x, y, z int32) float32 { return float32(n.input.at(x, y, z)) }

// blendAlpha is the weight of the middle of a blend.
type blendAlpha struct{}

func (blendAlpha) at(int32, int32, int32) float32 { return 1 }

// blendOffset is the height of the middle of a blend.
type blendOffset struct{}

func (blendOffset) at(int32, int32, int32) float32 { return 0 }

// beardifier is what the context of a beard adds, which no context gives yet.
type beardifier struct{}

func (beardifier) at(int32, int32, int32) float32 { return 0 }

// constValue returns the value of a function that is a number, and whether it is.
func constValue(n node) (float32, bool) {
	switch c := n.(type) {
	case constant:
		return float32(c), true
	case blendAlpha: // a weight that is always one
		return 1, true
	case blendOffset:
		return 0, true
	}
	return 0, false
}
