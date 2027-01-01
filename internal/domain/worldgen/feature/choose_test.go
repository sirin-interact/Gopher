package feature

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// The features that only choose others: each one is made from JSON of the same
// shape as the files of the game, and places one block of simple_block at a time.

const (
	blockA   = "minecraft:stone"
	blockB   = "minecraft:dirt"
	blockC   = "minecraft:cobblestone"
	blockD   = "minecraft:gravel"
	blockBad = "minecraft:vine" // with no faces on it, it hangs on nothing in the air above the ground
)

var blockNames = [...]string{"stone", "dirt", "cobblestone"}

// placedOf makes the JSON of a placed feature that puts one block and has no placement.
func placedOf(block string) string {
	return `{"feature":{"type":"minecraft:simple_block","to_place":{"id":"` + block + `"}},"placement":[]}`
}

// chooseOf makes a feature of the choosing kinds.
func chooseOf(tb testing.TB, raw string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(raw))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// testArea is a flat area with dirt under the place that the tests use.
type testArea struct {
	a   *Area
	air State
}

func testAreaOf(tb testing.TB) *testArea {
	tb.Helper()
	f := realFacts(tb)
	a := flatArea(f, 60)
	onDirt(a, parse(tb, f, "minecraft:dirt"))
	return &testArea{a: a, air: f.Air}
}

// place runs the feature at the place, returns the block that came (air when nothing came) and leaves the place as it was.
func (g *testArea) place(tb testing.TB, f Feature, r random.Source) State {
	tb.Helper()
	var got State
	if f.Place(g.a, r, 8, 60, 8) {
		got = g.a.Get(8, 60, 8)
	}
	g.a.Set(8, 60, 8, g.air)
	return got
}

// TestRandomSelectorTakesTheDrawnTurn: the entry whose chance passes is the one that comes, and the numbers left over go to the default.
func TestRandomSelectorTakesTheDrawnTurn(t *testing.T) {
	f := realFacts(t)
	all := [4]State{parse(t, f, blockA), parse(t, f, blockB), parse(t, f, blockC), parse(t, f, blockD)}
	s := chooseOf(t, `{"type":"random_selector","features":[
		{"feature":`+placedOf(blockA)+`,"chance":0.2},
		{"feature":`+placedOf(blockB)+`,"chance":0.5},
		{"feature":`+placedOf(blockC)+`,"chance":0.0}],
		"default":`+placedOf(blockD)+`}`)
	g, chances := testAreaOf(t), [3]float32{0.2, 0.5, 0.0}
	for seed := range int64(200) {
		want := all[3]
		r := random.NewXoroshiro(seed)
		for i, chance := range chances {
			if r.Float() < chance {
				want = all[i]
				break
			}
		}
		if got := g.place(t, s, random.NewXoroshiro(seed)); got != want {
			t.Errorf("seed %d: %d, want %d", seed, got, want)
		}
	}
}

// TestSimpleRandomSelectorTakesEachInTurn: one number of the list decides, and an empty list takes nothing.
func TestSimpleRandomSelectorTakesEachInTurn(t *testing.T) {
	f := realFacts(t)
	all := [3]State{parse(t, f, blockA), parse(t, f, blockB), parse(t, f, blockC)}
	s := chooseOf(t, `{"type":"simple_random_selector","features":[`+placedOf(blockA)+`,`+placedOf(blockB)+`,`+placedOf(blockC)+`]}`)
	g := testAreaOf(t)
	seen := [3]int{}
	for seed := range int64(200) {
		want := all[random.NewXoroshiro(seed).IntN(3)]
		got := g.place(t, s, random.NewXoroshiro(seed))
		if got != want {
			t.Errorf("seed %d: %d, want %d", seed, got, want)
		}
		for i := range all {
			if got == all[i] {
				seen[i]++
			}
		}
	}
	for i := range all {
		if seen[i] == 0 {
			t.Errorf("%s did not come", blockNames[i])
		}
	}
	empty := chooseOf(t, `{"type":"simple_random_selector","features":[]}`)
	if g.place(t, empty, random.NewXoroshiro(1)) != g.air {
		t.Error("an empty list placed something")
	}
}

// TestRandomBooleanSelectorTakesTheSideOfTheCoin: the coin decides which of the two comes.
func TestRandomBooleanSelectorTakesTheSideOfTheCoin(t *testing.T) {
	f := realFacts(t)
	truth, lie := parse(t, f, blockA), parse(t, f, blockB)
	s := chooseOf(t, `{"type":"random_boolean_selector","feature_true":`+placedOf(blockA)+`,"feature_false":`+placedOf(blockB)+`}`)
	g := testAreaOf(t)
	for seed := range int64(200) {
		want := truth
		if !random.NewXoroshiro(seed).Bool() {
			want = lie
		}
		if got := g.place(t, s, random.NewXoroshiro(seed)); got != want {
			t.Errorf("seed %d: %d, want %d", seed, got, want)
		}
	}
}

