package chunks_test

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// painting is what the game answered when it was asked to put something into land that was there already.
type painting struct {
	Kind, Name, Target string
	At                 [3]int32
	Seed               int64
	Depth              int32
	Keeps, Failed      bool
	Error              string
	Blocks             [][4]int32
	Tiles, Bodies      []string
}

// oldLand is the land of such paintings, which each of them finds as it was.
type oldLand map[[2]int32]*feature.Chunk

func readLand(tb testing.TB, name string) oldLand {
	tb.Helper()
	f, err := os.Open(name)
	if err != nil {
		tb.Skip(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		tb.Fatal(err)
	}
	in, l := bufio.NewReaderSize(z, 1<<20), oldLand{}
	for {
		var head [4]int32
		if err := binary.Read(in, binary.LittleEndian, &head); errors.Is(err, io.EOF) {
			return l
		} else if err != nil {
			tb.Fatal(err)
		}
		c := &feature.Chunk{X: head[0], Z: head[1], States: make([]uint16, head[3]<<8), Biomes: make([]uint16, head[3]<<8)}
		for _, to := range [][]uint16{c.States, c.Biomes} {
			if err := binary.Read(in, binary.LittleEndian, to); err != nil {
				tb.Fatal(err)
			}
		}
		l[[2]int32{c.X, c.Z}] = c
	}
}

func readPaintings(tb testing.TB, name string) (l []painting) {
	tb.Helper()
	for _, line := range lines(name) {
		var p painting
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			tb.Fatal(err)
		}
		l = append(l, p)
	}
	return l
}

// sketch is a copy of the chunks that a painting looked at.
type sketch struct {
	of             oldLand
	used           oldLand
	facts          *feature.Facts
	bottom, height int32
	low, high      int32 // the part of the land
}

func (s *sketch) Want(x0, z0, x1, z1, low, high int32) error {
	if s.used == nil || s.high-s.low < s.height {
		s.used, s.low, s.high = oldLand{}, low, high
	}
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			k := [2]int32{x, z}
			c := s.of[k]
			if s.used[k] != nil || c == nil {
				continue
			}
			n := &feature.Chunk{X: x, Z: z, States: slices.Clone(c.States), Biomes: c.Biomes}
			if s.facts.MeasureLiving(n, s.bottom); high-low < s.height {
				n.States, n.Biomes = n.States[(low-s.bottom)<<8:(high-s.bottom)<<8], nil
			}
			s.used[k] = n
		}
	}
	return nil
}

func (s *sketch) At(x, z int32) *feature.Chunk { return s.used[[2]int32{x, z}] }

// changes returns what is different in the copies.
func (s *sketch) changes() map[[3]int32]uint16 {
	l := map[[3]int32]uint16{}
	for k, c := range s.used {
		was := s.of[k].States[(s.low-s.bottom)<<8:]
		for i, now := range c.States {
			if now != was[i] {
				l[[3]int32{k[0]<<4 + int32(i&15), s.low + int32(i>>8), k[1]<<4 + int32(i>>4&15)}] = now
			}
		}
	}
	return l
}

var drawnWorlds = map[string]string{"overworld": "overworld", "nether": "nether", "end": "end", "try": "overworld"}

// drawnOtherwise names what does not come out as in the game yet in some places, with what is different there. Names go without their namespace
// and hold for all that begin with them.
var drawnOtherwise = map[string]string{
	"ancient_city": "sculk, and candles under water are lit", "sculk_patch": "sculk",
	"bastion/treasure":              "a few bricks where pieces meet",
	"stronghold":                    "cave air comes where the game leaves air",
	"mineshaft":                     "where land is cut off below and above",
	"mansion":                       "chests beside each other become one",
	"desert_pyramid":                "which sand hides something",
	"trial_chambers/reward/ominous": "candles under water are lit",
	"buried_treasure":               "sand over water",
	"rooted_":                       "the game says yes and changes nothing",
	"orange_poplar":                 "distances of leaves under water",
	"yellow_poplar":                 "distances of leaves under water",
	"pale_":                         "how high carpets climb",
	"pile_":                         "at the lowest blocks of the world",
	"desert_well":                   "air of two kinds",
	"sulfur_spring":                 "air of two kinds, and what grew in water",
	"freeze_top_layer":              "the samples have the biomes of cubes of four blocks only",
	"igloo":                         "what grew in water there",
	"ocean_ruin":                    "what grew in water there",
	"shipwreck":                     "what grew in water there",
	"ruined_portal":                 "netherrack around portals in some water, and water itself",
	"oak_leaf_litter":               "water in leaves",
	"fancy_oak":                     "plants and spikes that lose their hold",
	"azalea_tree":                   "plants and spikes that lose their hold",
	"end_city":                      "plants and spikes that lose their hold",
	"fallen_poplar_tree":            "one mushroom",
	"abandoned_camp":                "a vine, and all of it at the bottom of the end",
	"village_":                      "at the bottom of the end",
	"pillager_outpost":              "at the bottom of the end",
	"swamp_hut":                     "at the bottom of the end",
}

