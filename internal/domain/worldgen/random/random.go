// Package random holds the pseudo-random number generators used by world
// generation, reproducing the original ones bit for bit.
//
// Every hot-path method is allocation free: the state lives in flat value
// types and no scratch buffers or global RNG state are touched.
package random

import (
	"crypto/md5"
	"encoding/binary"
	"math"
	"math/bits"
)

// Source is a stream of random values.
type Source interface {
	SetSeed(seed int64)

	Int() int32
	IntN(n int32) int32
	Long() int64
	Bool() bool
	Float() float32
	Double() float64
	Gaussian() float64

	Fork() Source
	ForkPositional() Positional
	Consume(n int)
}

// Positional derives one stream per coordinate, per feature name or per seed,
// while staying independent of the load order.
type Positional interface {
	At(x, y, z int32) Source
	FromHashOf(name string) Source
	FromSeed(seed int64) Source
}

// Weyl-sequence style 64-bit constants used to split a single int64 seed into
// two independent 64-bit lanes before finalization.
const (
	silverRatio64 uint64 = 0x6A09E667F3BCC909
	goldenRatio64 uint64 = 0x9E3779B97F4A7C15
)

// Legacy 48-bit LCG parameters.
const (
	legacyMultiplier uint64 = 0x5DEECE66D
	legacyIncrement  uint64 = 11
	legacyMask       uint64 = (1 << 48) - 1
)

// nameHashBuffer is the largest name length hashed without touching the heap.
const nameHashBuffer = 128

// lcg is a generator exposing the legacy draws in terms of next(bits).
type lcg interface {
	next(n uint) int32
}

// lcgIntN returns a uniformly distributed value in [0, n).
func lcgIntN[T lcg](r T, n int32) int32 {
	if n <= 0 {
		panic("random: bound must be positive")
	}

	if n&(n-1) == 0 {
		return int32((int64(n) * int64(r.next(31))) >> 31)
	}

	var b, v int32
	for {
		b = r.next(31)
		v = b % n
		if b-v+(n-1) >= 0 {
			return v
		}
	}
}

// lcgLong combines two 32-bit draws into a full 64-bit value.
func lcgLong[T lcg](r T) int64 {
	return (int64(r.next(32)) << 32) + int64(r.next(32))
}

// lcgBool returns a single unbiased bit.
func lcgBool[T lcg](r T) bool {
	return r.next(1) != 0
}

// lcgFloat32 returns a float32 uniformly distributed in [0, 1).
func lcgFloat32[T lcg](r T) float32 {
	return float32(r.next(24)) * 0x1p-24
}

// lcgFloat64 returns a float64 uniformly distributed in [0, 1).
func lcgFloat64[T lcg](r T) float64 {
	return float64((int64(r.next(26))<<27)+int64(r.next(27))) * 0x1p-53
}

// BlockSeed is the classic Minecraft block position hash.
func BlockSeed(x, y, z int32) int64 {
	i := int64(x*3129871) ^ (int64(z) * 116129781) ^ int64(y)
	i = i*i*42317861 + i*11
	return i >> 16
}

// javaStringHash is the hash code of a Java String.
func javaStringHash(s string) int32 {
	h := int32(0)
	for _, c := range s {
		if c > 0xFFFF {
			c -= 0x10000
			h = 31*h + int32(0xD800+(c>>10))
			h = 31*h + int32(0xDC00+(c&0x3FF))
			continue
		}
		h = 31*h + int32(c)
	}
	return h
}

// Legacy is the 48-bit linear congruential generator, in the shape of
// java.util.Random.
type Legacy struct {
	state uint64
	gauss gaussian
}

// NewLegacy seeds the legacy generator.
func NewLegacy(seed int64) *Legacy {
	return &Legacy{state: (uint64(seed) ^ legacyMultiplier) & legacyMask}
}

// seed goes to the state of a seed, without making a generator.
func (r *Legacy) seed(seed int64) { r.state = (uint64(seed) ^ legacyMultiplier) & legacyMask }

// next advances the state and returns the top n bits as an int32.
func (r *Legacy) next(n uint) int32 {
	r.state = (r.state*legacyMultiplier + legacyIncrement) & legacyMask
	return int32(r.state >> (48 - n))
}

// SetSeed re-seeds the generator and drops a kept Gaussian.
func (r *Legacy) SetSeed(seed int64) {
	r.state = (uint64(seed) ^ legacyMultiplier) & legacyMask
	r.gauss = gaussian{}
}

// The draws are written out for the generator of its own and not taken from the ones below, since a draw through a type parameter
// makes the generator leave the stack, and a caller that keeps one in a local of its own would then pay for a place in the heap for every
// one of them.
func (r *Legacy) Int() int32 { return r.next(32) }
func (r *Legacy) Long() int64 {
	return (int64(r.next(32)) << 32) + int64(r.next(32))
}
func (r *Legacy) Bool() bool     { return r.next(1) != 0 }
func (r *Legacy) Float() float32 { return float32(r.next(24)) * 0x1p-24 }
func (r *Legacy) Double() float64 {
	return float64((int64(r.next(26))<<27)+int64(r.next(27))) * 0x1p-53
}

