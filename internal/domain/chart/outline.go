package chart

import "math"

// Colours of an outline, as maps have them: one of the 64 kinds times four, and how bright it is.
const (
	shore     = 26<<2 | 3 // of land with a little water around it
	beach     = 26<<2 | 1 // with more
	puddle    = 15<<2 | 3 // of water that has nearly none around it
	shallow   = 15 << 2
	deep      = 15<<2 | 1
	wavesWide = 8 // pixels of one colour
)

// waves are the colours of open water from the left to the right.
var waves = [...]byte{shallow, deep, 15<<2 | 2, deep, shallow}

// Outline draws the coasts for a map that leads somewhere. wet tells for each pixel whether it has water. The colours were read off maps of the
// game: each one follows from the pixel, the eight around it and, on open water, from where it is. The outermost pixels stay empty.
func Outline(wet func(x, y int) bool) []byte {
	out := make([]byte, Side*Side)
	var is [Side * Side]uint8
	for i := range is {
		if wet(i%Side, i/Side) {
			is[i] = 1
		}
	}
	for y := 1; y < Side-1; y++ {
		shift := int(math.Sin(float64(y)) * 7)
		for x := 1; x < Side-1; x++ {
			at := y*Side + x
			around := is[at-Side-1] + is[at-Side] + is[at-Side+1] + is[at-1] + is[at+1] + is[at+Side-1] + is[at+Side] + is[at+Side+1]
			switch {
			case is[at] == 0 && around == 0:
			case is[at] == 0 && around < 4:
				out[at] = shore
			case is[at] == 0:
				out[at] = beach
			case around < 2:
				out[at] = puddle
			case around < 6:
				out[at] = shallow
			case around < 8:
				out[at] = deep
			case y%2 == 0:
				out[at] = waves[max(x+shift, 0)/wavesWide%len(waves)]
			}
		}
	}
	return out
}
