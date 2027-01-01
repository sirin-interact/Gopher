package terrain

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// TestOrigin compares where worlds with thousands of seeds have their middle.
func TestOrigin(t *testing.T) {
	where, palette := oracle.Dir(t), oracle.States(t, version)
	for _, dimension := range []string{"overworld", "nether", "end"} {
		t.Run(dimension, func(t *testing.T) {
			t.Parallel()
			f, err := os.Open(filepath.Join(where, "out", version, "srv", "origins-"+dimension+".txt.gz"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			z, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			n, wrong, took := 0, 0, time.Duration(0)
			for in := bufio.NewScanner(z); in.Scan(); n++ {
				var seed int64
				var x, z int32
				if _, err := fmt.Sscan(in.Text(), &seed, &x, &z); err != nil {
					t.Fatal(err)
				}
				w, err := Open(seed, "minecraft:"+dimension, density.Dir(filepath.Join(where, version)), palette)
				if err != nil {
					t.Fatal(err)
				}
				begin := time.Now()
				gx, gz, err := w.Origin()
				took += time.Since(begin)
				if err != nil {
					t.Fatal(err)
				}
				if gx != x || gz != z {
					if wrong++; wrong < 20 {
						t.Errorf("seed %d: chunk %d %d, want %d %d", seed, gx, gz, x, z)
					}
				}
			}
			if n == 0 || wrong > 0 {
				t.Errorf("%d of %d are wrong", wrong, n)
			}
			t.Logf("%d worlds, %v for each", n, took/time.Duration(max(n, 1)))
		})
	}
}
