package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// shortGrassJSON is the JSON of the game, worldgen/feature/grass.json.
const shortGrassJSON = `{"type":"minecraft:simple_block","to_place":{"id":"minecraft:short_grass"}}`

func simpleOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(shortGrassJSON)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// A simple block puts one block where it can stay. Pins what was compared with the game.
func TestSimpleBlockPutsOneBlock(t *testing.T) {
	f := realFacts(t)
	dirt, wanted := parse(t, f, "minecraft:dirt"), parse(t, f, "minecraft:short_grass")
	s, a := simpleOf(t), flatArea(f, 60)
	onDirt(a, dirt)
	if !s.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Fatal("no grass")
	}
	if got := a.ofBlock(wanted); len(got) != 1 || got[0] != [3]int32{8, 60, 8} {
		t.Errorf("%d blocks of grass at %v", len(got), got)
	}
}

// What the JSON asks for decides what is put.
func TestSimpleBlockFields(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for _, c := range []struct {
		name     string
		changes  []string
		wants    string
		places   bool
		min, max int // of 20 blocks: the blocks of the wanted state
	}{
		{"the game's grass", nil, "short_grass", true, 20, 20},
		{"dry grass on dirt", []string{`"minecraft:short_grass"`, `"minecraft:short_dry_grass"`}, "short_dry_grass", true, 20, 20},
		{"tall grass comes as two blocks", []string{`"id":"minecraft:short_grass"`, `"id":"minecraft:tall_grass","properties":{"half":"lower"}`}, "tall_grass", true, 40, 40},
		{"pale moss", []string{`"minecraft:short_grass"`, `"minecraft:pale_moss_carpet"`}, "pale_moss_carpet", true, 20, 20},
	} {
		s, wanted := simpleOf(t, c.changes...), parse(t, f, "minecraft:"+c.wants)
		n, placed := 0, 0
		for seed := range int64(20) {
			a := flatArea(f, 60)
			onDirt(a, dirt)
			if got := s.Place(a, random.NewXoroshiro(seed), 8, 60, 8); got == c.places {
				placed++
			}
			for _, ch := range a.Chunks {
				for _, st := range ch.States {
					if f.Block(st) == f.Block(wanted) {
						n++
					}
				}
			}
		}
		if n < c.min || n > c.max {
			t.Errorf("%s: %d blocks in 20, want %d to %d", c.name, n, c.min, c.max)
		}
		if placed != 20 {
			t.Errorf("%s: %d of 20 placed as %v", c.name, placed, c.places)
		}
	}
}

// Plants of two blocks come whole, or not at all where the upper half has no room.
func TestSimpleBlockPutsBothHalvesOfAPlant(t *testing.T) {
	f := realFacts(t)
	dirt, stone := parse(t, f, "minecraft:dirt"), parse(t, f, "minecraft:stone")
	s := simpleOf(t, `"id":"minecraft:short_grass"`, `"id":"minecraft:tall_grass","properties":{"half":"lower"}`)
	lower, upper := parse(t, f, "minecraft:tall_grass[half=lower]"), parse(t, f, "minecraft:tall_grass[half=upper]")
	a := flatArea(f, 60)
	onDirt(a, dirt)
	if !s.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Fatal("no tall grass")
	}
	if a.Get(8, 60, 8) != lower || a.Get(8, 61, 8) != upper {
		t.Errorf("the plant is %d and %d", a.Get(8, 60, 8), a.Get(8, 61, 8))
	}
	a = flatArea(f, 60)
	onDirt(a, dirt)
	a.Set(8, 61, 8, stone)
	before := keepArea(a)
	if s.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Error("a plant with stone above")
	}
	if !before.sameArea(a) {
		t.Error("something changed")
	}
}

// TestTallSeagrassReachesOut puts tall seagrass into deep water, into a single block of it, and below rock.
func TestTallSeagrassReachesOut(t *testing.T) {
	f := realFacts(t)
	s := simpleOf(t, `"id":"minecraft:short_grass"`, `"id":"minecraft:tall_seagrass","properties":{"half":"lower"}`)
	lower, upper := parse(t, f, "minecraft:tall_seagrass[half=lower]"), parse(t, f, "minecraft:tall_seagrass[half=upper]")
	for above, want := range map[string]bool{"water": true, "air": true, "stone": false} {
		a := flatArea(f, 60)
		a.Set(8, 60, 8, parse(t, f, "minecraft:water"))
		a.Set(8, 61, 8, parse(t, f, "minecraft:"+above))
		got := s.Place(a, random.NewXoroshiro(1), 8, 60, 8)
		if whole := a.Get(8, 60, 8) == lower && a.Get(8, 61, 8) == upper; got != want || whole != want {
			t.Errorf("below %s it is put down: %v, whole: %v", above, got, whole)
		}
	}
}

