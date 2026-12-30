package helper

import (
	"bufio"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// place is a chunk in which a structure starts.
type place struct {
	dim, structure key.Key
	at             geom.ChunkPos
}

func readPlaces(t *testing.T, file string) (all []place) {
	t.Helper()
	f, err := os.Open(file)
	must(t, err)
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		words := strings.Fields(lines.Text())
		all = append(all, place{key.MC(words[0]), key.MC(words[1]), geom.ChunkPos{X: int32(atoi(t, words[2])), Z: int32(atoi(t, words[3]))}})
	}
	return all
}

func TestStructuresOfOtherSeeds(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.helper(t, nil)
		generation, level := e.settings(t, t.TempDir())
		dir := t.TempDir()
		must(t, h.Open(World{
			Dir: dir, Folder: func(dim key.Key) string { return e.folder(dir, dim) }, Settings: generation.Put("seed", int64(42)), Level: level,
			Seeds: func(key.Key) Seeds { return Seeds{Structures: otherSeeds} },
		}))
		var group sync.WaitGroup
		defer group.Wait()
		dims := map[key.Key]*world.Dimension{}
		room := make(chan struct{}, 8)
		for _, p := range readPlaces(t, "testdata/places.txt") {
			if dims[p.dim] == nil {
				dims[p.dim] = dimension(t, e.data, p.dim)
			}
			d := dims[p.dim]
			room <- struct{}{}
			group.Go(func() {
				defer func() { <-room }()
				c, _, err := h.Generate(t.Context(), d, p.at)
				if err != nil {
					t.Errorf("%v: %v", p, err)
					return
				}
				defer c.Release()
				if found := startsIn(c); !slices.Contains(found, string(p.structure)) {
					t.Errorf("chunk %v has %v and no %s", p.at, found, p.structure)
				}
			})
		}
	})
}

func startsIn(c *world.Column) (names []string) {
	structures, _ := c.Extra.Compound("structures")
	starts, _ := structures.Compound("starts")
	for name, v := range starts.All() {
		start, _ := v.(*nbt.Compound)
		if id, _ := start.String("id"); id != "INVALID" {
			names = append(names, name)
		}
	}
	return names
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	must(t, err)
	return n
}

// otherSeeds is what testdata/places.txt was made with: Paper 1.21.11 and 26.3 name these places for the world 42.
var otherSeeds = map[string]int64{
	"minecraft:ancient_cities": 11, "minecraft:trail_ruins": 12, "minecraft:trial_chambers": 13, "minecraft:buried_treasures": 14, "minecraft:mineshafts": 15,
	"minecraft:strongholds": 16, "minecraft:villages": 17, "minecraft:desert_pyramids": 18, "minecraft:igloos": 19, "minecraft:jungle_temples": 20,
	"minecraft:swamp_huts": 21, "minecraft:ocean_monuments": 22, "minecraft:shipwrecks": 23, "minecraft:ocean_ruins": 24, "minecraft:pillager_outposts": 25,
	"minecraft:end_cities": 26, "minecraft:nether_complexes": 28, "minecraft:woodland_mansions": 29, "minecraft:nether_fossils": 30, "minecraft:ruined_portals": 31,
}

func TestFeaturesOfOtherSeeds(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		d := dimension(t, e.data, "minecraft:overworld")
		h := e.helper(t, nil)
		ores := func(features map[string]int64) (iron, gold map[geom.BlockPos]bool) {
			iron, gold = map[geom.BlockPos]bool{}, map[geom.BlockPos]bool{}
			generation, level := e.settings(t, t.TempDir())
			dir := t.TempDir()
			must(t, h.Open(World{
				Dir: dir, Folder: func(dim key.Key) string { return e.folder(dir, dim) }, Settings: generation, Level: level,
				Seeds: func(key.Key) Seeds { return Seeds{Features: features} },
			}))
			c, _, err := h.Generate(t.Context(), d, geom.ChunkPos{X: 3, Z: 4})
			must(t, err)
			defer c.Release()
			for _, name := range allDimensions {
				h.Drop(name)
			}
			for y := d.MinY; y < d.MinY+d.Sections*16; y++ {
				for i := range int32(256) {
					at := geom.BlockPos{X: 48 + i&15, Y: y, Z: 64 + i>>4}
					switch name := string(e.data.AppendState(nil, c.Get(at.X, at.Y, at.Z))); {
					case strings.HasSuffix(name, "iron_ore"):
						iron[at] = true
					case strings.HasSuffix(name, "gold_ore"):
						gold[at] = true
					}
				}
			}
			return iron, gold
		}
		usualIron, usualGold := ores(map[string]int64{"minecraft:ore_iron": -1})
		iron, gold := ores(map[string]int64{"minecraft:ore_iron": 102})
		if len(iron) < len(usualIron)/4 || maps.Equal(iron, usualIron) {
			t.Errorf("there are %d iron ores, and %d with the seed of the world", len(iron), len(usualIron))
		}
		moved := len(usualGold)
		for at := range gold { // some may take the place of iron
			if usualGold[at] {
				moved--
			}
		}
		if len(gold) == 0 || moved > len(usualGold)/4 {
			t.Errorf("the seed for iron moved %d of %d gold ores", moved, len(usualGold))
		}
	})
}
