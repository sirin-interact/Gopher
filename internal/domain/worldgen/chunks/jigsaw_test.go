package chunks_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
)

// beginnings compares what begins in a square of chunks with a file of the game that has everything that begins there, of the kinds that
// are asked for. Nothing may be missing and nothing too much.
func beginnings(t *testing.T, m *chunks.Maker, name string, x0, z0, x1, z1 int32, asked func(id string) bool) (n, wrong int) {
	t.Helper()
	tell := func(format string, a ...any) {
		if wrong++; wrong < 4 {
			t.Errorf(filepath.Base(name)+": "+format, a...)
		}
	}
	want := map[string]*nbt.Compound{}
	for _, line := range lines(name) {
		f := strings.SplitN(line, " ", 4)
		if !asked(f[2]) {
			continue
		}
		tag, err := nbt.Parse(f[3])
		if err != nil {
			t.Fatal(err)
		}
		want[f[0]+" "+f[1]+" "+f[2]] = tag.(*nbt.Compound)
	}
	n = len(want)
	for z := z0; z <= z1; z++ {
		for x := x0; x <= x1; x++ {
			for _, s := range m.Starts(x, z) {
				if !asked(s.ID) {
					continue
				}
				key := fmt.Sprint(x, " ", z, " ", s.ID)
				tag := want[key]
				if tag == nil {
					tell("%s begins, but not in the game", key)
					continue
				}
				delete(want, key)
				pieces, _ := tag.List("Children")
				if pieces.Len() != len(s.Pieces) {
					tell("%s has %d pieces, want %d", key, len(s.Pieces), pieces.Len())
					continue
				}
				for i, one := range pieces.Items {
					if w, h := text(one), text(s.Pieces[i].Save()); w != h {
						tell("%s, piece %d of %d:\nwant %s\n got %s", key, i, pieces.Len(), w, h)
						break
					}
				}
			}
		}
	}
	for key := range want {
		tell("%s does not begin", key)
	}
	return n, wrong
}

// TestJigsawLab compares the structures of a data pack that were made to ask one question each: how joints fit, how far a structure
// reaches, how tall the boxes become, what stands for an alias. See src/measure/jig_lab.py in the folder of the oracle.
func TestJigsawLab(t *testing.T) {
	data(t)
	pack := filepath.Join(where, "packs", "jig-lab")
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "jig", "lab-*.txt.gz"))
	sets, _ := filepath.Glob(filepath.Join(pack, "data", "jig", "worldgen", "structure_set", "*.json"))
	if len(files) == 0 || len(sets) == 0 {
		t.Skip("the lab is not there")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			t.Parallel()
			o := options(t, "overworld", "bare")
			o.Files = append(layers{density.Dir(pack)}, o.Files.(layers)...)
			if _, err := fmt.Sscanf(filepath.Base(f), "lab-%d.txt.gz", &o.Seed); err != nil {
				t.Fatal(err)
			}
			for _, s := range sets {
				o.Structures = append(o.Structures, "jig:"+strings.TrimSuffix(filepath.Base(s), ".json"))
			}
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			n, wrong := beginnings(t, m, f, -30, -30, 29, 29, func(string) bool { return true })
			t.Logf("%d of %d structures are as in the game", n-wrong, n)
		})
	}
}