// With a tick asked for, the block is to be looked at once the chunk is done.
func TestSimpleBlockSchedulesATick(t *testing.T) {
	f := realFacts(t)
	dirt, kind := parse(t, f, "minecraft:dirt"), f.Block(parse(t, f, "minecraft:short_grass"))
	for _, c := range []struct {
		name  string
		asked bool
	}{
		{"no tick", false},
		{"a tick", true},
	} {
		changes := []string{}
		if c.asked {
			changes = append(changes, `"type":"minecraft:simple_block",`, `"type":"minecraft:simple_block","schedule_tick":true,`)
		}
		s, a := simpleOf(t, changes...), flatArea(f, 60)
		onDirt(a, dirt)
		if !s.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
			t.Fatalf("%s: no grass", c.name)
		}
		ticks := a.Chunks[4].Ticks
		if c.asked {
			if len(ticks) != 1 || ticks[0].Fluid || ticks[0].Kind != kind || ticks[0].Delay != 0 ||
				ticks[0].X != 8 || ticks[0].Y != 60 || ticks[0].Z != 8 {
				t.Errorf("%s: the ticks are %+v", c.name, ticks)
			}
		} else if len(ticks) != 0 {
			t.Errorf("%s: the ticks are %+v", c.name, ticks)
		}
	}
}

// Pale moss climbs up at each solid side, and as high as two blocks where the place above can be given.
func TestSimpleBlockClimbsPaleMoss(t *testing.T) {
	f, bk := realFacts(t), testBook(t)
	dirt, stone, carpet := parse(t, f, "minecraft:dirt"), parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:pale_moss_carpet")
	s, a := simpleOf(t, `"minecraft:short_grass"`, `"minecraft:pale_moss_carpet"`), flatArea(f, 60)
	onDirt(a, dirt)
	for _, p := range [][3]int32{{7, 60, 8}, {9, 60, 8}, {8, 60, 7}, {8, 60, 9}, {7, 61, 8}, {9, 61, 8}, {8, 61, 7}, {8, 61, 9}} {
		a.Set(p[0], p[1], p[2], stone)
	}
	if !s.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Fatal("no moss")
	}
	got := a.Get(8, 60, 8)
	if f.Block(got) != f.Block(carpet) || f.Value(got, "bottom") != "true" {
		t.Fatalf("the moss is %d", got)
	}
	names := [4]string{"north", "east", "south", "west"} // by block.Sides
	want, wantUp, anyTall := bk.With(carpet, "bottom", "true"), bk.With(carpet, "bottom", "false"), false
	coins := shared.Place(a.Seed, a.Oldest, a.X*16, 0, a.Z*16)
	for i := range block.Sides {
		height, top := "low", "none"
		if coins.Bool() {
			height, top, anyTall = "tall", "low", true
		}
		want, wantUp = bk.With(want, names[i], height), bk.With(wantUp, names[i], top)
	}
	if got != want {
		t.Errorf("the moss is %d, want %d", got, want)
	}
	if anyTall {
		if up := a.Get(8, 61, 8); up != wantUp {
			t.Errorf("the moss above is %d, want %d", up, wantUp)
		}
	} else if a.Get(8, 61, 8) != a.Air {
		t.Error("a second block of moss where no side could be tall")
	}
}

// Where the ground does not fit nothing changes at all.
func TestSimpleBlockStopsWhenTheGroundDoesNotFit(t *testing.T) {
	f := realFacts(t)
	dirt := parse(t, f, "minecraft:dirt")
	for _, c := range []struct {
		name string
		feat Feature
		at   [3]int32
		bed  bool
	}{
		{"grass on stone", simpleOf(t), [3]int32{8, 60, 8}, false},
		{"tall grass on stone", simpleOf(t, `"id":"minecraft:short_grass"`, `"id":"minecraft:tall_grass","properties":{"half":"lower"}`), [3]int32{8, 60, 8}, false},
		{"grass where there is stone already", simpleOf(t), [3]int32{8, 59, 8}, true},
	} {
		a := flatArea(f, 60)
		if c.bed {
			onDirt(a, dirt)
		}
		before := keepArea(a)
		if c.feat.Place(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2]) {
			t.Errorf("%s: a block", c.name)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

func TestSimpleBlockTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	s, a, dirt := simpleOf(t), flatArea(f, 60), parse(t, f, "minecraft:dirt")
	onDirt(a, dirt)
	r := random.NewXoroshiro(1)
	run := func() { s.Place(a, r, 8, 60, 8); a.Set(8, 60, 8, dirt) }
	run() // warm up
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkSimpleBlock(b *testing.B) {
	f := realFacts(b)
	s, a, dirt := simpleOf(b), flatArea(f, 60), parse(b, f, "minecraft:dirt")
	onDirt(a, dirt)
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		s.Place(a, r, 8, 60, 8)
		a.Set(8, 60, 8, dirt)
	}
}
