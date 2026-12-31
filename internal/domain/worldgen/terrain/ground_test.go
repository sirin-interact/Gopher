package terrain

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// dimension opens a dimension of the game with the biomes and climates that the oracle has written down.
func dimension(tb testing.TB, name string) (*Dimension, *oracle.Palette) {
	tb.Helper()
	w, palette := open(tb, name)
	var biomes []string
	ids := map[string]uint16{}
	for i, l := range oracle.Lines(tb, "out/"+version+"/biomes.txt") {
		_, b, _ := strings.Cut(strings.TrimSpace(l), " ")
		biomes = append(biomes, b)
		ids[b] = uint16(i)
	}
	height := int32(256)
	var source climate.Source
	if name == "end" {
		source = &climate.End{
			Erosion: w.Climate[3], Middle: ids["minecraft:the_end"], Highlands: ids["minecraft:end_highlands"], Midlands: ids["minecraft:end_midlands"],
			Small: ids["minecraft:small_end_islands"], Barrens: ids["minecraft:end_barrens"],
		}
	} else {
		p := &climate.Points{Functions: w.Climate}
		var points []climate.Point
		for _, l := range oracle.Lines(tb, "out/"+version+"/parameters-"+name+".txt") {
			f := strings.Fields(l)
			n := func(i int) int64 { v, _ := strconv.ParseInt(f[i], 10, 64); return v }
			var c climate.Point
			for i := range 6 {
				c.Min[i], c.Max[i] = n(2*i), n(2*i+1)
			}
			c.Min[6], c.Max[6] = n(12), n(12)
			points = append(points, c)
			p.Biomes = append(p.Biomes, ids[f[13]])
		}
		p.Tree = climate.NewTree(points)
		source = p
	}
	if name == "overworld" {
		height = 384
	}
	carvers := make([][]*Carver, len(biomes))
	known := map[string]*Carver{}
	for i, b := range biomes {
		raw, err := w.files.JSON("biome", b)
		if err != nil {
			tb.Fatal(err)
		}
		var f struct{ Carvers json.RawMessage }
		if err := json.Unmarshal(raw, &f); err != nil {
			tb.Fatal(err)
		}
		var list []string
		var one string
		if json.Unmarshal(f.Carvers, &one) == nil {
			list = []string{one}
		} else if err := json.Unmarshal(f.Carvers, &list); err != nil {
			tb.Fatal(err)
		}
		for _, id := range list {
			if known[id] == nil {
				if known[id], err = w.Carver(id); err != nil {
					tb.Fatal(err)
				}
			}
			carvers[i] = append(carvers[i], known[id])
		}
	}
	d, err := w.NewDimension(height, source, biomes, func(b uint16) []*Carver { return carvers[b] })
	if err != nil {
		tb.Fatal(err)
	}
	return d, palette
}

// TestGroundLikeTheGame compares whole chunks of every biome.
func TestGroundLikeTheGame(t *testing.T) {
	for name, pattern := range map[string]string{"overworld": "[fw]*-*.bin", "nether": "nether-*.bin", "end": "end-*.bin"} {
		d, palette := dimension(t, name)
		files, _ := filepath.Glob(filepath.Join(oracle.Dir(t), "out", version, "t", pattern))
		if len(files) == 0 {
			t.Fatal("no chunks of the game for " + name)
		}
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			bad, n, kinds := 0, 0, map[string]int{}
			work := make(chan string)
			var wg sync.WaitGroup
			for range 14 {
				wg.Go(func() {
					m, err := d.NewMaker()
					if err != nil {
						t.Error(err)
						return
					}
					for f := range work {
						for _, c := range oracle.Chunks(t, "out/"+version+"/t/"+filepath.Base(f)) {
							g := m.Make(c.X, c.Z)
							mu.Lock()
							n += len(c.States)
							for i, want := range c.States {
								if got := g.States[i]; got != want {
									k := "want " + palette.Names[want] + " got " + palette.Names[got]
									if bad++; kinds[k] == 0 {
										t.Logf("%s, first at %d %d %d", k, c.X<<4+int32(i&15), c.Bottom+int32(i>>8), c.Z<<4+int32(i>>4&15))
									}
									kinds[k]++
								}
							}
							mu.Unlock()
						}
					}
				})
			}
			for _, f := range files {
				work <- f
			}
			close(work)
			wg.Wait()
			t.Logf("%d of %d blocks differ", bad, n)
			if known := map[string]int{"overworld": 6}[name]; bad > known {
				t.Errorf("%d blocks differ, %d are known to: %v", bad, known, kinds)
			}
		})
	}
}

func BenchmarkGround(b *testing.B) {
	d, _ := dimension(b, "overworld")
	m, err := d.NewMaker()
	if err != nil {
		b.Fatal(err)
	}
	i := int32(0)
	b.ReportAllocs()
	for b.Loop() {
		m.Make(i%20, i/20)
		i++
	}
}
