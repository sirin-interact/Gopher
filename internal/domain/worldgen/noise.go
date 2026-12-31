// Package worldgen — noise.go
//
// Clean-room, zero-allocation Minecraft compatible noise:
//
//   - ImprovedNoise: Ken Perlin's 2002 "Improved Perlin Noise" (3D), with the
//     duplicated 512 entry permutation table so every lookup is a single
//     bounds-safe indexed read.
//   - PerlinNoise: multi-octave summation over a compact flat slice of active
//     octaves (no nil / zero amplitude checks in the inner loop).
//   - NormalNoise: two decorrelated PerlinNoise fields combined and rescaled
//     so the result approximates a standard normal distribution.
//
// The batch entry points (ImprovedNoise.SampleColumnAdd,
// PerlinNoise.SampleColumnAdd, NormalNoise.SampleColumn) hoist every
// X/Z dependent computation out of the Y loop and write straight into a
// caller supplied output slice: 0 allocs/op, no scratch buffers, no
// interface dispatch.
package worldgen

import (
	"math"
	"strconv"
)

// wrapThreshold is 2^25: coordinates are wrapped modulo this value so that
// float64 precision is preserved arbitrarily far from the world origin.
const wrapThreshold = 33554432.0

// normalInputFactor decorrelates the second NormalNoise field.
const normalInputFactor = 337.0 / 331.0

// WrapCoord wraps a coordinate into [-threshold/2, threshold/2) preserving
// the fractional part exactly.
func WrapCoord(v float64) float64 {
	return v - math.Floor(v/wrapThreshold+0.5)*wrapThreshold
}

// ImprovedNoise is a 3D Improved Perlin noise generator. The permutation
// table is stored twice (512 entries) so that the nested lookups
// p[p[p[i]+j]+k] never need a second mask and never risk a bounds check.
type ImprovedNoise struct {
	p  [512]uint8
	Xo, Yo, Zo float64
}

// perlinGradients documents the canonical 16 gradient vectors used by
// gradDot (Ken Perlin, 2002):
//
//	{1,1,0}, {-1,1,0}, {1,-1,0}, {-1,-1,0},
//	{1,0,1}, {-1,0,1}, {1,0,-1}, {-1,0,-1},
//	{0,1,1}, {0,-1,1}, {0,1,-1}, {0,-1,-1},
//	{1,1,0}, {0,-1,1}, {-1,1,0}, {0,-1,-1}
//
// The switch below is the branchless-friendly expansion of that table.
func initPermutation(r interface {
	NextFloat64() float64
	NextIntN(bound int32) int32
}) (xo, yo, zo float64, p [512]uint8) {
	xo = r.NextFloat64() * 256.0
	yo = r.NextFloat64() * 256.0
	zo = r.NextFloat64() * 256.0

	for i := 0; i < 256; i++ {
		p[i] = uint8(i)
	}
	for i := 0; i < 256; i++ {
		j := int(r.NextIntN(int32(256 - i)))
		p[i], p[i+j] = p[i+j], p[i]
	}
	copy(p[256:512], p[0:256])
	return xo, yo, zo, p
}

// NewImprovedNoise seeds an Improved Perlin generator from an Xoroshiro.
func NewImprovedNoise(r *Xoroshiro) ImprovedNoise {
	xo, yo, zo, p := initPermutation(r)
	return ImprovedNoise{p: p, Xo: xo, Yo: yo, Zo: zo}
}

// NewImprovedNoiseLegacy seeds an Improved Perlin generator from the legacy
// 48-bit LCG (bit-for-bit legacy world reproduction).
func NewImprovedNoiseLegacy(r *LegacyLCG) ImprovedNoise {
	xo, yo, zo, p := initPermutation(r)
	return ImprovedNoise{p: p, Xo: xo, Yo: yo, Zo: zo}
}

// gradDot evaluates the dot product of the gradient selected by hash with
// the offset vector (x, y, z).
func gradDot(hash uint8, x, y, z float64) float64 {
	switch hash & 15 {
	case 0:
		return x + y
	case 1:
		return -x + y
	case 2:
		return x - y
	case 3:
		return -x - y
	case 4:
		return x + z
	case 5:
		return -x + z
	case 6:
		return x - z
	case 7:
		return -x - z
	case 8:
		return y + z
	case 9:
		return -y + z
	case 10:
		return y - z
	case 11:
		return -y - z
	case 12:
		return x + y
	case 13:
		return -y + z
	case 14:
		return -x + y
	default:
		return -y - z
	}
}

