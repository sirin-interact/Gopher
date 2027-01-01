package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const plainCluster = `{"type":"speleothem_cluster","base_block":"gold_block","pointed_block":"pointed_dripstone","replaceable_blocks":"stone","radius":5,"height":4,
	"height_deviation":1,"density":1.0,"wetness":0.0,"speleothem_block_layer_thickness":2,"chance_of_speleothem_at_max_distance_from_center":1.0,
	"floor_to_ceiling_search_range":12,"max_distance_from_center_affecting_height_bias":8,"max_distance_from_edge_affecting_chance_of_speleothem":3,
	"max_stalagmite_stalactite_height_diff":1}`

func clusterOf(tb testing.TB, form string, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(form)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// hallOf returns an area with rock that has a hall with so much room above 60.
func hallOf(f *Facts, room int32) *Area {
	a := flatArea(f, 100)
	for x := int32(0); x < 16; x++ {
		for z := int32(0); z < 16; z++ {
			for y := range room {
				a.Set(x, 60+y, z, f.Air)
			}
		}
	}
	return a
}

func TestClusterFillsItsRoom(t *testing.T) {
	f := realFacts(t)
	c := clusterOf(t, plainCluster)
	gold, _ := f.Parse("minecraft:gold_block")
	for _, room := range []int32{1, 2, 3, 6} {
		met := 0
		for seed := range int64(20) {
			a := hallOf(f, room)
			if !c.Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
				t.Fatal("no cluster")
			}
			for x := int32(3); x <= 13; x++ {
				for z := int32(3); z <= 13; z++ {
					if a.Get(x, 59, z) != gold || a.Get(x, 58, z) != gold || a.Get(x, 57, z) == gold || a.Get(x, 60+room, z) != gold {
						t.Fatalf("room %d: the rock at %d %d did not turn two layers deep", room, x, z)
					}
					up, down := int32(0), int32(0)
					for y := range room {
						switch f.Value(a.Get(x, 60+y, z), "vertical_direction") {
						case "up":
							up++
						case "down":
							down++
						}
					}
					if d := up - down; up+down < room && (d > 1 || d < -1) {
						t.Errorf("room %d: %d blocks stand and %d hang", room, up, down)
					}
					if f.Value(a.Get(x, 60+max(up, 1)-1, z), "thickness") == "tip_merge" {
						if met++; up+down != room {
							t.Errorf("room %d: %d and %d blocks meet", room, up, down)
						}
					}
				}
			}
			if a.Get(2, 59, 8) == gold || a.Get(14, 59, 8) == gold {
				t.Error("the rock turned outside of the cluster")
			}
		}
		if room == 3 && met == 0 {
			t.Error("no two spikes met")
		}
	}
}

func TestClusterPools(t *testing.T) {
	f := realFacts(t)
	c := clusterOf(t, plainCluster, `"wetness":0.0`, `"wetness":1.0`, `"density":1.0`, `"density":0.0`)
	a := flatArea(f, 60)
	c.Place(a, random.NewXoroshiro(2), 8, 60, 8)
	water, _ := f.Parse("minecraft:water")
	for x := int32(3); x <= 13; x++ {
		for z := int32(3); z <= 13; z++ {
			if a.Get(x, 59, z) != water { // nothing has turned into rock at the side, as every place takes a pool
				t.Fatalf("no pool at %d %d", x, z)
			}
		}
	}
	// Ground of its own kind takes none.
	a = flatArea(f, 60)
	clusterOf(t, plainCluster, `"wetness":0.0`, `"wetness":1.0`, `"density":1.0`, `"density":0.0`, "gold_block", "stone").Place(a, random.NewXoroshiro(2), 8, 60, 8)
	if a.Get(8, 59, 8) == water {
		t.Error("a pool in rock of its own kind")
	}
}

func TestIciclesOnlyHang(t *testing.T) {
	f := realFacts(t)
	c := clusterOf(t, plainCluster, "pointed_dripstone", "icicle", `"radius":5`,
		`"radius":5,"placement_options":{"allow_water_placement":false,"base_block_transformer":"set_attached","placement_mode":"ceiling_only"}`)
	a := hallOf(f, 8)
	c.Place(a, random.NewXoroshiro(4), 8, 62, 8)
	hang := 0
	for x := int32(3); x <= 13; x++ {
		for z := int32(3); z <= 13; z++ {
			for y := int32(60); y < 68; y++ {
				s := a.Get(x, y, z)
				if f.Value(s, "vertical_direction") == "up" {
					t.Fatal("an icicle stands")
				}
				if f.Value(s, "vertical_direction") == "down" {
					hang++
					if held := y == 67; (f.Value(s, "attached") == "true") != held {
						t.Errorf("attached is %s at %d", f.Value(s, "attached"), y)
					}
				}
			}
		}
	}
	if hang == 0 {
		t.Error("no icicles")
	}
}

func BenchmarkCluster(b *testing.B) {
	f := realFacts(b)
	c := clusterOf(b, plainCluster)
	a := hallOf(f, 8)
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		c.Place(a, r, 8, 62, 8)
	}
}
