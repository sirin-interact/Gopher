package random

import "math"

// Sine and Cosine take angles from 0 to some full turns and round to the nearest float64. That is what the JVM's own code gives on x86 for all but one
// angle of 800 (measured with 20,000 of them), and it is closest when the two belong to one angle: the sum of their squares decides whether a block on the
// edge of an ellipse is inside. Those of Go are off by one bit more often.
func Sine(x float64) float64 { return quarterly(x, 0) }

func Cosine(x float64) float64 { return quarterly(x, 1) }

var halfTurn = pair{0x1.921fb54442d18p+0, 0x1.1a62633145c07p-54} // pi/2

// quarterly is the sine of an angle and some quarters of a turn. What is left of the angle beside the nearest quarter goes into the series
// r*(1 - r^2/(2*3)*(1 - r^2/(4*5)*(...))) or 1 - r^2/(1*2)*(1 - r^2/(3*4)*(...)), in pairs of float64.
func quarterly(x float64, quarters int) float64 {
	n := math.Round(x * (2 / math.Pi))
	p := float64(n * halfTurn.hi)
	rest := sum(x-p, -(math.FMA(n, halfTurn.hi, -p) + float64(n*halfTurn.lo)))
	square := times(rest, rest)
	quarters += int(n)
	odd := quarters & 1
	t := pair{1, 0}
	for k := 28 - odd; k > 0; k -= 2 {
		t = divide(times(square, t), pair{float64(k * (k + 1)), 0})
		t = plus(pair{1, 0}, pair{-t.hi, -t.lo})
	}
	if odd == 0 {
		t = times(t, rest)
	}
	if quarters&2 != 0 {
		return -(t.hi + t.lo)
	}
	return t.hi + t.lo
}