// fade is the Perlin quintic smoothstep: 6t^5 - 15t^4 + 10t^3.
func fade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

// lerp is the linear interpolation a + t*(b-a).
func lerp(t, a, b float64) float64 {
	return a + t*(b-a)
}

// floorInt truncates toward negative infinity without a math.Floor call.
func floorInt(v float64) int {
	i := int(v)
	if v < float64(i) {
		i--
	}
	return i
}

// Sample evaluates 3D Improved Perlin noise at (x, y, z).
func (n *ImprovedNoise) Sample(x, y, z float64) float64 {
	x += n.Xo
	y += n.Yo
	z += n.Zo

	ix := floorInt(x)
	iy := floorInt(y)
	iz := floorInt(z)

	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)

	x0 := ix & 255
	y0 := iy & 255
	z0 := iz & 255
	x1 := (ix + 1) & 255
	y1 := (iy + 1) & 255
	z1 := (iz + 1) & 255

	fx1 := fx - 1
	fy1 := fy - 1
	fz1 := fz - 1

	u := fade(fx)
	v := fade(fy)
	w := fade(fz)

	px0 := int(n.p[x0])
	px1 := int(n.p[x1])

	aa := int(n.p[px0+y0])
	ab := int(n.p[px0+y1])
	ba := int(n.p[px1+y0])
	bb := int(n.p[px1+y1])

	n000 := gradDot(n.p[aa+z0], fx, fy, fz)
	n100 := gradDot(n.p[ba+z0], fx1, fy, fz)
	n010 := gradDot(n.p[ab+z0], fx, fy1, fz)
	n110 := gradDot(n.p[bb+z0], fx1, fy1, fz)
	n001 := gradDot(n.p[aa+z1], fx, fy, fz1)
	n101 := gradDot(n.p[ba+z1], fx1, fy, fz1)
	n011 := gradDot(n.p[ab+z1], fx, fy1, fz1)
	n111 := gradDot(n.p[bb+z1], fx1, fy1, fz1)

	xMin := lerp(u, n000, n100)
	xMid := lerp(u, n010, n110)
	yMin := lerp(v, xMin, xMid)
	xMax := lerp(u, n001, n101)
	xMid2 := lerp(u, n011, n111)
	yMax := lerp(v, xMax, xMid2)

	return lerp(w, yMin, yMax)
}

// SampleWithYScale evaluates the noise with a vertically smeared Y coordinate.
// The interpolation weight along Y uses the un-smeared fraction while the
// gradient offsets use the smeared one, matching the reference behaviour.
func (n *ImprovedNoise) SampleWithYScale(x, y, z, yScale, yMax float64) float64 {
	x += n.Xo
	y += n.Yo
	z += n.Zo

	ix := floorInt(x)
	iy := floorInt(y)
	iz := floorInt(z)

	fx := x - float64(ix)
	fyOrig := y - float64(iy)
	fz := z - float64(iz)

	fy := fyOrig
	if yScale != 0 {
		smear := fyOrig
		if yMax >= 0 && yMax < fyOrig {
			smear = yMax
		}
		fy -= math.Floor(smear/yScale + 1e-7) * yScale
	}

	x0 := ix & 255
	y0 := iy & 255
	z0 := iz & 255
	x1 := (ix + 1) & 255
	y1 := (iy + 1) & 255
	z1 := (iz + 1) & 255

	fx1 := fx - 1
	fy1 := fy - 1
	fz1 := fz - 1

	u := fade(fx)
	v := fade(fyOrig)
	w := fade(fz)

	px0 := int(n.p[x0])
	px1 := int(n.p[x1])

	aa := int(n.p[px0+y0])
	ab := int(n.p[px0+y1])
	ba := int(n.p[px1+y0])
	bb := int(n.p[px1+y1])

	n000 := gradDot(n.p[aa+z0], fx, fy, fz)
	n100 := gradDot(n.p[ba+z0], fx1, fy, fz)
	n010 := gradDot(n.p[ab+z0], fx, fy1, fz)
	n110 := gradDot(n.p[bb+z0], fx1, fy1, fz)
	n001 := gradDot(n.p[aa+z1], fx, fy, fz1)
	n101 := gradDot(n.p[ba+z1], fx1, fy, fz1)
	n011 := gradDot(n.p[ab+z1], fx, fy1, fz1)
	n111 := gradDot(n.p[bb+z1], fx1, fy1, fz1)

	xMin := lerp(u, n000, n100)
	xMid := lerp(u, n010, n110)
	yMin := lerp(v, xMin, xMid)
	xMax := lerp(u, n001, n101)
	xMid2 := lerp(u, n011, n111)
	yMaxV := lerp(v, xMax, xMid2)

	return lerp(w, yMin, yMaxV)
}

