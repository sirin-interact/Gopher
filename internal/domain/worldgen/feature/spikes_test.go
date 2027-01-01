package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const oneSpike = `{"type":"speleothem","base_block":"gold_block","pointed_block":"pointed_dripstone","replaceable_blocks":"stone"}`

func rockSpike(tb testing.TB) (*Facts, Feature) {
	tb.Helper()
	f := realFacts(tb)
	s, err := testBook(tb).Feature(json.RawMessage(oneSpike))
	if err != nil {
		tb.Fatal(err)
	}
	return f, s
}

// TestSpikeStands looks at many spikes on a floor: how high they are, what they stand on and what lies around.
func TestSpikeStands(t *testing.T) {
	f, s := rockSpike(t)
	gold, _ := f.Parse("minecraft:gold_block")
	tip, _ := f.Parse("minecraft:pointed_dripstone[thickness=tip]")
	frustum, _ := f.Parse("minecraft:pointed_dripstone[thickness=frustum]")
	tall, sides := 0, 0
	const many = 2000
	for seed := range int64(many) {
		a := flatArea(f, 60)
		if !s.Place(a, random.NewXoroshiro(seed), 8, 60, 8) || a.Get(8, 59, 8) != gold {
			t.Fatalf("seed %d: no spike on rock", seed)
		}
		switch b := a.Get(8, 60, 8); {
		case b == tip && a.IsAir(a.Get(8, 61, 8)):
		case b == frustum && a.Get(8, 61, 8) == tip:
			tall++
		default:
			t.Fatalf("seed %d: %s and %s", seed, f.Value(b, "vertical_direction"), f.Value(b, "thickness"))
		}
		for _, n := range around {
			if a.Get(8+n[0], 59, 8+n[2]) == gold {
				sides++
			}
		}
	}
	if tall < many*17/100 || tall > many*23/100 {
		t.Errorf("%d of %d spikes are two high, want a fifth", tall, many)
	}
	if sides < many*4*68/100 || sides > many*4*76/100 { // 70 of 100, and some are reached from another side
		t.Errorf("%d sides of %d turned", sides, many*4)
	}
}

// TestSpikeNeedsRock tries places without rock above or below, and with both.
func TestSpikeNeedsRock(t *testing.T) {
	f, s := rockSpike(t)
	if s.Place(flatArea(f, 60), random.NewXoroshiro(1), 8, 70, 8) {
		t.Error("a spike in the air")
	}
	glass, _ := f.Parse("minecraft:glass")
	a := flatArea(f, 60)
	a.Set(8, 59, 8, glass)
	if s.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Error("a spike on glass")
	}
	ways := map[string]int{}
	for seed := range int64(200) {
		a := flatArea(f, 60)
		stone := a.Get(8, 59, 8)
		a.Set(8, 61, 8, stone) // a gap of one block
		s.Place(a, random.NewXoroshiro(seed), 8, 60, 8)
		ways[f.Value(a.Get(8, 60, 8), "vertical_direction")]++
	}
	if ways["up"] < 70 || ways["down"] < 70 {
		t.Errorf("in a gap of one block they point %v", ways)
	}
}

// TestFitSpike fits rows of every length up to 6, on floors and below ceilings.
func TestFitSpike(t *testing.T) {
	f := realFacts(t)
	for _, way := range []string{"up", "down"} {
		tip, err := f.Parse("minecraft:pointed_dripstone[vertical_direction=" + way + "]")
		if err != nil {
			t.Fatal(err)
		}
		for length, want := range []string{"", "tip", "frustum tip", "base frustum tip", "base middle frustum tip", "base middle middle frustum tip"} {
			a, d := flatArea(f, 40), int32(1)
			if way == "down" {
				d = -1
			}
			for i := range int32(length) {
				a.Set(8, 60+i*d, 8, tip)
			}
			got := ""
			for i := range int32(length) {
				a.fitSpike(8, 60+i*d, 8)
			}
			for i := range int32(length) {
				if got += f.Value(a.Get(8, 60+i*d, 8), "thickness"); i < int32(length)-1 {
					got += " "
				}
			}
			if got != want {
				t.Errorf("%d blocks %s: %q, want %q", length, way, got, want)
			}
		}
	}
}

func BenchmarkSpike(b *testing.B) {
	f, s := rockSpike(b)
	a := flatArea(f, 60)
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		s.Place(a, r, 8, 60, 8)
	}
}
