package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// coral grows one of gold in the air and returns its blocks from the foot on.
func coral(tb testing.TB, f *Facts, kind string, seed int64) map[[3]int32]bool {
	tb.Helper()
	c, err := testBook(tb).Feature(json.RawMessage(`{"type":"` + kind + `","feature":{"feature":{"type":"simple_block","to_place":"gold_block"},"placement":[]}}`))
	if err != nil {
		tb.Fatal(err)
	}
	gold, _ := f.Parse("minecraft:gold_block")
	a := flatArea(f, 60)
	if !c.Place(a, random.NewXoroshiro(seed), 8, 80, 8) {
		tb.Fatal("no coral")
	}
	l := map[[3]int32]bool{}
	for _, p := range a.ofBlock(gold) {
		l[[3]int32{p[0] - 8, p[1] - 80, p[2] - 8}] = true
	}
	return l
}

func TestCoralTree(t *testing.T) {
	f := realFacts(t)
	branches, heights := map[int]bool{}, map[int32]bool{}
	for seed := range int64(200) {
		l := coral(t, f, "coral_tree", seed)
		stem := int32(0)
		for l[[3]int32{0, stem, 0}] {
			stem++
		}
		heights[stem] = true
		n := 0
		for _, d := range compass {
			if l[[3]int32{d[0], stem, d[1]}] {
				if n++; !l[[3]int32{2 * d[0], stem + 1, 2 * d[1]}] {
					t.Fatalf("seed %d: a branch ends after one block", seed)
				}
			}
		}
		branches[n] = true
		for p := range l {
			if p[0] != 0 && p[2] != 0 || p[1] >= stem+6 {
				t.Fatalf("seed %d: a block at %v", seed, p)
			}
		}
	}
	if len(branches) != 3 || branches[1] || len(heights) != 3 || heights[4] {
		t.Errorf("stems of %v with %v branches", heights, branches)
	}
}

func TestCoralClaw(t *testing.T) {
	f := realFacts(t)
	arms := map[int]bool{}
	for seed := range int64(200) {
		l := coral(t, f, "coral_claw", seed)
		n := 0
		for _, d := range compass {
			if l[[3]int32{d[0], 0, d[1]}] || l[[3]int32{d[0], 1, d[1]}] {
				n++
			}
		}
		arms[n] = true
	}
	if len(arms) != 2 || !arms[2] || !arms[3] {
		t.Errorf("claws with %v arms", arms)
	}
}

func TestCuboidPlaces(t *testing.T) {
	f := realFacts(t)
	gold, _ := f.Parse("minecraft:gold_block")
	for _, c := range []struct { // of a box that is 4 wide, 5 tall and 4 deep
		flags string
		want  int
	}{{`"include_edges":false,"include_interior":false`, 2*2*2 + 4*2*3}, {`"include_edges":false,"include_interior":true`, 2*2*2 + 4*2*3 + 2*2*3},
		{`"include_edges":true,"include_interior":false`, 4*4*5 - 2*2*3}, {`"include_edges":true,"include_interior":true`, 4 * 4 * 5}} {
		p, err := testBook(t).Placed(json.RawMessage(`{"feature":{"type":"simple_block","to_place":"gold_block"},"placement":[{"type":"cuboid","xz_size":4,"y_size":5,` + c.flags + `}]}`))
		if err != nil {
			t.Fatal(err)
		}
		a := flatArea(f, 60)
		p.Place(a, random.NewXoroshiro(1), 4, 80, 4)
		l := a.ofBlock(gold)
		if len(l) != c.want {
			t.Errorf("%s: %d blocks, want %d", c.flags, len(l), c.want)
		}
		for _, q := range l {
			if q[0] < 4 || q[0] > 7 || q[1] < 80 || q[1] > 84 || q[2] < 4 || q[2] > 7 {
				t.Errorf("a block at %v", q)
			}
		}
	}
}
