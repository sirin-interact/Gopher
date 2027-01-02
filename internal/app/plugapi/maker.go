package plugapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	makerPatience = 30 * time.Second // for one chunk
	madeAtOnce    = 4                // chunks of a world
	biomeCells    = 64
	tileRegistry  = "minecraft:block_entity_type"
	biomeRegistry = "minecraft:worldgen/biome"

	originSince = 5023 // version of the data of 26.3, since which worlds of plugins have their spawn around 0 0
)

var errNoMaker = errors.New("the plugin that makes the chunks is not there")

// maker lets a plugin make the chunks of a world. No worker waits for it, and the tick never does.
type maker struct {
	api      *API
	w        int32
	under    port.Generator // makes what the plugin changes, or nil
	patience time.Duration
}

// Maker returns the generator of a world whose chunks come from a plugin.
func (a *API) Maker(w int32, under port.Generator) port.Generator {
	m := &maker{a, w, under, makerPatience}
	if under != nil {
		m.patience = sownPatience
	}
	return m
}

// Origin implements chunks.Seeker, for generators that name no spawn. Before 26.3 the climate of the game decided.
func (m *maker) Origin(ctx context.Context, d *world.Dimension) (at geom.ChunkPos, err error) {
	if seeker, ok := m.under.(chunks.Seeker); ok && m.api.data.Version.Data < originSince {
		return seeker.Origin(ctx, d)
	}
	return at, nil
}

func (m *maker) Parallel() int { return madeAtOnce }

func (m *maker) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if !m.api.bus.Wants(event.KindChunkGenerate) {
		return nil, nil, errNoMaker
	}
	e := event.ChunkGenerate{W: m.w, X: p.X, Z: p.Z}
	var blocks, fluids []world.ScheduledTick
	if m.under != nil {
		c, entities, err := m.under.Generate(ctx, d, p)
		if err != nil {
			return nil, nil, err
		}
		describe(&e, c, entities)
		blocks, fluids = c.BlockTicks, c.FluidTicks
		c.Release()
	}
	limited, cancel := context.WithTimeout(ctx, m.patience)
	defer cancel()
	if err := m.api.bus.FireAsync(limited, &e); err != nil {
		return nil, nil, fmt.Errorf("the plugin did not make chunk %d %d: %w", p.X, p.Z, err)
	}
	c := d.NewColumn(p)
	c.BlockTicks, c.FluidTicks = blocks, fluids
	entities, err := m.api.build(c, &e)
	if err != nil {
		c.Release()
		return nil, nil, fmt.Errorf("the plugin made chunk %d %d wrong: %w", p.X, p.Z, err)
	}
	return c, entities, nil
}

func describe(e *event.ChunkGenerate, c *world.Column, entities []*nbt.Compound) {
	var s section
	for i := 1; i < len(c.Sec)-1; i++ {
		biomes := c.Biomes(i)
		e.Sections = append(e.Sections, append([]byte(nil), s.put(c.Blocks(i), world.Volume)...))
		e.Biomes = append(e.Biomes, append([]byte(nil), s.put(biomes, biomes.Cells())...))
	}
	for _, tile := range c.Entities {
		saved := tile.Extra.Clone()
		if saved == nil {
			saved = nbt.NewCompound()
		}
		e.Tiles = append(e.Tiles, saved.Put("x", tile.Pos.X).Put("y", tile.Pos.Y).Put("z", tile.Pos.Z))
	}
	for _, body := range entities {
		e.Entities = append(e.Entities, body)
	}
}

// build checks everything, because it comes from a plugin.
func (a *API) build(c *world.Column, e *event.ChunkGenerate) ([]*nbt.Compound, error) {
	for i := 1; i < len(c.Sec)-1; i++ {
		if err := a.buildSection(c, i, partOf(e.Sections, i-1), partOf(e.Biomes, i-1)); err != nil {
			return nil, fmt.Errorf("section %d: %w", i-1, err)
		}
	}
	return a.equip(c, e)
}

// amend is build for land of the game. It leaves alone what no plugin has changed since was.
func (a *API) amend(c *world.Column, e, was *event.ChunkGenerate) ([]*nbt.Compound, error) {
	for i := 1; i < len(c.Sec)-1; i++ {
		blocks, biomes := partOf(e.Sections, i-1), partOf(e.Biomes, i-1)
		if bytes.Equal(blocks, partOf(was.Sections, i-1)) && bytes.Equal(biomes, partOf(was.Biomes, i-1)) {
			continue
		}
		maps.DeleteFunc(c.Entities, func(_ uint32, tile *world.BlockEntity) bool { return int(tile.Pos.Y-c.Dim.MinY)>>4+1 == i })
		if err := a.buildSection(c, i, blocks, biomes); err != nil {
			return nil, fmt.Errorf("section %d: %w", i-1, err)
		}
	}
	return a.equip(c, e)
}

