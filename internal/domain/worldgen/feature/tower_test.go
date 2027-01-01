package feature

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func endOf(tb testing.TB, form string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(form))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

func towerOf(tb testing.TB, form string) Feature {
	tb.Helper()
	return endOf(tb, `{"type":"end_spike",`+form+`}`)
}

// TestTowerShape compares towers in stone with what the game made of the same numbers.
func TestTowerShape(t *testing.T) {
	f := realFacts(t)
	obsidian, air := parse(t, f, "minecraft:obsidian"), f.Air
	for _, c := range []struct{ radius, height, columns, wide int32 }{ // the columns are those of the game
		{0, 90, 1, 0}, {1, 90, 9, 1}, {2, 90, 21, 2}, {-2, 90, 21, 2}, {3, 90, 37, 3}, {4, 90, 57, 4}, {5, 90, 89, 5}, {6, 90, 121, 6}, {9, 90, 261, 9}, {14, 90, 621, 14},
		{3, 50, 37, 3}, {3, 56, 37, 3}, {3, 64, 37, 3}, {3, 66, 37, 3}, {3, 312, 37, 3},
	} {
		a := flatArea(f, 320)
		towerOf(t, fmt.Sprintf(`"spikes":[{"centerX":8,"centerZ":7,"radius":%d,"height":%d}]`, c.radius, c.height)).Place(a, random.NewXoroshiro(1), 0, 0, 0)
		if n := int32(len(a.ofBlock(obsidian))); n != c.columns*(c.height+64) {
			t.Errorf("%+v: %d blocks of obsidian", c, n)
		}
		side := 2*c.wide + 1
		want := max(min(c.height+11, 320)-66, 0) * side * side // and then what is not air of that
		if c.height > 66 {
			want -= (c.height - 66) * c.columns
		}
		for _, y := range []int32{c.height, c.height + 1} { // bedrock and fire
			if y >= 66 && y < c.height+11 {
				want--
			}
		}
		if n := int32(len(a.ofBlock(air))); n != want {
			t.Errorf("%+v: %d blocks of air, want %d", c, n, want)
		}
		if b, s := f.Value(a.Get(8, c.height+1, 7), "age"), a.Get(8, c.height, 7); b != "0" || s != parse(t, f, "minecraft:bedrock") {
			t.Errorf("%+v: no fire on bedrock", c)
		}
		checkHeights(t, a)
	}
}

// checkHeights compares the height maps of an area with new ones.
func checkHeights(t *testing.T, a *Area) {
	t.Helper()
	for _, c := range a.Chunks {
		n := &Chunk{States: c.States}
		a.measure(n, a.Bottom, living)
		for _, kind := range []int{Surface, Floor, Blocking, BlockingNoLeaves} {
			if n.Heights[kind] != c.Heights[kind] {
				t.Fatalf("the height map %d of the chunk %d %d is wrong", kind, c.X, c.Z)
			}
		}
	}
}

// TestTowerCage looks at the bars of a tower that is guarded: 16 in each of three walls that stand on it, and 25 as a roof.
func TestTowerCage(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	towerOf(t, `"spikes":[{"centerX":8,"centerZ":8,"radius":3,"height":90,"guarded":true}]`).Place(a, random.NewXoroshiro(1), 0, 0, 0)
	arms := map[string]int{}
	for y := int32(89); y < 96; y++ {
		for x := int32(5); x < 12; x++ {
			for z := int32(5); z < 12; z++ {
				s := a.Get(x, y, z)
				if !strings.HasPrefix(f.name(s), "minecraft:iron_bars") {
					continue
				}
				arm := ""
				for i, side := range []string{"north", "east", "south", "west"} {
					has := f.Value(s, side) == "true"
					if beside := strings.HasPrefix(f.name(a.Get(x+compass[i][0], y, z+compass[i][1])), "minecraft:iron_bars"); beside != has {
						t.Errorf("the bar at %d %d %d has the arm %s: %v", x, y, z, side, has)
					}
					if has {
						arm += side[:1]
					}
				}
				arms[fmt.Sprint(y, len(arm))]++
			}
		}
	}
	if want := (map[string]int{"90 2": 16, "91 2": 16, "92 2": 16, "93 2": 4, "93 3": 12, "93 4": 9}); fmt.Sprint(arms) != fmt.Sprint(want) {
		t.Errorf("bars by height and arms: %v, want %v", arms, want)
	}
}