// TestDrawn puts features, structures and jigsaws into land that is there, as commands and plugins do, and compares with what the game did there
// with the same random numbers.
func TestDrawn(t *testing.T) {
	d := data(t)
	lands, _ := filepath.Glob(filepath.Join(where, "out", version, "dra", "*-land.bin.gz"))
	if len(lands) == 0 {
		t.Skip("there are no paintings")
	}
	for _, name := range lands {
		world := strings.TrimSuffix(filepath.Base(name), "-land.bin.gz")
		if only := os.Getenv("LAND"); only != "" && only != world || testing.Short() && world != "try" {
			continue
		}
		t.Run(world, func(t *testing.T) { compareDrawn(t, d, name, world) })
	}
}

func compareDrawn(t *testing.T, d *registry.Data, name, world string) {
	land := readLand(t, name)
	dimension, _, _ := strings.Cut(world, "_")
	o := options(t, drawnWorlds[dimension], "")
	g, err := chunks.New(o)
	if err != nil {
		t.Fatal(err)
	}
	m, err := g.NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	facts, err := feature.NewFacts(d)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(strings.TrimSuffix(name, "land.bin.gz") + "*.jsonl.gz")
	good, other, parts, left := 0, 0, 0, map[string]int{}
	for _, file := range files {
		for _, p := range readPaintings(t, file) {
			s := &sketch{of: land, facts: facts, bottom: o.Bottom, height: o.Height}
			at := geom.BlockPos{X: p.At[0], Y: p.At[1], Z: p.At[2]}
			done, err := draw(g.Drawer(), m, &p, at, s)
			short := strings.TrimPrefix(p.Name, "minecraft:")
			if errors.Is(err, feature.ErrUnsupported) || errors.Is(err, building.ErrUnsupported) {
				left[short]++ // for the helper
				continue
			}
			if (err != nil) != (p.Error != "") {
				t.Errorf("%s at %v: error %v, in the game %q", short, p.At, err, p.Error)
				continue
			}
			changed := s.changes()
			if s.high-s.low < s.height {
				parts++
			}
			if p.Failed && !done {
				clear(changed) // nobody gets to see them
			}
			said := p.against(d, changed)
			if done == p.Failed {
				said = fmt.Sprintf(" done %t%s", done, said)
			}
			if said == "" {
				good++
				continue
			}
			other++
			if why := otherwise(short); why == "" {
				t.Errorf("%s at %v:%s", short, p.At, said)
			} else if os.Getenv("ALL") != "" {
				t.Logf("%s at %v (%s):%s", short, p.At, why, said)
			}
		}
	}
	if good == 0 {
		t.Error("nothing was compared")
	}
	t.Logf("%d as in the game, %d not, for the helper: %v. For %d a part of the land was enough", good, other, left, parts)
}

func draw(pen *chunks.Drawer, m *chunks.Maker, p *painting, at geom.BlockPos, s *sketch) (bool, error) {
	switch p.Kind {
	case "feature":
		return pen.Feature(p.Name, p.Seed, at, s)
	case "structure":
		return pen.Structure(m.Land(), p.Name, p.Seed, at, s)
	}
	return pen.Jigsaw(m.Land(), p.Name, p.Target, p.Depth, p.Keeps, p.Seed, at, s)
}

func otherwise(name string) string {
	for begin, why := range drawnOtherwise {
		if strings.HasPrefix(name, begin) {
			return why
		}
	}
	return ""
}

// against says in which blocks the changes are not those of the game.
func (p *painting) against(d *registry.Data, got map[[3]int32]uint16) string {
	wrong, said := 0, ""
	say := func(words ...any) {
		if wrong++; wrong < 4 {
			for _, w := range words {
				if s, ok := w.(uint16); ok {
					w = strings.TrimPrefix(string(d.AppendState(nil, registry.State(s))), "minecraft:")
				}
				said += fmt.Sprint(" ", w)
			}
			said += ","
		}
	}
	for _, b := range p.Blocks {
		k := [3]int32{b[0], b[1], b[2]}
		now, changed := got[k]
		if delete(got, k); !changed {
			say(uint16(b[3]), "is missing")
		} else if int32(now) != b[3] {
			say(uint16(b[3]), "is", now)
		}
	}
	for _, now := range got {
		say(now, "is too much")
	}
	if wrong == 0 {
		return ""
	}
	return fmt.Sprintf(" %d wrong, %d in the game:%s", wrong, len(p.Blocks), said)
}