// TestJigsawSeeds compares where and how the jigsaw structures of nine worlds begin, in squares of 80 by 50 chunks of which a world has 160.
// It takes one square of each ten, or all of them with the environment variable ALL_STARTS.
func TestJigsawSeeds(t *testing.T) {
	data(t)
	step := 10
	if os.Getenv("ALL_STARTS") != "" {
		step = 1
	}
	kinds := map[string][]string{"overworld": {}, "nether": {}}
	isJigsaw := map[string]bool{}
	dir := density.Dir(filepath.Join(where, version))
	files, _ := filepath.Glob(filepath.Join(where, version, "data", "minecraft", "worldgen", "structure", "*.json"))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		raw, err := dir.JSON("structure", "minecraft:"+name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"minecraft:jigsaw"`) {
			isJigsaw["minecraft:"+name] = true
			d := "overworld"
			if name == "bastion_remnant" {
				d = "nether"
			}
			kinds[d] = append(kinds[d], name)
		}
	}
	for _, seed := range []int64{101, 102, 103, 104, 105, 106, 201, 202, 203} {
		for d, names := range kinds {
			t.Run(fmt.Sprint(d, "-", seed), func(t *testing.T) {
				t.Parallel()
				o := options(t, d, "bare")
				o.Seed = seed
				seen := map[string]bool{}
				for _, k := range names {
					for _, s := range setsOf(t, k) {
						if !seen[s] {
							seen[s] = true
							o.Structures = append(o.Structures, s)
						}
					}
				}
				g, err := chunks.New(o)
				if err != nil {
					t.Fatal(err)
				}
				m, err := g.NewMaker()
				if err != nil {
					t.Fatal(err)
				}
				n, wrong := 0, 0
				for i := int(seed) % step; i < 160; i += step {
					f := filepath.Join(where, "out", version, "c", "starts", fmt.Sprintf("%s-s%d-base-%04d.txt.gz", d, seed, i))
					if _, err := os.Stat(f); err != nil {
						t.Skip("the starts of this world are not there")
					}
					x, z := int32(-400+80*(i%10)), int32(-400+50*(i/10))
					a, b := beginnings(t, m, f, x, z, x+79, z+49, func(id string) bool { return isJigsaw[id] })
					n, wrong = n+a, wrong+b
				}
				t.Logf("%d of %d structures are as in the game", n-wrong, n)
			})
		}
	}
}

// BenchmarkJigsaws measures how long it takes to find the pieces of one structure, with what it asks about the land, each by a maker that has
// seen nothing of the land before.
func BenchmarkJigsaws(b *testing.B) {
	data(b)
	for _, k := range []string{"overworld-village_plains", "overworld-village_snowy", "overworld-trial_chambers", "overworld-ancient_city", "nether-bastion_remnant"} {
		b.Run(k, func(b *testing.B) {
			dimension, id, _ := strings.Cut(k, "-")
			o := options(b, dimension, "bare")
			o.Structures = setsOf(b, id)
			var at [][2]int32
			for _, s := range starts[dimension]() {
				if s.id == "minecraft:"+id {
					at = append(at, [2]int32{s.x, s.z})
				}
			}
			var m *chunks.Maker
			var spent uint64
			n := 0
			b.ReportAllocs()
			for b.Loop() {
				if n%len(at) == 0 { // a generator keeps the structures that it has found
					b.StopTimer()
					g, err := chunks.New(o)
					if err != nil {
						b.Fatal(err)
					}
					if m, err = g.NewMaker(); err != nil {
						b.Fatal(err)
					}
					b.StartTimer()
				}
				before := cycles()
				m.Starts(at[n%len(at)][0], at[n%len(at)][1])
				spent += cycles() - before
				n++
			}
			if spent > 0 {
				b.ReportMetric(float64(spent)/float64(n)/1e6, "Mcycles/op")
			}
		})
	}
}

// BenchmarkVillageGround measures what the first player at a village waits for: its pieces, and the ground of all chunks that they touch.
func BenchmarkVillageGround(b *testing.B) {
	o := options(b, "overworld", "bare")
	o.Structures = setsOf(b, "village_plains")
	g, err := chunks.New(o)
	if err != nil {
		b.Fatal(err)
	}
	var at [][2]int32
	for _, s := range starts["overworld"]() {
		if s.id == "minecraft:village_plains" {
			at = append(at, [2]int32{s.x, s.z})
		}
	}
	var spent uint64
	n, made := 0, 0
	for b.Loop() {
		b.StopTimer()
		if n%len(at) == 0 {
			if g, err = chunks.New(o); err != nil {
				b.Fatal(err)
			}
		}
		m, err := g.NewMaker()
		if err != nil {
			b.Fatal(err)
		}
		x, z := at[n%len(at)][0], at[n%len(at)][1]
		n++
		b.StartTimer()
		before := cycles()
		for _, s := range m.Starts(x, z) {
			for i := s.Box.X0 >> 4; i <= s.Box.X1>>4; i++ {
				for k := s.Box.Z0 >> 4; k <= s.Box.Z1>>4; k++ {
					m.Ground(i, k)
					made++
				}
			}
		}
		spent += cycles() - before
	}
	b.ReportMetric(float64(made)/float64(n), "chunks")
	if spent > 0 {
		b.ReportMetric(float64(spent)/float64(n)/1e6, "Mcycles/op")
	}
}

// BenchmarkGroundAtJigsaws measures the ground of the chunks in which structures begin, to which the land fits itself.
func BenchmarkGroundAtJigsaws(b *testing.B) {
	data(b)
	for _, id := range []string{"village_plains", "trial_chambers", "ancient_city", "trail_ruins"} {
		b.Run(id, func(b *testing.B) {
			o := options(b, "overworld", "bare")
			o.Structures = setsOf(b, id)
			g, err := chunks.New(o)
			if err != nil {
				b.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				b.Fatal(err)
			}
			var at [][2]int32
			for _, s := range starts["overworld"]() {
				if s.id == "minecraft:"+id && len(at) < 20 {
					at = append(at, [2]int32{s.x, s.z})
					m.Ground(s.x, s.z) // finds the structures around
				}
			}
			for i := 0; b.Loop(); i++ {
				m.Ground(at[i%len(at)][0], at[i%len(at)][1])
			}
		})
	}
}
