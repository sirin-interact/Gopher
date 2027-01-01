package landmaker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// BenchmarkOpen prepares a dimension as the server does when it starts: everything is read from the version pack, which is in memory by then.
func BenchmarkOpen(b *testing.B) {
	oracle.Dir(b)
	dir := filepath.Join(os.Getenv("GOPHER_WORLDGEN_ORACLE"), "gvp")
	for _, v := range []string{version, "26.3", "26.2", "26.1.2", "1.21.11"} {
		data, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, v+".gvp"), Bundle: filepath.Join(dir, v+".gvpd")})
		if err != nil {
			b.Fatal(err)
		}
		for _, d := range []struct {
			name, settings, biomes string
			bottom, height         int32
		}{{"overworld", "minecraft:overworld", "overworld", -64, 384}, {"nether", "minecraft:nether", "nether", 0, 256}, {"end", "minecraft:end", "the_end", 0, 256}} {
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
