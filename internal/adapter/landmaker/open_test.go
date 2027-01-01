package landmaker

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// lands are the three dimensions of the game as the server opens them.
var lands = []struct {
	name, settings, biomes string
	bottom, height         int32
}{{"overworld", "minecraft:overworld", "overworld", -64, 384}, {"nether", "minecraft:nether", "nether", 0, 256}, {"end", "minecraft:end", "the_end", 0, 256}}

// packOf returns the data of a version pack of the oracle.
func packOf(tb testing.TB, v string) *registry.Data {
	tb.Helper()
	dir := filepath.Join(oracle.Dir(tb), "gvp")
	data, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, v+".gvp"), Bundle: filepath.Join(dir, v+".gvpd")})
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

// without are files in which some features do nothing.
type without struct {
	chunks.Files
	features map[string]bool
}

func (f without) JSON(kind, id string) ([]byte, error) {
	switch {
	case f.features[id] && kind == "feature":
		return []byte(`{"type":"minecraft:no_op"}`), nil
	case f.features[id] && kind == "configured_feature": // up to 26.2
		return []byte(`{"type":"minecraft:no_op","config":{}}`), nil
	}
	return f.Files.JSON(kind, id)
}

// openLand opens a dimension as the server does, but without the features that are not supported yet, whose names it returns.
func openLand(tb testing.TB, data *registry.Data, settings, biomes string, bottom, height int32) (g *chunks.Generator, gone []string) {
	tb.Helper()
	o := dimensionOptions(data, 1234, settings, biomes, bottom, height, true)
	o.Unfinished = true
	files := without{o.Files, map[string]bool{}}
	o.Files = files
	for {
		g, err := chunks.New(o)
		if err == nil {
			return g, slices.Sorted(maps.Keys(files.features))
		}
		names := strings.Split(err.Error(), ": ") // the place and the feature
		if len(names) < 3 || files.features[names[1]] || !errors.Is(err, feature.ErrUnsupported) {
			tb.Fatal(err)
		}
		files.features[names[1]] = true
	}
}

// alive returns how many bytes are in use.
func alive() int64 {
	runtime.GC()
	runtime.GC() // the first one only lets go of what pools hold
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

// TestMemoryOfOpenWorlds opens all three dimensions of each version, as a server does, and measures what stays in memory of them before a chunk is made.
func TestMemoryOfOpenWorlds(t *testing.T) {
	const most = 30 << 20
	for _, v := range []string{version, "26.3", "26.2", "26.1.2", "1.21.11"} {
		data := packOf(t, v)
		before, last := alive(), int64(0)
		var open []*chunks.Generator
		for _, d := range lands {
			g, gone := openLand(t, data, d.settings, d.biomes, d.bottom, d.height)
			open = append(open, g)
			now := alive() - before
			t.Logf("%s %s: %.1f MB, without %v", v, d.name, float64(now-last)/(1<<20), gone)
			last = now
		}
		if t.Logf("%s: %.1f MB", v, float64(last)/(1<<20)); last > most {
			t.Errorf("%s keeps %.1f MB, more than %d", v, float64(last)/(1<<20), most>>20)
		}
		if name := os.Getenv("MEMORY_PROFILE"); name != "" && v == version {
			f, err := os.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			pprof.Lookup("heap").WriteTo(f, 0)
			f.Close()
		}
		runtime.KeepAlive(open)
		runtime.KeepAlive(data)
	}
}

// BenchmarkOpen prepares a dimension as the server does when it starts: everything is read from the version pack, which is in memory by then.
func BenchmarkOpen(b *testing.B) {
	for _, v := range []string{version, "26.3", "26.2", "26.1.2", "1.21.11"} {
		data := packOf(b, v)
		for _, d := range lands {
			b.Run(v+"/"+d.name, func(b *testing.B) {
				o := dimensionOptions(data, 1234, d.settings, d.biomes, d.bottom, d.height, true)
				o.Unfinished = true
				b.ReportAllocs()
				for b.Loop() {
					if _, err := chunks.New(o); err != nil {
						b.Skip(err)
					}
				}
			})
		}
	}
}
