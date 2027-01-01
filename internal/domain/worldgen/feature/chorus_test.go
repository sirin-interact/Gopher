package feature

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// told is a source whose bounded numbers are given.
type told struct {
	*random.Xoroshiro
	tb      testing.TB
	numbers []int32
}

func (s *told) IntN(n int32) int32 {
	if len(s.numbers) == 0 || s.numbers[0] >= n {
		s.tb.Fatalf("a number below %d is asked for, %v are left", n, s.numbers)
	}
	v := s.numbers[0]
	s.numbers = s.numbers[1:]
	return v
}

// chorusField is air over end stone, which ends at 59.
func chorusField(tb testing.TB) *Area {
	a := flatArea(realFacts(tb), 59)
	stone := parse(tb, a.Facts, "minecraft:end_stone")
	for x := int32(-16); x < 32; x++ {
		for z := int32(-16); z < 32; z++ {
			a.Set(x, 59, z, stone)
		}
	}
	return a
}

// chorus lists the plants around a place with their arms, such as "0 1 0 du", and the flowers.
func chorus(a *Area, x, y, z int32) (l []string) {
	for dy := int32(0); dy < 30; dy++ {
		for dz := int32(-6); dz <= 6; dz++ {
			for dx := int32(-6); dx <= 6; dx++ {
				switch s := a.Get(x+dx, y+dy, z+dz); a.name(s) {
				case "minecraft:chorus_plant":
					arms := ""
					for _, side := range []string{"down", "up", "north", "east", "south", "west"} {
						if a.Value(s, side) == "true" {
							arms += side[:1]
						}
					}
					l = append(l, fmt.Sprint(dx, dy, dz, " ", arms))
				case "minecraft:chorus_flower":
					l = append(l, fmt.Sprint(dx, dy, dz, " flower ", a.Value(s, "age")))
				}
			}
		}
	}
	return l
}

func TestChorusPlant(t *testing.T) {
	f := endOf(t, `{"type":"chorus_plant"}`)
	for _, c := range []struct {
		name    string
		blocks  map[[3]int32]string // around the start before it grows
		numbers []int32
		want    string
	}{
		{"no branch of the branch", nil, []int32{0, 0, 1, 2, 0},
			"0 0 0 du, 0 1 0 du, 0 2 0 de, 1 2 0 uw, 1 3 0 du, 1 4 0 du, 1 5 0 flower 5"},
		{"two tries to one side", nil, []int32{0, 1, 3, 0, 0, 3},
			"0 0 0 du, 0 1 0 du, -1 2 0 ue, 0 2 0 dw, -1 3 0 flower 5"},
		{"no room for the branch", map[[3]int32]string{{2, 2, 0}: "water"}, []int32{0, 0, 1},
			"0 0 0 du, 0 1 0 du, 0 2 0 flower 5"},
		{"a wall beside the stem", map[[3]int32]string{{1, 3, 0}: "stone"}, []int32{3},
			"0 0 0 du, 0 1 0 du, 0 2 0 d"},
		{"a block beside the first step", map[[3]int32]string{{0, 1, 1}: "stone"}, []int32{0},
			"0 0 0 d"},
		{"no branch back over the stem that it came from", nil, []int32{0, 0, 2, 0, 1, 0},
			"0 0 0 du, 0 1 0 du, 0 2 0 ds, 0 2 1 un, 0 3 1 flower 5"},
		{"a block over the stem is no hindrance", map[[3]int32]string{{0, 1, 0}: "stone", {0, 3, 1}: "stone"}, []int32{0, 0, 2, 0, 0},
			"0 0 0 du, 0 1 0 du, 0 2 0 ds, 0 2 1 un, 0 3 1 flower 5"},
		{"caves and nothing are air", map[[3]int32]string{{0, 0, 0}: "cave_air", {1, 1, 0}: "void_air"}, []int32{0, 0, 2, 0, 0},
			"0 0 0 du, 0 1 0 du, 0 2 0 ds, 0 2 1 un, 0 3 1 flower 5"},
		{"plants beside the start and above the end", map[[3]int32]string{{1, 0, 0}: "chorus_flower", {0, 0, -1}: "chorus_plant", {0, 3, 0}: "chorus_flower", {0, 2, 1}: "stone"}, []int32{0},
			"0 0 -1 , 0 0 0 dune, 1 0 0 flower 0, 0 1 0 d, 0 3 0 flower 0"},
	} {
		a := chorusField(t)
		for p, name := range c.blocks {
			a.Set(8+p[0], 60+p[1], 8+p[2], parse(t, a.Facts, "minecraft:"+name))
		}
		r := &told{Xoroshiro: random.NewXoroshiro(1), tb: t, numbers: slices.Clone(c.numbers)}
		if !f.Place(a, r, 8, 60, 8) {
			t.Errorf("%s: nothing grew", c.name)
		}
		if got := strings.Join(chorus(a, 8, 60, 8), ", "); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
		if len(r.numbers) > 0 {
			t.Errorf("%s: the numbers %v are left", c.name, r.numbers)
		}
		checkHeights(t, a)
	}
}

