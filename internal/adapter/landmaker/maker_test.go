package landmaker

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// errElsewhere is what the other generator answers when it makes a chunk of its own.
var errElsewhere = errors.New("the other generator makes it")

// fakeOther is the generator of the server for everything that Go does not make. It counts the chunks it was asked for.
type fakeOther struct{ columns int }

var (
	_ port.Generator = (*fakeOther)(nil)
	_ seeker         = (*fakeOther)(nil)
	_ renewer        = (*fakeOther)(nil)
)

func (f *fakeOther) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	f.columns++
	return nil, nil, errElsewhere
}

func (f *fakeOther) Origin(ctx context.Context, d *world.Dimension) (geom.ChunkPos, error) {
	return geom.ChunkPos{X: 1, Z: 2}, nil
}

func (f *fakeOther) Structure(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return []byte("renewed"), nil
}

// netherDim returns the dimension of the server below the overworld.
func netherDim(tb testing.TB, data *registry.Data) *world.Dimension {
	tb.Helper()
	d := testDim(tb, data, 0, 8)
	d.Key = "minecraft:the_nether"
	return d
}

// overworldDim returns the dimension of the server above the overworld.
func overworldDim(tb testing.TB, data *registry.Data) *world.Dimension {
	tb.Helper()
	return testDim(tb, data, -64, 24)
}

// BenchmarkGenerate makes one chunk of a world that Go makes, after the world is there.
func BenchmarkGenerate(b *testing.B) {
	data := pack(b)
	m := New(data, &fakeOther{}, nil)
	if err := m.register("minecraft:the_nether", netherOptions(b, data)); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			b.Skip(err)
		}
		b.Fatal(err)
	}
	d := netherDim(b, data)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if _, _, err := m.Generate(context.Background(), d, geom.ChunkPos{X: int32(i), Z: 7}); err != nil {
			b.Fatal(err)
		}
	}
}

// bareFiles are the files of the bare pack of the oracle over those of the version pack. The bare pack is what the tests of the
// chunks package read a dimension without the features that the package cannot make yet.
type bareFiles struct {
	packs  []chunks.Files
	normal chunks.Files
}

func (b bareFiles) JSON(kind, id string) ([]byte, error) {
	for _, f := range b.packs {
		if raw, err := f.JSON(kind, id); err == nil {
			return raw, nil
		}
	}
	return b.normal.JSON(kind, id)
}

func (b bareFiles) Structure(id string) ([]byte, error) {
	for _, f := range b.packs {
		if raw, err := f.Structure(id); err == nil {
			return raw, nil
		}
	}
	return b.normal.Structure(id)
}

// netherOptions returns the settings of the nether as Register makes them, with the land of the bare pack of the oracle.
func netherOptions(tb testing.TB, data *registry.Data) chunks.Options {
	tb.Helper()
	return bareOptions(tb, data, "minecraft:nether", "nether", 0, 128)
}

// bareOptions returns the settings of one dimension of the oracle, read through the bare pack first.
func bareOptions(tb testing.TB, data *registry.Data, settings, biomes string, bottom, height int32) chunks.Options {
	tb.Helper()
	where := os.Getenv("GOPHER_WORLDGEN_ORACLE") // pack(tb) has skipped without it
	o := dimensionOptions(data, 1234, settings, biomes, bottom, height, false)
	o.Files = bareFiles{packs: []chunks.Files{density.Dir(filepath.Join(where, "packs", "bare"))}, normal: packFiles{data}}
	return o
}

// TestColumnOfAChunkCostsNothing measures what a column costs beyond the chunk it is made of. It runs thousands of times per
// world, so it may take no memory of its own.
func TestColumnOfAChunkCostsNothing(t *testing.T) {
	data := testRegistry(64)
	d := testDim(t, data, -32, 6)
	c := testChunk(6, rand.New(rand.NewPCG(1, 2)))
	if _, _, err := column(d, data, c); err != nil {
		t.Fatal(err)
	}
	l := testing.AllocsPerRun(100, func() {
		col, _, err := column(d, data, c)
		if err != nil {
			t.Fatal(err)
		}
		col.Release()
	})
	t.Logf("a column of six sections takes %.0f allocations", l)
	if l > 12 {
		t.Errorf("a column takes %.0f allocations", l)
	}
}

