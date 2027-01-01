package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// shaft returns an area with a shaft of one block in stone, three blocks deep.
func shaft(f *Facts, x, y, z int32) *Area {
	a := flatArea(f, 90)
	for k := range int32(3) {
		a.Set(x, y+k, z, f.Air)
	}
	return a
}

// TestCarpetCoins lays moss into shafts of the first chunk. The game gave these sides to the first four carpets of it with the seed 1234
// (pale_coin2.py of the oracle), and none of them depends on the place inside the chunk.
func TestCarpetCoins(t *testing.T) {
	f := realFacts(t)
	moss, err := testBook(t).Feature(json.RawMessage(`{"type":"simple_block","to_place":"pale_moss_carpet"}`))
	if err != nil {
		t.Fatal(err)
	}
	a := shaft(f, 3, 70, 5)
	a.Seed = 1234
	for i, want := range []string{"1121", "1222", "2111", "2212"} {
		z := int32(5 + 3*i)
		for k := range int32(3) {
			a.Set(3, 70+k, z, f.Air)
		}
		if !moss.Place(a, random.NewXoroshiro(9), 3, 70, z) {
			t.Fatal("no moss")
		}
		got := ""
		for _, side := range [4]string{"north", "east", "south", "west"} {
			got += map[string]string{"none": "0", "low": "1", "tall": "2"}[f.Value(a.Get(3, 70, z), side)]
		}
		if got != want {
			t.Errorf("carpet %d has the sides %s, want %s", i, got, want)
		}
	}
}

// TestCarpetSides checks that only sides that could be tall take a coin.
func TestCarpetSides(t *testing.T) {
	f := realFacts(t)
	m := testBook(t).carpet
	stone := parse(t, f, "minecraft:stone")
	next := func(a *Area) (l [20]bool) {
		for i := range l {
			l[i] = a.Shared().Bool()
		}
		return l
	}
	after := func(n int) [20]bool {
		a := flatArea(f, 60)
		for range n {
			a.Shared().Bool()
		}
		return next(a)
	}
	for _, c := range []struct {
		tall, low int // how many sides have a wall of two blocks or of one
		roof      bool
		coins     int
	}{{0, 0, false, 0}, {1, 0, false, 1}, {3, 1, false, 3}, {0, 4, false, 0}, {4, 0, false, 4}, {4, 0, true, 0}} {
		a := flatArea(f, 60)
		for i, s := range compass {
			if i < c.tall+c.low {
				a.Set(8+s[0], 60, 8+s[1], stone)
			}
			if i < c.tall {
				a.Set(8+s[0], 61, 8+s[1], stone)
			}
		}
		if c.roof {
			a.Set(8, 61, 8, stone)
		}
		m.put(a, 8, 60, 8)
		if next(a) != after(c.coins) {
			t.Errorf("%d tall and %d low walls, roof %v: not %d coins", c.tall, c.low, c.roof, c.coins)
		}
	}
}

// TestCarpetTouched grows a log beside moss or on top of it. All sides are looked at then, also those whose wall came after the moss.
func TestCarpetTouched(t *testing.T) {
	f := realFacts(t)
	stone, log := parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:oak_log")
	m := f.carpet
	for _, c := range []struct {
		name         string
		sides, above [4]uint8 // of the moss and of that above it, which is not there when all are 0
		walls        [4]int32 // how high they are when the tree comes
		touch        [3]int32
		want         State
	}{
		{"a log beside", [4]uint8{0, 0, 0, 0}, [4]uint8{}, [4]int32{}, [3]int32{1, 0, 0}, m.lower[0][1][0][0]},
		{"a tall side stays", [4]uint8{2, 0, 1, 0}, [4]uint8{1, 0, 0, 0}, [4]int32{2, 0, 1, 0}, [3]int32{-1, 0, 0}, m.lower[2][0][1][1]},
		{"a wall that came later", [4]uint8{0, 0, 0, 0}, [4]uint8{}, [4]int32{0, 0, 2, 0}, [3]int32{1, 0, 0}, m.lower[0][1][1][0]},
		{"a log on top", [4]uint8{2, 1, 0, 2}, [4]uint8{1, 0, 0, 1}, [4]int32{2, 2, 0, 2}, [3]int32{0, 1, 0}, m.lower[1][1][0][1]},
	} {
		a := flatArea(f, 60)
		a.Set(8, 60, 8, m.lower[c.sides[0]][c.sides[1]][c.sides[2]][c.sides[3]])
		if c.above != [4]uint8{} {
			a.Set(8, 61, 8, m.upper[c.above[0]][c.above[1]][c.above[2]][c.above[3]])
		}
		for i, s := range compass {
			for k := range c.walls[i] {
				a.Set(8+s[0], 60+k, 8+s[1], stone)
			}
		}
		paleTree(a, log, f.Air, [][3]int32{{8 + c.touch[0], 60 + c.touch[1], 8 + c.touch[2]}}, nil)
		a.grown.mark()
		a.countLeaves()
		a.settle()
		if got := a.Get(8, 60, 8); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, f.Data.AppendState(nil, registry.State(got)), f.Data.AppendState(nil, registry.State(c.want)))
		}
	}
}

func BenchmarkCarpet(b *testing.B) {
	f := realFacts(b)
	m := testBook(b).carpet
	a := shaft(f, 3, 70, 5)
	b.ReportAllocs()
	for b.Loop() {
		m.put(a, 3, 70, 5)
		a.Set(3, 71, 5, f.Air)
	}
}
