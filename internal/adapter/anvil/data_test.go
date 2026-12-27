package anvil

import (
	"fmt"
	"strconv"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

func number(tb testing.TB, s string) int32 {
	tb.Helper()
	n, err := strconv.Atoi(s)
	must(tb, err)
	return int32(n)
}

func registryOf(names ...key.Key) *registry.Registry {
	r := &registry.Registry{Keys: names, ByKey: map[key.Key]registry.ID{}}
	for i, k := range names {
		r.ByKey[k] = registry.ID(i)
	}
	return r
}

const filler = 1200 // blocks without a property, enough for palettes of every width

// testData is a small version: air, a log and a repeater with properties, then many plain blocks.
func testData(version int32) *registry.Data {
	d := &registry.Data{Version: registry.Version{Name: "test", Data: version}, BiomeSize: 64}
	if version >= biomePerBlock {
		d.BiomeSize = world.Volume
	}
	names := []key.Key{"minecraft:air", "minecraft:oak_log", "minecraft:repeater"}
	for i := range filler {
		names = append(names, key.MC("filler_"+strconv.Itoa(i)))
	}
	for i, name := range names {
		b := registry.Block{Key: name, First: registry.State(len(d.States))}
		switch i {
		case 1:
			b.Props = []registry.Property{{Name: "axis", Values: []string{"x", "y", "z"}, Stride: 1}}
		case 2:
			b.Props = []registry.Property{
				{Name: "delay", Values: []string{"1", "2", "3", "4"}, Stride: 2},
				{Name: "powered", Values: []string{"true", "false"}, Stride: 1},
			}
		}
		b.Default = b.First + b.Count()/2
		info := registry.StateInfo{Block: registry.ID(i), Heightmaps: 0x3F}
		if i == 0 {
			info = registry.StateInfo{Flags: registry.Air}
		}
		for range b.Count() {
			d.States = append(d.States, info)
		}
		d.Blocks = append(d.Blocks, b)
	}
	biomes := []key.Key{"minecraft:desert", "minecraft:plains"}
	for i := range 40 {
		biomes = append(biomes, key.MC("biome_"+strconv.Itoa(i)))
	}
	d.Fluids = []registry.FluidState{{}}
	d.Reg = map[key.Key]*registry.Registry{
		"minecraft:block":             registryOf(names...),
		"minecraft:fluid":             registryOf("minecraft:empty", "minecraft:water"),
		"minecraft:block_entity_type": registryOf("minecraft:chest", "minecraft:sign"),
		"minecraft:worldgen/biome":    registryOf(biomes...),
	}
	return d
}

var sharedArena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](1<<30, nil)
})

func boundDimension(tb testing.TB, data *registry.Data) *world.Dimension {
	tb.Helper()
	d := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	states, err := world.NewStates(data)
	must(tb, err)
	arena, err := sharedArena()
	must(tb, err)
	must(tb, d.Bind(arena, states))
	return d
}

// walk calls differ for every place where two NBT values are not equal.
func walk(at any, want, got any, differ func(at any, want, got any)) {
	if w, ok := want.(*nbt.Compound); ok {
		if g, ok := got.(*nbt.Compound); ok {
			for k, v := range w.All() {
				other, _ := g.Get(k)
				walk(fmt.Sprintf("%v.%s", at, k), v, other, differ)
			}
			for k, v := range g.All() {
				if !w.Has(k) {
					differ(fmt.Sprintf("%v.%s", at, k), nil, v)
				}
			}
			return
		}
	}
	if w, ok := want.(*nbt.List); ok {
		if g, ok := got.(*nbt.List); ok && len(w.Items) == len(g.Items) {
			for i := range w.Items {
				walk(fmt.Sprintf("%v[%d]", at, i), w.Items[i], g.Items[i], differ)
			}
			return
		}
	}
	if want == nil || got == nil || !nbt.Equal(want, got) {
		differ(at, want, got)
	}
}

func show(v any) string {
	if v == nil {
		return "missing"
	}
	return fmt.Sprintf("%T %s", v, nbt.Format(v))
}
