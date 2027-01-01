package feature

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// The providers of blocks: each one is read from JSON and then asked at a place of an area.

// providerOf makes a provider of blocks.
func providerOf(tb testing.TB, raw string) provider {
	tb.Helper()
	p, err := testBook(tb).provider(json.RawMessage(raw))
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// TestProviderOfAStateAndAName: a state given as an object and a block given by its name are both that one state.
func TestProviderOfAStateAndAName(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	for _, c := range []struct {
		name string
		raw  string
		want string
	}{
		{"a block by its name", `"minecraft:dirt"`, "minecraft:dirt"},
		{"a state as an object", `{"id":"minecraft:oak_stairs","properties":{"facing":"east"}}`, "minecraft:oak_stairs[facing=east]"},
	} {
		p := providerOf(t, c.raw)
		s, ok := p.at(a, random.NewXoroshiro(1), 8, 60, 8)
		if !ok {
			t.Errorf("%s: nothing", c.name)
		} else if want := parse(t, f, c.want); s != want {
			t.Errorf("%s: %d, want %d", c.name, s, want)
		}
	}
}

// TestProviderWeightedTakesEachByItsWeight: over 4000 draws each one comes within four standard deviations of its share.
func TestProviderWeightedTakesEachByItsWeight(t *testing.T) {
	f := realFacts(t)
	all := [3]State{parse(t, f, blockA), parse(t, f, blockB), parse(t, f, blockC)}
	p := providerOf(t, `{"type":"weighted","entries":[
		{"data":"`+blockA+`","weight":1},
		{"data":"`+blockB+`","weight":5},
		{"data":"`+blockC+`","weight":2}]}`)
	a, counts, constRuns := flatArea(f, 60), [3]int{}, 4000
	r := random.NewXoroshiro(7)
	for range constRuns {
		s, ok := p.at(a, r, 8, 60, 8)
		if !ok {
			t.Fatal("nothing")
		}
		found := false
		for i := range all {
			if s == all[i] {
				counts[i]++
				found = true
			}
		}
		if !found {
			t.Fatalf("%d came", s)
		}
	}
	runs := float64(constRuns)
	for i, w := range [3]int{1, 5, 2} {
		share := float64(w) / 8
		mean, sd := runs*share, math.Sqrt(runs*share*(1-share))
		if d := math.Abs(float64(counts[i]) - mean); d > 4*sd {
			t.Errorf("%s came %d of %d times, want %v within %v", blockNames[i], counts[i], constRuns, mean, 4*sd)
		}
	}
}

// TestProviderRandomBlockTakesEveryBlockOfItsList: every block of two names and of a tag comes, and nothing else does.
func TestProviderRandomBlockTakesEveryBlockOfItsList(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	two := providerOf(t, `{"type":"random_block","blocks":["minecraft:stone","minecraft:dirt"]}`)
	seen := map[State]bool{}
	for seed := range int64(500) {
		s, ok := two.at(a, random.NewXoroshiro(seed), 8, 60, 8)
		if !ok {
			t.Fatal("nothing")
		}
		seen[s] = true
	}
	for _, name := range []string{blockA, blockB} {
		if !seen[parse(t, f, name)] {
			t.Errorf("%s did not come", name)
		}
	}
	if len(seen) != 2 {
		t.Errorf("%d states came, want 2", len(seen))
	}
	// Every block of a tag comes, and only blocks of it.
	tag := f.Tag("minecraft:logs")
	whole := providerOf(t, `{"type":"random_block","blocks":["#minecraft:logs"]}`)
	// One block gives its one usual state, so every block of the tag is one state of it.
	seen = map[State]bool{}
	for _, id := range f.Data.TagsOf(blocks)["minecraft:logs"] {
		s := State(f.Data.Blocks[id].Default)
		if !tag.Has(s) {
			t.Fatalf("%d is not in the tag", s)
		}
		seen[s] = false
	}
	if len(seen) == 0 {
		t.Fatal("the tag has no blocks")
	}
	for seed := range int64(5000) {
		s, ok := whole.at(a, random.NewXoroshiro(seed), 8, 60, 8)
		if !ok {
			t.Fatal("nothing")
		}
		if !tag.Has(s) {
			t.Fatalf("%d is not in the tag", s)
		}
		seen[s] = true
	}
	for s, came := range seen {
		if !came {
			t.Errorf("%d of the tag did not come", s)
		}
	}
}

// TestProviderRotatedLooksEveryStateToTheSide: every state of the source comes looking to the side, and a block that cannot is a mistake.
func TestProviderRotatedLooksEveryStateToTheSide(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	p := providerOf(t, `{"type":"rotated","state":{"type":"random_block","blocks":["minecraft:oak_stairs","minecraft:spruce_stairs"]},"direction":"east"}`)
	seen := map[State]bool{}
	for seed := range int64(64) {
		s, ok := p.at(a, random.NewXoroshiro(seed), 8, 60, 8)
		if !ok {
			t.Fatal("nothing")
		}
		if v := f.Value(s, "facing"); v != "east" {
			t.Fatalf("%d looks %s", s, v)
		}
		seen[s] = true
	}
	if len(seen) != 2 {
		t.Errorf("%d states came, want the 2 of the source", len(seen))
	}
	if _, err := testBook(t).provider(json.RawMessage(`{"type":"rotated","state":"minecraft:stone","direction":"east"}`)); err == nil {
		t.Error("a block that does not look east: no mistake")
	}
}

// TestProviderRandomizedIntStaysWithinItsValues: the property takes one of the values, and every one of them comes.
func TestProviderRandomizedIntStaysWithinItsValues(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	p := providerOf(t, `{"type":"randomized_int","source":{"type":"random_block","blocks":["minecraft:sweet_berry_bush"]},
		"property":"age","values":{"type":"uniform","min_inclusive":1,"max_inclusive":3}}`)
	seen := map[string]bool{}
	for seed := range int64(200) {
		s, ok := p.at(a, random.NewXoroshiro(seed), 8, 60, 8)
		if !ok {
			t.Fatal("nothing")
		}
		v := f.Value(s, "age")
		if v != "1" && v != "2" && v != "3" {
			t.Fatalf("age is %s", v)
		}
		seen[v] = true
	}
	if len(seen) != 3 {
		t.Errorf("%d of the three ages came: %v", len(seen), seen)
	}
}

// TestProviderRuleBasedTakesTheFirstRuleThatHolds: a rule holds only above stone, and without a fallback nothing comes where no rule holds.
func TestProviderRuleBasedTakesTheFirstRuleThatHolds(t *testing.T) {
	f := realFacts(t)
	dirt, gravel := parse(t, f, blockB), parse(t, f, blockD)
	a := flatArea(f, 60) // stone up to below y = 60, air above, so at y = 60 there is stone under the place
	rule := `{"if_true":{"type":"matching_blocks","blocks":"minecraft:stone","offset":[0,-1,0]},"then":"minecraft:dirt"}`
	for _, c := range []struct {
		name string
		raw  string
		at   [3]int32
		want State
		ok   bool
	}{
		{"above stone with a fallback", `{"type":"rule_based","rules":[` + rule + `],"fallback":"minecraft:gravel"}`, [3]int32{8, 60, 8}, dirt, true},
		{"where no rule holds with a fallback", `{"type":"rule_based","rules":[` + rule + `],"fallback":"minecraft:gravel"}`, [3]int32{8, 61, 8}, gravel, true},
		{"above stone without a fallback", `{"type":"rule_based","rules":[` + rule + `]}`, [3]int32{8, 60, 8}, dirt, true},
		{"where no rule holds without a fallback", `{"type":"rule_based","rules":[` + rule + `]}`, [3]int32{8, 61, 8}, 0, false},
	} {
		p := providerOf(t, c.raw)
		s, ok := p.at(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2])
		if ok != c.ok {
			t.Errorf("%s: %v, want %v", c.name, ok, c.ok)
		} else if ok && s != c.want {
			t.Errorf("%s: %d, want %d", c.name, s, c.want)
		}
	}
}

