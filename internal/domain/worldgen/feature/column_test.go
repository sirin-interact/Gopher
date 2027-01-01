package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestColumnRoom grows columns of two and three blocks towards a ceiling.
func TestColumnRoom(t *testing.T) {
	f := realFacts(t)
	stone := parse(t, f, "minecraft:stone")
	letters := map[State]string{f.Air: ".", stone: "#", parse(t, f, "minecraft:gold_block"): "G", parse(t, f, "minecraft:emerald_block"): "E"}
	for _, c := range []struct {
		way, tip string
		start    int32
		want     string // from the start on
		worked   bool
	}{
		{"up", "false", 60, "GGEEE.", true},
		{"up", "true", 64, "GGEEE.#", true}, // the ceiling begins at 70
		{"up", "true", 65, "GEEE.#", true},
		{"up", "false", 66, "GGE.#", true}, // the block below a ceiling stays free
		{"up", "true", 66, "EEE.#", true},
		{"up", "false", 69, ".#", true},
		{"up", "true", 75, "#####", true}, // the cell behind the start is not free
		{"down", "false", 61, "G.#", true},
		{"down", "true", 62, "EE.#", true},
		{"up", "false", 79, "GGEEE.", true}, // the block at the start is taken whatever it is
		{"up", "true", 317, "GGE", true},    // blocks above the world are not put anywhere
		{"east", "false", 62, "GGEEE.", true},
	} {
		for _, all := range []string{`"height":2`, `"height":0`} {
			p, err := testBook(t).Feature(json.RawMessage(`{"type":"block_column","direction":"` + c.way + `","prioritize_tip":` + c.tip + `,
				"allowed_placement":{"type":"matching_block_tag","tag":"minecraft:air"},"layers":[{` + all + `,"provider":{"id":"gold_block"}},
				{` + strings.ReplaceAll(all, "2", "3") + `,"provider":{"id":"emerald_block"}}]}`))
			if err != nil {
				t.Fatal(err)
			}
			a := flatArea(f, 60)
			for y := int32(70); y < 80; y++ {
				a.Set(8, y, 8, stone)
			}
			before := a.Get(8, c.start, 8)
			worked := p.Place(a, random.NewXoroshiro(1), 8, c.start, 8)
			if all != `"height":2` {
				if worked || a.Get(8, c.start, 8) != before {
					t.Errorf("%s from %d: a column of no blocks", c.way, c.start)
				}
				continue
			}
			got, step := "", sideOf[c.way]
			for i := range int32(len(c.want)) {
				got += letters[a.Get(8+i*step[0], c.start+i*step[1], 8+i*step[2])]
			}
			if got != c.want || worked != c.worked {
				t.Errorf("%s from %d, tip %s: %s %v, want %s", c.way, c.start, c.tip, got, worked, c.want)
			}
		}
	}
}

// TestColumnNumbers sees that all heights are drawn before the first block, and a number for each block.
func TestColumnNumbers(t *testing.T) {
	p := testPlaced(t, `{"feature":{"type":"block_column","direction":"up","prioritize_tip":true,"allowed_placement":{"type":"true"},"layers":[
		{"height":{"type":"uniform","min_inclusive":2,"max_inclusive":3},"provider":{"id":"gold_block"}},
		{"height":{"type":"uniform","min_inclusive":2,"max_inclusive":2},"provider":{"type":"randomized_int","property":"age",
			"source":{"id":"wheat","properties":{"age":"0"}},"values":{"type":"uniform","min_inclusive":0,"max_inclusive":7}}}]},"placement":[]}`)
	p.Place(flatArea(realFacts(t), 60), &spy{Source: random.NewXoroshiro(7)}, 8, 60, 8)
	if len(eventLog) != 4 {
		t.Errorf("%d numbers for two layers and two drawn blocks", len(eventLog))
	}
}

func BenchmarkColumn(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"twisting_vines"`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), 60)
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for i := int32(0); b.Loop(); i++ {
		p.Place(a, r, i&15, 60+i>>4&63, i>>10&15)
	}
}
