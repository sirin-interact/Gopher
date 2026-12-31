package climate

import (
	"crypto/sha256"
	"encoding/binary"
)

// Scramble turns a seed into the number the game draws the cells with.
func Scramble(seed int64) int64 {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(seed))
	s := sha256.Sum256(b[:])
	return int64(binary.LittleEndian.Uint64(s[:]))
}

// Zoom returns the cell of four blocks whose biome a block has. scrambled is
// what Scramble returned.
func Zoom(scrambled int64, x, y, z int32) (cx, cy, cz int32) {
	x, y, z = x-2, y-2, z-2
	cx, cy, cz = x>>2, y>>2, z>>2
	fx, fy, fz := float64(x&3)/4, float64(y&3)/4, float64(z&3)/4

	best, at := 0.0, -1
	for i := range 8 {
		a, b, c := cx+int32(i>>2), cy+int32(i>>1&1), cz+int32(i&1)
		dx, dy, dz := fx-float64(i>>2), fy-float64(i>>1&1), fz-float64(i&1)

		m := next(scrambled, int64(a))
		m = next(m, int64(b))
		m = next(m, int64(c))
		m = next(m, int64(a))
		m = next(m, int64(b))
		m = next(m, int64(c))
		ex := fiddle(m)
		m = next(m, scrambled)
		ey := fiddle(m)
		m = next(m, scrambled)
		ez := fiddle(m)

		d := float64((dz+ez)*(dz+ez)) + float64((dy+ey)*(dy+ey)) + float64((dx+ex)*(dx+ex))
		if at < 0 || best > d {
			best, at = d, i
		}
	}
	return cx + int32(at>>2), cy + int32(at>>1&1), cz + int32(at&1)
}

// next is the step of the game random, of one number.
func next(l, m int64) int64 { return l*(l*6364136223846793005+1442695040888963407) + m }

// fiddle is the offset the game takes out of such a step.
func fiddle(l int64) float64 {
	return (float64((l>>24)&1023)/1024 - 0.5) * 0.9
}