// providing returns one provider of each kind.
func providing(tb testing.TB) []provider {
	tb.Helper()
	return []provider{
		providerOf(tb, `"minecraft:stone"`),
		providerOf(tb, `{"type":"weighted","entries":[{"data":"minecraft:stone","weight":1},{"data":"minecraft:dirt","weight":1}]}`),
		providerOf(tb, `{"type":"random_block","blocks":["minecraft:stone","minecraft:dirt"]}`),
		providerOf(tb, `{"type":"rotated","state":{"type":"random_block","blocks":["minecraft:oak_stairs"]},"direction":"east"}`),
		providerOf(tb, `{"type":"randomized_int","source":"minecraft:sweet_berry_bush","property":"age","values":{"type":"uniform","min_inclusive":1,"max_inclusive":3}}`),
		providerOf(tb, `{"type":"rule_based","rules":[{"if_true":{"type":"matching_blocks","blocks":"minecraft:stone","offset":[0,-1,0]},"then":"minecraft:dirt"}],"fallback":"minecraft:gravel"}`),
	}
}

var provideNames = [...]string{"single", "mixed", "even", "turned", "numbered", "ruled"}

// TestProvidersTakeNoMemory: asking any of them at a place costs nothing.
func TestProvidersTakeNoMemory(t *testing.T) {
	a := flatArea(realFacts(t), 60)
	r := random.NewXoroshiro(1)
	for i, p := range providing(t) {
		s := p
		run := func() { s.at(a, r, 8, 60, 8) }
		run() // warm up
		if n := testing.AllocsPerRun(50, run); n != 0 {
			t.Errorf("%s: %v allocations", provideNames[i], n)
		}
	}
}

func BenchmarkProviders(b *testing.B) {
	a := flatArea(realFacts(b), 60)
	r := random.NewXoroshiro(1)
	all := providing(b)
	b.ReportAllocs()
	for i, p := range all {
		s := p
		b.Run(provideNames[i], func(b *testing.B) {
			for b.Loop() {
				s.at(a, r, 8, 60, 8)
			}
		})
	}
}
