package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// bones returns a fossil of one row of five blocks that never rots, with one block of ore over it.
func bones(tb testing.TB, f *Facts, limit string) Feature {
	tb.Helper()
	files := boxed{"lab:bones": row(tb, f, "minecraft:bone_block", "minecraft:bone_block", "minecraft:bone_block", "minecraft:bone_block", "minecraft:bone_block"),
		"lab:ore": row(tb, f, "minecraft:coal_ore")}
	b, err := NewBook(f, files).Feature(json.RawMessage(`{"type":"fossil","fossil_structures":["lab:bones"],"overlay_structures":["lab:ore"],"max_empty_corners_allowed":` + limit + `,
		"fossil_processors":{"processors":[{"processor_type":"block_rot","integrity":1.0},{"processor_type":"protected_blocks","value":"minecraft:bedrock"}]},
		"overlay_processors":{"processors":[{"processor_type":"rule","rules":[{"input_predicate":{"block":"coal_ore","predicate_type":"block_match"},"location_predicate":{"predicate_type":"always_true"},"output_state":"gold_ore"}]}]}}`))
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// ofBlock lists where a block is.
func (a *Area) ofBlock(s State) (l [][3]int32) {
	for y := a.Bottom; y < a.Top; y++ {
		for x := int32(-16); x < 32; x++ {
			for z := int32(-16); z < 32; z++ {
				if a.Get(x, y, z) == s {
					l = append(l, [3]int32{x, y, z})
				}
			}
		}
	}
	return l
}

func TestFossilDepth(t *testing.T) {
	f := realFacts(t)
	b := bones(t, f, "8")
	gold, _ := f.Parse("minecraft:gold_ore")
	seen := map[int32]bool{}
	for seed := range int64(60) {
		for _, from := range []struct{ start, ground, top int32 }{{200, 60, 60}, {30, 60, 30}, {-50, 60, -50}} {
			a := flatArea(f, from.ground)
			for _, c := range a.Chunks {
				a.Measure(c, a.Bottom)
			}
			if !b.Place(a, random.NewXoroshiro(seed), 8, from.start, 8) {
				t.Fatal("no fossil")
			}
			l := a.ofBlock(gold)
			if len(l) != 1 {
				t.Fatalf("%d blocks of ore", len(l))
			}
			y := l[0][1]
			if low, high := max(from.top-24, a.Bottom+10), max(from.top-15, a.Bottom+10); y < low || y > high {
				t.Errorf("from %d the fossil lies at %d, want %d to %d", from.start, y, low, high)
			}
			if from.start == 200 {
				seen[y] = true
			}
		}
	}
	if len(seen) != 10 {
		t.Errorf("%d different depths, want 10", len(seen))
	}
}

// TestFossilCorners opens the two ends of a row of five, each of which is four corners of the box.
func TestFossilCorners(t *testing.T) {
	f := realFacts(t)
	for limit, want := range map[string]bool{"7": false, "8": true} {
		a := flatArea(f, -64+40) // the fossil is everywhere in the air that is dug below
		for _, c := range a.Chunks {
			a.Measure(c, a.Bottom)
		}
		for x := int32(-16); x < 32; x++ {
			for z := int32(-16); z < 32; z++ {
				for y := a.Bottom; y < a.Top; y++ {
					a.Set(x, y, z, f.CaveAir)
				}
			}
		}
		if got := bones(t, f, limit).Place(a, random.NewXoroshiro(3), 8, 100, 8); got != want {
			t.Errorf("with %s open corners allowed: %v", limit, got)
		}
	}
}
