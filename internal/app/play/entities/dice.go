package entities

import "math"

// dice are the random numbers of one being, so that they do not depend on the worker that runs it.
type dice uint64

func (d *dice) next() uint64 {
	*d += 0x9E3779B97F4A7C15
	x := uint64(*d)
	x = (x ^ x>>30) * 0xBF58476D1CE4E5B9
	x = (x ^ x>>27) * 0x94D049BB133111EB
	return x ^ x>>31
}

// below returns a number from 0 to less than n, which has to be positive.
func (d *dice) below(n int32) int32 { return int32(d.next() >> 32 * uint64(n) >> 32) }

// share returns a number from 0 to less than 1.
func (d *dice) share() float64 { return float64(d.next()>>11) / (1 << 53) }

// normal returns a number of the normal distribution with a mean of 0 and a deviation of 1.
func (d *dice) normal() float64 {
	return math.Sqrt(-2*math.Log(1-d.share())) * math.Cos(2*math.Pi*d.share())
}

// spread returns a number from -most to most.
func (d *dice) spread(most int32) int32 { return d.below(2*most+1) - most }

// nearby is like spread, but rather close to 0.
func (d *dice) nearby(most int32) int32 { return d.below(most+1) - d.below(most+1) }
