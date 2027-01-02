package helper

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var someChunk = geom.ChunkPos{X: -3, Z: 5}

func registryOf(names ...key.Key) *registry.Registry {
	r := &registry.Registry{Keys: names, ByKey: map[key.Key]registry.ID{}}
	for i, k := range names {
		r.ByKey[k] = registry.ID(i)
	}
	return r
}

// smallData has air, stone and 300 more states, and three biomes.
func smallData() *registry.Data {
	d := &registry.Data{Fluids: []registry.FluidState{{}}, BiomeSize: 64}
	for i := range 302 {
		info := registry.StateInfo{Block: registry.ID(min(i, 2)), Heightmaps: 0x3F}
		if i == 0 {
			info = registry.StateInfo{Flags: registry.Air}
		}
		d.States = append(d.States, info)
	}
	d.Reg = map[key.Key]*registry.Registry{
		"minecraft:block":             registryOf("minecraft:air", "minecraft:stone", "minecraft:many"),
		"minecraft:fluid":             registryOf("minecraft:empty", "minecraft:water"),
		"minecraft:block_entity_type": registryOf("minecraft:chest"),
		"minecraft:worldgen/biome":    registryOf("minecraft:plains", "minecraft:desert", "minecraft:taiga"),
	}
	return d
}

func smallDimension(tb testing.TB, d *registry.Data) *world.Dimension {
	tb.Helper()
	states, err := world.NewStates(d)
	must(tb, err)
	slots, err := arena()
	must(tb, err)
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -16, Sections: 4}
	must(tb, dim.Bind(slots, states))
	return dim
}

func registryList(states int, biomes ...string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(states))
	b = binary.BigEndian.AppendUint32(b, uint32(len(biomes)))
	for _, name := range biomes {
		b = append(binary.BigEndian.AppendUint16(b, uint16(len(name))), name...)
	}
	return b
}

