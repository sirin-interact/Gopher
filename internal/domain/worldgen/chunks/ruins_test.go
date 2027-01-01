package chunks_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// TestRuins compares what some thousand chunks are saved with about structures. The game keeps the references in a hash table, so their order
// means nothing.
func TestRuins(t *testing.T) {
	data(t)
	for _, dimension := range []string{"overworld", "nether", "end"} {
		t.Run(dimension, func(t *testing.T) {
			t.Parallel()
			o := options(t, dimension, "bare")
			o.Structures = setsOf(t, "")
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			n, wrong := 0, 0
			for _, line := range lines(filepath.Join(where, "out", version, "srv", "ruins-"+dimension+".txt.gz")) {
				var x, z int32
				if _, err := fmt.Sscan(line, &x, &z); err != nil {
					t.Fatal(err)
				}
				want, err := nbt.Parse(strings.SplitN(line, " ", 3)[2])
				if err != nil {
					t.Fatal(err)
				}
				got := m.Ruins(x, z)
				for _, c := range []*nbt.Compound{want.(*nbt.Compound), got} {
					references, _ := c.Compound("References")
					for _, v := range references.All() {
						slices.Sort(v.([]int64))
					}
				}
				n++
				if w, h := text(want), text(got); w != h {
					if wrong++; wrong < 4 {
						t.Errorf("chunk %d %d:\nwant %.1500s\n got %.1500s", x, z, w, h)
					}
				}
			}
			if n == 0 || wrong > 0 {
				t.Errorf("%d of %d chunks are wrong", wrong, n)
			}
		})
	}
}
