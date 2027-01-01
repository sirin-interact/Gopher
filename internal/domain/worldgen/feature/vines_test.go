package feature

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// vinesJSON is the JSON of the game, worldgen/feature/vines.json.
const vinesJSON = `{"type":"minecraft:vines"}`

func vinesOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(vinesJSON)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// nextTo is the place a vine hangs from at a side.
func nextTo(p [3]int32, side geom.Face) [3]int32 {
	n := block.Next(geom.BlockPos{X: p[0], Y: p[1], Z: p[2]}, side)
	return [3]int32{n.X, n.Y, n.Z}
}

// A vine hangs from the first side that holds it, above first. Pins what was compared with the game.
func TestVinesHangFromOneSide(t *testing.T) {
	f := realFacts(t)
	stone, v := parse(t, f, "minecraft:stone"), vinesOf(t).(*vines)
	for i, side := range vineSides {
		a := flatArea(f, 60)
		p := nextTo([3]int32{8, 60, 8}, side)
		a.Set(p[0], p[1], p[2], stone)
		if !v.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
			t.Fatalf("%v: no vine", side)
		}
		if got := a.ofBlock(v[i]); len(got) != 1 || got[0] != [3]int32{8, 60, 8} {
			t.Errorf("%v: %d vines at %v", side, len(got), got)
		}
		// The vine is the one the JSON asks for at that side.
		if want := parse(t, f, fmt.Sprintf("minecraft:vine[east=%t,north=%t,south=%t,up=%t,west=%t]",
			side == geom.East, side == geom.North, side == geom.South, side == geom.Up, side == geom.West)); v[i] != want {
			t.Errorf("%v: the state is not the one of %v", side, want)
		}
		if a.Get(p[0], p[1], p[2]) != stone {
			t.Errorf("%v: the side is no longer stone", side)
		}
	}
}

// The sides are tried in order: above before the four sides, and west before east.
func TestVinesTakeTheFirstSide(t *testing.T) {
	f := realFacts(t)
	stone, v := parse(t, f, "minecraft:stone"), vinesOf(t).(*vines)
	for _, c := range []struct {
		name string
		at   [][3]int32
		want State
	}{
		{"stone above and beside", [][3]int32{{8, 61, 8}, {8, 60, 7}}, v[0]},
		{"stone west and east", [][3]int32{{7, 60, 8}, {9, 60, 8}}, v[3]},
	} {
		a := flatArea(f, 60)
		for _, p := range c.at {
			a.Set(p[0], p[1], p[2], stone)
		}
		if !v.Place(a, random.NewXoroshiro(1), 8, 60, 8) {
			t.Fatalf("%s: no vine", c.name)
		}
		if got := a.Get(8, 60, 8); got != c.want {
			t.Errorf("%s: the vine is %d, want %d", c.name, got, c.want)
		}
	}
}

// Where nothing holds it nothing changes at all.
func TestVinesStopWhenNothingHolds(t *testing.T) {
	f := realFacts(t)
	v := vinesOf(t)
	for _, c := range []struct {
		name string
		at   [3]int32
	}{
		{"air on every side", [3]int32{8, 60, 8}},
		{"stone on every side", [3]int32{8, 59, 8}},
	} {
		a := flatArea(f, 60)
		if c.name == "stone on every side" {
			for _, p := range [][3]int32{{8, 61, 8}, {7, 60, 8}, {9, 60, 8}, {8, 60, 7}, {8, 60, 9}} {
				a.Set(p[0], p[1], p[2], parse(t, f, "minecraft:stone"))
			}
		}
		before := keepArea(a)
		if v.Place(a, random.NewXoroshiro(1), c.at[0], c.at[1], c.at[2]) {
			t.Errorf("%s: a vine", c.name)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

func TestVinesTakeNoMemory(t *testing.T) {
	f := realFacts(t)
	v, a := vinesOf(t), flatArea(f, 60)
	a.Set(8, 60, 7, parse(t, f, "minecraft:stone"))
	r := random.NewXoroshiro(1)
	run := func() { v.Place(a, r, 8, 60, 8); a.Set(8, 60, 8, a.Air) }
	run() // warm up
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkVines(b *testing.B) {
	f := realFacts(b)
	v, a := vinesOf(b), flatArea(f, 60)
	a.Set(8, 60, 7, parse(b, f, "minecraft:stone"))
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		v.Place(a, r, 8, 60, 8)
		a.Set(8, 60, 8, a.Air)
	}
}
