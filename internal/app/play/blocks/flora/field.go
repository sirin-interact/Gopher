package flora

import (
	"math"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/loot"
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
			return func(at geom.BlockPos, _ *rand.Rand) registry.State { return all[local.Pick(at, 0, len(all))] }
		}
	case "dual_noise", "dual_noise_provider":
		slow, limits := fieldOf(c, "slow_noise", "slow_scale"), several(c["variety"])
		if len(all) > 0 && len(limits) == 2 {
			least, most := whole(limits[0], 1), whole(limits[1], 1)
			return func(at geom.BlockPos, _ *rand.Rand) registry.State { // a few kinds for the region, and one of them for the place
				return all[slow.Two(at, local, int(least), int(most), len(all))]
			}
		}
	case "noise_threshold", "noise_threshold_provider":
		usual, low, high := f.provider(c["default_state"]), f.each(c["low_states"]), f.each(c["high_states"])
		limit, share := real(c["threshold"]), real(c["high_chance"])
		if len(usual) > 0 && len(low) > 0 && len(high) > 0 {
			return func(at geom.BlockPos, r *rand.Rand) registry.State {
				switch {
				case local.At(at, 0) < limit:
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

func fieldOf(c node, noise, scale string) loot.Patches {
	n, _ := c[noise].(node)
	octave := n["firstOctave"]
	if octave == nil {
		octave = n["base_octave"]
	}
	return loot.Patches{Seed: uint64(whole(c["seed"], 0)), Scale: real(c[scale]) * math.Exp2(float64(whole(octave, 0)))}
}
