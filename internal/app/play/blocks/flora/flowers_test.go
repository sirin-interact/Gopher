package flora

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestFlowersStandAsMeasured holds the shares of flowers and the size of their patches against 73728 places of each kind of land on the
// official server.
func TestFlowersStandAsMeasured(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("cherry_log") {
			return
		}
		x.r = rand.New(rand.NewPCG(1, 2))
		for feature, want := range map[string]map[string]float64{
			"flower_flower_forest": {"dandelion": .0052, "poppy": .0212, "allium": .061, "azure_bluet": .124, "red_tulip": .188, "orange_tulip": .214, "white_tulip": .182, "pink_tulip": .118, "oxeye_daisy": .061, "cornflower": .0205, "lily_of_the_valley": .0044},
			"flower_plain":         {"dandelion": .664, "poppy": .083, "azure_bluet": .082, "oxeye_daisy": .082, "cornflower": .083, "red_tulip": .0015, "orange_tulip": .0015, "white_tulip": .0015, "pink_tulip": .0015},
			"flower_meadow":        {"tall_grass": .015, "allium": .074, "poppy": .186, "azure_bluet": .286, "dandelion": .263, "cornflower": .139, "oxeye_daisy": .032, "short_grass": .006},
		} {
			bed := x.bed("minecraft:"+feature, nil)
			if bed == nil {
				t.Fatalf("no %s", feature)
			}
			kind := func(at geom.BlockPos) string { return plain(string(x.table.Data.BlockOf(bed(at, x.r)).Key)) }
			n, apart, shares := 0.0, map[int32]float64{}, map[string]float64{}
			for i := range int32(60000) {
				at := geom.BlockPos{X: i * 211, Y: 64 + i%3*50, Z: i % 977 * 103}
				here := kind(at)
				n++
				shares[here]++
				if feature != "flower_plain" && kind(at) != here {
					t.Fatalf("%s: two flowers at %v", feature, at)
				}
				for _, far := range []int32{1, 12, 48} {
					if kind(block.Add(at, 0, 0, far)) == here {
						apart[far]++
					}
				}
			}
			for name, share := range want {
				within := min(share/8+0.002, share/2)
				if feature == "flower_meadow" {
					within = 0.035 // measured at 240 far places only
				}
				if got := shares[name] / n; math.Abs(got-share) > within {
					t.Errorf("%s: %.4f %s, not %.4f", feature, got, name, share)
				}
			}
			if feature == "flower_flower_forest" && (apart[1] < .88*n || math.Abs(apart[12]/n-.35) > .05 || math.Abs(apart[48]/n-.15) > .03) {
				t.Errorf("alike in 1, 12 and 48 blocks: %v of %v", apart, n)
			}
		}
		// A few kinds share each part of a meadow.
		few, bed := 0, x.bed("minecraft:flower_meadow", nil)
		for spot := range int32(200) {
			var kinds []registry.ID
			for i := range int32(24 * 24) {
				if kind := x.table.Block(bed(geom.BlockPos{X: spot*592 + i%24, Y: 64, Z: spot*71 + i/24}, x.r)); !slices.Contains(kinds, kind) {
					kinds = append(kinds, kind)
				}
			}
			if len(kinds) <= 3 {
				few++
			}
		}
		if few < 170 {
			t.Errorf("only %d of 200 places have up to three kinds", few)
		}
	})
}
