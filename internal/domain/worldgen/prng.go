// Package worldgen provides zero-allocation, deterministic pseudo-random
// number generators used by the clean-room world generation pipeline.
//
// The generators implemented here are derived purely from public
// mathematical specifications:
//
//   - Xoroshiro128++ (Blackman & Vigna) seeded through SplitMix64 /
//     Stafford13 finalizers (Steele, Lea & Flood).
//   - A positional (coordinate keyed) Xoroshiro variant using the classic
//     Minecraft block position hash.
//   - The legacy 48-bit linear congruential generator (Java Random shape).
//   - MD5 based positional/name hashing for stable per-name seeds.
//
// Every hot-path method is allocation free: state lives in flat value types
// and no scratch buffers, interfaces or global RNG state are touched.
package worldgen

import (
	"crypto/md5"
	"encoding/binary"
	"math/bits"
)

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

// MixStafford13 is the Stafford13 variant 13 finalizer used by SplitMix64.
// It is a bijective avalanche mixer: three multiply/rotate-xor rounds.
func MixStafford13(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// UpgradeSeed128 expands a single int64 seed into a pair of well distributed
// 64-bit lanes suitable for seeding a 128-bit state generator.
func UpgradeSeed128(seed int64) (lo, hi uint64) {
	l := uint64(seed) ^ silverRatio64
	h := l + goldenRatio64
	return MixStafford13(l), MixStafford13(h)
}

// Xoroshiro is a Xoroshiro128++ generator held entirely by value so that it
// can be copied, forked and stored in flat slices without allocation.
type Xoroshiro struct {
	Lo, Hi uint64
}

// NewXoroshiro seeds a generator from a single int64 seed.
func NewXoroshiro(seed int64) Xoroshiro {
	lo, hi := UpgradeSeed128(seed)
	return NewXoroshiro128(lo, hi)
}

// NewXoroshiro128 seeds a generator from an explicit 128-bit state. The all
// zero state is degenerate for Xoroshiro, so it is replaced by the golden /
// silver ratio pair.
func NewXoroshiro128(lo, hi uint64) Xoroshiro {
	if lo == 0 && hi == 0 {
		lo = goldenRatio64
		hi = silverRatio64
	}
	return Xoroshiro{Lo: lo, Hi: hi}
}

// NextUint64 advances the state once and returns the next 64-bit value.
func (r *Xoroshiro) NextUint64() uint64 {
	s0, s1 := r.Lo, r.Hi

	res := bits.RotateLeft64(s0+s1, 17) + s0

	s1 ^= s0
	r.Lo = bits.RotateLeft64(s0, 49) ^ s1 ^ (s1 << 21)
	r.Hi = bits.RotateLeft64(s1, 28)

	return res
}

// NextBits returns the top n bits of the next value.
func (r *Xoroshiro) NextBits(n uint) uint64 {
	return r.NextUint64() >> (64 - n)
}

// NextInt32 returns the low 32 bits of the next value.
func (r *Xoroshiro) NextInt32() int32 {
	return int32(r.NextUint64())
}

// NextIntN returns a uniformly distributed value in [0, bound) using an
// unsigned 64-bit Lemire style multiply with a rejection tail.
func (r *Xoroshiro) NextIntN(bound int32) int32 {
	if bound <= 0 {
		panic("worldgen: bound must be positive")
	}

	b := uint64(bound)
	m := uint64(uint32(r.NextUint64())) * b
	lo := uint32(m)
	if lo < uint32(bound) {
		thresh := uint32(-bound) % uint32(bound)
		for lo < thresh {
			m = uint64(uint32(r.NextUint64())) * b
			lo = uint32(m)
		}
	}
	return int32(m >> 32)
}

// NextFloat64 returns a float64 uniformly distributed in [0, 1).
func (r *Xoroshiro) NextFloat64() float64 {
	return float64(r.NextBits(53)) * 0x1p-53
}

// NextFloat32 returns a float32 uniformly distributed in [0, 1).
func (r *Xoroshiro) NextFloat32() float32 {
	return float32(r.NextBits(24)) * 0x1p-24
}

// NextBool returns a single unbiased bit.
func (r *Xoroshiro) NextBool() bool {
	return (r.NextUint64() & 1) != 0
}

// Skip advances the stream count times without retaining any values.
func (r *Xoroshiro) Skip(count int) {
	lo, hi := r.Lo, r.Hi
	for i := count; i > 0; i-- {
		s0, s1 := lo, hi
		s1 ^= s0
		lo = bits.RotateLeft64(s0, 49) ^ s1 ^ (s1 << 21)
		hi = bits.RotateLeft64(s1, 28)
	}
	r.Lo, r.Hi = lo, hi
}

// Fork derives an independent child generator from the current state.
func (r *Xoroshiro) Fork() Xoroshiro {
	return NewXoroshiro128(r.NextUint64(), r.NextUint64())
}

// ForkPositional derives a positional generator whose per-coordinate streams
// are keyed off the current state.
func (r *Xoroshiro) ForkPositional() PositionalXoroshiro {
	return PositionalXoroshiro{Lo: r.NextUint64(), Hi: r.NextUint64()}
}

// PositionalXoroshiro is a coordinate keyed generator: every (x, y, z) triple
// maps to its own deterministic stream while remaining position independent
// and chunk-load safe.
type PositionalXoroshiro struct {
	Lo, Hi uint64
}

// BlockPosHash is the classic Minecraft block position hash.
func BlockPosHash(x, y, z int32) int64 {
	i := int64(x*3129871) ^ (int64(z) * 116129781) ^ int64(y)
	i = i*i*42317861 + i*11
	return i >> 16
}

// At returns the generator stream for the given block position.
func (p PositionalXoroshiro) At(x, y, z int32) Xoroshiro {
	return NewXoroshiro128(uint64(BlockPosHash(x, y, z))^p.Lo, p.Hi)
}

// FromHashOf returns a generator stream keyed by the MD5 digest of name.
// Names up to 128 bytes are hashed straight out of a stack buffer so the call
// performs no heap allocation.
func (p PositionalXoroshiro) FromHashOf(name string) Xoroshiro {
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

	return NewXoroshiro128(md5Lo^p.Lo, md5Hi^p.Hi)
}

// LegacyLCG is the classic 48-bit linear congruential generator. It exists for
// reproducing legacy world layouts bit-for-bit.
type LegacyLCG struct {
	state uint64
}

// NewLegacyLCG seeds the legacy generator.
func NewLegacyLCG(seed int64) LegacyLCG {
	return LegacyLCG{state: (uint64(seed) ^ legacyMultiplier) & legacyMask}
}

// NextBits advances the state and returns the top n bits as an int32.
func (r *LegacyLCG) NextBits(n uint) int32 {
	r.state = (r.state*legacyMultiplier + legacyIncrement) & legacyMask
	return int32(r.state >> (48 - n))
}

// NextInt32 returns the next full 32-bit value.
func (r *LegacyLCG) NextInt32() int32 {
	return r.NextBits(32)
}

// NextIntN returns a uniformly distributed value in [0, bound).
func (r *LegacyLCG) NextIntN(bound int32) int32 {
	if bound <= 0 {
		panic("worldgen: bound must be positive")
	}

	if bound&(bound-1) == 0 {
		return int32((int64(bound) * int64(r.NextBits(31))) >> 31)
	}

	var bits31, val int32
	for {
		bits31 = r.NextBits(31)
		val = bits31 % bound
		if bits31-val+(bound-1) >= 0 {
			return val
		}
	}
}

// NextInt64 combines two 32-bit draws into a full 64-bit value.
func (r *LegacyLCG) NextInt64() int64 {
	return (int64(r.NextBits(32)) << 32) + int64(r.NextBits(32))
}

// NextFloat64 returns a float64 uniformly distributed in [0, 1).
func (r *LegacyLCG) NextFloat64() float64 {
	return float64((int64(r.NextBits(26))<<27)+int64(r.NextBits(27))) * 0x1p-53
}

// Skip advances the state count times.
func (r *LegacyLCG) Skip(count int) {
	s := r.state
	for i := count; i > 0; i-- {
		s = (s*legacyMultiplier + legacyIncrement) & legacyMask
	}
	r.state = s
}
