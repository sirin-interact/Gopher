package landmaker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// errUnknown means that only the other generator can answer, because the world has chunks of which this package cannot tell what is in them.
var errUnknown = errors.New("the world has chunks of another version")

const (
	biomeKind     key.Key = "minecraft:worldgen/biome"
	structureKind key.Key = "minecraft:worldgen/structure"

	structureReach = 100 // squares of a set, as far as commands look
)

// named returns what a name or a tag with a # in front stands for, by number.
func (m *Maker) named(kind key.Key, name string) ([]bool, error) {
	r := m.data.Reg[kind]
	if r == nil {
		return nil, fmt.Errorf("worldgen: the version has nothing of %s", kind)
	}
	wanted := make([]bool, len(r.Keys))
	name, isTag := strings.CutPrefix(name, "#")
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	if isTag {
		ids, known := m.data.TagsOf(kind)[key.Key(name)]
		if !known {
			return nil, fmt.Errorf("worldgen: there is no tag %s of %s", name, kind)
		}
		for _, id := range ids {
			wanted[id] = true
		}
		return wanted, nil
	}
	id := r.ID(key.Key(name))
	if id == registry.None {
		return nil, fmt.Errorf("worldgen: there is no %s in %s", name, kind)
	}
	wanted[id] = true
	return wanted, nil
}

func (m *Maker) locate(ctx context.Context, w *maker, d *world.Dimension, s port.Search) (*port.Spot, error) {
	if !s.Biome {
		f, err := m.structure(ctx, w, d, s.From, s.Name, structureReach, nil)
		if f == nil || err != nil {
			return nil, err
		}
		return &port.Spot{At: geom.BlockPos{X: f.X, Z: f.Z}, Name: key.Key(f.ID)}, nil
	}
	wanted, err := m.named(biomeKind, s.Name)
	if err != nil {
		return nil, err
	}
	var spot *port.Spot
	err = w.land.With(func(k *chunks.Maker) error {
		if at, biome, ok := k.NearestBiome(s.From, chunks.BiomeReach, wanted, func() bool { return ctx.Err() != nil }); ok {
			spot = &port.Spot{At: at, Name: m.data.Reg[biomeKind].Key(registry.ID(biome))}
		}
		return ctx.Err()
	})
	return spot, err
}

// structure finds the nearest structure with a name or a tag, or nothing. take may be nil, see building.Quest.
func (m *Maker) structure(ctx context.Context, w *maker, d *world.Dimension, from geom.BlockPos, name string, reach int32, take func(building.Find) bool) (found *building.Find, err error) {
	wanted, err := m.named(structureKind, name)
	if err != nil {
		return nil, err
	}
	r := m.data.Reg[structureKind]
	var unknown error
	q := building.Quest{X: from.X, Z: from.Z, Radius: reach, Take: take}
	q.Wanted = func(id string) bool { n := r.ID(key.Key(id)); return n != registry.None && wanted[n] }
	q.Stop = func() bool { return unknown != nil || ctx.Err() != nil }
	if m.archive != nil {
		q.Made = func(x, z int32) ([]string, bool) {
			names, saved, err := m.archive.Ruins(d.Key, geom.ChunkPos{X: x, Z: z})
			if err != nil {
				unknown = errors.Join(errUnknown, err)
			}
			return names, saved
		}
	}
	err = w.land.With(func(k *chunks.Maker) error {
		if f, ok := k.NearestStructure(&q); ok {
			found = &f
		}
		if unknown != nil {
			return unknown
		}
		return ctx.Err()
	})
	return found, err
}

// quests are the structures that maps lead to. A new map leads to another one, as long as the server runs.
type quests struct {
	sync.Mutex
	known map[building.Find]bool
}

// take reports whether no map leads to a structure yet, and remembers it.
func (q *quests) take(f building.Find) bool {
	q.Lock()
	defer q.Unlock()
	if q.known[f] {
		return false
	}
	if q.known == nil {
		q.known = map[building.Find]bool{}
	}
	q.known[f] = true
	return true
}

func (m *Maker) treasure(ctx context.Context, w *maker, d *world.Dimension, t port.Treasure) (*port.Found, error) {
	var take func(building.Find) bool
	if t.Fresh {
		take = w.maps.take
	}
	f, err := m.structure(ctx, w, d, t.From, tagged(t.Destination), t.Radius, take)
	if f == nil || err != nil {
		return nil, err
	}
	blank := chart.New(0, d.Key, float64(f.X), float64(f.Z), t.Zoom)
	found := &port.Found{X: blank.X, Z: blank.Z}
	found.At.X, found.At.Z = f.X, f.Z
	err = w.land.With(func(k *chunks.Maker) error {
		found.Pixels = m.outline(w, k, found.X, found.Z, t.Zoom)
		return nil
	})
	return found, err
}

// tagged puts a # in front of the name of a tag.
func tagged(name string) string { return "#" + strings.TrimPrefix(name, "#") }

// wetBiomes is a tag with the biomes that have water on maps.
const wetBiomes = "#minecraft:water_on_map_outlines"

// outline draws the coasts around the middle of a map. Each pixel has the biome of one block at the height of the sea.
func (m *Maker) outline(w *maker, k *chunks.Maker, x, z int32, zoom uint8) []byte {
	wet, err := m.named(biomeKind, wetBiomes)
	if err != nil || !k.HasBiome(wet) {
		return make([]byte, chart.Side*chart.Side)
	}
	biome, sea := k.BlockBiome(), w.gen.SeaLevel()
	return chart.Outline(func(px, py int) bool {
		return wet[biome(x+(int32(px)-chart.Side/2)<<zoom, sea, z+(int32(py)-chart.Side/2)<<zoom)]
	})
}