// appendCells packs cells the way the JVM has them.
func appendCells(b []byte, width int, palette []uint16, cells []uint16) []byte {
	b = binary.BigEndian.AppendUint16(append(b, byte(width)), uint16(len(palette)))
	for _, v := range palette {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	if width == 0 {
		return binary.BigEndian.AppendUint16(b, 0)
	}
	per := 64 / width
	b = binary.BigEndian.AppendUint16(b, uint16((len(cells)+per-1)/per))
	for len(cells) > 0 {
		word := uint64(0)
		part := cells[:min(per, len(cells))]
		for i, v := range part {
			word |= uint64(v) << (i * width)
		}
		b, cells = binary.BigEndian.AppendUint64(b, word), cells[len(part):]
	}
	return b
}

func smallChunk(rest *nbt.Compound) []byte {
	b := appendCompound(nil, rest)
	b = append(b, 0xFF, 4) // from section -1 on
	many, few, biomes := make([]uint16, world.Volume), make([]uint16, world.Volume), make([]uint16, 64)
	for i := range many {
		many[i], few[i] = uint16(i%302), uint16(i%3)
	}
	for i := range biomes {
		biomes[i] = uint16(i % 2)
	}
	b = appendCells(appendCells(b, 0, []uint16{1}, nil), 0, []uint16{0}, nil)
	b = appendCells(appendCells(b, 4, []uint16{0, 1, 301}, few), 1, []uint16{2, 0}, biomes)
	b = appendCells(appendCells(b, 9, nil, many), 0, []uint16{1}, nil)
	return appendCells(appendCells(b, 0, []uint16{0}, nil), 0, []uint16{0}, nil)
}

func smallRest() *nbt.Compound {
	compound := nbt.NewCompound
	entity := compound().Put("id", "minecraft:pig")
	chest := compound().Put("id", "minecraft:chest").Put("x", int32(-47)).Put("y", int32(3)).Put("z", int32(82)).Put("LootTable", "x:y")
	tick := compound().Put("i", "minecraft:water").Put("x", int32(-48)).Put("y", int32(1)).Put("z", int32(80)).Put("t", int32(4)).Put("p", int32(-1))
	return compound().Put("DataVersion", int32(5141)).Put("status", "minecraft:full").Put("xPos", int32(-3)).
		Put("entities", nbt.NewList(nbt.CompoundKind, entity)).
		Put("block_entities", nbt.NewList(nbt.CompoundKind, chest)).
		Put("fluid_ticks", nbt.NewList(nbt.CompoundKind, tick)).
		Put("structures", compound().Put("starts", compound()))
}

func TestChunkIsReadAsItIs(t *testing.T) {
	d := smallData()
	dim := smallDimension(t, d)
	n, err := newNumbers(registryList(302, "minecraft:taiga", "minecraft:plains", "minecraft:desert"), d)
	must(t, err)
	c, entities, err := n.column(smallChunk(smallRest()), dim, someChunk)
	must(t, err)
	defer c.Release()
	for _, b := range []struct {
		x, y, z int32
		want    registry.State
	}{{0, -16, 0, 1}, {15, -1, 15, 1}, {0, 0, 0, 0}, {1, 0, 0, 1}, {2, 0, 0, 301}, {5, 17, 2, 293}, {0, 40, 0, 0}} {
		if got := c.Get(b.x, b.y, b.z); got != b.want {
			t.Errorf("block %d,%d,%d is %d instead of %d", b.x, b.y, b.z, got, b.want)
		}
	}
	for y, want := range map[int32]registry.ID{-5: 2, 0: 1, 20: 0} {
		if got := c.Biome(0, y, 0); got != want {
			t.Errorf("biome at %d is %d instead of %d", y, got, want)
		}
	}
	if c.Biome(4, 0, 0) != 2 || c.Status != world.Full || c.LightValid || c.Height(world.WorldSurface, 3, 3) != 32 {
		t.Error("second biome, status, light or height is wrong")
	}
	if len(entities) != 1 || entities[0].Len() != 1 {
		t.Errorf("%d entities", len(entities))
	}
	chest := c.Entity(geom.BlockPos{X: -47, Y: 3, Z: 82})
	if chest == nil || chest.Type != 0 || chest.Extra.Len() != 1 {
		t.Errorf("block entity %+v", chest)
	}
	want := world.ScheduledTick{Pos: geom.BlockPos{X: -48, Y: 1, Z: 80}, Target: 1, At: 4, Priority: -1}
	if len(c.FluidTicks) != 1 || c.FluidTicks[0] != want {
		t.Errorf("ticks %+v", c.FluidTicks)
	}
	if c.Extra.Len() != 1 || !c.Extra.Has("structures") {
		t.Errorf("the rest is %s", nbt.Format(c.Extra))
	}
}

func TestTerrainWithPluginStates(t *testing.T) {
	d := smallData()
	d.States = append(d.States, d.States[1], d.States[1], d.States[1])
	d.DisplayStates = []uint16{1, 1, 1}
	// Only the plugin JVM knows about the last three states.
	n, err := newNumbers(registryList(302, "minecraft:plains"), d)
	must(t, err)
	if v, err := n.state(301); err != nil || v != 301 {
		t.Fatalf("last original state became %d: %v", v, err)
	}
	if _, err := n.state(302); err == nil {
		t.Error("the terrain helper can send a plugin state")
	}
	if _, err := newNumbers(registryList(305, "minecraft:plains"), d); err == nil {
		t.Error("the plugin count hid a different server version")
	}
}

func TestOtherDataIsRefused(t *testing.T) {
	d := smallData()
	for want, list := range map[string][]byte{
		"301 block states":      registryList(301, "minecraft:plains"),
		"other:moon is unknown": registryList(302, "minecraft:plains", "other:moon"),
		"too early":             registryList(302, "minecraft:plains", "minecraft:desert")[:30],
	} {
		if _, err := newNumbers(list, d); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v instead of %q", err, want)
		}
	}
}

func FuzzColumn(f *testing.F) {
	d := smallData()
	dim := smallDimension(f, d)
	n, err := newNumbers(registryList(302, "minecraft:taiga", "minecraft:plains"), d)
	must(f, err)
	whole := smallChunk(smallRest())
	f.Add(whole)
	f.Add(whole[:len(whole)/2])
	f.Add(append(whole, 0))
	f.Fuzz(func(t *testing.T, b []byte) {
		c, _, err := n.column(b, dim, someChunk)
		if (c == nil) != (err != nil) {
			t.Fatal("neither a chunk nor an error")
		}
		if c != nil {
			c.Release()
		}
	})
}

func TestEveryCutIsNoticed(t *testing.T) {
	d := smallData()
	dim := smallDimension(t, d)
	n, err := newNumbers(registryList(302, "minecraft:taiga", "minecraft:plains", "minecraft:desert"), d)
	must(t, err)
	whole := smallChunk(smallRest())
	for size := 0; size < len(whole); size += 7 {
		if _, _, err := n.column(whole[:size], dim, someChunk); err == nil {
			t.Fatalf("%d of %d bytes are a chunk", size, len(whole))
		}
	}
	if _, _, err := n.column(whole[:len(whole)-3], dim, someChunk); !errors.Is(err, errShort) {
		t.Error(err)
	}
}
