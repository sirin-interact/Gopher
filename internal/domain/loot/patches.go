package loot

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// patched reads a choice that is the same every time at the same place, and alike at places that are close together.
func (p *parser) patched(n datafile.Node, kind string) stateSource {
	read := func(field string) (list []registry.State) {
		for _, one := range n.Field(field).List() {
			list = append(list, p.oneState(one))
		}
		if len(list) == 0 {
			n.Failf("want %s", field)
			list = make([]registry.State, 1)
		}
		return list
	}
	field := func(noise, scale string) Patches {
		octave := n.Field(noise).Field("base_octave", "firstOctave").IntOr(0)
		return Patches{uint64(n.Field("seed").IntOr(0)), n.Field(scale).FloatOr(1) * math.Exp2(float64(octave))}
	}
	local := field("noise", "scale")
	if kind == "minecraft:noise_threshold" {
		usual, low, high, limit, share := read("default_state")[0], read("low_states"), read("high_states"), n.Field("threshold").FloatOr(0), float32(n.Field("high_chance").FloatOr(0))
		return func(r enchant.Rand, _ World, at geom.BlockPos) (registry.State, bool) {
			switch {
			case local.At(at, 0) < limit:
				return low[r.IntN(len(low))], true
			case r.Float32() < share:
				return high[r.IntN(len(high))], true
			}
			return usual, true
		}
	}
	all := read("states")
	if kind == "minecraft:noise" {
		return func(_ enchant.Rand, _ World, at geom.BlockPos) (registry.State, bool) {
			return all[local.Pick(at, 0, len(all))], true
		}
	}
	slow, least, most := field("slow_noise", "slow_scale"), n.Field("variety"), n.Field("variety")
	if limits := least.List(); least.IsObject() {
		least, most = least.Field("min_inclusive"), most.Field("max_inclusive")
	} else if len(limits) == 2 {
		least, most = limits[0], limits[1]
	}
	few, many := int(least.Int()), int(most.Int())
	return func(_ enchant.Rand, _ World, at geom.BlockPos) (registry.State, bool) {
		return all[slow.Two(at, local, few, many, len(all))], true
	}
}

// Patches is a smooth random number for every place, seldom beyond 1 or -1. The game has such fields too, but how it makes them is written
// nowhere: our patches have the same size, and are not at the same places.
type Patches struct {
	Seed  uint64
	Scale float64
}

// Pick chooses one of n things. Those in the middle come most often.
func (f Patches) Pick(at geom.BlockPos, layer, n int) int {
	return min(max(int((f.At(at, layer)+1)/2*float64(n)), 0), n-1)
}

// Two chooses one of n things, of which each region has only a few kinds, with the finer patches local.
func (f Patches) Two(at geom.BlockPos, local Patches, least, most, n int) int {
	kinds := max(least, 1) + f.Pick(at, 0, max(most-least, 0)+1)
	return f.Pick(at, 1+local.Pick(at, 0, kinds), n)
}

// At mixes the slopes that the corners of a cube around a place have by chance.
func (f Patches) At(p geom.BlockPos, layer int) (sum float64) {
	const strength = 1.16
	x, y, z := float64(p.X)*f.Scale, float64(p.Y)*f.Scale, float64(p.Z)*f.Scale
	for half := range 2 { // the second grid is moved by half a cube, so that no grid shows
		s := float64(half) / 2
		fx, fy, fz := math.Floor(x+s), math.Floor(y+s), math.Floor(z+s)
		for corner := range 8 {
			cx, cy, cz := fx+float64(corner&1), fy+float64(corner>>1&1), fz+float64(corner>>2)
			dx, dy, dz := x+s-cx, y+s-cy, z+s-cz
			h := f.Seed + uint64(layer*2+half)
			for _, v := range [...]float64{cx, cy, cz} {
				h = (h ^ uint64(int64(v))) * 0x9e3779b97f4a7c15
				h ^= h >> 32
			}
			slope := func(shift int) float64 { return float64(h>>shift&1023)/511.5 - 1 }
			sum += fade(dx) * fade(dy) * fade(dz) * (slope(0)*dx + slope(10)*dy + slope(20)*dz)
		}
	}
	return sum * strength
}

// fade falls smoothly from 1 to 0 within one unit.
func fade(d float64) float64 {
	d = 1 - math.Abs(d)
	return d * d * d * (d*(d*6-15) + 10)
}
