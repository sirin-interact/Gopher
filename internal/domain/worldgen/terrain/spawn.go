package terrain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// wish is what a part of the climate should be at the spawn, in units of 1/10000. The end does not belong to it.
type wish struct {
	of        *density.Function
	low, high int64
}

// misses returns how far the climate at a place is from what it should be, squared.
func (w *wish) misses(x, z int32) int64 {
	d := int64(0)
	if v := int64(w.of.At(x, 0, z) * 10000); v >= w.high {
		d = v - w.high + 1
	} else if v < w.low {
		d = w.low - v
	}
	return d * d
}

// wishes reads lists of functions with the numbers that they should have. A place has to meet all of one list.
func (w *World) wishes() (all [][]wish, err error) {
	if len(w.spawn) == 0 {
		return nil, nil
	}
	var lists []map[string][2]float32
	if err := json.Unmarshal(w.spawn, &lists); err != nil {
		return nil, err
	}
	for _, l := range lists {
		var one []wish
		for name, span := range l {
			f, err := w.Builder.Function(json.RawMessage(strconv.Quote(name)))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if !f.IsFlat() { // not measured: at which height the game looks
				return nil, errors.New(name + " depends on the height")
			}
			one = append(one, wish{f, int64(span[0] * 10000), int64(span[1] * 10000)})
		}
		all = append(all, one)
	}
	return all, nil
}

// The search for the spawn first looks at rings that are 512 blocks apart around the middle of the world, and then at rings 32 blocks apart around
// the best place of those.
var spawnRings = [2]struct{ reach, step float64 }{{2048, 512}, {512, 32}}

// Origin returns the chunk around which the spawn of a new world has to be. Of all places that the search looks at it is in the one whose climate
// misses what the settings want by the least, and of those that miss it by as much the nearest to the middle of the world.
func (w *World) Origin() (x, z int32, err error) {
	lists, err := w.wishes()
	if err != nil {
		return 0, 0, fmt.Errorf("the place of the spawn: %w", err)
	}
	if len(lists) == 0 {
		return 0, 0, nil
	}
	misses := func(x, z int32) int64 {
		least := int64(math.MaxInt64)
		for _, l := range lists {
			sum := int64(0)
			for i := range l {
				sum += l[i].misses(x&^3, z&^3) // the climate is that of cells of four blocks
			}
			least = min(least, sum)
		}
		return least
	}
	square := func(x, z int32) int64 { return int64(x)*int64(x) + int64(z)*int64(z) }
	best := misses(0, 0)
	for _, rings := range spawnRings {
		mx, mz := x, z
		for r := rings.step; r <= rings.reach; r += rings.step {
			for turn := 0.0; turn <= 2*math.Pi; turn += rings.step / r {
				px, pz := mx+int32(random.Sine(turn)*r), mz+int32(random.Cosine(turn)*r)
				if d := misses(px, pz); d < best || d == best && square(px, pz) < square(x, z) {
					best, x, z = d, px, pz
				}
			}
		}
	}
	return x >> 4, z >> 4, nil
}