// TestWeightedRandomSelectorTakesEachByItsWeight: over 4000 seeds each one comes within four standard deviations of its share.
func TestWeightedRandomSelectorTakesEachByItsWeight(t *testing.T) {
	f := realFacts(t)
	all := [3]State{parse(t, f, blockA), parse(t, f, blockB), parse(t, f, blockC)}
	weights := [3]int32{1, 5, 2}
	s := chooseOf(t, `{"type":"weighted_random_selector","features":[
		{"data":`+placedOf(blockA)+`,"weight":1},
		{"data":`+placedOf(blockB)+`,"weight":5},
		{"data":`+placedOf(blockC)+`,"weight":2}]}`)
	g, counts, constRuns := testAreaOf(t), [3]int{}, 4000
	for seed := range int64(constRuns) {
		got := g.place(t, s, random.NewXoroshiro(seed))
		found := false
		for i := range all {
			if got == all[i] {
				counts[i]++
				found = true
			}
		}
		if !found {
			t.Fatalf("seed %d: %d came", seed, got)
		}
	}
	total, runs := int32(0), float64(constRuns)
	for _, w := range weights {
		total += w
	}
	for i := range counts {
		p := float64(weights[i]) / float64(total)
		mean, sd := runs*p, math.Sqrt(runs*p*(1-p))
		if d := math.Abs(float64(counts[i]) - mean); d > 4*sd {
			t.Errorf("%s came %d of %d times, want %v within %v", blockNames[i], counts[i], constRuns, mean, 4*sd)
		}
	}
}

// TestSequenceStopsAtTheFirstRefusal: the third one does not come when the second stays nowhere.
func TestSequenceStopsAtTheFirstRefusal(t *testing.T) {
	f := realFacts(t)
	first, third, hanging := parse(t, f, blockA), parse(t, f, blockC), parse(t, f, blockBad)
	g := testAreaOf(t)
	s := chooseOf(t, `{"type":"sequence","features":[`+placedOf(blockA)+`,`+placedOf(blockBad)+`,`+placedOf(blockC)+`]}`)
	if s.Place(g.a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Error("the sequence worked")
	}
	if got := g.a.Get(8, 60, 8); got == third {
		t.Error("the third one came")
	} else if got != first {
		t.Errorf("the place holds %d, want the first, %d, and not %d", got, first, hanging)
	}
}

// TestSequenceRunsAllWhenEachWorks: every one comes when all of them can stay.
func TestSequenceRunsAllWhenEachWorks(t *testing.T) {
	f := realFacts(t)
	last, g := parse(t, f, blockC), testAreaOf(t)
	s := chooseOf(t, `{"type":"sequence","features":[`+placedOf(blockA)+`,`+placedOf(blockB)+`,`+placedOf(blockC)+`]}`)
	if got := g.place(t, s, random.NewXoroshiro(1)); got != last {
		t.Errorf("%d came, want the last, %d", got, last)
	}
}

// TestOverlayRunsAllAndSaysWhetherAnyWorked: a later one comes after one in the middle stayed nowhere, and the result tells whether
// any worked.
func TestOverlayRunsAllAndSaysWhetherAnyWorked(t *testing.T) {
	f := realFacts(t)
	last, g := parse(t, f, blockC), testAreaOf(t)
	s := chooseOf(t, `{"type":"overlay","features":[`+placedOf(blockA)+`,`+placedOf(blockBad)+`,`+placedOf(blockC)+`]}`)
	if got := g.place(t, s, random.NewXoroshiro(1)); got != last {
		t.Errorf("%d came, want the last, %d", got, last)
	}
	none := chooseOf(t, `{"type":"overlay","features":[`+placedOf(blockBad)+`,`+placedOf(blockBad)+`]}`)
	if got := g.place(t, none, random.NewXoroshiro(1)); got != g.air {
		t.Errorf("%d came, want nothing", got)
	}
}

// TestNoOpWorksAndChangesNothing: the feature is true and leaves the area as it was.
func TestNoOpWorksAndChangesNothing(t *testing.T) {
	g := testAreaOf(t)
	before := keepArea(g.a)
	s := chooseOf(t, `{"type":"no_op"}`)
	if !s.Place(g.a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Error("no_op said false")
	}
	if !before.sameArea(g.a) {
		t.Error("something changed")
	}
}

