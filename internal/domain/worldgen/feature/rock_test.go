package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const graniteRock = `{"type":"block_blob","can_place_on":{"type":"matching_blocks","blocks":["minecraft:stone","minecraft:granite"]},
	"state":"minecraft:granite"}`

func rockOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(graniteRock)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// A boulder of three balls lies in the four blocks around the place and in the three below it, and never above it.
func TestRockIsThreeSmallBalls(t *testing.T) {
	f := realFacts(t)
	granite := parse(t, f, "minecraft:granite")
	r := rockOf(t)
	total := 0
	for seed := range int64(20) {
		a := flatArea(f, 60)
		if !r.Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
			t.Fatalf("seed %d: no boulder", seed)
		}
		l := a.ofBlock(granite)
		if len(l) < 1 || len(l) > 36 { // one block at least, and the balls of three may lie in one another
			t.Errorf("seed %d: %d blocks of granite", seed, len(l))
		}
		for _, p := range l {
			if dx, dy, dz := p[0]-8, p[1]-60, p[2]-8; dx < -3 || dx > 1 || dy < -3 || dy > 1 || dz < -3 || dz > 1 {
				t.Errorf("seed %d: granite at %v", seed, p)
			}
		}
		total += len(l)
	}
	if total < 20 || total > 20*36 {
		t.Errorf("%d blocks of granite in 20, want %d to %d", total, 20, 20*36)
	}
}

// What the JSON asks for decides what a boulder is made of and where it comes to rest.
func TestRockFields(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name     string
		changes  []string
		wants    string
		low      int32 // the lowest block of a boulder that came to rest at 70
		high     int32 // the highest
		min, max int   // of 20 boulders
	}{{"granite", nil, "granite", 57, 61, 1, 36},
		{"gold", []string{`"minecraft:granite"`, `"minecraft:gold_block"`}, "gold_block", 57, 61, 1, 36},
		{"on anything", []string{`"can_place_on":{"type":"matching_blocks","blocks":["minecraft:stone","minecraft:granite"]}`, `"can_place_on":{"type":"true"}`}, "granite", 67, 71, 1, 36}} {
		n, one := 0, rockOf(t, c.changes...)
		wanted := parse(t, f, "minecraft:"+c.wants)
		for seed := range int64(20) {
			a := flatArea(f, 60)
			if !one.Place(a, random.NewXoroshiro(seed), 8, 70, 8) {
				t.Errorf("%s, seed %d: no boulder", c.name, seed)
			}
			l := a.ofBlock(wanted)
			if len(l) < c.min || len(l) > c.max {
				t.Errorf("%s, seed %d: %d blocks", c.name, seed, len(l))
			}
			for _, p := range l {
				if p[1] < c.low || p[1] > c.high {
					t.Errorf("%s, seed %d: %s at %v", c.name, seed, c.wants, p)
				}
			}
			n += len(l)
		}
		if n < 20*c.min || n > 20*c.max {
			t.Errorf("%s: %d blocks in 20, want %d to %d", c.name, n, 20*c.min, 20*c.max)
		}
	}
}

// Where nothing holds a boulder it falls past the bottom and nothing changes at all.
func TestRockStopsWhenNothingHoldsIt(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	before := keepArea(a)
	if rockOf(t, `"blocks":["minecraft:stone","minecraft:granite"]`, `"blocks":["minecraft:gold_block"]`).
		Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Error("a boulder over gold")
	}
	if !before.sameArea(a) {
		t.Error("something changed")
	}
}

func TestRockTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	r, a, one := rockOf(t), flatArea(f, 60), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { r.Place(a, one, 8, 60, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkRock(b *testing.B) {
	f := realFacts(b)
	r, a, one := rockOf(b), flatArea(f, 60), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		r.Place(a, one, 8, 60, 8)
	}
}