// TestChorusStart tries places where nothing grows: no number is taken and nothing changes.
func TestChorusStart(t *testing.T) {
	f := endOf(t, `{"type":"chorus_plant"}`)
	for _, c := range [][2]string{{"stone", "air"}, {"chorus_plant", "air"}, {"end_stone", "water"}, {"end_stone", "chorus_plant"}, {"end_stone", "short_grass"}} {
		a := chorusField(t)
		below, at := parse(t, a.Facts, "minecraft:"+c[0]), parse(t, a.Facts, "minecraft:"+c[1])
		a.Set(8, 59, 8, below)
		a.Set(8, 60, 8, at)
		if f.Place(a, &told{tb: t}, 8, 60, 8) || a.Get(8, 60, 8) != at || a.Get(8, 61, 8) != a.Air {
			t.Errorf("a plant grew in %s on %s", c[1], c[0])
		}
	}
}

// TestChorusAtTheTop grows through the top of the world: what would be above it is free for the next branch.
func TestChorusAtTheTop(t *testing.T) {
	f := endOf(t, `{"type":"chorus_plant"}`)
	a := chorusField(t)
	a.Set(8, 316, 8, parse(t, a.Facts, "minecraft:end_stone"))
	// The stem ends with the world. Two branches begin there, and the second is not in the way of the first, though both go on to the same side.
	f.Place(a, &told{Xoroshiro: random.NewXoroshiro(1), tb: t, numbers: []int32{0, 2, 1, 0, 1, 2, 0, 0, 2, 0, 1, 1, 0, 0, 3, 0, 0}}, 8, 317, 8)
	if got, want := strings.Join(chorus(a, 8, 317, 8), ", "), "0 0 0 du, 0 1 0 du, 0 2 0 desw, 1 2 0 w, -1 2 0 e, 0 2 1 n"; !sameList(got, want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func sameList(a, b string) bool {
	l, m := strings.Split(a, ", "), strings.Split(b, ", ")
	slices.Sort(l)
	slices.Sort(m)
	return slices.Equal(l, m)
}

func TestChorusTakesNoMemory(t *testing.T) {
	f, a, r := endOf(t, `{"type":"chorus_plant"}`), chorusField(t), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(100, func() { f.Place(a, r, 8, 60, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkChorus(b *testing.B) {
	f, a, clean, r := endOf(b, `{"type":"chorus_plant"}`), chorusField(b), chorusField(b), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		f.Place(a, r, 8, 60, 8)
		b.StopTimer()
		for i, c := range a.Chunks {
			copy(c.States[(60+64)<<8:(90+64)<<8], clean.Chunks[i].States[(60+64)<<8:])
			c.Heights = clean.Chunks[i].Heights
		}
		b.StartTimer()
	}
}