// SampleColumnAdd accumulates the noise over a vertical column of Y
// coordinates into out (out[i] += value). All X/Z work is hoisted out of the
// loop; the routine performs no heap allocation.
func (n *ImprovedNoise) SampleColumnAdd(x, z float64, ys []float64, yFreq, amp float64, out []float64) {
	n.sampleColumnAdd(x, z, ys, 1.0, yFreq, amp, out)
}

// sampleColumnAdd is the batch core. y = ys[i]*yMult*yFreq, which for
// yMult == 1 is bit-identical to ys[i]*yFreq.
func (n *ImprovedNoise) sampleColumnAdd(x, z float64, ys []float64, yMult, yFreq, amp float64, out []float64) {
	dx := x + n.Xo
	dz := z + n.Zo

	ix := floorInt(dx)
	iz := floorInt(dz)

	fx := dx - float64(ix)
	fz := dz - float64(iz)

	u := fade(fx)
	w := fade(fz)

	fx1 := fx - 1
	fz1 := fz - 1

	x0 := ix & 255
	z0 := iz & 255
	x1 := (ix + 1) & 255
	z1 := (iz + 1) & 255

	px0 := int(n.p[x0])
	px1 := int(n.p[x1])

	for i := range ys {
		dy := ys[i]*yMult*yFreq + n.Yo

		iy := floorInt(dy)
		fy := dy - float64(iy)
		v := fade(fy)

		y0 := iy & 255
		y1 := (iy + 1) & 255
		fy1 := fy - 1

		aa := int(n.p[px0+y0])
		ab := int(n.p[px0+y1])
		ba := int(n.p[px1+y0])
		bb := int(n.p[px1+y1])

		n000 := gradDot(n.p[aa+z0], fx, fy, fz)
		n100 := gradDot(n.p[ba+z0], fx1, fy, fz)
		n010 := gradDot(n.p[ab+z0], fx, fy1, fz)
		n110 := gradDot(n.p[bb+z0], fx1, fy1, fz)
		n001 := gradDot(n.p[aa+z1], fx, fy, fz1)
		n101 := gradDot(n.p[ba+z1], fx1, fy, fz1)
		n011 := gradDot(n.p[ab+z1], fx, fy1, fz1)
		n111 := gradDot(n.p[bb+z1], fx1, fy1, fz1)

		xMin := lerp(u, n000, n100)
		xMid := lerp(u, n010, n110)
		yMin := lerp(v, xMin, xMid)
		xMax := lerp(u, n001, n101)
		xMid2 := lerp(u, n011, n111)
		yMaxV := lerp(v, xMax, xMid2)

		out[i] += lerp(w, yMin, yMaxV) * amp
	}
}

// octave is a single active octave of a PerlinNoise field.
type octave struct {
	noise ImprovedNoise
	freq  float64
	amp   float64
}

// PerlinNoise is a multi-octave Perlin field. Only octaves with a non-zero
// amplitude are retained, so the sampling loops are free of guards.
type PerlinNoise struct {
	active   []octave
	maxValue float64
}

// NewPerlinNoise builds a multi-octave Perlin field from a set of amplitudes.
func NewPerlinNoise(r *Xoroshiro, firstOctave int, amplitudes []float64) *PerlinNoise {
	pos := r.ForkPositional()

	lowestFreqInput := math.Exp2(float64(firstOctave))

	lowestFreqValue := 0.0
	if n := len(amplitudes); n > 0 {
		lowestFreqValue = math.Exp2(float64(n-1)) / (math.Exp2(float64(n)) - 1.0)
	}

	p := &PerlinNoise{}
	if len(amplitudes) > 0 {
		p.active = make([]octave, 0, len(amplitudes))
	}

	maxValue := 0.0
	for i, a := range amplitudes {
		if a == 0 {
			continue
		}
		octIdx := firstOctave + i
		octRng := pos.FromHashOf("octave_" + strconv.Itoa(octIdx))

		freq := lowestFreqInput * math.Exp2(float64(i))
		amp := a * lowestFreqValue * math.Exp2(float64(-i))

		p.active = append(p.active, octave{
			noise: NewImprovedNoise(&octRng),
			freq:  freq,
			amp:   amp,
		})
		maxValue += 2.0 * math.Abs(amp)
	}

	p.maxValue = maxValue
	return p
}