// TestWeightedSelectorsRefuseWeightsThatNothingCanComeWith: a list whose weights add up to nothing, or one with a weight below
// nothing, is a mistake and not a panic, both in the selector and in the provider.
func TestWeightedSelectorsRefuseWeightsThatNothingCanComeWith(t *testing.T) {
	for _, weights := range [][]string{{"0", "0"}, {"1", "-1"}} {
		features, blocks := "", ""
		for i, w := range weights {
			if i > 0 {
				features, blocks = features+",", blocks+","
			}
			features += `{"data":` + placedOf(blockA) + `,"weight":` + w + `}`
			blocks += `{"data":{"id":"` + blockA + `"},"weight":` + w + `}`
		}
		s := testBook(t)
		if _, err := s.Feature(json.RawMessage(`{"type":"weighted_random_selector","features":[` + features + `]}`)); err == nil {
			t.Errorf("weights [%s]: no mistake", strings.Join(weights, ", "))
		}
		p := testBook(t)
		if _, err := p.provider(json.RawMessage(`{"type":"weighted","entries":[` + blocks + `]}`)); err == nil {
			t.Errorf("weights [%s]: no mistake", strings.Join(weights, ", "))
		}
	}
	// A provider has nothing to choose from when its list is empty; the selector keeps it.
	if _, err := testBook(t).provider(json.RawMessage(`{"type":"weighted","entries":[]}`)); err == nil {
		t.Error("an empty list of a provider: no mistake")
	}
	if _, err := testBook(t).Feature(json.RawMessage(`{"type":"weighted_random_selector","features":[]}`)); err != nil {
		t.Errorf("an empty list of a selector: %v", err)
	}
}

// choosing returns one feature of each kind that only chooses others.
func choosing(tb testing.TB) []Feature {
	tb.Helper()
	return []Feature{
		chooseOf(tb, `{"type":"random_selector","features":[{"feature":`+placedOf(blockA)+`,"chance":0.5}],"default":`+placedOf(blockB)+`}`),
		chooseOf(tb, `{"type":"simple_random_selector","features":[`+placedOf(blockA)+`]}`),
		chooseOf(tb, `{"type":"random_boolean_selector","feature_true":`+placedOf(blockA)+`,"feature_false":`+placedOf(blockB)+`}`),
		chooseOf(tb, `{"type":"weighted_random_selector","features":[{"data":`+placedOf(blockA)+`,"weight":1}]}`),
		chooseOf(tb, `{"type":"sequence","features":[`+placedOf(blockA)+`,`+placedOf(blockB)+`]}`),
		chooseOf(tb, `{"type":"overlay","features":[`+placedOf(blockA)+`,`+placedOf(blockB)+`]}`),
		chooseOf(tb, `{"type":"no_op"}`),
	}
}

// TestChoosingTakesNoMemory: placing any of them costs nothing.
func TestChoosingTakesNoMemory(t *testing.T) {
	g := testAreaOf(t)
	r := random.NewXoroshiro(1)
	for i, s := range choosing(t) {
		f := s
		run := func() { f.Place(g.a, r, 8, 60, 8) }
		run() // warm up
		if n := testing.AllocsPerRun(50, run); n != 0 {
			t.Errorf("%d: %v allocations", i, n)
		}
	}
}

// chooseNames are the kinds of choosing, in the order of choosing.
var chooseNames = [...]string{"random_selector", "simple_random_selector", "random_boolean_selector", "weighted_random_selector", "sequence", "overlay", "no_op"}

func BenchmarkChoosing(b *testing.B) {
	g := testAreaOf(b)
	r := random.NewXoroshiro(1)
	all := choosing(b)
	b.ReportAllocs()
	for i, s := range all {
		f := s
		b.Run(chooseNames[i], func(b *testing.B) {
			for b.Loop() {
				f.Place(g.a, r, 8, 60, 8)
				g.a.Set(8, 60, 8, g.air)
			}
		})
	}
}

// TestOneStandsForAList: where a list of features has only one, the files of the game may leave the brackets out.
func TestOneStandsForAList(t *testing.T) {
	g, want := testAreaOf(t), parse(t, realFacts(t), blockA)
	for _, list := range []string{placedOf(blockA), "[" + placedOf(blockA) + "]", "\n " + placedOf(blockA)} {
		if got := g.place(t, chooseOf(t, `{"type":"overlay","features":`+list+`}`), random.NewXoroshiro(1)); got != want {
			t.Errorf("%.20q puts %d, want %d", list, got, want)
		}
	}
	for _, list := range []string{"7", "true", "null"} {
		if _, err := testBook(t).Feature(json.RawMessage(`{"type":"overlay","features":` + list + `}`)); err == nil && list != "null" {
			t.Errorf("%s was read as a list", list)
		}
	}
}
