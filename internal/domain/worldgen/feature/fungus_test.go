package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func fungusOf(tb testing.TB, hat, more string) Feature {
	tb.Helper()
	p, err := testBook(tb).Feature(json.RawMessage(`{"type":"huge_fungus","valid_base_block":{"id":"stone"},"stem_state":{"id":"gold_block"},"decor_state":{"id":"diamond_block"},
		"hat_state":{"id":"` + hat + `"},"replaceable_blocks":{"type":"matching_blocks","blocks":"oak_log"}` + more + `}`))
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

func TestFungusShape(t *testing.T) {
	f := realFacts(t)
	gold, hat := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:nether_wart_block")
	thick, doubled, vines := 0, 0, 0
	const many = 600
	for seed := range int64(many) {
		a := flatArea(f, 60)
		if !fungusOf(t, "nether_wart_block", "").Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
			t.Fatal("no fungus")
		}
		tall := int32(0)
		for a.Get(8, 60+tall, 8) == gold {
			tall++
		}
		if tall < 4 || tall > 26 || tall > 13 && tall%2 == 1 {
			t.Fatalf("a stem of %d", tall)
		}
		if tall > 13 {
			doubled++
		}
		if a.Get(9, 60, 8) == gold {
			thick++
		}
		for _, p := range a.ofBlock(hat) {
			if p[1] > 60+tall || max(p[0]-8, 8-p[0], p[2]-8, 8-p[2]) > 4 {
				t.Fatalf("a block of the hat at %v of a stem of %d", p, tall)
			}
		}
		for y := int32(60); y < 90; y++ {
			for i := range int32(81) {
				x, z := 4+i%9, 4+i/9
				if s := a.Get(x, y, z); f.Info(s).Block == f.Info(parse(t, f, "minecraft:weeping_vines")).Block {
					vines++
					if f.Value(s, "age") < "23" {
						t.Fatalf("a vine of age %s", f.Value(s, "age"))
					}
				}
			}
		}
	}
	// 6 of 100 are thick, and one of 12 is twice as tall, which 6 of 10 heights show.
	if thick < many*3/100 || thick > many*10/100 || doubled < many*2/100 || doubled > many*10/100 || vines < many {
		t.Errorf("%d thick, %d doubled, %d vines", thick, doubled, vines)
	}
}

func TestFungusPlace(t *testing.T) {
	f := realFacts(t)
	gold, log, wood := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:oak_log"), parse(t, f, "minecraft:oak_planks")
	grow := func(more string, y int32, prepare func(a *Area)) (*Area, bool) {
		a := flatArea(f, y)
		if prepare != nil {
			prepare(a)
		}
		a.Roof = 128
		return a, fungusOf(t, "emerald_block", more).Place(a, random.NewXoroshiro(5), 8, y, 8)
	}
	if _, ok := grow("", 60, func(a *Area) { a.Set(8, 59, 8, log) }); ok {
		t.Error("a fungus on the wrong ground")
	}
	// The place itself is taken whatever is there, further up only what the feature names.
	a, _ := grow("", 60, func(a *Area) { a.Set(8, 60, 8, wood); a.Set(8, 61, 8, log); a.Set(8, 62, 8, wood) })
	if a.Get(8, 60, 8) != gold || a.Get(8, 61, 8) != gold || a.Get(8, 62, 8) != wood || a.Get(8, 63, 8) != gold {
		t.Error("the stem does not go through what it should")
	}
	if _, ok := grow("", 126, nil); ok {
		t.Error("a fungus above the height of the land")
	}
	if _, ok := grow(`,"planted":true`, 126, nil); !ok {
		t.Error("a planted fungus minds the height of the land")
	}
}

func BenchmarkFungus(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"crimson_fungus"`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), 60)
	a.Set(8, 59, 8, parse(b, a.Facts, "minecraft:crimson_nylium"))
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		if !p.Place(a, r, 8, 60, 8) {
			b.Fatal("no fungus")
		}
		for y := 60 + 64; y < 90+64; y++ { // as it was before
			layer := a.Chunks[4].States[y<<8:][:256]
			for i := range layer {
				layer[i] = a.Air
			}
		}
	}
}
