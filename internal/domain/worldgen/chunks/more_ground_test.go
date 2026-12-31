package chunks_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// TestMoreGround compares the bare ground of all places in worlds with other seeds.
func TestMoreGround(t *testing.T) {
	d := data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "mf", "*-ground.bin"))
	groups := map[string][]string{}
	for _, f := range files {
		name := filepath.Base(f)
		dimension, rest, _ := strings.Cut(strings.TrimSuffix(name, "-ground.bin"), "-")
		k := dimension + "-" + rest[len(rest)-4:len(rest)-2]
		groups[k] = append(groups[k], name)
	}
	for k, names := range groups {
		t.Run(k, func(t *testing.T) {
			t.Parallel()
			dimension, seed, _ := strings.Cut(k, "-")
			o := options(t, dimension, "bare")
			o.Seed, _ = strconv.ParseInt(seed, 10, 64)
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			var all differences
			n := 0
			for _, name := range names {
				for _, w := range oracle.Chunks(t, "out/"+version+"/mf/"+name) {
					all.look(d, w, m.Ground(w.X, w.Z).States)
					n += len(w.States)
				}
			}
			all.report(t, n)
		})
	}
}
