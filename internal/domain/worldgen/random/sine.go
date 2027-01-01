package random

import "math"

// Sine and Cosine give what Math.sin and Math.cos of the JVM give on x86-64, which is not the nearest float64 for one angle of 800. How it calculates
// was worked out from its values alone, with src/measure/singo of the oracle. Of 10,000,000 angles from 0 to 2 pi all are the same bit by bit. Of 8,000,000
// others up to 100, also below 0, one cosine is not: that of 19.194440841674805 has another last bit. Nobody knows why yet. Further out it happens more
// often: 6 of 4,000,000 values up to 5,000 and 873 of 4,000,000 up to 100,000.
//
// The angle is n*pi/32 + r. With S and C for the sine and cosine of n*pi/32 the sine is S + C*r + S*(cos r - 1) + C*(sin r - r). C*r goes in two steps into the
// sum, that of the power of two that is nearest to C and that of what is left, and what the sum loses in both is kept and added at the end.
func Sine(x float64) float64 { return sineFrom(x, 0) }

func Cosine(x float64) float64 { return sineFrom(x, 16) }

// The parts of pi/32. Whole numbers of the first two are exact, and the last one only corrects.
const part1, part2, part3 = 0x1.921fb54p-04, 0x1.10b4611a6p-34, 0x1.3198a2e037073p-73

// eighths are the sines of 0 to 16 times pi/32, in two halves.
var eighths = [17]pair{
	{0, 0},
	{0x1.917a6bc29b42cp-04, -0x1.e2718d26ed686p-60},
	{0x1.8f8b83c69a60bp-03, -0x1.26d19b9ff8d8p-57},
	{0x1.294062ed59f06p-02, -0x1.5d28da2c4612cp-56},
	{0x1.87de2a6aea963p-02, -0x1.72cedd3d5a61p-57},
	{0x1.e2b5d3806f63bp-02, 0x1.e0d891d3c6844p-58},
	{0x1.1c73b39ae68c8p-01, 0x1.b25dd267f66p-55},
	{0x1.44cf325091dd6p-01, 0x1.8076a2cfdc6b4p-57},
	{0x1.6a09e667f3bcdp-01, -0x1.bdd3413b26456p-55},
	{0x1.8bc806b151741p-01, -0x1.2c5e12ed1336cp-55},
	{0x1.a9b66290ea1a3p-01, 0x1.9f630e8b6dacp-60},
	{0x1.c38b2f180bdb1p-01, -0x1.6e0b1757c8d04p-56},
	{0x1.d906bcf328d46p-01, 0x1.457e610231acp-56},
	{0x1.e9f4156c62ddap-01, 0x1.760b1e2e3f81cp-55},
	{0x1.f6297cff75cbp-01, 0x1.562172a361fdp-56},
	{0x1.fd88da3d12526p-01, -0x1.87df6378811c4p-55},
	{1, 0},
}

// multiple is what the sum needs for one multiple of pi/32.
type multiple struct {
	sine      pair
	power     float64 // the power of two that is nearest to the cosine
	remainder float64 // of the cosine
}

var multiples = func() (t [64]multiple) {
	sine := func(k int) pair {
		p := eighths[min(k&31, 32-k&31)]
		if k&32 != 0 {
			return pair{-p.hi, -p.lo}
		}
		return p
	}
	for k := range t {
		c, power := sine(k+16), 0.0
		if c.hi != 0 {
			power = math.Copysign(1, c.hi)
			for math.Abs(c.hi) < 0.75*math.Abs(power) {
				power /= 2
			}
		}
		t[k] = multiple{sine(k), power, (c.hi - power) + c.lo}
	}
	return t
}()

func sineFrom(x float64, further int) float64 {
	n := math.RoundToEven(x * (32 / math.Pi))
	t := &multiples[(int(n)+further)&63]
	rough := x - float64(n*part1)
	r := rough - float64(n*part2)
	lost := ((rough - r) - float64(n*part2)) - float64(n*part3)
	z := float64(r * r)
	cosine := t.power + t.remainder

	first, second := float64(t.power*r), float64(t.remainder*r)
	half := t.sine.hi + first
	sum := half + second
	rest := ((t.sine.hi - half) + first) + ((half - sum) + second)
	rest += t.sine.lo
	rest += float64(lost * (cosine - float64(t.sine.hi*r)))
	rest += float64(beyondR(z) * float64(z*float64(r*cosine)))
	rest += float64(beyondOne(z) * float64(z*t.sine.hi))
	return sum + rest
}

// beyondR is (sin r - r) / r^3 and beyondOne (cos r - 1) / r^2, for the square of r.
func beyondR(z float64) float64 {
	return float64((float64(z*(1.0/362880))-1.0/5040)*float64(z*z)) + (float64(z*(1.0/120)) - 1.0/6)
}

func beyondOne(z float64) float64 {
	return float64((float64(z*(1.0/40320))-1.0/720)*float64(z*z)) + (float64(z*(1.0/24)) - 0.5)
}
