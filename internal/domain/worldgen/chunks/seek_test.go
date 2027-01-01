package chunks_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// namesIn returns what a name, several with a + between them, or a tag with a # in front stands for.
func namesIn(d *registry.Data, kind key.Key, name string) (all []string) {
	if name[0] != '#' {
		return strings.Split(name, "+")
	}
	for _, id := range d.TagsOf(kind)[key.Key(name[1:])] {
		all = append(all, string(d.Reg[kind].Key(id)))
	}
	return all
}

// TestSearches looks for the structures and biomes that the game was asked for. Where a question says so, those that an earlier one of that kind has
// come upon do not count, until the next empty line.
func TestSearches(t *testing.T) {
	d := data(t)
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
			known := map[building.Find]bool{}
			n, wrong := map[string]int{}, 0
			took, longest := map[string]time.Duration{}, map[string]time.Duration{}
			for _, line := range lines(filepath.Join(where, "out", version, "srv", "locate-"+dimension+".txt.gz")) {
				if line == "" {
					clear(known)
					continue
				}
				var kind, name string
				var from geom.BlockPos
				var reach, fresh int32
				if _, err := fmt.Sscan(line, &kind, &name, &from.X, &from.Y, &from.Z, &reach, &fresh); err != nil {
					t.Fatal(err)
				}
				want := strings.Join(strings.Fields(line)[7:], " ")
				got, begin := "nothing", time.Now()
				if kind == "biome" {
					r := d.Reg["minecraft:worldgen/biome"]
					wanted := make([]bool, len(r.Keys))
					for _, one := range namesIn(d, "minecraft:worldgen/biome", name) {
						wanted[r.ID(key.Key(one))] = true
					}
					if at, b, ok := m.NearestBiome(from, reach, wanted, nil); ok {
						got = fmt.Sprintf("%d %d %d %s", at.X, at.Y, at.Z, r.Key(registry.ID(b)))
					}
				} else {
					names := namesIn(d, "minecraft:worldgen/structure", name)
					q := building.Quest{X: from.X, Z: from.Z, Radius: reach, Wanted: func(id string) bool { return slices.Contains(names, id) }}
					if fresh != 0 {
						q.Take = func(f building.Find) bool {
							had := known[f]
							known[f] = true
							return !had
						}
					}
					if f, ok := m.NearestStructure(&q); ok {
						got = fmt.Sprintf("%d 0 %d %s", f.X, f.Z, f.ID)
					}
				}
				one := time.Since(begin)
				took[kind] += one
				longest[kind] = max(longest[kind], one)
				if one > time.Second {
					t.Logf("%v for %s", one, line)
				}
				if n[kind]++; got != want {
					if wrong++; wrong < 20 {
						t.Errorf("%s: we find %s", line, got)
					}
				}
			}
			if len(n) == 0 || wrong > 0 {
				t.Errorf("%d of %v answers are wrong", wrong, n)
			}
			for kind := range n {
				t.Logf("%d searches for a %s took %v on average and %v at most", n[kind], kind, took[kind]/time.Duration(n[kind]), longest[kind])
			}
		})
	}
}

// TestBiomeSearchesOfOlderVersions looks for the biomes that the game of older versions was asked for, in the dimensions that the server makes of them.
func TestBiomeSearchesOfOlderVersions(t *testing.T) {
	where = oracle.Dir(t)
	for _, v := range olderVersions {
		for _, dimension := range []string{"nether", "end"} {
			t.Run(v+"-"+dimension, func(t *testing.T) {
				o := optionsOf(t, v, dimension)
				g, err := chunks.New(o)
				if err != nil {
					t.Fatal(err)
				}
				m, err := g.NewMaker()
				if err != nil {
					t.Fatal(err)
				}
				const biomes = "minecraft:worldgen/biome"
				all := lines(filepath.Join(where, "out", v, "srv", "biomes-"+dimension+".txt.gz"))
				wrong := 0
				for _, line := range all {
					var kind, name string
					var from geom.BlockPos
					var reach int32
					if _, err := fmt.Sscan(line, &kind, &name, &from.X, &from.Y, &from.Z, &reach); err != nil {
						t.Fatal(err)
					}
					wanted := make([]bool, len(o.Data.Reg[biomes].Keys))
					for _, one := range namesIn(o.Data, biomes, name) {
						wanted[o.Data.ID(biomes, key.Key(one))] = true
					}
					got := "nothing"
					if at, b, ok := m.NearestBiome(from, reach, wanted, nil); ok {
						got = fmt.Sprintf("%d %d %d %s", at.X, at.Y, at.Z, o.Data.Reg[biomes].Key(registry.ID(b)))
					}
					if want := strings.Join(strings.Fields(line)[7:], " "); got != want {
						if wrong++; wrong < 8 {
							t.Errorf("%s: we find %s", line, got)
						}
					}
				}
				if len(all) == 0 || wrong > 0 {
					t.Errorf("%d of %d answers are wrong", wrong, len(all))
				}
			})
		}
	}
}
