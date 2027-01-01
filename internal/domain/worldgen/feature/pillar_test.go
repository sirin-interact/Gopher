package feature

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const pillarOf = `{"type":"single_block_pillar","block":{"id":"gold_block"},"can_replace":{"type":"matching_block_tag","tag":"minecraft:air"},
	"cap_feature":{"feature":{"type":"simple_block","to_place":{"id":"emerald_block"}},"placement":[]},`

func TestPillar(t *testing.T) {
	f := realFacts(t)
	gold, green, stone := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:emerald_block"), parse(t, f, "minecraft:stone")
	for _, c := range []struct {
		more   string
		start  int32
		blocks int   // without the one below the cap
		end    int32 // where the cap is
	}{
		{`"direction":"down"`, 70, 10, 60},
		{`"direction":"up"`, 70, 9, 79}, // the ceiling begins at 80
		{`"direction":"down","chance_to_continue":0.0}`, 70, 0, 71},
		{`"direction":"down"`, 50, 0, 51}, // no room: the cap comes before the start
		{`"direction":"up"`, 300, 19, 319},
	} {
		a := flatArea(f, 60)
		for y := int32(80); y < 90; y++ {
			a.Set(8, y, 8, stone)
		}
		raw := pillarOf + c.more
		if raw[len(raw)-1] != '}' {
			raw += "}"
		}
		p, err := testBook(t).Feature(json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !p.Place(a, random.NewXoroshiro(1), 8, c.start, 8) {
			t.Errorf("%s from %d: says no", c.more, c.start)
		}
		if n := len(a.ofBlock(gold)); n != c.blocks || a.Get(8, c.end, 8) != green {
			t.Errorf("%s from %d: %d blocks, the cap is not at %d", c.more, c.start, n, c.end)
		}
	}
	if _, err := testBook(t).Feature(json.RawMessage(pillarOf + `"direction":"east"}`)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a pillar to the side: %v", err)
	}
}

func TestPatchySquare(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	for _, c := range []struct {
		raw   string
		start int32
		y     int32
	}{{"3", 62, 60}, {"3", 70, 67}, {"0", 70, 69}, {"3", 50, 50}} {
		p, err := testBook(t).Feature(json.RawMessage(`{"type":"projected_random_patchy_square","block":{"id":"gold_block"},"max_projection_height":` + c.raw + `,
			"project_through":{"type":"matching_block_tag","tag":"minecraft:air"},"size":3}`))
		if err != nil {
			t.Fatal(err)
		}
		filled := map[[2]int32]int{}
		for seed := range int64(400) {
			a := flatArea(f, 60)
			p.Place(a, random.NewXoroshiro(seed), 8, c.start, 8)
			for _, q := range a.ofBlock(gold) {
				if q[1] != c.y {
					t.Fatalf("from %d a block at %d, want %d", c.start, q[1], c.y)
				}
				filled[[2]int32{q[0] - 8, q[2] - 8}]++
			}
		}
		if len(filled) != 49 || filled[[2]int32{0, 3}] != 400 || filled[[2]int32{3, 3}] > 70 || filled[[2]int32{-2, 1}] < 280 {
			t.Errorf("%d cells, %d times in a corner", len(filled), filled[[2]int32{3, 3}])
		}
	}
}

func BenchmarkBasaltPillar(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"basalt_pillar"`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), 60)
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		p.Place(a, r, 8, 90, 8)
		for y := int32(59); y <= 91; y++ { // as it was before
			for i := range int32(64) {
				if x, z := 4+i&7, 4+i>>3; y > 59 {
					a.Set(x, y, z, a.Air)
				}
			}
		}
	}
}
