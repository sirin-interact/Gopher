package helper

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var errShort = errors.New("the answer ends too early")

// numbers knows what the numbers of the JVM are here. Datapacks can give biomes other ones.
type numbers struct {
	states uint16
	biomes []uint16

	blocks, fluids, blockEntities *registry.Registry
	biomeSize                     int
}

func newNumbers(list []byte, d *registry.Data) (*numbers, error) {
	r := reader{b: list}
	if states := int(r.u32()); states != len(d.States) {
		return nil, fmt.Errorf("the server file has %d block states and the version data %d", states, len(d.States))
	}
	n := &numbers{states: uint16(len(d.States) - 1), biomeSize: d.BiomeSize}
	biomes := d.Reg["minecraft:worldgen/biome"]
	for range r.u32() {
		name := string(r.take(int(r.u16())))
		if r.failed {
			return nil, errShort
		}
		id := biomes.ID(key.Key(name))
		if id == registry.None {
			return nil, fmt.Errorf("the biome %s is unknown here", name)
		}
		n.biomes = append(n.biomes, uint16(id))
	}
	n.blocks, n.fluids, n.blockEntities = d.Reg["minecraft:block"], d.Reg["minecraft:fluid"], d.Reg["minecraft:block_entity_type"]
	if r.failed || n.blocks == nil || n.fluids == nil || n.blockEntities == nil {
		return nil, errors.New("the version data is not complete")
	}
	return n, nil
}

// column reads what gopher.helper.ChunkForm writes.
func (n *numbers) column(b []byte, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	r := reader{b: b}
	_, rest, err := nbt.Decode(r.take(int(r.u32())))
	if err != nil {
		return nil, nil, err
	}
	lowest, sections := int32(int8(r.u8())), int32(r.u8())
	if r.failed {
		return nil, nil, errShort
	}
	if lowest != d.MinY>>4 || sections != d.Sections {
		return nil, nil, fmt.Errorf("%d sections from %d on do not fit %s", sections, lowest, d.Key)
	}
	c := d.NewColumn(p)
	if err := n.fill(c, &r); err != nil {
		c.Release()
		return nil, nil, err
	}
	return c, n.dress(c, rest), nil
}

func (n *numbers) fill(c *world.Column, r *reader) error {
	var cells [world.Volume]uint16
	for i := 1; i <= int(c.Dim.Sections); i++ {
		if err := r.cells(cells[:], n.state); err != nil {
			return fmt.Errorf("blocks of section %d: %w", i, err)
		}
		if err := c.Fill(i, &cells); err != nil {
			return err
		}
		if err := r.cells(cells[:n.biomeSize], n.biome); err != nil {
			return fmt.Errorf("biomes of section %d: %w", i, err)
		}
		if err := c.FillBiomes(i, cells[:n.biomeSize]); err != nil {
			return err
		}
	}
	if len(r.b) > 0 {
		return fmt.Errorf("%d bytes too much", len(r.b))
	}
	return nil
}

func (n *numbers) state(v uint16) (uint16, error) {
	if v > n.states {
		return 0, fmt.Errorf("unknown block state %d", v)
	}
	return v, nil
}

func (n *numbers) biome(v uint16) (uint16, error) {
	if int(v) >= len(n.biomes) {
		return 0, fmt.Errorf("unknown biome %d", v)
	}
	return n.biomes[v], nil
}

// dress adds everything but the blocks and returns the entities.
func (n *numbers) dress(c *world.Column, rest *nbt.Compound) (entities []*nbt.Compound) {
	c.Extra = nbt.NewCompound()
	c.BuildHeights()
	for name, v := range rest.All() {
		switch name {
		case "DataVersion", "xPos", "yPos", "zPos", "status", "Status", "sections", "Heightmaps", "InhabitedTime":
		case "entities":
			entities = compounds(v)
		case "block_entities":
			for _, t := range compounds(v) {
				n.putBlockEntity(c, t)
			}
		case "block_ticks":
			c.BlockTicks = ticks(v, n.blocks)
		case "fluid_ticks":
			c.FluidTicks = ticks(v, n.fluids)
		default:
			c.Extra.Put(name, v)
		}
	}
	return entities
}

func compounds(v any) (all []*nbt.Compound) {
	if list, ok := v.(*nbt.List); ok && list.Kind == nbt.CompoundKind {
		for _, item := range list.Items {
			all = append(all, item.(*nbt.Compound))
		}
	}
	return all
}

func position(t *nbt.Compound) (p geom.BlockPos) {
	p.X, _ = t.Int32("x")
	p.Y, _ = t.Int32("y")
	p.Z, _ = t.Int32("z")
	return p
}

func (n *numbers) putBlockEntity(c *world.Column, t *nbt.Compound) {
	name, _ := t.String("id")
	e := &world.BlockEntity{Type: n.blockEntities.ID(key.Key(name)), Pos: position(t), Extra: t}
	if y := e.Pos.Y - c.Dim.MinY; e.Pos.Chunk() != c.Pos || y < 0 || y >= c.Dim.Height() {
		return
	}
	for _, name := range [...]string{"x", "y", "z"} {
		t.Delete(name)
	}
	if e.Type != registry.None {
		t.Delete("id")
	}
	c.PutEntity(e)
}

func ticks(v any, r *registry.Registry) (all []world.ScheduledTick) {
	for _, t := range compounds(v) {
		name, _ := t.String("i")
		delay, _ := t.Int64("t")
		priority, _ := t.Int64("p")
		if target := r.ID(key.Key(name)); target != registry.None {
			all = append(all, world.ScheduledTick{Pos: position(t), Target: target, At: delay, Priority: int8(priority), Seq: uint32(len(all))})
		}
	}
	return all
}

// reader is all zero after the end of its bytes.
type reader struct {
	b      []byte
	failed bool
}

func (r *reader) take(n int) []byte {
	if n > len(r.b) {
		r.b, r.failed = nil, true
		return nil
	}
	taken := r.b[:n]
	r.b = r.b[n:]
	return taken
}

func (r *reader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

// cells reads a palette and what refers to it, or the numbers themselves when the palette is empty.
func (r *reader) cells(dst []uint16, number func(uint16) (uint16, error)) (err error) {
	width := int(r.u8())
	palette := make([]uint16, r.u16())
	for i := range palette {
		if palette[i], err = number(r.u16()); err != nil {
			return err
		}
	}
	words := r.take(8 * int(r.u16()))
	if r.failed {
		return errShort
	}
	if width == 0 {
		if len(palette) != 1 {
			return fmt.Errorf("a palette of %d for one value", len(palette))
		}
		for i := range dst {
			dst[i] = palette[0]
		}
		return nil
	}
	per := 64 / width
	if width > 16 || len(words) != 8*((len(dst)+per-1)/per) {
		return fmt.Errorf("%d words for %d cells of %d bits", len(words)/8, len(dst), width)
	}
	mask := uint64(1)<<width - 1
	for i := 0; i < len(dst); i += per {
		word := binary.BigEndian.Uint64(words)
		words = words[8:]
		for k := i; k < min(i+per, len(dst)); k++ {
			v := uint16(word & mask)
			word >>= width
			if len(palette) == 0 {
				if v, err = number(v); err != nil {
					return err
				}
			} else if int(v) < len(palette) {
				v = palette[v]
			} else {
				return fmt.Errorf("entry %d of a palette of %d", v, len(palette))
			}
			dst[k] = v
		}
	}
	return nil
}
