package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// basaltBlobs is the JSON of the game, worldgen/feature/basalt_blobs.json.
const basaltBlobs = `{"type":"minecraft:netherrack_replace_blobs","radius":{"type":"minecraft:uniform","max_inclusive":7,"min_inclusive":3},
	"state":"minecraft:basalt","target":"minecraft:netherrack"}`

func patchesOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(basaltBlobs)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// netherrackArea returns nine chunks of netherrack up to below y = 60 and air above.
func netherrackArea(tb testing.TB, f *Facts) *Area {
	a, stone, netherrack := flatArea(f, 60), parse(tb, f, "minecraft:stone"), parse(tb, f, "minecraft:netherrack")
	for _, ch := range a.Chunks {
		for k := range ch.States {
			if ch.States[k] == stone {
				ch.States[k] = netherrack
			}
		}
	}
	return a
}

// A patch replaces a cut diamond of the ground, no further along an axis than the radii and
// no more steps away than the largest of them. Pins what was compared with the game.
func TestPatchesReplaceADiamond(t *testing.T) {
	f := realFacts(t)
	basalt, p := parse(t, f, "minecraft:basalt"), patchesOf(t).(*patches)
	for seed := range int64(20) {
		a := netherrackArea(t, f)
		before := keepArea(a)
		// The radii, drawn as the feature draws them.
		w := random.NewXoroshiro(seed)
		rx, ry, rz := p.radius.draw(w), p.radius.draw(w), p.radius.draw(w)
		if !p.Place(a, random.NewXoroshiro(seed), 8, 50, 8) {
			t.Fatalf("seed %d: no patch", seed)
		}
		most, want := max(rx, max(ry, rz)), 0
		for dy := -ry; dy <= ry; dy++ {
			for dz := -rz; dz <= rz; dz++ {
				if left := min(rx, most-max(dy, -dy)-max(dz, -dz)); left >= 0 {
					want += int(2*left + 1)
				}
			}
		}
		n := 0
		for x := int32(0); x < 17; x++ {
			for y := int32(40); y < 62; y++ {
				for z := int32(0); z < 17; z++ {
					if a.Get(x, y, z) == basalt {
						n++
					}
				}
			}
		}
		if n != want {
			t.Errorf("seed %d: %d blocks of basalt, want %d", seed, n, want)
		}
		if d := differing(a, before); d != want {
			t.Errorf("seed %d: %d blocks changed, want %d", seed, d, want)
		}
	}
}

// What the JSON asks for decides how big the diamond is and what it puts.
func TestPatchesFields(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name     string
		changes  []string
		wants    string
		min, max int // of 20 patches: blocks of the wanted state
	}{
		{"radii of three to seven", nil, "basalt", 20 * 63, 20 * 575},
		{"radii of one", []string{`"max_inclusive":7,"min_inclusive":3`, `"max_inclusive":1,"min_inclusive":1`}, "basalt", 20 * 7, 20 * 7},
		{"gold instead of basalt", []string{`"minecraft:basalt"`, `"minecraft:gold_block"`}, "gold_block", 20 * 63, 20 * 575},
	} {
		p := patchesOf(t, c.changes...)
		wanted := parse(t, f, "minecraft:"+c.wants)
		n := 0
		for seed := range int64(20) {
			a := netherrackArea(t, f)
			p.Place(a, random.NewXoroshiro(seed), 8, 50, 8)
			for _, ch := range a.Chunks {
				for _, s := range ch.States {
					if s == wanted {
						n++
					}
				}
			}
		}
		if n < c.min || n > c.max {
			t.Errorf("%s: %d blocks in 20, want %d to %d", c.name, n, c.min, c.max)
		}
	}
}

// Where the ground does not fit nothing changes at all.
func TestPatchesStopWhenTheGroundDoesNotFit(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name string
		at   [3]int32
		feat Feature
		dig  bool // netherrack below
	}{
		{"stone ground", [3]int32{8, 50, 8}, patchesOf(t), false},
		{"a target of stone in netherrack", [3]int32{8, 50, 8}, patchesOf(t, `"target":"minecraft:netherrack"`, `"target":"minecraft:stone"`), true},
		{"at the bottom of the world", [3]int32{8, -63, 8}, patchesOf(t), true},
	} {
		var a *Area
		if c.dig {
			a = netherrackArea(t, f)
		} else {
			a = flatArea(f, 60)
		}
		before := keepArea(a)
		if c.feat.Place(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2]) {
			t.Errorf("%s: a patch", c.name)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

func TestPatchesTakeNoMemory(t *testing.T) {
	f := realFacts(t)
	p, a, netherrack := patchesOf(t), netherrackArea(t, f), parse(t, f, "minecraft:netherrack")
	r := random.NewXoroshiro(1)
	run := func() {
		a.Set(8, 50, 8, netherrack) // leave the ground below the patch as it was
		p.Place(a, r, 8, 50, 8)
	}
	run() // warm up
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkPatches(b *testing.B) {
	f := realFacts(b)
	p, a, netherrack := patchesOf(b), netherrackArea(b, f), parse(b, f, "minecraft:netherrack")
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		a.Set(8, 50, 8, netherrack)
		p.Place(a, r, 8, 50, 8)
	}
}