// TestRegisterOfTheNether makes a nether without features and asks many goroutines for the same chunks. All of them have to get
// the same blocks, whatever order they come in.
func TestRegisterOfTheNether(t *testing.T) {
	data := pack(t)
	const x, z, most = 3, -5, 9
	other := &fakeOther{}
	m := New(data, other, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	if err := m.register("minecraft:the_nether", netherOptions(t, data)); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	d := netherDim(t, data)
	wide := int(d.Sections) * world.Volume
	seen := make([][]uint16, 16)
	for i := range seen {
		seen[i] = make([]uint16, wide)
	}
	var g sync.WaitGroup
	for i := range 16 {
		g.Add(1)
		go func(i int) {
			defer g.Done()
			for k := range most {
				at := geom.ChunkPos{X: x + int32(k%3) - 1, Z: z + int32(k/3) - 1}
				col, _, err := m.Generate(context.Background(), d, at)
				if err != nil {
					t.Errorf("chunk %d %d: %v", at.X, at.Z, err)
					return
				}
				for s := range int(d.Sections) {
					for c := range world.Volume {
						seen[i][s<<12+c] = uint16(col.StateAt(s+1, c))
					}
				}
			}
		}(i)
	}
	g.Wait()
	for i := 1; i < 16; i++ {
		if !slices.Equal(seen[i], seen[0]) {
			t.Fatal("two goroutines got a different chunk")
		}
	}
	if other.columns != 0 {
		t.Errorf("%d chunks came from the other generator", other.columns)
	}
}

// TestRegisterOfTheEnd makes the dimension that the tests of the chunks package call the end.
func TestRegisterOfTheEnd(t *testing.T) {
	data := pack(t)
	m := New(data, &fakeOther{}, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	o := bareOptions(t, data, "minecraft:end", "the_end", 0, 256)
	if err := m.register("minecraft:the_end", o); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
}

// usual is the land of the three dimensions as the server writes it, by the name of the dimension and by the settings and the biomes
// that Go has to make it with. It is what normalTerrain of the store puts in the settings of a new world.
var usual = []struct {
	dim                  key.Key
	settings, biomes     string
	entries, min, height int32
}{
	{"minecraft:overworld", "minecraft:overworld", "overworld", 24, -64, 384},
	{"minecraft:the_nether", "minecraft:nether", "nether", 8, 0, 128},
	{"minecraft:the_end", "minecraft:end", "the_end", 16, 0, 256},
}

// usualGenerator returns the generator of one kind of land, as the store writes it: of the type, of the name of the noise settings
// and of the biome source of the name.
func usualGenerator(tb testing.TB, settings, biomes string) *nbt.Compound {
	tb.Helper()
	source := nbt.NewCompound()
	switch biomes {
	case "overworld", "nether":
		source = source.Put("type", "minecraft:multi_noise").Put("preset", "minecraft:"+biomes)
	case "the_end":
		source = source.Put("type", "minecraft:the_end")
	default:
		tb.Fatalf("%s is no biome source that Go knows", biomes)
	}
	return nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", settings).Put("biome_source", source)
}

// usualDimensions returns the entries of the settings of a new world, one of them per dimension.
func usualDimensions(tb testing.TB) *nbt.Compound {
	tb.Helper()
	dims := nbt.NewCompound()
	for _, w := range usual {
		dims.Put(string(w.dim), nbt.NewCompound().Put("type", string(w.dim)).Put("generator", usualGenerator(tb, w.settings, w.biomes)))
	}
	return dims
}

// TestRegisterOfTheThreeUsualLand registers each of the three kinds of land of a new world, from the settings of the server.
func TestRegisterOfTheThreeUsualLand(t *testing.T) {
	data := pack(t)
	for _, w := range usual {
		t.Run(string(w.dim), func(t *testing.T) {
			logged := 0
			m := New(data, &fakeOther{}, func(format string, args ...any) { logged++; t.Log(fmt.Sprintf(format, args...)) })
			d := testDim(t, data, w.min, w.entries)
			d.Key = w.dim
			if err := m.Register(d, usualGenerator(t, w.settings, w.biomes), 4321, false); err != nil {
				t.Fatal(err)
			}
			if m.of(d) == nil {
				// the other generator takes the world, and the line above tells why
				if _, _, err := m.Generate(context.Background(), d, geom.ChunkPos{}); !errors.Is(err, errElsewhere) {
					t.Errorf("%s gives %v", w.dim, err)
				}
				if logged != 1 {
					t.Errorf("%s was said of in %d lines", w.dim, logged)
				}
			}
			m.Drop(d.Key)
		})
	}
}

// TestUncompared lists the land of older versions that the server may make itself.
func TestUncompared(t *testing.T) {
	for _, c := range []struct {
		version, settings string
		structures, ok    bool
	}{
		{"26.4.1", "minecraft:overworld", true, true}, {"26.3", "minecraft:end", false, true}, {"1.21.11", "minecraft:end", false, true},
		{"26.2", "minecraft:end", true, false}, {"26.1.2", "minecraft:overworld", false, false}, {"26.3", "minecraft:overworld", false, false},
		{"26.3", "minecraft:nether", false, true}, {"26.3", "minecraft:nether", true, false},
		{"26.2", "minecraft:nether", false, true}, {"26.1.2", "minecraft:nether", false, true}, {"1.21.11", "minecraft:nether", false, true}, {"1.21.11", "minecraft:nether", true, false},
	} {
		if why := uncompared(c.version, c.settings, c.structures); (why == "") != c.ok {
			t.Errorf("%+v: %q", c, why)
		}
	}
}

// TestChunksNameTheirStructures makes a chunk in which a bastion begins and one that has only a part of it. Without what they say about it nobody
// would know later that a place belongs to the bastion, neither its piglins nor the advancement for finding it.
func TestChunksNameTheirStructures(t *testing.T) {
	data := pack(t)
	other := &fakeOther{}
	m := New(data, other, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	d := netherDim(t, data)
	if err := m.Register(d, usualGenerator(t, "minecraft:nether", "nether"), 1234, true); err != nil {
		t.Fatal(err)
	}
	const name = "minecraft:bastion_remnant"
	from := geom.ChunkPos{X: 17, Z: -10}
	for _, p := range []geom.ChunkPos{from, {X: 15, Z: -11}} {
		c, _, err := m.Generate(context.Background(), d, p)
		if err != nil {
			t.Fatal(err)
		}
		begins := slices.ContainsFunc(c.Ruins(), func(r world.Ruin) bool { return r.Name == name && len(r.Pieces) > 10 })
		if begins != (p == from) {
			t.Errorf("chunk %v: a bastion begins there: %v", p, begins)
		}
		near := false
		for n, at := range c.RuinsAround(nil) {
			near = near || n == name && at == from
		}
		if !near {
			t.Errorf("chunk %v does not say that it has a part of the bastion", p)
		}
		c.Release()
	}
}

// TestChunksAroundUnfinishedStructures makes an overworld with a desert pyramid, or whatever is left on the list of building. Only the chunks around
// it come from the other generator, and the rest of the world is made in Go.
func TestChunksAroundUnfinishedStructures(t *testing.T) {
	data := pack(t)
	places := map[string]geom.BlockPos{ // where some of the world with this seed are, as the game says
		"minecraft:desert_pyramid": {X: -2464, Z: 6432}, "minecraft:monument": {X: 208, Z: 208}, "minecraft:ocean_ruin_warm": {X: 2896, Z: -1120},
	}
	for id := range building.Unfinished() {
		at, known := places[id]
		if !known {
			t.Logf("no place of %s is known here", id)
			continue
		}
		other := &fakeOther{}
		said := ""
		m := New(data, other, func(format string, args ...any) { said += fmt.Sprintf(format, args...) })
		o := bareOptions(t, data, "minecraft:overworld", "overworld", -64, 384)
		o.Structures = dimensionOptions(data, 1234, "minecraft:overworld", "overworld", -64, 384, true).Structures
		if err := m.register("minecraft:overworld", o); err != nil {
			t.Fatal(err)
		}
		if name := strings.TrimPrefix(id, "minecraft:"); !strings.Contains(said, name) {
			t.Errorf("the log does not name %s: %s", name, said)
		}
		d := overworldDim(t, data)
		if m.of(d) == nil {
			t.Fatalf("the whole world goes to the other generator: %s", said)
		}
		c := at.Chunk()
		if _, _, err := m.Generate(context.Background(), d, c); !errors.Is(err, errElsewhere) {
			t.Errorf("Go makes the chunk in which %s begins: %v", id, err)
		}
		if _, err := m.Remake(context.Background(), d, nil, c); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("Go makes the chunk in which %s begins again: %v", id, err)
		}
		elsewhere, all := 0, 0
		for x := c.X - 16; x <= c.X+16; x++ {
			for z := c.Z - 16; z <= c.Z+16; z++ {
				if all++; m.Elsewhere(d, geom.ChunkPos{X: x, Z: z}) {
					elsewhere++
				}
			}
		}
		if elsewhere < 49 || elsewhere > all/2 {
			t.Errorf("%d of %d chunks around %s are made elsewhere", elsewhere, all, id)
		}
		m.AllowUnfinished()
		if m.Elsewhere(d, c) {
			t.Error("a test that wants everything does not get it")
		}
	}
}

// TestRegisterOfWhatGoDoesNotMake leaves the flat land, the other settings and the other biome sources to the other generator, and
// says of each of them one line that says why.
func TestRegisterOfWhatGoDoesNotMake(t *testing.T) {
	data := pack(t)
	other := &fakeOther{}
	for _, w := range []struct {
		what string
		give *nbt.Compound
		why  string
	}{
		{"no settings at all", nil, "there is no generator"},
		{"flat land", flatGenerator(), "minecraft:flat"},
		{"another type of generator", generator("minecraft:checkerboard"), "minecraft:checkerboard"},
		{"no name of noise settings", noSettings(), "no name of noise settings"},
		{"no biome source", noSource(), "the biomes of the generator"},
		{"another biome source", fixedSource(), "the biomes of the generator"},
		{"another preset", swamp(), "the biomes of the generator"},
		{"another noise setting", named("minecraft:caves"), "the other generator makes the land"},
	} {
		t.Run(w.what, func(t *testing.T) {
			lines := 0
			m := New(data, other, func(format string, args ...any) {
				lines++
				line := fmt.Sprintf(format, args...)
				if !strings.Contains(line, w.why) {
					t.Errorf("%s is said of in this line: %s", w.what, line)
				}
				t.Log(line)
			})
			d := overworldDim(t, data)
			if err := m.Register(d, w.give, 7, false); err != nil {
				t.Fatal(err)
			}
			if lines != 1 {
				t.Errorf("%s was said of in %d lines", w.what, lines)
			}
			if m.of(d) != nil {
				t.Errorf("%s is made in Go, and the line says %q", w.what, w.why)
			}
			if _, _, err := m.Generate(context.Background(), d, geom.ChunkPos{}); !errors.Is(err, errElsewhere) {
				t.Errorf("%s gives %v", w.what, err)
			}
		})
	}
}

// TestRegisterOfASecondNether registers a world that is like the nether, in the overworld, and has a seed of its own. The settings
// decide what the land is, and not the key of the dimension.
func TestRegisterOfASecondNether(t *testing.T) {
	data := pack(t)
	m := New(data, &fakeOther{}, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	w := usual[1]
	custom := testDim(t, data, w.min, w.entries)
	custom.Key = "minecraft:skylands" // a world of a plugin, with the terrain of the nether
	if err := m.Register(custom, usualGenerator(t, w.settings, w.biomes), 99, false); err != nil {
		t.Fatal(err)
	}
	nether := netherDim(t, data)
	if err := m.Register(nether, usualGenerator(t, w.settings, w.biomes), 7, false); err != nil {
		t.Fatal(err)
	}
	own, kept := m.of(custom), m.of(nether)
	switch {
	case own == nil || kept == nil:
		t.Fatal("the nether is not made in Go")
	case own == kept:
		t.Error("the world of the plugin and the nether of the server are one world")
	case own.seed != 99 || kept.seed != 7:
		t.Errorf("the worlds have the seeds %d and %d, want 99 and 7", own.seed, kept.seed)
	}
	m.Drop(custom.Key)
	if m.of(custom) != nil || m.of(nether) != kept {
		t.Error("dropping the world of the plugin took the nether with it, or did not drop it")
	}
}

// generator returns a generator of one type, with the noise settings of the overworld and the biomes of that preset.
func generator(kind string) *nbt.Compound {
	return nbt.NewCompound().Put("type", kind).Put("settings", "minecraft:overworld").Put("biome_source", preset("overworld"))
}

// preset returns the biome source of the preset of one name.
func preset(name string) *nbt.Compound {
	return nbt.NewCompound().Put("type", "minecraft:multi_noise").Put("preset", "minecraft:"+name)
}

// named returns a noise generator with the biomes of the overworld and one name of noise settings.
func named(settings string) *nbt.Compound {
	return nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", settings).Put("biome_source", preset("overworld"))
}

// noSettings returns a noise generator without a name of noise settings.
func noSettings() *nbt.Compound {
	return nbt.NewCompound().Put("type", "minecraft:noise").Put("biome_source", preset("overworld"))
}

// noSource returns a noise generator of the usual settings without a biome source.
func noSource() *nbt.Compound {
	return nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", "minecraft:overworld")
}

// swamp returns a noise generator of the usual settings whose biomes come from another preset.
func swamp() *nbt.Compound {
	return nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", "minecraft:overworld").Put("biome_source", preset("swamp"))
}

// fixedSource returns a generator whose biomes are one fixed biome.
func fixedSource() *nbt.Compound {
	source := nbt.NewCompound().Put("type", "minecraft:fixed").Put("biome", "minecraft:plains")
	return nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", "minecraft:overworld").Put("biome_source", source)
}

// flatGenerator returns the settings of a flat land.
func flatGenerator() *nbt.Compound {
	return nbt.NewCompound().Put("type", "minecraft:flat").Put("settings", "minecraft:overworld").Put("biome_source", preset("overworld"))
}

// TestUnsupportedGoesToTheOther checks that a world that Go cannot make yet is left to the other generator, and only said of once.
// Its packs have a feature, or a density function, of a kind that nobody knows, or files that are wrong.
func TestUnsupportedGoesToTheOther(t *testing.T) {
	for _, c := range [][3]string{
		{"an unknown feature", "placed_feature", `{"feature":{"type":"lab:unknown"},"placement":[]}`},
		{"an unknown density function", "density_function", `{"type":"lab:unknown"}`},
		{"a feature without a type", "placed_feature", `{"feature":{},"placement":[]}`},
		{"a file that is no JSON", "placed_feature", `{"feature"`},
	} {
		t.Run(c[0], func(t *testing.T) { unsupported(t, c[1], c[2]) })
	}
}

// TestMistakesAreToldWithoutAnother checks that a world with wrong files is an error when nobody else can make it.
func TestMistakesAreToldWithoutAnother(t *testing.T) {
	data := pack(t)
	m := New(data, nil, t.Logf)
	o := dimensionOptions(data, 1234, "minecraft:overworld", "overworld", -64, 384, false)
	o.Files = strangeFiles{o.Files, "placed_feature", `{"feature"`}
	if err := m.register("minecraft:the_end", o); err == nil {
		t.Error("no error")
	}
}

// strangeFiles are those of the version pack, with something else for everything of a kind.
type strangeFiles struct {
	chunks.Files
	kind, strange string
}

func (s strangeFiles) JSON(kind, id string) ([]byte, error) {
	if kind == s.kind {
		return []byte(s.strange), nil
	}
	return s.Files.JSON(kind, id)
}

func unsupported(t *testing.T, kind, strange string) {
	data := pack(t)
	logged := 0
	m := New(data, &fakeOther{}, func(format string, args ...any) { logged++; t.Log(fmt.Sprintf(format, args...)) })
	o := dimensionOptions(data, 1234, "minecraft:overworld", "overworld", -64, 384, false)
	o.Files = strangeFiles{o.Files, kind, strange}
	if err := m.register("minecraft:the_end", o); err != nil {
		t.Fatal(err)
	}
	if logged != 1 {
		t.Fatalf("the world was said of %d times", logged)
	}
	d := &world.Dimension{Key: "minecraft:the_end", Sections: 16}
	if _, _, err := m.Generate(context.Background(), d, geom.ChunkPos{}); !errors.Is(err, errElsewhere) {
		t.Errorf("the world that was handed over gives %v", err)
	}
	m.Drop("minecraft:the_end")
	if logged != 1 {
		t.Errorf("dropping a world was said of %d times", logged)
	}
}

// TestDropWhileGenerating drops a world while many goroutines make chunks of it.
func TestDropWhileGenerating(t *testing.T) {
	data := pack(t)
	other := &fakeOther{}
	m := New(data, other, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	if err := m.register("minecraft:the_nether", netherOptions(t, data)); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	d := netherDim(t, data)
	var g sync.WaitGroup
	for i := range 8 {
		g.Add(1)
		go func(i int) {
			defer g.Done()
			col, _, err := m.Generate(context.Background(), d, geom.ChunkPos{X: int32(i), Z: 0})
			switch {
			case errors.Is(err, errElsewhere):
			case err != nil:
				t.Errorf("chunk %d: %v", i, err)
			case col == nil:
				t.Errorf("chunk %d came back empty without an error", i)
			}
		}(i)
	}
	m.Drop("minecraft:the_nether")
	g.Wait()
}

// TestCancelledContext stops a world before it begins, whether it is registered or not.
func TestCancelledContext(t *testing.T) {
	data := pack(t)
	m := New(data, &fakeOther{}, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	if err := m.register("minecraft:the_nether", netherOptions(t, data)); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	for _, d := range []*world.Dimension{netherDim(t, data), overworldDim(t, data)} {
		if _, _, err := m.Generate(ctx, d, geom.ChunkPos{}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s with a cancelled context gives %v", d.Key, err)
		}
	}
}

// TestTheHandedOverCalls checks what the calls that a world of its own does not answer give, with and without the other one.
func TestTheHandedOverCalls(t *testing.T) {
	data := testRegistry(64)
	other := &fakeOther{}
	m := New(data, other, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	d := overworldDim(t, data)
	ctx := context.Background()
	if at, err := m.Origin(ctx, d); err != nil || at != (geom.ChunkPos{X: 1, Z: 2}) {
		t.Errorf("origin is %v, %v", at, err)
	}
	if got, err := m.Structure(ctx, 3, nil); err != nil || string(got) != "renewed" {
		t.Errorf("structure is %q, %v", got, err)
	}
	if _, _, err := m.Generate(ctx, d, geom.ChunkPos{}); !errors.Is(err, errElsewhere) {
		t.Errorf("a world of its own gives %v", err)
	}
	none := New(data, nil, nil)
	for name, err := range map[string]error{
		"locate":    func() error { _, e := none.Locate(ctx, d, port.Search{}); return e }(),
		"treasure":  func() error { _, e := none.Treasure(ctx, d, port.Treasure{}); return e }(),
		"paint":     func() error { _, e := none.Paint(ctx, d, port.Painting{}); return e }(),
		"fix":       func() error { _, e := none.Fix(ctx, port.OldBlock, 1, nil); return e }(),
		"remake":    func() error { _, e := none.Remake(ctx, d, nil, geom.ChunkPos{}); return e }(),
		"structure": func() error { _, e := none.Structure(ctx, 1, nil); return e }(),
		"generate":  func() error { _, _, e := none.Generate(ctx, d, geom.ChunkPos{}); return e }(),
	} {
		switch name {
		case "locate", "treasure": // nothing near enough, as the router answers it
			if err != nil {
				t.Errorf("%s without the other gives %v", name, err)
			}
		case "generate": // no generator at all
			if err == nil || !strings.Contains(err.Error(), "minecraft:overworld") {
				t.Errorf("%s without the other gives %v", name, err)
			}
		default:
			if !errors.Is(err, errors.ErrUnsupported) {
				t.Errorf("%s without the other gives %v", name, err)
			}
		}
	}
	if spot, err := none.Locate(ctx, d, port.Search{}); spot != nil || err != nil {
		t.Errorf("locate without the other is %v, %v", spot, err)
	}
	if at, err := none.Origin(ctx, d); err != nil || at != (geom.ChunkPos{}) {
		t.Errorf("origin without the other is %v, %v", at, err)
	}
}

// TestRemakeWithAnotherSeed has chunks made with other seeds than that of the world, which are those of a world that has that seed.
func TestRemakeWithAnotherSeed(t *testing.T) {
	data := pack(t)
	m, d := New(data, &remaking{}, nil), netherDim(t, data)
	same, other := netherOptions(t, data), netherOptions(t, data)
	other.Seed++
	for name, o := range map[key.Key]chunks.Options{d.Key: same, "minecraft:other": other} {
		if err := m.register(name, o); err != nil {
			if errors.Is(err, feature.ErrUnsupported) {
				t.Skip(err)
			}
			t.Fatal(err)
		}
	}
	m.idle = time.Hour
	beside := *d
	beside.Key = "minecraft:other"
	at := geom.ChunkPos{X: 3, Z: -5}
	blocks := func(c *world.Column, err error) (l []registry.State) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Release()
		for i := range int(d.Sections) << 12 {
			l = append(l, c.StateAt(i>>12+1, i&(world.Volume-1)))
		}
		return l
	}
	generated := func(d *world.Dimension) []registry.State {
		c, _, err := m.Generate(t.Context(), d, at)
		return blocks(c, err)
	}
	mine, its := generated(d), generated(&beside)
	if slices.Equal(mine, its) {
		t.Fatal("both seeds give the same land")
	}
	for _, k := range []struct {
		seed *int64
		want []registry.State
	}{{nil, mine}, {&same.Seed, mine}, {&other.Seed, its}, {&other.Seed, its}} {
		if got := blocks(m.Remake(t.Context(), d, k.seed, at)); !slices.Equal(got, k.want) {
			t.Errorf("a chunk made again with the seed %v is another one", k.seed)
		}
	}
	w := m.of(d)
	twin := w.twin
	if twin == nil || w.forgetTwin(time.Hour) != 1 || w.twin != twin {
		t.Error("the world with the other seed is gone at once")
	}
	if w.forgetTwin(0) != 0 || w.twin != nil {
		t.Error("the world with the other seed stays for good")
	}
	if _, err := m.Remake(t.Context(), overworldDim(t, data), nil, at); !errors.Is(err, errElsewhere) {
		t.Errorf("a world of somebody else: %v", err)
	}
}

// TestIdleWorldGivesBackItsMemory makes chunks of one world, waits for the idle time to pass and then makes a chunk again: the
// world has no cells in memory after it was idle, and the chunk that comes after is the one it was before.
func TestIdleWorldGivesBackItsMemory(t *testing.T) {
	data := pack(t)
	m := New(data, &fakeOther{}, nil)
	if err := m.register("minecraft:the_nether", netherOptions(t, data)); err != nil {
		if errors.Is(err, feature.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	m.idle = 30 * time.Millisecond
	d := netherDim(t, data)
	const x, z = 3, -5
	first, _, err := m.Generate(context.Background(), d, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		t.Fatal(err)
	}
	wide := int(d.Sections) * world.Volume
	firstColumn := make([]uint16, wide)
	for s := range int(d.Sections) {
		for c := range world.Volume {
			firstColumn[s<<12+c] = uint16(first.StateAt(s+1, c))
		}
	}
	first.Release()
	time.Sleep(3 * m.idle)
	enough := time.Now().Add(5 * time.Second)
	for m.of(d).land.Trim(1<<30) != 0 {
		time.Sleep(5 * time.Millisecond)
		if time.Now().After(enough) {
			t.Fatal("the world kept its cells")
		}
	}
	if m.ticks.Load() {
		t.Error("the timer still runs after the world is empty")
	}
	got, _, err := m.Generate(context.Background(), d, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		t.Fatal(err)
	}
	defer got.Release()
	for s := range int(d.Sections) {
		for c := range world.Volume {
			if uint16(got.StateAt(s+1, c)) != firstColumn[s<<12+c] {
				t.Fatalf("the chunk after the idle time is another one at %d %d", s, c)
			}
		}
	}
}

type remaking struct{ fakeOther }

func (*remaking) Remake(context.Context, *world.Dimension, *int64, geom.ChunkPos) (*world.Column, error) {
	return nil, errElsewhere
}