// MaxValue returns the theoretical maximum absolute output of the field.
func (p *PerlinNoise) MaxValue() float64 {
	if p == nil {
		return 0
	}
	return p.maxValue
}

// Sample evaluates the multi-octave field at (x, y, z).
func (p *PerlinNoise) Sample(x, y, z float64) float64 {
	if p == nil {
		return 0
	}
	sum := 0.0
	for i := range p.active {
		o := &p.active[i]
		sum += o.noise.Sample(WrapCoord(x*o.freq), WrapCoord(y*o.freq), WrapCoord(z*o.freq)) * o.amp
	}
	return sum
}

// SampleColumnAdd accumulates the field over a vertical column into out.
func (p *PerlinNoise) SampleColumnAdd(x, z float64, ys []float64, scale float64, out []float64) {
	p.sampleColumnAdd(x, z, ys, 1.0, scale, out)
}

// sampleColumnAdd is the batch core; yMult scales the world Y coordinates
// before the per-octave frequency is applied (used by NormalNoise's second
// field) with zero temporary allocation.
func (p *PerlinNoise) sampleColumnAdd(x, z float64, ys []float64, yMult, scale float64, out []float64) {
	if p == nil {
		return
	}
	for i := range p.active {
		o := &p.active[i]
		o.noise.sampleColumnAdd(WrapCoord(x*o.freq), WrapCoord(z*o.freq), ys, yMult, o.freq, o.amp*scale, out)
	}
}

// NormalNoise combines two decorrelated PerlinNoise fields and rescales them
// so the output approximates a standard normal distribution.
type NormalNoise struct {
	first, second *PerlinNoise
	valueFactor   float64
	maxValue      float64
}

// NewNormalNoise builds a NormalNoise field from a set of amplitudes.
func NewNormalNoise(r *Xoroshiro, firstOctave int, amplitudes []float64) *NormalNoise {
	first := NewPerlinNoise(r, firstOctave, amplitudes)
	second := NewPerlinNoise(r, firstOctave, amplitudes)

	n := &NormalNoise{first: first, second: second}

	minIdx, maxIdx := -1, -1
	for i, a := range amplitudes {
		if a != 0 {
			if minIdx < 0 {
				minIdx = i
			}
			maxIdx = i
		}
	}

	if minIdx < 0 {
		n.valueFactor = 0
	} else {
		expectedDeviation := 0.1 * (1.0 + 1.0/float64(maxIdx-minIdx+1))
		n.valueFactor = (1.0 / 6.0) / expectedDeviation
	}

	n.maxValue = (first.MaxValue() + second.MaxValue()) * n.valueFactor
	return n
}

// MaxValue returns the theoretical maximum absolute output.
func (n *NormalNoise) MaxValue() float64 {
	if n == nil {
		return 0
	}
	return n.maxValue
}

// Sample evaluates the normalised noise at (x, y, z).
func (n *NormalNoise) Sample(x, y, z float64) float64 {
	if n == nil || n.valueFactor == 0 {
		return 0
	}
	return (n.first.Sample(x, y, z) +
		n.second.Sample(x*normalInputFactor, y*normalInputFactor, z*normalInputFactor)) * n.valueFactor
}

// SampleColumn evaluates the normalised noise over a vertical column, writing
// out[:len(ys)] (zeroed first, then accumulated). Zero allocations.
func (n *NormalNoise) SampleColumn(x, z float64, ys []float64, out []float64) {
	if n == nil || n.valueFactor == 0 {
		clear(out[:len(ys)])
		return
	}

	clear(out[:len(ys)])

	n.first.sampleColumnAdd(x, z, ys, 1.0, n.valueFactor, out)
	n.second.sampleColumnAdd(x*normalInputFactor, z*normalInputFactor, ys, normalInputFactor, n.valueFactor, out)
}