func (f *Facts) name(s State) string { return string(f.Data.Blocks[f.Block(s)].Key) }

// TestTowerCrystal looks at what stands on towers, and that each of them takes one number.
func TestTowerCrystal(t *testing.T) {
	f := realFacts(t)
	tower := towerOf(t, `"spikes":[{"centerX":3,"centerZ":4,"height":70},{"centerX":17,"height":9},{"centerX":12,"centerZ":13,"radius":1,"height":-90}],"crystal_invulnerable":true,"crystal_beam_target":[1,2,3]`)
	a, r, same := flatArea(f, 60), random.NewXoroshiro(5), random.NewXoroshiro(5)
	tower.Place(a, r, 15, 300, 0)
	l := a.Chunks[4].Beings
	if len(l) != 2 || len(a.Chunks[5].Beings) != 0 {
		t.Fatalf("%d crystals", len(l))
	}
	for i, at := range [][3]float64{{3.5, 71, 4.5}, {12.5, -89, 13.5}} {
		pos, _ := l[i].List("Pos")
		look, _ := l[i].List("Rotation")
		beam, _ := l[i].Get("beam_target")
		if pos.Items[0] != at[0] || pos.Items[1] != at[1] || pos.Items[2] != at[2] || look.Items[0] != same.Float()*360 || look.Items[1] != float32(0) || !slices.Equal(beam.([]int32), []int32{1, 2, 3}) || !l[i].Has("Invulnerable") {
			t.Errorf("the crystal %d is %v", i, l[i])
		}
	}
	if r.Long() != same.Long() {
		t.Error("the towers took more than one number each")
	}
}

// TestTowerRing compares the order of the sizes with worlds of the game. Each line has a seed and the heights, from the tower in the east on and southwards.
func TestTowerRing(t *testing.T) {
	file, err := os.Open(filepath.Join("testdata", "towers.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	n := 0
	for in := bufio.NewScanner(file); in.Scan(); n++ {
		var seed int64
		var want, got [10]int32
		p := []any{&seed}
		for i := range want {
			p = append(p, &want[i])
		}
		if _, err := fmt.Sscan(in.Text(), p...); err != nil {
			t.Fatal(err)
		}
		for i, size := range towerOrder(seed) {
			_, got[i], _ = towerSize(size)
		}
		if got != want {
			t.Errorf("seed %d: %v, want %v", seed, got, want)
		}
	}
	if n < 40 {
		t.Errorf("only %d worlds", n)
	}
}

// TestStack compares filling a column with setting each block.
func TestStack(t *testing.T) {
	f := realFacts(t)
	states := []State{f.Air, parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:water[level=0]"), parse(t, f, "minecraft:oak_leaves"), parse(t, f, "minecraft:fire")}
	r := random.NewXoroshiro(3)
	a, b := flatArea(f, 60), flatArea(f, 60)
	for range 3000 {
		x, z, from, to, s := r.IntN(52)-18, r.IntN(52)-18, r.IntN(400)-72, r.IntN(400)-72, states[r.IntN(int32(len(states)))]
		if r.IntN(3) == 0 {
			a.PutTile(x, 70, z, nbt.NewCompound())
			b.PutTile(x, 70, z, nbt.NewCompound())
		}
		a.Stack(x, z, from, to, s)
		for y := from; y < to; y++ {
			if b.Set(x, y, z, s) {
				b.chunk(x, z).dropTile(x, y, z)
			}
		}
	}
	for i, c := range a.Chunks {
		if d := b.Chunks[i]; !slices.Equal(c.States, d.States) || c.Heights != d.Heights || len(c.Tiles) != len(d.Tiles) {
			t.Fatalf("the chunk %d differs", i)
		}
	}
	checkHeights(t, a)
}

func TestNoTowerTakesNoMemory(t *testing.T) {
	f := towerOf(t, `"spikes":[]`)
	a := flatArea(realFacts(t), 60)
	r := random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(100, func() { f.Place(a, r, 3, 0, 5) }); n != 0 {
		t.Errorf("%v allocations in a chunk without a tower", n)
	}
}

func BenchmarkTower(b *testing.B) {
	f := towerOf(b, `"spikes":[{"centerX":8,"centerZ":8,"radius":5,"height":103,"guarded":true}]`)
	a := flatArea(realFacts(b), 60)
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		f.Place(a, r, 0, 0, 0)
		a.Chunks[4].Beings = a.Chunks[4].Beings[:0]
	}
}
