package building

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const version = "26.4.1"

var loadFacts = sync.OnceValues(func() (*feature.Facts, error) {
	dir := filepath.Join(os.Getenv("GOPHER_WORLDGEN_ORACLE"), "gvp")
	d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: filepath.Join(dir, version+".gvpd")})
	if err != nil {
		return nil, err
	}
	return feature.NewFacts(d)
})

// realFacts returns the blocks of the game.
func realFacts(tb testing.TB) *feature.Facts {
	tb.Helper()
	oracle.Dir(tb)
	f, err := loadFacts()
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// dataFiles reads the files of a data pack below worldgen.
type dataFiles struct{ dir string }

func (d dataFiles) JSON(kind, id string) ([]byte, error) {
	return os.ReadFile(filepath.Join(d.dir, kind, strings.TrimPrefix(id, "minecraft:")+".json"))
}

func (d dataFiles) Structure(id string) ([]byte, error) { return nil, os.ErrNotExist }

// flatArea returns nine chunks from -64 to 320 with stone up to below ground and air above, as feature.flatArea makes them.
func flatArea(f *feature.Facts, ground int32) *feature.Area {
	stone, _ := f.Parse("minecraft:stone")
	var chunks [9]*feature.Chunk
	for i := range chunks {
		c := &feature.Chunk{X: int32(i%3) - 1, Z: int32(i/3) - 1, States: make([]feature.State, 384<<8), Biomes: make([]uint16, 384<<8)}
		for k := range c.States {
			c.States[k] = f.Air
			if int32(k>>8)-64 < ground {
				c.States[k] = stone
			}
		}
		f.Measure(c, -64)
		chunks[i] = c
	}
	return feature.NewArea(f, 1, -64, 320, 63, chunks)
}

// drawnPlanner returns a planner that knows blocks but no structures.
func drawnPlanner(tb testing.TB) *Planner {
	tb.Helper()
	f := realFacts(tb)
	files := dataFiles{filepath.Join(oracle.Dir(tb), version, "data", "minecraft", "worldgen")}
	book := feature.NewBook(f, files)
	p := &Planner{Options: Options{Data: f.Data, Book: book, Files: files, Bottom: -64, Height: 384}, book: book}
	if err := p.learn(); err != nil {
		tb.Fatal(err)
	}
	return p
}

// TestSpotIsATurn checks that each way leads every place of a drawing to a place of its own inside the turned box.
func TestSpotIsATurn(t *testing.T) {
	const wide, deep = 5, 7
	for way := range 4 {
		w, d := int32(wide), int32(deep)
		if way&1 != 0 {
			w, d = d, w
		}
		seen := map[[2]int32]bool{}
		for x := range int32(wide) {
			for z := range int32(deep) {
				px, pz := spot(way, wide, deep, x, z)
				if px < 0 || px >= w || pz < 0 || pz >= d || seen[[2]int32{px, pz}] {
					t.Fatalf("way %d leads %d %d to %d %d", way, x, z, px, pz)
				}
				seen[[2]int32{px, pz}] = true
				if way == 0 && (px != x || pz != z) {
					t.Fatalf("way 0 moves %d %d", x, z)
				}
			}
		}
	}
}

// TestDrawingsAreRead counts the marks of each drawing in the file and in all four directions.
func TestDrawingsAreRead(t *testing.T) {
	p := drawnPlanner(t)
	for _, kind := range []string{"fortress", "stronghold", "temples"} {
		raw, _ := drawings.ReadFile("shapes/" + kind + ".txt")
		got, err := p.draw(kind)
		if err != nil {
			t.Fatal(err)
		}
		next := map[string]int{}
		for _, text := range strings.Split(string(raw), "\npiece ")[1:] {
			lines := strings.Split(text, "\n")
			var id string
			var wide, tall, deep int
			fmt.Sscan(lines[0], &id, &wide, &tall, &deep)
			id = "minecraft:" + id
			s := got[id][next[id]]
			next[id]++
			dots, layers := 0, 0
			for i, l := range lines {
				if strings.HasPrefix(l, "layer ") {
					layers++
					dots += strings.Count(strings.Join(lines[i+1:i+1+deep], ""), ".")
				}
			}
			if layers != tall || int(s.wide) != wide || int(s.tall) != tall || int(s.deep) != deep {
				t.Fatalf("%s: %d %d %d with %d layers became %d %d %d", id, wide, tall, deep, layers, s.wide, s.tall, s.deep)
			}
			for way, v := range s.views {
				holes := 0
				for _, c := range v.cells {
					if c == feature.Hole {
						holes++
					}
				}
				if len(v.cells) != wide*tall*deep || holes != dots {
					t.Errorf("%s way %d: %d of %d places stay as they are, not %d", id, way, holes, len(v.cells), dots)
				}
			}
		}
	}
}

func TestDrawingsWithMistakes(t *testing.T) {
	p := drawnPlanner(t)
	const good = "test 3 1 1\n# stone\nlayer 0\n#.#"
	read := func(text string) error { return (&drawing{p: p, lines: strings.Split(text, "\n")}).read() }
	if err := read(good); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"no layer":           "test 3 1 1\n# stone",
		"half a layer":       "test 3 1 2\n# stone\nlayer 0\n###",
		"a short row":        "test 3 1 1\n# stone\nlayer 0\n##",
		"an unknown mark":    "test 3 1 1\n# stone\nlayer 0\n#Q#",
		"an unknown block":   "test 3 1 1\n# no_such_block\nlayer 0\n###",
		"an unknown word":    "test 3 1 1\nwords 1 2 3",
		"no table":           good + "\nchest 0 0 0 Chest=1",
		"a row that leaves":  good + "\nrow 0 0 9",
		"a place of nothing": good + "\n+ 0 0 0 stone",
		"half a brick":       good + "\nbricks 0.5",
	} {
		if read(text) == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestChestLooks(t *testing.T) {
	sides := [4]geom.Face{geom.South, geom.West, geom.North, geom.East}
	for walls, looks := range chestLooks {
		for k, side := range sides {
			if walls == 1<<k && looks != sides[(k+2)&3] {
				t.Errorf("beside a wall at %v it looks to %v", side, looks)
			}
			if walls != 15 && walls>>k&1 != 0 && looks == side {
				t.Errorf("walls %04b: it looks at one of them", walls)
			}
		}
	}
	if chestLooks[0] != geom.North || chestLooks[15] != geom.East {
		t.Errorf("without a wall %v, between four %v", chestLooks[0], chestLooks[15])
	}
}

// TestPieceAcrossChunks builds a piece where four chunks meet, once for each of them, and compares it with the same piece inside of one chunk.
func TestPieceAcrossChunks(t *testing.T) {
	p := drawnPlanner(t)
	shapes, err := p.draw("fortress")
	if err != nil {
		t.Fatal(err)
	}
	const low = 100
	build := func(id string, x, z, way int32, chunks [][2]int32) []feature.State {
		s := shapes[id][0]
		v := &s.views[way]
		d := &drawn{hall: &hall{id: id, box: Box{x, low, z, x + v.wide - 1, low + s.tall - 1, z + v.deep - 1}}, shape: s, way: way, mob: "blaze"}
		world := flatArea(p.book.Facts, low-9)
		for _, c := range chunks {
			var around [9]*feature.Chunk // only the middle one is written
			for i := range around {
				around[i] = &feature.Chunk{X: c[0] + int32(i%3) - 1, Z: c[1] + int32(i/3) - 1, States: make([]feature.State, 384<<8), Biomes: make([]uint16, 384<<8)}
			}
			around[4] = world.Chunks[(c[1]+1)*3+c[0]+1]
			a := feature.NewArea(p.book.Facts, 1, -64, 320, 63, around)
			d.place(&job{p: p, a: a, r: random.NewXoroshiro(7), box: Box{c[0] << 4, -63, c[1] << 4, c[0]<<4 + 15, 319, c[1]<<4 + 15}})
		}
		var l []feature.State
		for y := int32(low - 12); y < low+s.tall; y++ {
			for dz := range v.deep {
				for dx := range v.wide {
					l = append(l, world.Get(x+dx, y, z+dz))
				}
			}
		}
		return l
	}
	for _, id := range []string{"minecraft:nerc", "minecraft:nemt", "minecraft:necsr"} {
		for way := range int32(4) {
			one := build(id, 1, 1, way, [][2]int32{{0, 0}})
			four := build(id, -4, -4, way, [][2]int32{{-1, -1}, {0, -1}, {-1, 0}, {0, 0}})
			if !slices.Equal(one, four) {
				t.Errorf("%s way %d is not the same across chunks", id, way)
			}
		}
	}
}

func BenchmarkPlace(b *testing.B) {
	p := drawnPlanner(b)
	for _, c := range [][2]string{{"fortress", "minecraft:nesc"}, {"fortress", "minecraft:necsr"}, {"stronghold", "minecraft:shs"}, {"stronghold", "minecraft:shrc"}} {
		shapes, err := p.draw(c[0])
		if err != nil {
			b.Fatal(err)
		}
		s := shapes[c[1]][0]
		b.Run(c[1], func(b *testing.B) {
			a := flatArea(p.book.Facts, 200)
			d := &drawn{hall: &hall{box: Box{1, 100, 1, s.wide, 99 + s.tall, s.deep}}, shape: s}
			j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
			b.ReportAllocs()
			for b.Loop() {
				d.place(j)
				a.Chunks[4].Loose, a.Chunks[4].Ticks = a.Chunks[4].Loose[:0], a.Chunks[4].Ticks[:0]
			}
		})
	}
}
