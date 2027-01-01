package terrain

import (
	"encoding/json"
	"path/filepath"
	"slices"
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
		var points []climate.Point
		var of []uint16
		for _, l := range oracle.Lines(tb, "out/"+version+"/parameters-"+name+".txt") {
			f := strings.Fields(l)
			n := func(i int) int64 { v, _ := strconv.ParseInt(f[i], 10, 64); return v }
			var c climate.Point
			for i := range 6 {
				c.Min[i], c.Max[i] = n(2*i), n(2*i+1)
			}
			c.Min[6], c.Max[6] = n(12), n(12)
			points = append(points, c)
			of = append(of, ids[f[13]])
		}
		source = climate.NewPoints(w.Climate, points, of)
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
							g := m.Make(c.X, c.Z, nil)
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
			if bad > 0 {
				t.Errorf("%d blocks differ: %v", bad, kinds)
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
		m.Make(i%20, i/20, nil)
		i++
	}
}

// TestIceMeetsCaves puts icebergs on land whose caves are still to be dug and on land where they are open already. Both have to be the same once the caves have taken
// their ice out, which they are not when the icebergs do not know of the caves.
func TestIceMeetsCaves(t *testing.T) {
	d, _ := dimension(t, "overworld")
	d.Source = climate.Fixed(d.rules.biomes["minecraft:frozen_ocean"])
	m, err := d.NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	none := &caves{mask: &mask{bits: make([]uint64, len(m.before)/64)}}
	ice, told := 0, 0
	for i := range int32(40) {
		cx, cz := i*31, i*-17
		m.Make(cx, cz, nil)
		dig := func(blocks []uint16) {
			for i := range blocks {
				if m.caves.has(i) {
					blocks[i] = m.caves.open(i, blocks[i])
				}
			}
		}
		put := func(opened bool, c *caves) []uint16 {
			blocks := slices.Clone(m.before)
			if opened {
				dig(blocks)
			}
			var height [256]int32
			d.measure(m.before, &height)
			p := d.rules.newPainter(c)
			p.biomes = make([]uint16, len(blocks))
			for i, h := range height {
				p.column(cx, cz, int32(i&15), int32(i>>4), &height, &m.level)
				d.rules.icebergs.put(p, int32(i), 0, blocks, h)
			}
			dig(blocks)
			return blocks
		}
		got, want, late := put(false, &m.caves), put(true, none), put(false, none)
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("chunk %d %d, block %d %d %d: %d, want %d", cx, cz, i&15, int(d.Bottom)+i>>8, i>>4&15, got[i], want[i])
			}
			if got[i] == d.rules.icebergs.ice {
				ice++
			}
			if got[i] != late[i] {
				told++
			}
		}
	}
	if ice == 0 || told == 0 {
		t.Errorf("%d blocks of ice, %d of which hang on the caves", ice, told)
	}
}

// TestEvenCells compares what aquifers say about whole cells with each of their blocks, at the density where a wall comes most easily. Some of the chunks have a spot that only counts
// because of the wall between the second and the third one.
func TestEvenCells(t *testing.T) {
	d, _ := dimension(t, "overworld")
	m, err := d.NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	f := m.fluids
	even, blocks := 0, 0
	places := [][2]int32{{4863 >> 4, -3462 >> 4}, {-8388 >> 4, 10400 >> 4}, {9460 >> 4, -7173 >> 4}}
	for i := range int32(60) {
		places = append(places, [2]int32{i*37 - 900, 500 - i*53})
	}
	var out [8]uint16
	for _, p := range places {
		m.context.Reset()
		f.begin(p[0], p[1])
		for x := p[0] << 4; x < (p[0]+1)<<4; x += 4 {
			for z := p[1] << 4; z < (p[1]+1)<<4; z += 4 {
				for y := d.Bottom; y < 72; y += 8 {
					if !f.even(out[:], x, y, z, 4, 4) {
						continue
					}
					even++
					for i := range int32(128) {
						bx, by, bz := x+i&3, y+i>>4, z+i>>2&3
						if s, ground := f.at(bx, by, bz, 0); ground || s != out[by-y] {
							t.Fatalf("block %d %d %d has %d (ground %v), and its cell %d", bx, by, bz, s, ground, out[by-y])
						}
						blocks++
					}
				}
			}
		}
	}
	if even < 5000 {
		t.Errorf("only %d cells are even", even)
	}
	t.Logf("%d cells, %d blocks", even, blocks)
}
