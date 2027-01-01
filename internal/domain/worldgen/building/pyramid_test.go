package building

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// buildPyramid puts a pyramid down in all chunks that it touches, one after the other in an order of their own. Its box begins at 0 y 0.
func buildPyramid(t *testing.T, p *Planner, seed int64, y int32, facing geom.Face, chunks [][2]int32) *feature.Area {
	t.Helper()
	l, err := readPyramid(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	of := l.(*pyramid)
	piece := &pyramidPiece{templePiece{of: &of.temple, box: Box{0, 64, 0, 20, 78, 20}, facing: facing, settled: settled{known: true, y: y}}, of}
	world := flatArea(p.book.Facts, y)
	for _, c := range chunks {
		var around [9]*feature.Chunk
		for i := range around {
			around[i] = &feature.Chunk{X: c[0] + int32(i%3) - 1, Z: c[1] + int32(i/3) - 1, States: make([]feature.State, 384<<8), Biomes: make([]uint16, 384<<8)}
		}
		around[4] = world.Chunks[(c[1]+1)*3+c[0]+1]
		a := feature.NewArea(p.book.Facts, seed, -64, 320, 63, around)
		piece.place(&job{p: p, a: a, r: random.NewXoroshiro(7), box: Box{c[0] << 4, -63, c[1] << 4, c[0]<<4 + 15, 319, c[1]<<4 + 15}})
	}
	return world
}

// TestPyramidRoom builds the pyramid that the game put at 0 0 into a world with the seed 1, at three heights (x/grid-1, -101 and -201 of the oracle).
func TestPyramidRoom(t *testing.T) {
	p := drawnPlanner(t)
	for _, c := range []struct {
		y     int32
		roof  [5]string // from north to south: s for sand, # for sandstone, S for sand that hides something
		below [][3]int32
	}{
		{67, [5]string{"ss###", "#sss#", "s#sSs", "s#s#s", "#ssss"}, [][3]int32{{16, -1, 13}, {16, -1, 15}, {17, -2, 11}, {18, -3, 13}, {19, -3, 13}}},
		{68, [5]string{"ss###", "#Sss#", "s#s#s", "s#s#s", "#ssss"}, [][3]int32{{13, -2, 13}, {14, -1, 15}, {15, -3, 15}, {17, -3, 12}, {17, -2, 11}}},
		{66, [5]string{"ss###", "#sss#", "s#s#s", "s#s#s", "#Ssss"}, [][3]int32{{15, -3, 13}, {15, -2, 13}, {15, -1, 13}, {16, -1, 15}, {17, -1, 15}, {18, -2, 13}}},
	} {
		for _, chunks := range [][][2]int32{{{0, 0}, {1, 0}, {0, 1}, {1, 1}}, {{1, 1}, {0, 1}, {1, 0}, {0, 0}}} {
			a := buildPyramid(t, p, 1, c.y, geom.South, chunks)
			mark := func(x, y, z int32) byte {
				switch string(p.Data.Blocks[a.Block(a.Get(x, y, z))].Key) {
				case "minecraft:sand":
					return 's'
				case "minecraft:sandstone":
					return '#'
				case "minecraft:suspicious_sand":
					return 'S'
				}
				return '?'
			}
			for z, row := range c.roof {
				got := ""
				for x := range int32(5) {
					got += string(mark(14+x, c.y, 11+int32(z)))
				}
				if got != row {
					t.Errorf("height %d, row %d of the roof: %s, want %s", c.y, z, got, row)
				}
			}
			var got [][3]int32
			for y := c.y - 3; y < c.y; y++ {
				for z := range int32(21) {
					for x := range int32(21) {
						if mark(x, y, z) == 'S' {
							got = append(got, [3]int32{x, y - c.y, z})
							var seed int64
							if tile := a.Tile(x, y, z); tile != nil {
								seed, _ = tile.Int64("LootTableSeed")
							}
							if seed != packed(geom.BlockPos{X: x, Y: y, Z: z}) {
								t.Errorf("nothing is hidden at %d %d %d", x, y, z)
							}
						}
					}
				}
			}
			slices.SortFunc(got, func(a, b [3]int32) int { return slices.Compare(a[:], b[:]) })
			if !slices.Equal(got, c.below) {
				t.Errorf("height %d: suspicious sand at %v, want %v", c.y, got, c.below)
			}
		}
	}
}

func TestPackedPlace(t *testing.T) {
	if n := packed(geom.BlockPos{X: 10830, Y: 72, Z: -7957}); n != 2977202577518664 { // as in the sample overworld-desert_pyramid
		t.Errorf("the place is %d", n)
	}
}

// TestPyramidHides looks at all four directions: 5 to 7 blocks in the room and one in its roof.
func TestPyramidHides(t *testing.T) {
	p := drawnPlanner(t)
	sizes := map[int]bool{}
	for _, facing := range []geom.Face{geom.North, geom.East, geom.South, geom.West} {
		for seed := range int64(12) {
			a := buildPyramid(t, p, seed, 70, facing, [][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}})
			below, roof := 0, 0
			for _, c := range a.Chunks {
				for _, tile := range c.Tiles {
					if s, _ := tile.Data.String("LootTable"); s != buried {
						continue
					}
					if tile.Y == 70 {
						roof++
					} else if tile.Y < 70 && tile.Y >= 67 {
						below++
					}
				}
			}
			if roof != 1 || below < 5 || below > 7 {
				t.Fatalf("facing %v, seed %d: %d in the roof and %d below", facing, seed, roof, below)
			}
			sizes[below] = true
		}
	}
	if len(sizes) != 3 {
		t.Errorf("always %v below the roof", sizes)
	}
}

func BenchmarkPyramidRoom(b *testing.B) {
	p := drawnPlanner(b)
	l, err := readPyramid(p, nil)
	if err != nil {
		b.Fatal(err)
	}
	of := l.(*pyramid)
	piece := &pyramidPiece{templePiece{of: &of.temple, box: Box{0, 64, 0, 20, 78, 20}, facing: geom.South}, of}
	j := &job{p: p, a: flatArea(p.book.Facts, 70), r: random.NewXoroshiro(7), box: Box{200, -63, 200, 215, 319, 215}} // nothing of it lies in the chunk
	b.ReportAllocs()
	for b.Loop() {
		piece.hide(j, Box{0, 70, 0, 20, 84, 20})
	}
}