func (r *Legacy) IntN(n int32) int32 {
	if n <= 0 {
		panic("random: bound must be positive")
	}
	if n&(n-1) == 0 {
		return int32((int64(n) * int64(r.next(31))) >> 31)
	}
	var b, v int32
	for {
		b = r.next(31)
		v = b % n
		if b-v+(n-1) >= 0 {
			return v
		}
	}
}
func (r *Legacy) Gaussian() float64 { return nextGaussian(r, &r.gauss) }

// Fork returns an independent child seeded from the current stream.
func (r *Legacy) Fork() Source { return NewLegacy(r.Long()) }

// ForkPositional returns a coordinate keyed generator over the current stream.
func (r *Legacy) ForkPositional() Positional {
	return &legacyPositional{seed: r.Long()}
}

// Consume discards n 32-bit draws.
func (r *Legacy) Consume(n int) {
	for i := n; i > 0; i-- {
		r.next(32)
	}
}

// legacyPositional keys the streams off a single seed.
type legacyPositional struct{ seed int64 }

func (p *legacyPositional) At(x, y, z int32) Source {
	return NewLegacy(BlockSeed(x, y, z) ^ p.seed)
}

func (p *legacyPositional) FromHashOf(name string) Source {
	return NewLegacy(int64(javaStringHash(name)) ^ p.seed)
}

func (p *legacyPositional) FromSeed(seed int64) Source { return NewLegacy(seed) }

