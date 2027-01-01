package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestBlankSection asks for plain air where cave air stands: alone in its section it is seen as plain air, and with a stone in the same section as what it is.
func TestBlankSection(t *testing.T) {
	f := realFacts(t)
	b := testBook(t)
	plain, err := b.predicate(json.RawMessage(`{"type":"matching_blocks","blocks":"air"}`))
	if err != nil {
		t.Fatal(err)
	}
	other, err := b.predicate(json.RawMessage(`{"type":"not","predicate":{"type":"matching_blocks","blocks":"air","offset":[0,1,0]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ore := func(to string) Feature {
		o, err := b.Feature(json.RawMessage(`{"type":"scattered_ore","size":1,"discard_chance_on_air_exposure":0.0,"targets":[{"state":"` + to + `","target":{"predicate_type":"block_match","block":"air"}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	glass := parse(t, f, "minecraft:glass")
	for _, c := range []struct {
		name  string
		stone int32 // the height of a stone somewhere else, or 0
		alone bool
	}{{"alone", 0, true}, {"with a stone in the section below", 95, true}, {"with a stone in the same section", 111, false}} {
		a := flatArea(f, 60)
		a.Set(5, 100, 5, f.CaveAir)
		if c.stone != 0 {
			a.Set(9, c.stone, 9, parse(t, f, "minecraft:stone"))
		}
		if plain.test(a, 5, 100, 5) != c.alone || other.test(a, 5, 99, 5) == c.alone {
			t.Errorf("%s: cave air is seen as plain air: %v", c.name, !c.alone)
		}
		r := random.NewXoroshiro(1)
		for range 9 {
			ore("air").Place(a, r, 5, 100, 5)
		}
		if a.Get(5, 100, 5) != f.CaveAir {
			t.Errorf("%s: plain air took the place of cave air", c.name)
		}
		for range 9 {
			ore("glass").Place(a, r, 5, 100, 5)
		}
		if got := a.Get(5, 100, 5); (got == glass) != c.alone {
			t.Errorf("%s: there is %s", c.name, f.name(got))
		}
	}
}
