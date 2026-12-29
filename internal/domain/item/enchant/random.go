package enchant

import "math"

// Seeded is the generator that documents java.util.Random. Enchanting tables use it, so that a seed keeps its offers.
type Seeded struct{ state uint64 }

const (
	multiplier = 0x5DEECE66D
	increment  = 0xB
	stateMask  = 1<<48 - 1
)

func NewSeeded(seed int64) *Seeded { return &Seeded{(uint64(seed) ^ multiplier) & stateMask} }

func (r *Seeded) next(bits uint) int32 {
	r.state = (r.state*multiplier + increment) & stateMask
	return int32(uint32(r.state >> (48 - bits)))
}

func (r *Seeded) IntN(n int) int {
	if n > math.MaxInt32 { // which Java has no numbers for
		return int((uint64(uint32(r.next(32)))<<32 | uint64(uint32(r.next(32)))) % uint64(n))
	}
	bound := int32(n)
	if bound <= 1 {
		if bound == 1 {
			r.next(31)
		}
		return 0
	}
	if bound&(bound-1) == 0 {
		return int(int64(bound) * int64(r.next(31)) >> 31)
	}
	for {
		bits := r.next(31)
		if v := bits % bound; bits-v+(bound-1) >= 0 {
			return int(v)
		}
	}
}

func (r *Seeded) Float32() float32 { return float32(r.next(24)) / (1 << 24) }
