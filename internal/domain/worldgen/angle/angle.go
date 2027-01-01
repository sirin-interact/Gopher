// Package angle has the sine and cosine of the game, which come from a table and so differ a little from the real ones.
package angle

import "math"

const steps = 65536

var sines = func() (t [steps]float32) {
	for i := range t {
		t[i] = float32(math.Sin(float64(i) * math.Pi * 2 / steps))
	}
	return t
}()

// turns is how many steps of the table one radian has.
const turns = steps / (2 * math.Pi)

// Sin returns the entry of the table that is next to an angle in radians.
func Sin(v float64) float32 { return sines[int64(math.Floor(v*turns+0.5))&(steps-1)] }

// Cos is Sin a quarter of a turn further.
func Cos(v float64) float32 { return sines[int64(math.Floor(v*turns+steps/4+0.5))&(steps-1)] }

// Way is how a version of the game finds the entry of an angle.
type Way uint8

const (
	Nearest Way = iota // as Sin and Cos do
	Cut                // the fraction is left out: 1.21.11 to 26.3, all of 48,000 angles in src/measure/e_sin.py of the oracle
)

// Sin returns the sine of an angle as the version has it.
func (w Way) Sin(v float64) float32 {
	if w == Cut {
		return sines[int64(v*turns)&(steps-1)]
	}
	return Sin(v)
}

// Cos returns the cosine of an angle as the version has it.
func (w Way) Cos(v float64) float32 {
	if w == Cut {
		return sines[int64(v*turns+steps/4)&(steps-1)]
	}
	return Cos(v)
}
