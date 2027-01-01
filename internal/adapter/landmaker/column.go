// Package landmaker makes new land for the server, without the helper.
package landmaker

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// column puts the finished chunk c of the dimension d into a column. The entities of c come back as they are.
func column(d *world.Dimension, data *registry.Data, c *feature.Chunk) (*world.Column, []*nbt.Compound, error) {
	if h := int32(len(c.States)) >> 8; h != d.Height() {
		return nil, nil, fmt.Errorf("%s: a chunk of %d blocks does not fit %d", d.Key, h, d.Height())
	}
	col := d.NewColumn(geom.ChunkPos{X: c.X, Z: c.Z})
	if err := fill(d, col, c); err != nil {
		col.Release()
		return nil, nil, err
	}
	col.Extra = nbt.NewCompound()
	if c.Ruins != nil { // mobs of structures appear by this, and searches of players and plugins look here
		col.Extra.Put("structures", c.Ruins)
	}
	col.BuildHeights()
	dress(d, data, col, c)
	return col, c.Beings, nil
}

func fill(d *world.Dimension, col *world.Column, c *feature.Chunk) error {
	for i := range int(d.Sections) {
		blocks, biomes := (*[world.Volume]uint16)(c.States[i<<12:]), c.Biomes[i<<12:(i+1)<<12]
		if err := col.Fill(i+1, blocks); err != nil {
			return fmt.Errorf("blocks of section %d: %w", i+1, err)
		}
		if d.BiomeSize() < world.Volume { // these versions keep one biome for each cube of four blocks
			if len(c.Cubes) != len(c.States)>>6 {
				return fmt.Errorf("the chunk has the biomes of %d cubes, want %d", len(c.Cubes), len(c.States)>>6)
			}
			biomes = c.Cubes[i<<6 : (i+1)<<6]
		}
		if err := col.FillBiomes(i+1, biomes); err != nil {
			return fmt.Errorf("biomes of section %d: %w", i+1, err)
		}
	}
	return nil
}

// dress adds the block entities and the ticks.
func dress(d *world.Dimension, data *registry.Data, col *world.Column, c *feature.Chunk) {
	blocks := data.Reg["minecraft:block"]
	fluids := data.Reg["minecraft:fluid"]
	for _, t := range c.Tiles {
		putBlockEntity(d, data, col, t)
	}
	for _, t := range c.Ticks {
		r := blocks
		if t.Fluid {
			r = fluids
		}
		if !known(r, t.Kind) {
			continue // a kind that is not known here cannot be ticked
		}
		target := world.ScheduledTick{Pos: geom.BlockPos{X: t.X, Y: t.Y, Z: t.Z}, Target: t.Kind, At: int64(t.Delay), Seq: uint32(len(col.BlockTicks) + len(col.FluidTicks))}
		if t.Fluid {
			col.FluidTicks = append(col.FluidTicks, target)
		} else {
			col.BlockTicks = append(col.BlockTicks, target)
		}
	}
}

// putBlockEntity gives the block at t what it holds. The data of the chunk stays as it is: the copy that the column keeps loses the keys x, y and z,
// and id of a known type. A block that holds only what every new one does has no data.
func putBlockEntity(d *world.Dimension, data *registry.Data, col *world.Column, t feature.Tile) {
	e := &world.BlockEntity{Pos: geom.BlockPos{X: t.X, Y: t.Y, Z: t.Z}, Type: registry.None, Extra: nbt.NewCompound()}
	if y := e.Pos.Y - d.MinY; e.Pos.Chunk() != col.Pos || y < 0 || y >= d.Height() {
		return
	}
	if t.Data != nil {
		e.Type, e.Extra = data.Reg["minecraft:block_entity_type"].ID(keyOf(t.Data)), t.Data.Copy()
	}
	if e.Type == registry.None { // by the block, as nobody can send one without a type
		e.Type = data.BlockOf(registry.State(col.Get(t.X, t.Y, t.Z))).Entity
	}
	if e.Type == registry.None {
		return
	}
	for _, name := range [...]string{"id", "x", "y", "z"} {
		e.Extra.Delete(name)
	}
	col.PutEntity(e)
}

// known reports whether id is an entry of the registry, by its number alone.
func known(r *registry.Registry, id registry.ID) bool { return id >= 0 && int(id) < len(r.Keys) }

func keyOf(t *nbt.Compound) key.Key {
	name, _ := t.String("id")
	return key.Key(name)
}
