package worldgen

import (
	"math"
	"testing"
)

func generateSyntheticBiomeTable(n int, seed int64) []BiomeEntry {
	r := NewXoroshiro(seed)
	entries := make([]BiomeEntry, n)
	randInterval := func() ClimateInterval {
		a := r.NextFloat64()*2.0 - 1.0
		b := a + r.NextFloat64()*0.35
		return Interval(a, b)
	}
	for i := range n {
		entries[i] = BiomeEntry{
			Param: ClimateParam{
				Temperature:     randInterval(),
				Humidity:        randInterval(),
				Continentalness: randInterval(),
				Erosion:         randInterval(),
				Depth:           Interval(0, 0),
				Weirdness:       randInterval(),
				Offset:          QuantizeClimate(r.NextFloat64() * 0.1),
			},
			BiomeID: uint16(i + 1),
		}
	}
	return entries
}

func bruteForceBiome(entries []BiomeEntry, target ClimateTarget) (uint16, int64) {
	bestDist := int64(math.MaxInt64)
	var bestID uint16
	for i := range entries {
		d := entries[i].Param.DistanceSq(target)
		if d < bestDist {
			bestDist = d
			bestID = entries[i].BiomeID
		}
	}
	return bestID, bestDist
}

func TestBiomeRTreeExactNearestNeighbor(t *testing.T) {
	// Minecraft Overworld has ~7500 climate parameter entries; test 200 and 2000!
	for _, size := range []int{1, 6, 37, 250, 2000} {
		entries := generateSyntheticBiomeTable(size, int64(size*31+7))
		tree := BuildBiomeRTree(entries)
		if tree.NodeCount() < size {
			t.Fatalf("size %d: node count %d < %d", size, tree.NodeCount(), size)
		}

		r := NewXoroshiro(int64(size + 999))
		var hint int32 = -1
		for q := range 500 {
			target := NewClimateTarget(
				r.NextFloat64()*2.4-1.2,
				r.NextFloat64()*2.4-1.2,
				r.NextFloat64()*2.4-1.2,
				r.NextFloat64()*2.4-1.2,
				0,
				r.NextFloat64()*2.4-1.2,
			)
			got := tree.Search(target)
			gotHint, nextHint := tree.SearchWithHint(target, hint)
			hint = nextHint

			_, wantDist := bruteForceBiome(entries, target)

			// Verify both Search and SearchWithHint achieve the EXACT minimum squared distance!
			gotDist := entries[got-1].Param.DistanceSq(target)
			if gotDist != wantDist {
				t.Fatalf("size %d query %d: Search returned biome %d (dist=%d), want minDist=%d",
					size, q, got, gotDist, wantDist)
			}
			gotHintDist := entries[gotHint-1].Param.DistanceSq(target)
			if gotHintDist != wantDist {
				t.Fatalf("size %d query %d: SearchWithHint returned biome %d (dist=%d), want minDist=%d",
					size, q, gotHint, gotHintDist, wantDist)
			}
		}
	}

	// Empty tree safety
	empty := BuildBiomeRTree(nil)
	if id := empty.Search(NewClimateTarget(0, 0, 0, 0, 0, 0)); id != 0 {
		t.Fatalf("empty tree returned %d, want 0", id)
	}
}

func TestBiomeRTreeZeroAllocs(t *testing.T) {
	entries := generateSyntheticBiomeTable(2000, 12345)
	tree := BuildBiomeRTree(entries)
	target := NewClimateTarget(0.2, -0.3, 0.4, -0.1, 0.0, 0.5)
	var hint int32 = -1

	if a := testing.AllocsPerRun(500, func() {
		_ = tree.Search(target)
	}); a != 0 {
		t.Fatalf("Search allocated %.1f allocs/run", a)
	}
	if a := testing.AllocsPerRun(500, func() {
		_, hint = tree.SearchWithHint(target, hint)
	}); a != 0 {
		t.Fatalf("SearchWithHint allocated %.1f allocs/run", a)
	}
}

func BenchmarkBiomeBruteForce2000(b *testing.B) {
	entries := generateSyntheticBiomeTable(2000, 12345)
	target := NewClimateTarget(0.2, -0.3, 0.4, -0.1, 0.0, 0.5)
	var sink uint16
	b.ReportAllocs()
	for b.Loop() {
		id, _ := bruteForceBiome(entries, target)
		sink ^= id
	}
	_ = sink
}

func BenchmarkBiomeRTreeSearch2000(b *testing.B) {
	entries := generateSyntheticBiomeTable(2000, 12345)
	tree := BuildBiomeRTree(entries)
	target := NewClimateTarget(0.2, -0.3, 0.4, -0.1, 0.0, 0.5)
	var sink uint16
	b.ReportAllocs()
	for b.Loop() {
		sink ^= tree.Search(target)
	}
	_ = sink
}

