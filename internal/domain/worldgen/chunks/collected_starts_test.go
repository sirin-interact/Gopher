package chunks_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// TestCollectedStarts compares the starts of whole squares of 801 by 801 chunks, for six seeds on which the rules were found and three that
// were only looked at afterwards: every start of the game has to be there piece by piece, and none of ours may be too much.
func TestCollectedStarts(t *testing.T) {
	data(t)
	const far = 400
	kinds := collected
	if only := os.Getenv("KIND"); only != "" {
		kinds = strings.Split(only, ",")
	}
	seeds := []int64{101, 102, 103, 104, 105, 106, 201, 202, 203}
	if testing.Short() {
		seeds = []int64{101, 201}
	}
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			dimension := "overworld"
			switch kind {
			case "end_city":
				dimension = "end"
			case "ruined_portal_nether", "nether_fossil", "fortress":
				dimension = "nether"
			}
			count, wrong := 0, 0
			bad := func(format string, args ...any) {
				if wrong++; wrong < 6 {
					t.Errorf(format, args...)
				}
			}
			for _, seed := range seeds {
				files, _ := filepath.Glob(filepath.Join(where, "out", version, "c", "starts", fmt.Sprintf("%s-s%d-base-*.txt.gz", dimension, seed)))
				if len(files) == 0 {
					t.Skip("no starts were collected")
				}
				want := map[[2]int32]string{}
				for _, name := range files {
					for _, line := range lines(name) {
						f := strings.SplitN(line, " ", 4)
						if f[2] != "minecraft:"+kind {
							continue
						}
						var x, z int32
						fmt.Sscan(line, &x, &z)
						v, err := nbt.Parse(f[3])
						if err != nil {
							t.Fatal(err)
						}
						pieces, _ := v.(*nbt.Compound).List("Children")
						var l []string
						for _, p := range pieces.Items {
							l = append(l, text(p))
						}
						want[[2]int32{x, z}] = strings.Join(l, "\n")
					}
				}
				o := options(t, dimension, "bare")
				o.Seed, o.Structures = seed, setsOf(t, kind)
				g, err := chunks.New(o)
				if err != nil {
					t.Fatal(err)
				}
				m, err := g.NewMaker()
				if err != nil {
					t.Fatal(err)
				}
				for z := int32(-far); z <= far; z++ {
					for x := int32(-far); x <= far; x++ {
						got := ""
						for _, s := range m.Starts(x, z) {
							if s.ID != "minecraft:"+kind {
								continue
							}
							var l []string
							for _, p := range s.Pieces {
								l = append(l, text(p.Save()))
							}
							got = strings.Join(l, "\n")
						}
						w := want[[2]int32{x, z}]
						if w != "" {
							count++
						}
						if got != w {
							bad("seed %d, chunk %d %d:\nwant %.600s\n got %.600s", seed, x, z, w, got)
						}
					}
				}
			}
			t.Logf("%d starts compared, %d are wrong", count, wrong)
		})
	}
}
