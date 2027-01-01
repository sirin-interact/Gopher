package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func columnsOf(tb testing.TB, count, far, wide, tall string) Feature {
	tb.Helper()
	c, err := testBook(tb).Feature(json.RawMessage(`{"type":"stepped_column_cluster","block":{"id":"gold_block"},"can_replace":{"type":"any_of","predicates":[
		{"type":"matching_block_tag","tag":"minecraft:air"},{"type":"all_of","predicates":[{"type":"matching_blocks","blocks":"lava"},
		{"type":"height_range","min_inclusive":{"above_bottom":0},"max_inclusive":{"relative_to_sea_level":0}}]}]},"cannot_place_on":["bedrock","lava"],
		"continue_through":{"type":"matching_blocks","blocks":"oak_log"},"cluster_reach":` + far + `,"column_count":` + count + `,"column_reach":` + wide + `,"height":` + tall + `}`))
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func TestColumnSteps(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	a := flatArea(f, 60)
	if !columnsOf(t, "1", "0", "3", "8").Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Fatal("no columns")
	}
	for dx := int32(-4); dx <= 4; dx++ {
		for dz := int32(-4); dz <= 4; dz++ {
			want := int32(0) // also in the middle, where nothing is looked for
			if away := max(dx, -dx) + max(dz, -dz); away > 0 && max(dx, -dx, dz, -dz) <= 3 {
				want = 9 - away/2
			}
			got := int32(0)
			for a.Get(8+dx, 60+got, 8+dz) == gold {
				got++
			}
			if got != want {
				t.Errorf("%d blocks at %d %d, want %d", got, dx, dz, want)
			}
		}
	}
}

func TestColumnGround(t *testing.T) {
	f := realFacts(t)
	gold, stone, log, bedrock, lava := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:oak_log"), parse(t, f, "minecraft:bedrock"), parse(t, f, "minecraft:lava")
	// The cells two blocks to the east of the middle take two steps and get 8 blocks.
	for name, c := range map[string]struct {
		prepare func(a *Area)
		y       [2]int32 // the lowest and the highest block, or nothing
		more    int32    // blocks of another kind in between
	}{
		"flat":              {func(*Area) {}, [2]int32{60, 67}, 0},
		"one down":          {func(a *Area) { a.Set(10, 59, 8, a.Air) }, [2]int32{59, 66}, 0},
		"two down":          {func(a *Area) { a.Set(10, 59, 8, a.Air); a.Set(10, 58, 8, a.Air) }, [2]int32{}, 0},
		"one up":            {func(a *Area) { a.Set(10, 60, 8, stone) }, [2]int32{61, 68}, 0},
		"two up":            {func(a *Area) { a.Set(10, 60, 8, stone); a.Set(10, 61, 8, stone) }, [2]int32{}, 0},
		"ground of bedrock": {func(a *Area) { a.Set(10, 59, 8, bedrock) }, [2]int32{}, 0},
		"bedrock in front":  {func(a *Area) { a.Set(10, 60, 8, bedrock) }, [2]int32{}, 0},
		"a ceiling":         {func(a *Area) { a.Set(10, 64, 8, stone) }, [2]int32{60, 63}, 0},
		"through a log":     {func(a *Area) { a.Set(10, 64, 8, log) }, [2]int32{60, 67}, 1},
		"lava in the way":   {func(a *Area) { a.Set(10, 64, 8, lava) }, [2]int32{60, 67}, 0},
		"lava above the sea": {func(a *Area) {
			a.Set(10, 64, 8, lava)
			a.SeaLevel = 63
		}, [2]int32{60, 63}, 0},
	} {
		a := flatArea(f, 60)
		a.SeaLevel = 64
		c.prepare(a)
		columnsOf(t, "1", "0", "2", "8").Place(a, random.NewXoroshiro(1), 8, 60, 8)
		low, high, n := int32(0), int32(0), int32(0)
		for y := int32(50); y < 80; y++ {
			if a.Get(10, y, 8) == gold {
				if high = y; low == 0 {
					low = y
				}
				n++
			}
		}
		if low != c.y[0] || high != c.y[1] || n > 0 && n != high-low+1-c.more {
			t.Errorf("%s: %d blocks from %d to %d, want %v", name, n, low, high, c.y)
		}
	}
}

func TestColumnStart(t *testing.T) {
	f := realFacts(t)
	for _, y := range []int32{59, 61, -64, -65, 319, 320} {
		s := &spy{Source: random.NewXoroshiro(1)}
		eventLog = nil
		if columnsOf(t, "5", "4", "2", "8").Place(flatArea(f, 60), s, 8, y, 8) || len(eventLog) > 0 {
			t.Errorf("columns from %d", y)
		}
	}
}

func BenchmarkBasaltColumns(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"large_basalt_columns"`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), 60)
	a.SeaLevel = 32
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		if !p.Place(a, r, 8, 60, 8) {
			b.Fatal("no columns")
		}
		for _, c := range a.Chunks { // as it was before
			layers := c.States[(60+64)<<8 : (72+64)<<8]
			for i := range layers {
				layers[i] = a.Air
			}
		}
	}
}
