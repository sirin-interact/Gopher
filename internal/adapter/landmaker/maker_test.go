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

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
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

// TestRegisterOfADimensionOfTheServer registers the three dimensions of the server, and says of one that is none of them.
func TestRegisterOfADimensionOfTheServer(t *testing.T) {
	data := testRegistry(64)
	m := New(data, &fakeOther{}, func(format string, args ...any) { t.Log(fmt.Sprintf(format, args...)) })
	for k, want := range map[key.Key][3]string{
		"minecraft:overworld":  {"minecraft:overworld", "overworld", "overworld"},
		"minecraft:the_nether": {"minecraft:nether", "nether", "nether"},
		"minecraft:the_end":    {"minecraft:end", "the_end", "end"},
	} {
		if home[k] != want {
			t.Errorf("%s is made as %v, not as %v", k, home[k], want)
		}
	}
	if err := m.Register(&world.Dimension{Key: "minecraft:skylands", Sections: 8}, 7, true); err == nil {
		t.Error("a dimension that is not of the server gives no error")
	} else if !strings.Contains(err.Error(), "skylands") {
		t.Errorf("the error does not name the world: %v", err)
	}
	m.Drop("minecraft:skylands")
}

// TestUnsupportedGoesToTheOther checks that a world that Go cannot make yet is left to the other generator, and only said of once.
// The end of the version pack has the spikes of the end cities, which the chunks package cannot place.
func TestUnsupportedGoesToTheOther(t *testing.T) {
	data := pack(t)
	logged := 0
	m := New(data, &fakeOther{}, func(format string, args ...any) { logged++; t.Log(fmt.Sprintf(format, args...)) })
	o := dimensionOptions(data, 1234, "minecraft:end", "the_end", 0, 256, false)
	if err := m.register("minecraft:the_end", o); err != nil {
		t.Fatal(err)
	}
	if logged != 1 {
		t.Errorf("the world was said of %d times", logged)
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

// TestRemakeWithAnotherSeed has a world of Go asked for a chunk of another seed, which it cannot make.
func TestRemakeWithAnotherSeed(t *testing.T) {
	data := testRegistry(64)
	m := New(data, &remaking{}, nil)
	d := overworldDim(t, data)
	m.worlds[d.Key] = &maker{seed: 5}
	for _, k := range []struct {
		seed  int64
		other bool
	}{{6, true}, {5, false}} {
		ctx, stop := context.WithCancel(context.Background())
		stop() // a world of Go looks at this first
		_, err := m.Remake(ctx, d, &k.seed, geom.ChunkPos{})
		if errors.Is(err, errElsewhere) != k.other {
			t.Errorf("seed %d gives %v", k.seed, err)
		}
	}
}

type remaking struct{ fakeOther }

func (*remaking) Remake(context.Context, *world.Dimension, *int64, geom.ChunkPos) (*world.Column, error) {
	return nil, errElsewhere
}
