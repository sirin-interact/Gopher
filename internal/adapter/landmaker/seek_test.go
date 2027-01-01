package landmaker

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// seekingOther answers all searches with a place that nobody else names.
type seekingOther struct{ fakeOther }

func (*seekingOther) Locate(context.Context, *world.Dimension, port.Search) (*port.Spot, error) {
	return &port.Spot{At: geom.BlockPos{X: 77}}, nil
}

func (*seekingOther) Treasure(context.Context, *world.Dimension, port.Treasure) (*port.Found, error) {
	return &port.Found{X: 77}, nil
}

// archive has chunks that are there, with the structures that begin in them.
type archive map[geom.ChunkPos][]string

func (a archive) Ruins(_ key.Key, p geom.ChunkPos) ([]string, bool, error) {
	names, ok := a[p]
	if len(names) == 1 && names[0] == "older" {
		return nil, true, errors.New("saved by another version")
	}
	return names, ok, nil
}

// seekingNether is the nether of seed 1234 with its structures.
func seekingNether(t *testing.T) (*Maker, *world.Dimension) {
	data := pack(t)
	m, d := New(data, &seekingOther{}, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) }), netherDim(t, data)
	if err := m.Register(d, usualGenerator(t, "minecraft:nether", "nether"), 1234, true); err != nil {
		t.Fatal(err)
	}
	return m, d
}

// TestLocateInWorldsOfGo looks for what the game was asked for too, see TestSearches of the chunks package for more of it.
func TestLocateInWorldsOfGo(t *testing.T) {
	m, d := seekingNether(t)
	ctx, from := context.Background(), geom.BlockPos{Y: 64}
	find := func(biome bool, name string) string {
		t.Helper()
		s, err := m.Locate(ctx, d, port.Search{From: from, Biome: biome, Name: name})
		if s == nil || err != nil {
			return fmt.Sprint("nothing, ", err)
		}
		return fmt.Sprintf("%d %d %d %s", s.At.X, s.At.Y, s.At.Z, s.Name)
	}
	for name, want := range map[string]string{
		"minecraft:fortress": "224 0 128 minecraft:fortress", "fortress": "224 0 128 minecraft:fortress",
		"#minecraft:ruined_portal": "128 0 320 minecraft:ruined_portal_nether", "minecraft:mansion": "nothing, <nil>",
	} {
		if got := find(false, name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if got := find(true, "minecraft:plains"); got != "nothing, <nil>" {
		t.Errorf("there are plains in the nether: %s", got)
	}
	for _, unknown := range []string{"minecraft:nowhere", "#minecraft:nowhere"} {
		if got := find(false, unknown); !strings.Contains(got, "there is no") {
			t.Errorf("%s: %s", unknown, got)
		}
	}

	begins := geom.ChunkPos{X: 14, Z: 8}
	m.Keep(archive{begins: nil})
	if got := find(false, "minecraft:fortress"); strings.HasPrefix(got, "224 0 128") || strings.HasPrefix(got, "nothing") {
		t.Errorf("a chunk that is there has no fortress, and the nearest is %s", got)
	}
	m.Keep(archive{begins: {"minecraft:bastion_remnant"}})
	if got := find(false, "minecraft:bastion_remnant"); got != "224 0 128 minecraft:bastion_remnant" {
		t.Errorf("a chunk that is there has a bastion, and the nearest is %s", got)
	}
	m.Keep(archive{begins: {"older"}})
	if got := find(false, "minecraft:fortress"); !strings.HasPrefix(got, "77 0 0") {
		t.Errorf("a chunk of an older version is a question for the other generator, and the answer is %s", got)
	}

	ctx, stop := context.WithCancel(ctx)
	stop()
	for _, biome := range []bool{false, true} {
		name := map[bool]string{false: "minecraft:fortress", true: "minecraft:warped_forest"}[biome]
		if _, err := m.Locate(ctx, d, port.Search{From: from, Biome: biome, Name: name}); !errors.Is(err, context.Canceled) {
			t.Errorf("a search for %s that nobody waits for gives %v", name, err)
		}
	}
}

// TestMapsLeadToNewPlaces has four maps made at one place, three of them to where no other one leads.
func TestMapsLeadToNewPlaces(t *testing.T) {
	m, d := seekingNether(t)
	seen := map[[2]int32]bool{}
	for i := range 4 {
		f, err := m.Treasure(context.Background(), d, port.Treasure{From: geom.BlockPos{Y: 64}, Destination: "minecraft:ruined_portal", Radius: 50, Fresh: i < 3, Zoom: 2})
		if err != nil || f == nil {
			t.Fatal(f, err)
		}
		at := [2]int32{f.At.X, f.At.Z}
		if first := at == [2]int32{128, 320}; first != (i == 0 || i == 3) || seen[at] != (i == 3) {
			t.Errorf("map %d leads to %v", i, at)
		}
		seen[at] = true
		if len(f.Pixels) != chart.Side*chart.Side || bytes.ContainsFunc(f.Pixels, func(r rune) bool { return r != 0 }) {
			t.Error("the nether has coasts on a map")
		}
	}
}

// TestPicturesOfMaps compares maps that lead somewhere with those of the game, pixel by pixel.
func TestPicturesOfMaps(t *testing.T) {
	data := pack(t)
	m := New(data, &fakeOther{}, nil)
	if err := m.register("minecraft:overworld", bareOptions(t, data, "minecraft:overworld", "overworld", -64, 384)); err != nil {
		t.Fatal(err)
	}
	w := m.of(overworldDim(t, data))
	f, err := os.Open(filepath.Join(os.Getenv("GOPHER_WORLDGEN_ORACLE"), "out", "26.4.1", "srv", "maps-overworld.txt.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	in := bufio.NewScanner(z)
	in.Buffer(nil, 1<<20)
	n := 0
	for ; in.Scan(); n++ {
		var x, z, middleX, middleZ int32
		var zoom uint8
		var pixels string
		if _, err := fmt.Sscan(in.Text(), &x, &z, &zoom, &middleX, &middleZ, &pixels); err != nil {
			t.Fatal(err)
		}
		want, err := hex.DecodeString(pixels)
		if err != nil {
			t.Fatal(err)
		}
		if c := chart.New(0, "minecraft:overworld", float64(x), float64(z), zoom); c.X != middleX || c.Z != middleZ {
			t.Errorf("the middle of a map for %d %d is %d %d, want %d %d", x, z, c.X, c.Z, middleX, middleZ)
		}
		err = w.land.With(func(k *chunks.Maker) error {
			got, wrong := m.outline(w, k, middleX, middleZ, zoom), 0
			for i := range want {
				if got[i] != want[i] {
					wrong++
				}
			}
			if wrong > 0 {
				t.Errorf("%d pixels of the map around %d %d with zoom %d differ", wrong, middleX, middleZ, zoom)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if n < 19 {
		t.Errorf("only %d maps", n)
	}
}

// BenchmarkPicture draws one map of the usual size.
func BenchmarkPicture(b *testing.B) {
	data := pack(b)
	m := New(data, &fakeOther{}, nil)
	if err := m.register("minecraft:overworld", bareOptions(b, data, "minecraft:overworld", "overworld", -64, 384)); err != nil {
		b.Fatal(err)
	}
	w := m.of(overworldDim(b, data))
	for i := range b.N {
		_ = w.land.With(func(k *chunks.Maker) error {
			m.outline(w, k, int32(i)*512+192, 192, 2)
			return nil
		})
	}
}
