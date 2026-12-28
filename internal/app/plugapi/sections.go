package plugapi

import (
	"cmp"
	"encoding/binary"
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	brightest = 15
	lightSky  = 4 // bits below the light of the sky
)

// lightOf returns the light of a section: one byte when it is the same everywhere, or one for every block.
func lightOf(c *world.Column, y int32) []byte {
	i := int(y - c.Dim.MinY>>4 + 1)
	if i < 0 || i >= len(c.Sec) {
		if i > 0 && c.Dim.SkyLight {
			return []byte{brightest << lightSky}
		}
		return []byte{0}
	}
	sky, glow := c.Levels(world.Sky, i), c.Levels(world.Glow, i)
	b, same := make([]byte, world.Volume), true
	for cell := range b {
		b[cell] = sky.At(cell)<<lightSky | glow.At(cell)
		same = same && b[cell] == b[0]
	}
	if same {
		return b[:1]
	}
	return b
}

// biomesOf returns one biome for a section that is the same everywhere, or as many as the version keeps.
func biomesOf(c *world.Column, y int32, size int) []byte {
	i := min(max(int(y-c.Dim.MinY>>4+1), 1), len(c.Sec)-2)
	biomes := c.Biomes(i)
	if biomes.Bits == 0 {
		return binary.LittleEndian.AppendUint16(nil, biomes.Single)
	}
	cells := make([]uint16, size)
	biomes.Unpack(cells)
	b := make([]byte, 0, stateBytes*len(cells))
	for _, v := range cells {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	return b
}

// tilesOf returns the places of the block entities of a chunk in a fixed order.
func tilesOf(c *world.Column) []geom.BlockPos {
	list := make([]geom.BlockPos, 0, len(c.Entities))
	for _, e := range slices.SortedFunc(maps.Values(c.Entities), func(a, b *world.BlockEntity) int {
		return cmp.Or(cmp.Compare(a.Pos.Y, b.Pos.Y), cmp.Compare(a.Pos.Z, b.Pos.Z), cmp.Compare(a.Pos.X, b.Pos.X))
	}) {
		list = append(list, e.Pos)
	}
	return list
}

// ofColumn runs f with a chunk, which is loaded first.
func ofColumn[T any](o ops, w, x, z int32, f func(*world.Column) T) (v T, err error) {
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return v, err
	}
	return f(c), nil
}

func (o ops) BlockLight(w, x, y, z int32) ([]byte, error) {
	return ofColumn(o, w, x, z, func(c *world.Column) []byte { return lightOf(c, y) })
}

func (o ops) BlockBiomes(w, x, y, z int32) ([]byte, error) {
	return ofColumn(o, w, x, z, func(c *world.Column) []byte { return biomesOf(c, y, o.api.data.BiomeSize) })
}

func (o ops) WorldTiles(w, x, z int32) ([]geom.BlockPos, error) { return ofColumn(o, w, x, z, tilesOf) }

// WorldTrackedBy returns the players whose clients have a chunk.
func (o ops) WorldTrackedBy(w, x, z int32) ([]int32, error) {
	l, err := o.api.level(w)
	if err != nil {
		return nil, err
	}
	var list []int32
	for _, p := range o.api.game.Sessions.Players() {
		if p.Level() == l && p.Viewer().Has(geom.ChunkPos{X: x, Z: z}) {
			list = append(list, idOf(p.Body()))
		}
	}
	return list, nil
}

func (t pluginThread) BlockLight(w, x, y, z int32) ([]byte, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.BlockLight(w, x, y, z)
}

func (t pluginThread) BlockBiomes(w, x, y, z int32) ([]byte, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.BlockBiomes(w, x, y, z)
}

func (t pluginThread) WorldTiles(w, x, z int32) ([]geom.BlockPos, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.WorldTiles(w, x, z)
}

func (d detached) BlockLight(w, x, y, z int32) (b []byte, err error) {
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { b = lightOf(c, y) })
	return b, err
}

func (d detached) BlockBiomes(w, x, y, z int32) (b []byte, err error) {
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { b = biomesOf(c, y, d.api.data.BiomeSize) })
	return b, err
}

func (d detached) WorldTiles(w, x, z int32) (list []geom.BlockPos, err error) {
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { list = tilesOf(c) })
	return list, err
}
