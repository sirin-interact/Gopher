package feature

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// paints are 64 kinds of blocks as the labs of the oracle list them (KINDS in pale_flowerlib.py).
func paints(tb testing.TB, f *Facts) (names string, all []State) {
	tb.Helper()
	var l []string
	for _, kind := range []string{"concrete", "wool", "terracotta", "stained_glass"} {
		for _, c := range strings.Fields("white orange magenta light_blue yellow lime pink gray light_gray cyan purple blue brown green red black") {
			n := "minecraft:" + c + "_" + kind
			l = append(l, `"`+n+`"`)
			all = append(all, parse(tb, f, n))
		}
	}
	return "[" + strings.Join(l, ",") + "]", all
}

func fieldProvider(tb testing.TB, raw string) provider {
	tb.Helper()
	p, err := testBook(tb).provider(json.RawMessage(raw))
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

const usualNoise = `{"base_amplitude":0.955388882960065,"base_octave":0}`

// TestPatchedField asks for the entries that the game chose at some places of the lab flower3a.
func TestPatchedField(t *testing.T) {
	f := realFacts(t)
	names, all := paints(t, f)
	form := func(variety string, slow, fast, amplitude float64) string {
		return fmt.Sprintf(`{"type":"dual_noise","noise":%s,"scale":%v,"seed":2345,"slow_noise":{"base_amplitude":%v,"base_octave":0},"slow_scale":%v,"states":%s,"variety":%s}`, usualNoise, fast, amplitude, slow, names, variety)
	}
	for raw, places := range map[string][][4]int32{
		form("[1,1]", 0.2, 0.05, 0.955388882960065): {{69, 89, 0, 41}, {111, 91, 92, 33}, {91, 94, 20, 35}, {145, 96, 107, 47}, {14, 99, 47, 44}, {74, 101, 129, 43}, {75, 104, 67, 40}, {150, 106, 158, 32}},
		form("[3,3]", 0.05, 0.3, 0.955388882960065): {{157, 146, 0, 36}, {59, 148, 90, 47}, {75, 151, 19, 25}, {52, 153, 100, 49}, {53, 156, 35, 25}, {53, 158, 119, 25}, {128, 161, 58, 33}, {113, 163, 158, 35}},
		form("[1,3]", 0.05, 0.3, 3):                 {{10, 260, 1, 56}, {13, 262, 92, 13}, {19, 265, 20, 39}, {75, 267, 108, 30}, {12, 270, 47, 7}, {37, 272, 129, 6}, {38, 275, 62, 25}, {38, 277, 159, 0}},
	} {
		p := fieldProvider(t, raw)
		for _, q := range places {
			if s, ok := p.at(nil, nil, q[0], q[1], q[2]); !ok || s != all[q[3]] {
				t.Errorf("%.60s at %v: %s, want %s", raw, q[:3], f.Data.AppendState(nil, registry.State(s)), f.Data.AppendState(nil, registry.State(all[q[3]])))
			}
		}
		if n := testing.AllocsPerRun(100, func() { p.at(nil, nil, 5, 70, -9) }); n != 0 {
			t.Errorf("%v allocations", n)
		}
	}
}

func TestFieldEntry(t *testing.T) {
	for _, c := range []struct {
		v    float32
		n, i int
	}{{-3, 11, 0}, {-1, 11, 0}, {-0.82, 11, 0}, {-0.81, 11, 1}, {0, 2, 1}, {-0.001, 2, 0}, {0.818, 11, 9}, {0.8182, 11, 10}, {1, 11, 10}, {4, 11, 10}, {4, 20000, 19998}} {
		if i := listed(c.v, c.n); i != c.i {
			t.Errorf("a noise of %v is entry %d of %d, want %d", c.v, i, c.n, c.i)
		}
	}
}

// TestSparseField counts what grows where the noise is low and where it is not, and the numbers that are drawn.
func TestSparseField(t *testing.T) {
	p := fieldProvider(t, `{"type":"noise_threshold","default_state":"stone","high_chance":0.25,"high_states":["gold_block","iron_block"],"low_states":["dirt"],"noise":`+usualNoise+`,"scale":0.05,"seed":2345,"threshold":-0.1}`).(*sparseField)
	low, high := [3]int32{}, [3]int32{}
	for x := range int32(4000) {
		if p.get(x, 70, 0) < -0.1 {
			low = [3]int32{x, 70, 0}
		} else {
			high = [3]int32{x, 70, 0}
		}
	}
	r := random.NewXoroshiro(5)
	count := map[State]int{}
	for range 4000 {
		if s, _ := p.at(nil, r, low[0], low[1], low[2]); s != p.low[0] {
			t.Fatal("something else where the noise is low")
		}
		s, _ := p.at(nil, r, high[0], high[1], high[2])
		count[s]++
	}
	gold, iron := count[p.high[0]], count[p.high[1]]
	if len(count) != 3 || gold+iron < 900 || gold+iron > 1100 || gold < 400 || iron < 400 {
		t.Errorf("%v of 4000 where the noise is high", count)
	}
	a, b := random.NewXoroshiro(8), random.NewXoroshiro(8)
	p.at(nil, a, low[0], low[1], low[2])
	b.IntN(1) // a list of one draws too, as the places after it show in the lab pale_flowers
	if a.Int() != b.Int() {
		t.Error("the choice from one draws no number")
	}
}

func BenchmarkPatchedField(b *testing.B) {
	p, err := realBook(b).provider(json.RawMessage(`"minecraft:flower_meadow"`))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := int32(0); b.Loop(); i++ {
		p.at(nil, nil, i*7, 70, i*13)
	}
}
