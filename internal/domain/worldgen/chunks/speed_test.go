package chunks_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// openOnly are the files of the game, in which some features do nothing.
type openOnly struct {
	layers
	closed map[string]bool
}

func (o openOnly) JSON(kind, id string) ([]byte, error) {
	switch {
	case o.closed[id] && kind == "feature":
		return []byte(`{"type":"minecraft:no_op"}`), nil
	case o.closed[id] && kind == "configured_feature": // up to 26.2
		return []byte(`{"type":"minecraft:no_op","config":{}}`), nil
	}
	return o.layers.JSON(kind, id)
}

// closedOf are the features that are not supported yet, by dimension and version, as far as somebody has looked.
var closedOf = map[string][]string{}

// wholeLand opens a dimension of a version without the features that are not supported yet, and returns their names.
func wholeLand(tb testing.TB, v, dimension string) (*chunks.Generator, []string) {
	o := options(tb, dimension, "")
	if v != version {
		o = optionsOf(tb, v, dimension)
	}
	files := openOnly{o.Files.(layers), map[string]bool{}}
	for _, name := range closedOf[dimension+"/"+v] {
		files.closed[name] = true
	}
	o.Files = files
	for {
		g, err := chunks.New(o)
		if err == nil {
			closedOf[dimension+"/"+v] = slices.Sorted(maps.Keys(files.closed))
			return g, closedOf[dimension+"/"+v]
		}
		names := strings.Split(err.Error(), ": ") // the place and the feature
		if len(names) < 3 || files.closed[names[1]] {
			tb.Skip(err)
		}
		files.closed[names[1]] = true
	}
}

// cycles returns how many cycles of the processors this process has taken, where the system counts them.
var cycles = func() uint64 { return 0 }

// BenchmarkWhole makes whole chunks in rows, as somebody who walks through new land asks for them: the ground, and everything that grows on it. Structures stay out.
func BenchmarkWhole(b *testing.B) {
	for _, dimension := range []string{"overworld", "nether", "end"} {
		for _, v := range append([]string{version}, olderVersions[:]...) {
			var g *chunks.Generator
			b.Run(dimension+"/"+v, func(b *testing.B) {
				if g == nil { // once is enough for all passes
					var closed []string
					if g, closed = wholeLand(b, v, dimension); len(closed) > 0 {
						b.Log("without", closed)
					}
				}
				l := g.NewLand(600)
				b.ReportAllocs()
				b.ResetTimer()
				n, before := int32(0), cycles()
				for b.Loop() {
					if err := l.Chunk(context.Background(), 60+n%32, 60+n/32, func(*feature.Chunk) error { return nil }); err != nil {
						b.Fatal(err)
					}
					n++
				}
				if now := cycles(); now > 0 {
					b.ReportMetric(float64(now-before)/float64(n)/1e6, "Mcycles/op")
				}
			})
		}
	}
}
