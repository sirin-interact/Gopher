package flora

import (
	"math"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// bed tells which flower grows at a place, the same one each time in some biomes.
type bed func(at geom.BlockPos, r *rand.Rand) registry.State

// bedOf reads what a feature plants.
func (f *Flora) bedOf(v any) bed {
	kind, c := about(v)
	if name, ok := v.(string); ok {
		kind, c = about(f.doc(name, "block_state_provider"))
	}
	all := f.each(c["states"])
	local := fieldOf(c, "noise", "scale")
	switch kind {
	case "noise", "noise_provider":
		if len(all) > 0 {
			return func(at geom.BlockPos, _ *rand.Rand) registry.State { return all[local.pick(at, 0, len(all))] }
		}
	case "dual_noise", "dual_noise_provider":
		slow, limits := fieldOf(c, "slow_noise", "slow_scale"), several(c["variety"])
		if len(all) > 0 && len(limits) == 2 {
			least, most := whole(limits[0], 1), whole(limits[1], 1)
			return func(at geom.BlockPos, _ *rand.Rand) registry.State { // a few kinds for the region, and one of them for the place
				kinds := int(max(least, 1)) + slow.pick(at, 0, int(max(most-least, 0))+1)
				return all[slow.pick(at, 1+local.pick(at, 0, kinds), len(all))]
			}
		}
	case "noise_threshold", "noise_threshold_provider":
		usual, low, high := f.provider(c["default_state"]), f.each(c["low_states"]), f.each(c["high_states"])
		limit, share := real(c["threshold"]), real(c["high_chance"])
		if len(usual) > 0 && len(low) > 0 && len(high) > 0 {
			return func(at geom.BlockPos, r *rand.Rand) registry.State {
				switch {
				case local.at(at, 0) < limit:
					return low[r.IntN(len(low))]
				case r.Float64() < share:
					return high[r.IntN(len(high))]
				}
				return usual[0]
			}
		}
	}
	list := f.provider(v)
	if len(list) == 0 {
		return nil
	}
	return func(_ geom.BlockPos, r *rand.Rand) registry.State { return list[r.IntN(len(list))] }
}

func (f *Flora) each(v any) (list []registry.State) {
	if v != nil {
		for _, one := range several(v) {
			list = append(list, f.provider(one)...)
		}
	}
	return list
}

// field is a smooth random number for every place, seldom beyond 1 or -1. The game has such fields too, but how it makes them is written
// nowhere: our flowers stand in patches of the same size, not at the same places.
type field struct {
	seed  uint64
	scale float64
}

func fieldOf(c node, noise, scale string) field {
	n, _ := c[noise].(node)
	octave := n["firstOctave"]
	if octave == nil {
		octave = n["base_octave"]
	}
	return field{uint64(whole(c["seed"], 0)), real(c[scale]) * math.Exp2(float64(whole(octave, 0)))}
}

// pick chooses one of n things. Those in the middle come most often.
func (f field) pick(at geom.BlockPos, layer, n int) int {
	return min(max(int((f.at(at, layer)+1)/2*float64(n)), 0), n-1)
}

// at mixes the slopes that the corners of a cube around a place have by chance.
func (f field) at(p geom.BlockPos, layer int) (sum float64) {
	const strength = 1.16
	x, y, z := float64(p.X)*f.scale, float64(p.Y)*f.scale, float64(p.Z)*f.scale
	for half := range 2 { // the second grid is moved by half a cube, so that no grid shows
		s := float64(half) / 2
		fx, fy, fz := math.Floor(x+s), math.Floor(y+s), math.Floor(z+s)
		for corner := range 8 {
			cx, cy, cz := fx+float64(corner&1), fy+float64(corner>>1&1), fz+float64(corner>>2)
			dx, dy, dz := x+s-cx, y+s-cy, z+s-cz
			h := f.seed + uint64(layer*2+half)
			for _, v := range [...]float64{cx, cy, cz} {
				h = (h ^ uint64(int64(v))) * 0x9e3779b97f4a7c15
				h ^= h >> 32
			}
			slope := func(shift int) float64 { return float64(h>>shift&1023)/511.5 - 1 }
			sum += near(dx) * near(dy) * near(dz) * (slope(0)*dx + slope(10)*dy + slope(20)*dz)
		}
	}
	return sum * strength
}

// near falls smoothly from 1 to 0 within one unit.
func near(d float64) float64 {
	d = 1 - math.Abs(d)
	return d * d * d * (d*(d*6-15) + 10)
}
