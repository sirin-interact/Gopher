package landmaker

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// version is the version of the pack of the oracle.
const version = "26.4.1"

var loadPack = sync.OnceValues(func() (*registry.Data, error) {
	dir := filepath.Join(os.Getenv("GOPHER_WORLDGEN_ORACLE"), "gvp")
	return versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: filepath.Join(dir, version+".gvpd")})
})

// pack returns the data of the version pack of the oracle. The test is skipped without the variable.
func pack(tb testing.TB) *registry.Data {
	tb.Helper()
	oracle.Dir(tb)
	d, err := loadPack()
	if err != nil {
		tb.Fatal(err)
	}
	return d
}

// kinds are the folders of worldgen that hold files a dimension reads.
var kinds = []string{"biome", "density_function", "noise_settings", "material_rule", "structure_set", "structure", "placed_feature", "feature"}

// TestJSONsCanBeRead reads every file of these kinds by its id, and says the same of one that is not there.
func TestJSONsCanBeRead(t *testing.T) {
	d := pack(t)
	f := packFiles{d}
	n := 0
	for _, kind := range kinds {
		prefix := "data/minecraft/worldgen/" + kind + "/"
		t.Run(kind, func(t *testing.T) {
			for _, path := range d.List(prefix) {
				n++
				id := "minecraft:" + strings.TrimSuffix(strings.TrimPrefix(path, prefix), ".json")
				raw, err := f.JSON(kind, id)
				if err != nil {
					t.Errorf("%s: %v", id, err)
					continue
				}
				want, _ := d.File(path)
				if !bytes.Equal(raw, want) {
					t.Errorf("%s: the file is not the one of the pack", id)
				}
				if len(raw) == 0 {
					t.Errorf("%s: the file is empty", id)
				}
			}
		})
	}
	if n == 0 {
		t.Error("the version pack holds no file of worldgen")
	}
	for _, kind := range kinds {
		if _, err := f.JSON(kind, "minecraft:no_such_thing"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: a missing file gives %v, not a missing file", kind, err)
		}
	}
}

// TestStructureCanBeRead reads a structure with the blocks, so that the building package can make it.
func TestStructureCanBeRead(t *testing.T) {
	d := pack(t)
	f := packFiles{d}
	raw, err := f.Structure("minecraft:igloo/top")
	if err != nil {
		t.Fatal(err)
	}
	c, err := structure.Unpack(raw)
	if err != nil {
		t.Fatal(err)
	}
	s, err := structure.Read(d, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Palettes) == 0 || len(s.Cells) == 0 {
		t.Errorf("the igloo top has %d palettes and %d cells", len(s.Palettes), len(s.Cells))
	}
	if _, err := f.Structure("minecraft:no_such_thing/top"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing structure gives %v, not a missing file", err)
	}
}

// TestStructureSets are the ids of the registry, as the files below structure_set are.
func TestStructureSets(t *testing.T) {
	d := pack(t)
	got := dimensionOptions(d, 7, "minecraft:overworld", "overworld", -64, 384, true).Structures
	files := make([]string, 0, len(got))
	for _, path := range d.List("data/minecraft/worldgen/structure_set/") {
		files = append(files, "minecraft:"+strings.TrimSuffix(filepath.Base(path), ".json"))
	}
	slices.Sort(files)
	if !slices.Equal(slices.Sorted(slices.Values(got)), files) || len(files) == 0 {
		t.Errorf("%d sets are %v, the files are %v", len(got), got, files)
	}
	if l := dimensionOptions(d, 7, "minecraft:overworld", "overworld", -64, 384, false).Structures; l != nil {
		t.Errorf("without structures there are %v", l)
	}
}

// TestGroundOfThePack makes the ground of a chunk with the version pack and with the files of the game, and compares it.
func TestGroundOfThePack(t *testing.T) {
	d := pack(t)
	where := oracle.Dir(t)
	mineStates, mineBiomes := ground(t, dimensionOptions(d, 1234, "minecraft:overworld", "overworld", -64, 384, false))
	bare := chunks.Options{Seed: 1234, Data: d, Files: density.Dir(filepath.Join(where, version)), Settings: "minecraft:overworld", Biomes: "overworld", Bottom: -64, Height: 384}
	theirStates, theirBiomes := ground(t, bare)
	mine, theirs := [][]string{mineStates, mineBiomes}, [][]string{theirStates, theirBiomes}
	n := len(mine[0]) + len(mine[1])
	for i := range mine {
		for k := range mine[i] {
			if mine[i][k] != theirs[i][k] {
				t.Fatalf("%d of chunk 0 0 is %s, the files of the game give %s", i, mine[i][k], theirs[i][k])
			}
		}
	}
	t.Logf("%d states and biomes of chunk 0 0 are the same", n)
}

// names returns the name of every state, by its number.
func names(tb testing.TB, d *registry.Data, states []uint16) []string {
	tb.Helper()
	l := make([]string, len(states))
	for i, s := range states {
		l[i] = string(d.AppendState(nil, registry.State(s)))
	}
	return l
}

// ground makes the ground of chunks 0 0 with the options, the states and the biomes of it by name.
func ground(tb testing.TB, o chunks.Options) (states, biomes []string) {
	tb.Helper()
	g, err := chunks.New(o)
	if err != nil {
		if !errors.Is(err, feature.ErrUnsupported) {
			tb.Fatal(err)
		}
		tb.Skip(err)
	}
	m, err := g.NewMaker()
	if err != nil {
		tb.Fatal(err)
	}
	c := m.Ground(0, 0)
	d := o.Data
	return names(tb, d, c.States), names(tb, d, c.Biomes)
}
