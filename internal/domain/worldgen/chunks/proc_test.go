package chunks_test

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// TestProcessorLabs builds worlds full of pieces that ask one question each: which numbers a chance takes, which blocks change first, what
// becomes of water, chests and what they hold. See src/measure/jig_proc.py, jig_proc2.py and jig_proc3.py in the folder of the oracle.
func TestProcessorLabs(t *testing.T) {
	d := data(t)
	for _, lab := range []string{"proc", "proc2", "proc3", "proc8"} {
		t.Run(lab, func(t *testing.T) {
			built := "out/" + version + "/jig/" + lab + "-built.bin"
			seed, err := os.ReadFile(filepath.Join(where, "out", version, "jig", lab+".seed"))
			if err != nil {
				t.Skip(err)
			}
			pack := "jig-" + strings.TrimSuffix(lab, "8") // the same pieces with the seed 8
			o := options(t, "overworld", pack)
			if o.Seed, err = strconv.ParseInt(strings.TrimSpace(string(seed)), 10, 64); err != nil {
				t.Fatal(err)
			}
			o.Structures = []string{"jig:all"}
			if o.Data, err = versionpack.Load(versionpack.Options{
				Pack: filepath.Join(where, "gvp", version+".gvp"), Bundle: filepath.Join(where, "gvp", version+".gvpd"),
				Datapacks: []versionpack.Datapack{{Name: "file/" + pack, FS: os.DirFS(filepath.Join(where, "packs", pack))}},
				Warn:      func(err error) { t.Error(err) },
			}); err != nil {
				t.Fatal(err)
			}
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			all := places(t, built)
			var boxes []building.Box
			var kinds []string
			pieces := map[string]int{}
			for _, at := range all {
				for _, s := range m.Starts(at[0], at[1]) {
					for _, p := range s.Pieces {
						boxes, kinds = append(boxes, p.Box()), append(kinds, strings.TrimPrefix(s.ID, "jig:"))
						pieces[kinds[len(kinds)-1]]++
					}
				}
			}
			wrong, blocks, examples := map[string]int{}, 0, map[string]string{}
			look := func(h held, c *feature.Chunk) {
				for i, w := range h.want.States {
					if blocks++; c.States[i] == w {
						continue
					}
					x, y, z := h.want.X*16+int32(i&15), h.want.Bottom+int32(i>>8), h.want.Z*16+int32(i>>4&15)
					kind := "outside of all pieces"
					for k, b := range boxes {
						if x >= b.X0 && x <= b.X1 && y >= b.Y0 && y <= b.Y1 && z >= b.Z0 && z <= b.Z1 {
							kind = kinds[k]
						}
					}
					if wrong[kind]++; wrong[kind] <= 3 {
						examples[kind] += fmt.Sprintf("\n\t%d %d %d: %s, want %s", x, y, z, d.AppendState(nil, registry.State(c.States[i])), d.AppendState(nil, registry.State(w)))
					}
				}
			}
			kept, area := map[[2]int32]things{}, newArea(m, all)
			oracle.Each(t, built, func(w *oracle.Chunk) {
				at := [2]int32{w.X, w.Z}
				area.hold(held{at: at, want: &oracle.Chunk{X: w.X, Z: w.Z, Bottom: w.Bottom, States: slices.Clone(w.States)}})
				area.use(at, func(k [2]int32, c *feature.Chunk) { kept[k] = things{tiles: c.Tiles, beings: c.Beings, ticks: c.Ticks} }, look)
			})
			if ticks := compareThings(t, d, filepath.Join(where, "out", version, "jig", lab+"-things.txt.gz"), kept, nil); ticks > 0 {
				t.Errorf("%d blocks are looked at again in only one of the two", ticks)
			}
			for _, k := range slices.SortedFunc(maps.Keys(wrong), func(a, b string) int { return cmp.Compare(wrong[b], wrong[a]) }) {
				t.Errorf("%s: %d blocks are wrong%s", k, wrong[k], examples[k])
			}
			t.Logf("%d blocks, pieces of %d kinds %v", blocks, len(pieces), pieces)
		})
	}
}