// mixStafford13 is the Stafford13 variant 13 finalizer used by SplitMix64.
func mixStafford13(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// upgradeSeed128 expands a single int64 seed into a pair of 64-bit lanes.
func upgradeSeed128(seed int64) (lo, hi uint64) {
	l := uint64(seed) ^ silverRatio64
	h := l + goldenRatio64
	return mixStafford13(l), mixStafford13(h)
}

// Xoroshiro is a Xoroshiro128++ generator.
type Xoroshiro struct {
	lo, hi uint64
	gauss  gaussian
}

// NewXoroshiro seeds a generator from a single int64 seed.
func NewXoroshiro(seed int64) *Xoroshiro {
	lo, hi := upgradeSeed128(seed)
	return NewXoroshiro128(lo, hi)
}

// NewXoroshiro128 seeds a generator from an explicit 128-bit state. The all
// zero state is degenerate for Xoroshiro, so it is replaced by the golden /
// silver ratio pair.
func NewXoroshiro128(lo, hi uint64) *Xoroshiro {
	if lo == 0 && hi == 0 {
		lo = goldenRatio64
		hi = silverRatio64
	}
	return &Xoroshiro{lo: lo, hi: hi}
}

// seed goes to a state of its own, without making a generator. The all zero state is degenerate, so it is replaced.
func (r *Xoroshiro) seed(lo, hi uint64) {
	if lo == 0 && hi == 0 {
		lo, hi = goldenRatio64, silverRatio64
	}
	r.lo, r.hi = lo, hi
}

// nextUint64 advances the state once and returns the next 64-bit value.
func (r *Xoroshiro) nextUint64() uint64 {
	s0, s1 := r.lo, r.hi

	res := bits.RotateLeft64(s0+s1, 17) + s0

	s1 ^= s0
	r.lo = bits.RotateLeft64(s0, 49) ^ s1 ^ (s1 << 21)
	r.hi = bits.RotateLeft64(s1, 28)

	return res
}

// nextBits returns the top n bits of the next value.
func (r *Xoroshiro) nextBits(n uint) uint64 {
	return r.nextUint64() >> (64 - n)
}

// SetSeed re-seeds the generator. The state copy also drops a kept Gaussian.
func (r *Xoroshiro) SetSeed(seed int64) {
	lo, hi := upgradeSeed128(seed)
	*r = *NewXoroshiro128(lo, hi)
}

func (r *Xoroshiro) Int() int32      { return int32(r.nextUint64()) }
func (r *Xoroshiro) Long() int64     { return int64(r.nextUint64()) }
func (r *Xoroshiro) Bool() bool      { return (r.nextUint64() & 1) != 0 }
func (r *Xoroshiro) Float() float32  { return float32(r.nextBits(24)) * 0x1p-24 }
func (r *Xoroshiro) Double() float64 { return float64(r.nextBits(53)) * 0x1p-53 }

func (r *Xoroshiro) Gaussian() float64 { return nextGaussian(r, &r.gauss) }

// IntN returns a uniformly distributed value in [0, n) using an unsigned
// 64-bit Lemire style multiply with a rejection tail.
func (r *Xoroshiro) IntN(n int32) int32 {
	if n <= 0 {
		panic("random: bound must be positive")
	}

	b := uint64(n)
	m := uint64(uint32(r.nextUint64())) * b
	lo := uint32(m)
	if lo < uint32(n) {
		thresh := uint32(-n) % uint32(n)
		for lo < thresh {
			m = uint64(uint32(r.nextUint64())) * b
			lo = uint32(m)
		}
	}
	return int32(m >> 32)
}

// Fork returns an independent child seeded from the current stream.
func (r *Xoroshiro) Fork() Source {
	lo := r.Long()
	hi := r.Long()
	return NewXoroshiro128(uint64(lo), uint64(hi))
}

// ForkPositional returns a coordinate keyed generator over the current stream.
func (r *Xoroshiro) ForkPositional() Positional {
	lo := r.Long()
	hi := r.Long()
	return &xoroshiroPositional{lo: uint64(lo), hi: uint64(hi)}
}

// Consume advances the generator n times.
func (r *Xoroshiro) Consume(n int) {
	for i := n; i > 0; i-- {
		r.nextUint64()
	}
}

// xoroshiroPositional keys the streams off a 128-bit state.
type xoroshiroPositional struct{ lo, hi uint64 }

func (p *xoroshiroPositional) At(x, y, z int32) Source {
	return NewXoroshiro128(uint64(BlockSeed(x, y, z))^p.lo, p.hi)
}

// FromHashOf returns a generator stream keyed by the MD5 digest of name.
// Names up to 128 bytes are hashed straight out of a stack buffer so the call
// performs no heap allocation.
func (p *xoroshiroPositional) FromHashOf(name string) Source {
	var sum [16]byte
	if len(name) <= nameHashBuffer {
		var buf [nameHashBuffer]byte
		copy(buf[:], name)
		sum = md5.Sum(buf[:len(name)])
	} else {
		sum = md5.Sum([]byte(name))
	}

	md5Lo := binary.BigEndian.Uint64(sum[0:8])
	md5Hi := binary.BigEndian.Uint64(sum[8:16])

	return NewXoroshiro128(md5Lo^p.lo, md5Hi^p.hi)
}

func (p *xoroshiroPositional) FromSeed(seed int64) Source {
	return NewXoroshiro128(uint64(seed)^p.lo, uint64(seed)^p.hi)
}

// Place is the stream of one place, held by value. A caller that asks for place after place keeps one of them in a field of its own and
// moves it from one place to another, so that nothing is allocated in between.
type Place struct {
	xoro   Xoroshiro
	legacy Legacy
	oldest bool // the generator of the oldest worlds is used
}

// Places are the positional streams that hand out their places by value.
type Places interface {
	Positional

	// Place returns the stream of a place.
	Place(x, y, z int32) Place
}

// ByValue returns p when it can hand out places by value, and nil otherwise.
func ByValue(p Positional) Places {
	if of, ok := p.(Places); ok {
		return of
	}
	return nil
}

// Float returns the next uniform value in [0, 1) of the place.
func (p *Place) Float() float32 {
	if p.oldest {
		return p.legacy.Float()
	}
	return p.xoro.Float()
}

// Double returns the next uniform value in [0, 1) of the place, with more bits.
func (p *Place) Double() float64 {
	if p.oldest {
		return p.legacy.Double()
	}
	return p.xoro.Double()
}

// Bool returns the next coin of the place.
func (p *Place) Bool() bool {
	if p.oldest {
		return p.legacy.Bool()
	}
	return p.xoro.Bool()
}

// IntN returns a uniformly distributed value in [0, n) of the place.
func (p *Place) IntN(n int32) int32 {
	if p.oldest {
		return p.legacy.IntN(n)
	}
	return p.xoro.IntN(n)
}

func (p *legacyPositional) Place(x, y, z int32) Place {
	var of Place
	of.legacy.seed(BlockSeed(x, y, z) ^ p.seed)
	of.oldest = true
	return of
}

func (p *xoroshiroPositional) Place(x, y, z int32) Place {
	var of Place
	of.xoro.seed(uint64(BlockSeed(x, y, z))^p.lo, p.hi)
	return of
}

// Between returns a value in [lo, hi].
func Between(r Source, lo, hi int32) int32 {
	return lo + r.IntN(hi-lo+1)
}

// Range returns a value in [lo, hi).
func Range(r Source, lo, hi int32) int32 {
	return lo + r.IntN(hi-lo)
}

// Triangle returns a value drawn around mean by two uniform draws.
func Triangle(r Source, mean, spread float64) float64 {
	return mean + float64(spread*(r.Double()-r.Double()))
}

// Shuffle permutes s in place.
func Shuffle[T any](r Source, s []T) {
	for i := len(s); i > 1; i-- {
		j := int(r.IntN(int32(i)))
		s[i-1], s[j] = s[j], s[i-1]
	}
}

// PassShuffle draws the numbers that Shuffle would draw for n things.
func (r *Legacy) PassShuffle(n int) {
	for i := int32(n); i > 1; i-- {
		// One number is enough for IntN, but for the few highest ones, for which it may have to draw again.
		before := r.state
		if r.next(31) > math.MaxInt32-i {
			r.state = before
			r.IntN(i)
		}
	}
}