func generateOverworldGridTable() []BiomeEntry {
	// Realistic Minecraft Overworld climate partition:
	// 5 temp × 5 humidity × 5 continentalness × 5 erosion × 12 weirdness = 7,500 tiled 6D cells.
	cuts5 := [6]float64{-1.0, -0.45, -0.15, 0.2, 0.55, 1.0}
	cuts12 := [13]float64{-1.0, -0.93, -0.76, -0.56, -0.4, -0.26, -0.05, 0.05, 0.26, 0.4, 0.56, 0.76, 1.0}
	entries := make([]BiomeEntry, 0, 7500)
	var id uint16 = 1
	for ti := range 5 {
		for hi := range 5 {
			for ci := range 5 {
				for ei := range 5 {
					for wi := range 12 {
						entries = append(entries, BiomeEntry{
							Param: ClimateParam{
								Temperature:     Interval(cuts5[ti], cuts5[ti+1]),
								Humidity:        Interval(cuts5[hi], cuts5[hi+1]),
								Continentalness: Interval(cuts5[ci], cuts5[ci+1]),
								Erosion:         Interval(cuts5[ei], cuts5[ei+1]),
								Depth:           Interval(0, 0),
								Weirdness:       Interval(cuts12[wi], cuts12[wi+1]),
								Offset:          0,
							},
							BiomeID: id,
						})
						id++
					}
				}
			}
		}
	}
	return entries
}

func BenchmarkBiomeOverworldBruteForce7500(b *testing.B) {
	entries := generateOverworldGridTable()
	target := NewClimateTarget(0.25, -0.3, 0.4, -0.1, 0.0, 0.5)
	var sink uint16
	b.ReportAllocs()
	for b.Loop() {
		id, _ := bruteForceBiome(entries, target)
		sink ^= id
	}
	_ = sink
}

func BenchmarkBiomeOverworldRTreeSearch7500(b *testing.B) {
	entries := generateOverworldGridTable()
	tree := BuildBiomeRTree(entries)
	target := NewClimateTarget(0.25, -0.3, 0.4, -0.1, 0.0, 0.5)
	var sink uint16
	b.ReportAllocs()
	for b.Loop() {
		sink ^= tree.Search(target)
	}
	_ = sink
}

func BenchmarkBiomeOverworldRTreeHint7500(b *testing.B) {
	entries := generateOverworldGridTable()
	tree := BuildBiomeRTree(entries)
	target := NewClimateTarget(0.25, -0.3, 0.4, -0.1, 0.0, 0.5)
	var hint int32 = -1
	var sink uint16
	b.ReportAllocs()
	for b.Loop() {
		var id uint16
		id, hint = tree.SearchWithHint(target, hint)
		sink ^= id
	}
	_ = sink
}

func BenchmarkBiomeRTreeSearchWithHint2000(b *testing.B) {
	entries := generateSyntheticBiomeTable(2000, 12345)
	tree := BuildBiomeRTree(entries)
	target := NewClimateTarget(0.2, -0.3, 0.4, -0.1, 0.0, 0.5)
	var hint int32 = -1
	var sink uint16
	b.ReportAllocs()
	for b.Loop() {
		var id uint16
		id, hint = tree.SearchWithHint(target, hint)
		sink ^= id
	}
	_ = sink
}

func TestBiomeRTreeOverlappingTieBreakParity(t *testing.T) {
	// Entry 0 (specific) overlaps Entry 1 (broad) — Search and SearchWithHint MUST agree!
	entries := []BiomeEntry{
		{Param: ClimateParam{Temperature: Interval(-0.5, 0.5), Humidity: Interval(-1, 1), Continentalness: Interval(-1, 1), Erosion: Interval(-1, 1), Depth: Interval(-1, 1), Weirdness: Interval(-1, 1)}, BiomeID: 10},
		{Param: ClimateParam{Temperature: Interval(-1.0, 1.0), Humidity: Interval(-1, 1), Continentalness: Interval(-1, 1), Erosion: Interval(-1, 1), Depth: Interval(-1, 1), Weirdness: Interval(-1, 1)}, BiomeID: 20},
	}
	tree := BuildBiomeRTree(entries)
	// First query hits entry 1 (biome 20) outside [-0.5, 0.5]
	id1, hint := tree.SearchWithHint(NewClimateTarget(0.8, 0, 0, 0, 0, 0), -1)
	if id1 != 20 {
		t.Fatalf("got %d, want 20", id1)
	}
	// Second query enters [-0.5, 0.5]: hint points to entry 1 (dist=0), MUST STILL pick entry 0 (biome 10)!
	id2, _ := tree.SearchWithHint(NewClimateTarget(0.0, 0, 0, 0, 0, 0), hint)
	if id2 != 10 {
		t.Fatalf("SearchWithHint broke tie-break on overlapping boxes: got %d, want 10", id2)
	}
}
