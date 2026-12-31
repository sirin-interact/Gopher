package feature

import (
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// fakeFiles answers any placed feature with the same recorder.
type fakeFiles struct{}

func (fakeFiles) JSON(kind, id string) ([]byte, error) {
	if kind != "placed_feature" {
		return nil, errors.New("no such file: " + kind + " " + id)
	}
	return []byte(`{"feature":{"type":"recorder"},"placement":[]}`), nil
}

func planBook(tb testing.TB) *Book { return NewBook(realFacts(tb), fakeFiles{}) }

// order returns, per step, the feature numbers in the order of the plan.
func order(p *Plan) [][]int {
	out := make([][]int, p.nSteps)
	for step := range out {
		for _, n := range p.byStep[step] {
			out[step] = append(out[step], p.featOf[n])
		}
	}
	return out
}

func TestPlanOrder(t *testing.T) {
	// Two biomes share a feature: the order of the game puts a step whole
	// after the step before it, and keeps the order inside a step.
	b := planBook(t)
	p, err := b.Plan([]BiomeFeatures{
		{Biome: 1, Steps: [][]string{{"oak", "birch"}, {"stone"}}},
		{Biome: 2, Steps: [][]string{{"birch"}, {"pine"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// oak 0, birch 1, stone 2, pine 3 by first sight.
	want := [][]int{{0, 1}, {3, 2}}
	got := order(p)
	same := len(got) == len(want)
	for i := range got {
		same = same && slices.Equal(got[i], want[i])
	}
	if !same {
		t.Errorf("the order is %v, want %v", got, want)
	}
	// The index of a feature is its place in its step: pine comes first in
	// the last step, because it comes before stone in the reversed list.
	for n := range p.byStep[1] {
		if p.index[p.byStep[1][n]] != int32(n) {
			t.Errorf("node %d of the last step has index %d", n, p.index[p.byStep[1][n]])
		}
	}
}

func TestPlanChains(t *testing.T) {
	// One feature in one step of one biome has no successor.
	b := planBook(t)
	p, err := b.Plan([]BiomeFeatures{{Biome: 1, Steps: [][]string{{"a"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.nextOf[0]) != 0 || p.index[0] != 0 {
		t.Errorf("a lone feature: %v %v", p.nextOf, p.index)
	}
}

func TestPlanCircle(t *testing.T) {
	b := planBook(t)
	_, err := b.Plan([]BiomeFeatures{
		{Biome: 1, Steps: [][]string{{"a", "b"}, {"a"}}},
		{Biome: 2, Steps: [][]string{{"b", "a"}, {"b"}}},
	})
	if err == nil {
		t.Error("a circle of steps gave no mistake")
	}
}

func BenchmarkPlanDecorate(b *testing.B) {
	f := realFacts(b)
	a := flatArea(f, 36)
	for _, c := range a.Chunks {
		for i := range c.Biomes {
			c.Biomes[i] = 7
		}
	}
	p, err := NewBook(f, fakeFiles{}).Plan([]BiomeFeatures{
		{Biome: 7, Steps: [][]string{{"a", "b"}, {"c"}}},
		{Biome: 8, Steps: [][]string{{"b"}, {"c"}}},
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		p.Decorate(a, nil)
	}
}

func TestDecorate(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 36)
	for _, c := range a.Chunks { // one biome, 1, in the middle chunk
		for i := range c.Biomes {
			c.Biomes[i] = 1
		}
	}
	b := NewBook(f, fakeFiles{})
	p, err := b.Plan([]BiomeFeatures{{Biome: 1, Steps: [][]string{{"oak"}, {"birch"}}}})
	if err != nil {
		t.Fatal(err)
	}
	eventLog = nil
	// The recorder places at the middle of the area, so we can see that both
	// features ran, once per step, after its step.
	p.Decorate(a, func(step int, w *random.WorldGen, seed int64) { eventLog = append(eventLog, "step") })
	want := []string{"step", "place 0 -64 0", "step", "place 0 -64 0"} // and more steps for structures
	for len(want) < 2+decorationSteps {
		want = append(want, "step")
	}
	if !slices.Equal(eventLog, want) {
		t.Errorf("the log is %v, want %v", eventLog, want)
	}
}