// equip adds everything besides blocks and biomes.
func (a *API) equip(c *world.Column, e *event.ChunkGenerate) (entities []*nbt.Compound, err error) {
	c.BuildHeights()
	for _, v := range e.Tiles {
		tile, _ := v.(*nbt.Compound)
		if err := a.furnish(c, tile); err != nil {
			return nil, err
		}
	}
	for _, v := range e.Entities {
		body, ok := v.(*nbt.Compound)
		if !ok {
			return nil, fmt.Errorf("%w: an entity that is no compound", ErrArgument)
		}
		entities = append(entities, body)
	}
	for list, places := range map[*[]world.ScheduledTick][]geom.BlockPos{&c.BlockTicks: e.BlockTicks, &c.FluidTicks: e.FluidTicks} {
		for _, at := range places {
			if at.Chunk() != c.Pos || at.Y < c.Dim.MinY || at.Y >= c.Dim.MinY+16*c.Dim.Sections {
				return nil, fmt.Errorf("%w: an update at %v", ErrArgument, at)
			}
			s := c.Get(at.X, at.Y, at.Z)
			target := a.data.States[s].Block
			if list == &c.FluidTicks {
				if f := &a.data.Fluids[a.data.States[s].Fluid]; f.Amount > 0 {
					target = f.Fluid
				} else {
					continue
				}
			}
			*list = append(*list, world.ScheduledTick{Pos: at, Target: target, Seq: uint32(len(*list))})
		}
	}
	return entities, nil
}

func (a *API) buildSection(c *world.Column, i int, blocks, biomes []byte) error {
	var cells [world.Volume]uint16
	if err := spread(cells[:], blocks, len(a.data.States)); err != nil {
		return fmt.Errorf("blocks: %w", err)
	}
	if err := c.Fill(i, &cells); err != nil {
		return err
	}
	for at, s := range cells {
		if kind := a.data.Blocks[a.data.States[s].Block].Entity; kind != registry.None {
			c.PutEntity(&world.BlockEntity{Type: kind, Pos: c.Spot(i, at), Extra: nbt.NewCompound()})
		}
	}
	size := a.data.BiomeSize
	if len(biomes) == biomeCells*stateBytes && size > biomeCells {
		size = biomeCells
	}
	if err := spread(cells[:size], biomes, len(a.data.Reg[biomeRegistry].Keys)); err != nil {
		return fmt.Errorf("biomes: %w", err)
	}
	if size == a.data.BiomeSize {
		return c.FillBiomes(i, cells[:size])
	}
	var fine [world.Volume]uint16
	for at := range fine {
		fine[at] = cells[at>>10<<4|at>>6&3<<2|at>>2&3]
	}
	return c.FillBiomes(i, fine[:])
}

func partOf(list [][]byte, i int) []byte {
	if i < len(list) {
		return list[i]
	}
	return []byte{0, 0}
}

// spread writes the same number to all cells, or one to each.
func spread(cells []uint16, from []byte, end int) error {
	if len(from) != stateBytes && len(from) != stateBytes*len(cells) {
		return fmt.Errorf("%w: %d bytes for %d places", ErrArgument, len(from), len(cells))
	}
	for i := range cells {
		at := stateBytes * i
		if len(from) == stateBytes {
			at = 0
		}
		if cells[i] = binary.LittleEndian.Uint16(from[at:]); int(cells[i]) >= end {
			return fmt.Errorf("%w: there is no number %d", ErrArgument, cells[i])
		}
	}
	return nil
}

// furnish adds what a plugin says about a block that has more than its state.
func (a *API) furnish(c *world.Column, tile *nbt.Compound) error {
	x, _ := tile.Int32("x")
	y, _ := tile.Int32("y")
	z, _ := tile.Int32("z")
	at := geom.BlockPos{X: x, Y: y, Z: z}
	if at.Chunk() != c.Pos || !inside(c.Dim, y) {
		return fmt.Errorf("%w: a block entity at %d %d %d", ErrArgument, x, y, z)
	}
	e := c.Entity(at)
	if e == nil {
		return nil
	}
	name, named := tile.String("id")
	if kind := a.data.ID(tileRegistry, key.Key(name)); named && kind != e.Type {
		return nil
	}
	e.Extra = tile
	for _, name := range [...]string{"id", "x", "y", "z"} {
		tile.Delete(name)
	}
	return nil
}
