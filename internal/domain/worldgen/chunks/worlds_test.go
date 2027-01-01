package chunks_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// worlds are made by src/measure/tem_lab.py of the oracle: a square of chunks that is full of one structure, on ground of its own, some with
// files of their own. The name is that of the datapack.
var worlds = []struct {
	name string
	seed int64
}{
	{"ruwarm", 101}, {"rucold", 101}, {"rubigw", 101}, {"rubigc", 101}, // ocean ruins on hills below and above the sea, small and large
	{"rushore", 101},               // at the height of the sea
	{"rumixed4", 101},              // files with blocks that hold water, fall, or reach out to others, out of order, in rock mixed with water and lava
	{"shipa", 101}, {"shipb", 101}, // shipwrecks, at sea and on a beach
	{"rusheet1", 101}, {"rusheet2", 102}, // nothing but sand
}

// TestWorldsOfStructures compares every block, what blocks hold, the mobs and the blocks that are looked at again.
func TestWorldsOfStructures(t *testing.T) {
	d := data(t)
	for _, w := range worlds {
		t.Run(w.name, func(t *testing.T) {
			built := "out/" + version + "/tem/" + w.name + "-built.bin"
			if _, err := os.Stat(filepath.Join(where, built)); err != nil {
				t.Skip(err)
			}
			t.Parallel()
			o := options(t, "overworld", "tem-"+w.name)
			o.Seed, o.Structures = w.seed, setsOf(t, "")
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			var all differences
			n, kept, area := 0, map[[2]int32]things{}, newArea(m, places(t, built))
			oracle.Each(t, built, func(w *oracle.Chunk) {
				at := [2]int32{w.X, w.Z}
				area.hold(held{at: at, want: &oracle.Chunk{X: w.X, Z: w.Z, Bottom: w.Bottom, States: slices.Clone(w.States)}})
				area.use(at,
					func(k [2]int32, c *feature.Chunk) { kept[k] = things{tiles: c.Tiles, beings: c.Beings, ticks: c.Ticks} },
					func(h held, c *feature.Chunk) { all.look(d, h.want, c.States); n += len(h.want.States) })
			})
			riders := 0
			ticks := compareThings(t, data(t), filepath.Join(where, "out", version, "tem", w.name+"-things.txt.gz"), kept, nil, func(c *nbt.Compound) *nbt.Compound {
				of := ridden(c)
				if of != c {
					riders++
				}
				return of
			})
			if riders > 0 {
				t.Logf("not measured: which mobs ride on another one. %d do in the game and none of ours", riders)
			}
			if ticks > 0 {
				t.Errorf("%d blocks are looked at again in only one of the two", ticks)
			}
			all.report(t, n)
		})
	}
}
