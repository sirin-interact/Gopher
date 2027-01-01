package feature

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const waterSpring = `{"type":"spring_feature","state":{"id":"minecraft:water","properties":{"level":"8","source":"true"}},
	"valid_blocks":["minecraft:stone","minecraft:granite","minecraft:diorite","minecraft:andesite","minecraft:deepslate","minecraft:tuff",
	"minecraft:calcite","minecraft:dirt","minecraft:snow_block","minecraft:powder_snow","minecraft:packed_ice"]}`

func springOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(waterSpring)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// oneHole leaves the ground up to 60 with one block of air south of 8 50 8, so that four sides of it are stone and one is open.
func oneHole(a *Area) { a.Set(8, 50, 9, a.Air) }

// openBelow leaves the ground under 8 50 8 open, so that its four sides are stone and nothing lies below it.
func openBelow(a *Area) { a.Set(8, 49, 8, a.Air) }

// an keptArea holds what an area is made of, to look at it before and after a feature.
type keptArea struct {
	states  [9][]State
	biomes  [9][]uint16
	heights [9][maps][]int32
}

func keepArea(a *Area) keptArea {
	var c keptArea
	for i, ch := range a.Chunks {
		c.states[i], c.biomes[i] = slices.Clone(ch.States), slices.Clone(ch.Biomes)
		for k := range ch.Heights {
			c.heights[i][k] = slices.Clone(ch.Heights[k][:])
		}
	}
	return c
}

// sameArea reports whether an area still is what it was.
func (c keptArea) sameArea(a *Area) bool {
	for i, ch := range a.Chunks {
		if !slices.Equal(ch.States, c.states[i]) || !slices.Equal(ch.Biomes, c.biomes[i]) {
			return false
		}
		for k := range ch.Heights {
			if !slices.Equal(ch.Heights[k][:], c.heights[i][k]) {
				return false
			}
		}
	}
	return true
}

// A spring of water puts one block of water where a hole is, and asks for it to be looked at once the chunk is done.
func TestSpringPutsWaterInOneHole(t *testing.T) {
	f := realFacts(t)
	water, stone := parse(t, f, "minecraft:water[level=0]"), parse(t, f, "minecraft:stone")
	s, wanted := springOf(t), f.Fluid(parse(t, f, "minecraft:water[level=0]")).Fluid
	for seed := range int64(20) {
		a := flatArea(f, 60)
		oneHole(a)
		if !s.Place(a, random.NewXoroshiro(seed), 8, 50, 8) {
			t.Fatalf("seed %d: no spring", seed)
		}
		if got := a.ofBlock(water); len(got) != 1 || got[0] != [3]int32{8, 50, 8} {
			t.Errorf("seed %d: %d blocks of water: %v", seed, len(got), got)
		}
		ticks := a.Chunks[4].Ticks
		if len(ticks) != 1 || !ticks[0].Fluid || ticks[0].Kind != wanted || ticks[0].Delay != 0 ||
			ticks[0].X != 8 || ticks[0].Y != 50 || ticks[0].Z != 8 {
			t.Errorf("seed %d: the ticks are %+v", seed, ticks)
		}
		for _, p := range [][3]int32{{8, 49, 8}, {7, 50, 8}, {9, 50, 8}, {8, 50, 7}, {8, 51, 8}} {
			if a.Get(p[0], p[1], p[2]) != stone {
				t.Errorf("seed %d: %v is no longer stone", seed, p)
			}
		}
	}
}

// What the JSON asks for decides whether a spring is there and what it puts.
func TestSpringFields(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name     string
		changes  []string
		dig      func(*Area)
		wants    string // the block to count
		min, max int    // of 20 springs
	}{
		{"four rocks of stone", nil, nil, "water", 20, 20},
		{"three rocks of stone", []string{`"state":`, `"rock_count":3,"state":`}, nil, "water", 0, 0},
		{"five rocks of stone", []string{`"state":`, `"rock_count":5,"state":`}, nil, "water", 0, 0},
		{"one hole", []string{`"state":`, `"hole_count":1,"state":`}, nil, "water", 20, 20},
		{"two holes", []string{`"state":`, `"hole_count":2,"state":`}, nil, "water", 0, 0},
		{"the floor asked for", nil, openBelow, "water", 0, 0},
		{"no floor asked for", []string{`"state":`, `"requires_block_below":false,"state":`}, openBelow, "water", 20, 20},
		{"gravel instead of stone", []string{`"minecraft:stone"`, `"minecraft:gravel"`}, nil, "water", 0, 0},
		{"lava", []string{`"minecraft:water"`, `"minecraft:lava"`}, nil, "lava", 20, 20},
	} {
		n, one := 0, springOf(t, c.changes...)
		block := parse(t, f, "minecraft:"+c.wants+"[level=0]")
		for seed := range int64(20) {
			a := flatArea(f, 60)
			if c.dig != nil {
				c.dig(a)
			} else {
				oneHole(a)
			}
			one.Place(a, random.NewXoroshiro(seed), 8, 50, 8)
			n += len(a.ofBlock(block))
		}
		if n < c.min || n > c.max {
			t.Errorf("%s: %d blocks in 20, want %d to %d", c.name, n, c.min, c.max)
		}
	}
}

// Where the ground does not fit nothing changes at all.
func TestSpringStopsWhenTheGroundDoesNotFit(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name    string
		feature Feature
		at      [3]int32
		dig     func(*Area)
	}{
		{"air at the place", springOf(t), [3]int32{8, 70, 8}, nil},
		{"air above the place", springOf(t), [3]int32{8, 59, 8}, nil},
		{"air below the place", springOf(t), [3]int32{8, 50, 8}, func(a *Area) { a.Set(8, 49, 8, a.Air) }},
		{"a ground without stone", springOf(t, `"minecraft:stone"`, `"minecraft:gravel"`), [3]int32{8, 50, 8}, oneHole},
		{"a spring that asks for no floor", springOf(t, `"state":`, `"requires_block_below":false,"state":`), [3]int32{8, 50, 8},
			func(a *Area) { oneHole(a); a.Set(8, 49, 8, a.Air) }},
	} {
		a := flatArea(f, 60)
		if c.dig != nil {
			c.dig(a)
		}
		before := keepArea(a)
		if c.feature.Place(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2]) {
			t.Errorf("%s: a spring", c.name)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

func TestSpringTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	s, a, r := springOf(t), flatArea(f, 60), random.NewXoroshiro(1)
	c := a.Chunks[4]
	oneHole(a)
	// The ticks are looked at once the chunk is done, so they do not belong to the next spring.
	run := func() { s.Place(a, r, 8, 50, 8); c.Ticks = c.Ticks[:0] }
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkSpring(b *testing.B) {
	f := realFacts(b)
	s, a, r := springOf(b), flatArea(f, 60), random.NewXoroshiro(1)
	oneHole(a)
	c, stone := a.Chunks[4], parse(b, f, "minecraft:stone")
	b.ReportAllocs()
	for b.Loop() {
		s.Place(a, r, 8, 50, 8)
		a.Set(8, 50, 8, stone)
		c.Ticks = c.Ticks[:0]
	}
}
