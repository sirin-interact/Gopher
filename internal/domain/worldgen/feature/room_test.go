package feature

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func testRoom(tb testing.TB) Feature {
	tb.Helper()
	p, err := testBook(tb).Feature([]byte(`{"type":"monster_room"}`))
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// rockWith returns rock with doors, which are columns of two blocks of air from y 20 on.
func rockWith(f *Facts, doors ...[2]int32) *Area {
	a := flatArea(f, 60)
	for _, d := range doors {
		a.Set(d[0], 20, d[1], f.Air)
		a.Set(d[0], 21, d[1], f.Air)
	}
	return a
}

// seen draws a layer of 11 by 11 blocks around 8 8 with a letter for each block.
func seen(a *Area, y int32) string {
	var b strings.Builder
	for z := int32(3); z <= 13; z++ {
		for x := int32(3); x <= 13; x++ {
			n := strings.TrimPrefix(a.name(a.Get(x, y, z)), "minecraft:")
			switch {
			case n == "air":
				b.WriteByte(' ')
			case n == "cave_air":
				b.WriteByte('.')
			case n == "stone":
				b.WriteByte('#')
			case n == "chest": // the side that it looks to
				b.WriteByte(a.Value(a.Get(x, y, z), "facing")[0] - 'a' + 'A')
			default:
				b.WriteByte(n[0])
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestRoomShape(t *testing.T) {
	a := rockWith(realFacts(t), [2]int32{11, 7}, [2]int32{11, 8})
	// 3 to the walls in the west and east, 4 in the north and south. All of the floor is mossy but for its first block. Both chests are tried at one place, where the
	// first one leaves no room for the second. The last number is the mob.
	numbers := append([]int32{0, 1, 0}, slices.Repeat([]int32{1}, 62)...)
	numbers = append(numbers, 0, 1, 0, 1, 0, 1, 0, 1, 3)
	if !testRoom(t).Place(a, &fixed{Source: random.NewXoroshiro(1), ints: numbers}, 8, 20, 8) {
		t.Fatal("no room")
	}
	const rock, wall, row = "###########\n", "##ccccccc##\n", "##c.....c##\n"
	// A door stays as it is on the floor and is air of a cave above, and so is the block over it, which nothing holds.
	for y, want := range map[int32]string{
		18: strings.Repeat(rock, 11),
		19: rock + "##cmmmmmm##\n" + strings.Repeat("##mmmmmmm##\n", 8) + rock,
		20: rock + wall + row + "##cE....c##\n" + "##c..... ##\n##c..s.. ##\n" + row + row + row + wall + rock,
		21: rock + wall + row + row + "##c......##\n##c......##\n" + row + row + row + wall + rock,
		22: rock + wall + row + row + "##c......##\n##c......##\n" + row + row + row + wall + rock,
		23: rock + wall + strings.Repeat(row, 7) + wall + rock,
		24: strings.Repeat(rock, 11),
	} {
		if got := seen(a, y); got != want {
			t.Errorf("layer %d:\n%swant\n%s", y, got, want)
		}
	}
	if e, _ := a.Tile(8, 20, 8).Compound("SpawnData"); e == nil || !strings.Contains(fmt.Sprint(e.Get("entity")), "spider") {
		t.Errorf("the spawner holds %v", e)
	}
}

func TestRoomDoors(t *testing.T) {
	f := realFacts(t)
	small := func() *fixed { return &fixed{Source: random.NewXoroshiro(1), ints: []int32{0}} } // 3 to all walls
	doors := [][2]int32{{5, 5}, {11, 11}, {8, 5}, {5, 8}, {11, 7}, {9, 11}}                    // the first two are corners
	for n := range len(doors) + 1 {
		if got := testRoom(t).Place(rockWith(f, doors[:n]...), small(), 8, 20, 8); got != (n >= 1 && n <= 5) {
			t.Errorf("%d doors: %v", n, got)
		}
	}
	for name, change := range map[string]func(a *Area){
		"a door of one block":  func(a *Area) { a.Set(8, 21, 5, a.Get(0, 0, 0)) },
		"a hole in the floor":  func(a *Area) { a.Set(11, 19, 11, a.Air) },
		"a hole in the roof":   func(a *Area) { a.Set(5, 24, 11, a.CaveAir) },
		"a torch in the floor": func(a *Area) { a.Set(8, 19, 8, parse(t, f, "minecraft:torch")) },
		"water in the door":    func(a *Area) { a.Set(8, 20, 5, parse(t, f, "minecraft:water")) },
	} {
		a := rockWith(f, doors[2])
		change(a)
		draw := small()
		if testRoom(t).Place(a, draw, 8, 20, 8) || draw.n != 2 {
			t.Errorf("%s: a room, or %d numbers", name, draw.n)
		}
	}
	for y, want := range map[int32]bool{-64: false, -63: true, 315: true, 316: false} { // the floor and the ceiling have to be there
		a := flatArea(f, 320)
		a.Set(8, y, 5, a.Air)
		a.Set(8, y+1, 5, a.Air)
		if got := testRoom(t).Place(a, small(), 8, y, 8); got != want {
			t.Errorf("at the height %d: %v", y, got)
		}
		if below := a.Get(8, -64, 7); y == -63 && below != a.CaveAir {
			t.Error("a floor with nothing below it stays")
		}
	}
}

func TestRoomKeeps(t *testing.T) {
	f := realFacts(t)
	bedrock, chest, gold := parse(t, f, "minecraft:bedrock"), parse(t, f, "minecraft:chest"), parse(t, f, "minecraft:gold_block")
	a := rockWith(f, [2]int32{8, 5})
	a.Set(6, 22, 6, bedrock)  // inside
	a.Set(7, 22, 6, gold)     // inside
	a.Set(5, 21, 9, bedrock)  // in a wall
	a.Set(8, 22, 5, bedrock)  // over the door
	a.Set(8, 19, 10, bedrock) // in the floor: it takes its number
	a.Set(7, 19, 10, chest)   // in the floor: it takes none
	draw := &fixed{Source: random.NewXoroshiro(1), ints: []int32{0}}
	if !testRoom(t).Place(a, draw, 8, 20, 8) {
		t.Fatal("no room")
	}
	for _, c := range []struct {
		x, y, z int32
		want    State
	}{{6, 22, 6, bedrock}, {7, 22, 6, a.CaveAir}, {5, 21, 9, bedrock}, {8, 22, 5, a.CaveAir}, {8, 19, 10, bedrock}, {7, 19, 10, chest}} {
		if got := a.Get(c.x, c.y, c.z); got != c.want {
			t.Errorf("%s at %d %d %d", a.name(got), c.x, c.y, c.z)
		}
	}
	// Two for the size, 48 for the floor, six tries for chests in a corner, one for the mob.
	if want := 2 + 48 + 12 + 1; draw.n != want {
		t.Errorf("%d numbers, want %d", draw.n, want)
	}
}

func TestRoomChests(t *testing.T) {
	f := realFacts(t)
	looks := map[string]int{}
	both := 0
	for seed := range int64(400) {
		a := rockWith(f, [2]int32{11, 8}, [2]int32{12, 8})
		if !testRoom(t).Place(a, random.NewWorldGen(random.NewXoroshiro(seed)), 8, 20, 8) {
			t.Fatal("no room")
		}
		tiles := 0
		for _, c := range a.Chunks {
			for _, k := range c.Tiles {
				if id, _ := k.Data.String("id"); id == "minecraft:mob_spawner" {
					continue
				}
				tiles++
				if !k.Data.Has("LootTableSeed") {
					t.Fatal("a chest without loot")
				}
				side := a.Value(a.Get(k.X, k.Y, k.Z), "facing")
				walls, chests := 0, 0
				for i, d := range compass {
					switch n := a.name(a.Get(k.X+d[0], k.Y, k.Z+d[1])); {
					case n == "minecraft:chest":
						chests++
					case n == "minecraft:cobblestone":
						walls++
						if side != [4]string{"south", "west", "north", "east"}[i] {
							t.Errorf("seed %d: a chest looks %s with a wall at the side %d", seed, side, i)
						}
					}
				}
				if walls > 1 || walls+chests == 0 || walls == 0 && side != "north" {
					t.Errorf("seed %d: a chest with %d walls and %d chests beside it looks %s", seed, walls, chests, side)
				}
				looks[side]++
			}
		}
		if tiles == 2 {
			both++
		}
	}
	if len(looks) != 4 || both < 200 || both == 400 {
		t.Errorf("chests look %v, %d rooms have two", looks, both)
	}
}

// TestRoomMiddle has a chest beside the middle, so that a chest of the room can stand in the middle itself. Then there is no spawner.
func TestRoomMiddle(t *testing.T) {
	f := realFacts(t)
	a := rockWith(f, [2]int32{8, 5})
	a.Set(9, 20, 8, parse(t, f, "minecraft:chest"))
	draw := &fixed{Source: random.NewXoroshiro(1), ints: append(append([]int32{0, 0}, make([]int32, 49)...), 2)} // the middle again and again
	if !testRoom(t).Place(a, draw, 8, 20, 8) {
		t.Fatal("no room")
	}
	if got := a.Get(8, 20, 8); a.name(got) != "minecraft:chest" || a.Value(got, "facing") != "north" || !a.Tile(8, 20, 8).Has("LootTable") {
		t.Errorf("%s in the middle", a.name(got))
	}
	if want := 2 + 49 + 2 + 6; draw.n != want { // no number for a mob
		t.Errorf("%d numbers, want %d", draw.n, want)
	}
}

func BenchmarkMonsterRoom(b *testing.B) {
	p, err := testBook(b).Feature([]byte(`{"type":"monster_room"}`))
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		name string
		y    int32
		want bool
	}{{"rock", 20, false}, {"cave", 70, false}, {"surface", 60, false}, {"room", 40, true}} {
		b.Run(c.name, func(b *testing.B) {
			a := flatArea(realFacts(b), 60)
			a.Set(11, 40, 8, a.Air)
			a.Set(11, 41, 8, a.Air)
			r := &fixed{Source: random.NewXoroshiro(3), ints: []int32{0}} // always the smallest room, and so each one does the work of the first
			b.ReportAllocs()
			for b.Loop() {
				r.n = 0
				if p.Place(a, r, 8, c.y, 8) != c.want {
					b.Fatal("a room or none")
				}
			}
		})
	}
}
