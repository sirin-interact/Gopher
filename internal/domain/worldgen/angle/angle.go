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
