package world

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func cell(x, y, z int32) int { return int(y&15)<<8 | int(z&15)<<4 | int(x&15) }

// NewColumn returns a finished, empty chunk without light.
func (d *Dimension) NewColumn(p geom.ChunkPos) *Column {
	return &Column{Pos: p, Dim: d, Status: Full, Sec: make([]Section, d.Sections+2)}
}

// Get returns the state at a block of this chunk, air outside the build height.
func (c *Column) Get(x, y, z int32) registry.State {
	rel := y - c.Dim.MinY
	i := int(rel>>4) + 1
	if rel < 0 || i >= len(c.Sec)-1 {
		return 0
	}
	return registry.State(c.Sec[i].get(&c.Dim.mem, cell(x, rel, z)))
}

// StateAt returns the state of cell i of a section, including the two that carry only light.
func (c *Column) StateAt(section, i int) registry.State {
	return registry.State(c.Sec[section].get(&c.Dim.mem, i&(Volume-1)))
}

// Set changes one block and keeps counters, height maps and the record of changes up to date.
func (c *Column) Set(x, y, z int32, v registry.State) (old registry.State, ok bool) {
	m := &c.Dim.mem
	rel := y - c.Dim.MinY
	i := int(rel>>4) + 1
	if rel < 0 || i >= len(c.Sec)-1 || int(v) >= m.states.count {
		return 0, false
	}
	s := &c.Sec[i]
	at := cell(x, rel, z)
	before, ok := s.set(m, at, uint16(v))
	if before == uint16(v) || !ok {
		return registry.State(before), ok
	}
	was, now := m.states.traits[before], m.states.traits[uint16(v)]
	if was != now {
		s.count(now&^was, 1)
		s.count(was&^now, ^uint16(0))
		if differ := (was ^ now) & heightTypes; differ != 0 {
			c.raiseOrLower(x, rel, z, differ, now)
		}
	}
	s.Rev++
	c.changed(i, at, m.states.light[before] != m.states.light[uint16(v)])
	return registry.State(before), true
}

// Fill replaces the blocks of section i of a column that is not in a world yet and leaves the height maps alone. It can fail with ErrFull.
func (c *Column) Fill(i int, cells *[Volume]uint16) error {
	if err := c.fillable(i); err != nil {
		return err
	}
	return c.Sec[i].fill(&c.Dim.mem, cells)
}

func (c *Column) fillable(i int) error {
	if c.changes.world != nil {
		return fmt.Errorf("world: chunk %d,%d is loaded and cannot be filled", c.Pos.X, c.Pos.Z)
	}
	if i < 1 || i > len(c.Sec)-2 {
		return fmt.Errorf("world: section %d of chunk %d,%d holds no blocks", i, c.Pos.X, c.Pos.Z)
	}
	return nil
}

// FillBiomes is Fill for biomes, with 64 or 4096 entries, whichever the version uses.
func (c *Column) FillBiomes(i int, cells []uint16) error {
	if err := c.fillable(i); err != nil {
		return err
	}
	if len(cells) != c.Dim.mem.states.biomeSize {
		return fmt.Errorf("world: %d biomes for a section, this version has %d", len(cells), c.Dim.mem.states.biomeSize)
	}
	return c.Sec[i].fillBiomes(&c.Dim.mem, cells)
}

// Blocks returns the storage of section i.
func (c *Column) Blocks(i int) Packed { return c.Sec[i].blocks(&c.Dim.mem) }

// Biomes returns the storage of section i.
func (c *Column) Biomes(i int) Packed { return c.Sec[i].biomes(&c.Dim.mem) }

// Compact drops unused palette entries. It costs some microseconds and is meant for loading and saving.
func (c *Column) Compact() {
	for i := range c.Sec {
		c.Sec[i].compact(&c.Dim.mem)
		c.Sec[i].compactBiomes(&c.Dim.mem)
	}
}

// Release frees all memory of a column that is not in a world. Every later use of it panics.
func (c *Column) Release() {
	m := &c.Dim.mem
	for i := range c.Sec {
		s := &c.Sec[i]
		s.freeBlocks(m)
		s.freeBiomes(m)
		s.freeLight(m, Sky)
		s.freeLight(m, Glow)
	}
	c.Dim, c.Sec, c.changes = nil, nil, changes{}
}

// Time is the game time that At of scheduled ticks refers to, 0 before the column is added to a world.
func (c *Column) Time() int64 {
	if c.changes.world == nil {
		return 0
	}
	return c.changes.world.Time
}

func (c *Column) entityKey(p geom.BlockPos) uint32 {
	return uint32(p.Y-c.Dim.MinY)<<8 | uint32(p.Z&15)<<4 | uint32(p.X&15)
}

// Entity returns the block entity at p, or nil.
func (c *Column) Entity(p geom.BlockPos) *BlockEntity { return c.Entities[c.entityKey(p)] }

// PutEntity stores a block entity at its own position.
func (c *Column) PutEntity(e *BlockEntity) {
	if c.Entities == nil {
		c.Entities = map[uint32]*BlockEntity{}
	}
	c.Entities[c.entityKey(e.Pos)] = e
	c.touch()
}

// RemoveEntity forgets the block entity at p and returns it.
func (c *Column) RemoveEntity(p geom.BlockPos) *BlockEntity {
	e := c.Entity(p)
	if e != nil {
		delete(c.Entities, c.entityKey(p))
		c.touch()
	}
	return e
}
