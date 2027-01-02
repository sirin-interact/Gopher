package world

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func cell(x, y, z int32) int { return int(y&15)<<8 | int(z&15)<<4 | int(x&15) }

// NewColumn returns a finished, empty chunk without light.
func (d *Dimension) NewColumn(p geom.ChunkPos) *Column {
	c := &Column{Pos: p, Dim: d, Status: Full, Sec: make([]Section, d.Sections+2)}
	if c.ticking = c.few[:]; len(c.Sec) > len(c.few) {
		c.ticking = make([]uint16, len(c.Sec))
	}
	c.ticking = c.ticking[:len(c.Sec)]
	return c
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

// Spot returns the place of a cell of a section, as StateAt and Unpack count them.
func (c *Column) Spot(section, i int) geom.BlockPos {
	return geom.BlockPos{X: c.Pos.X<<4 | int32(i&15), Y: c.Dim.MinY + int32(section-1)<<4 + int32(i>>8), Z: c.Pos.Z<<4 | int32(i>>4&15)}
}

// StateAt returns the state of cell i of a section, including the two that carry only light.
func (c *Column) StateAt(section, i int) registry.State {
	return registry.State(c.Sec[section].get(&c.Dim.mem, i&(Volume-1)))
}

// Ticking has a bit for each layer of each section in which there may be something for random ticks, the lowest layer first.
// Where there is none, nobody has to look at the blocks.
func (c *Column) Ticking() []uint16 { return c.ticking }

// Set changes one block and keeps counters, height maps and the record of changes up to date.
func (c *Column) Set(x, y, z int32, v registry.State) (old registry.State, ok bool) {
	m := &c.Dim.mem
	rel := y - c.Dim.MinY
	i := int(rel>>4) + 1
	if rel < 0 || i >= len(c.Sec)-1 || int(v) >= m.states.count {
		return 0, false
	}
	at := cell(x, rel, z)
	before, ok := c.put(i, at, uint16(v))
	if before == uint16(v) || !ok {
		return registry.State(before), ok
	}
	c.Sec[i].Rev++
	c.changed(i, at, m.states.light[before] != m.states.light[uint16(v)])
	if c.changes.minded.Has(i) {
		c.noted(i, at, before, uint16(v))
	}
	return registry.State(before), true
}

// put changes a cell with the counters and height maps, but without a record of it.
func (c *Column) put(i, at int, v uint16) (before uint16, ok bool) {
	m, s, r := &c.Dim.mem, &c.Sec[i], c.row(i)
	before, ok = s.set(m, r, at, v)
	if before == v && ok {
		return before, true
	}
	c.changes.worn.Add(i)
	r.changed(s)
	if !ok {
		return before, false
	}
	was, now := m.states.traits[before], m.states.traits[v]
	if was != now {
		s.count(now&^was, 1)
		s.count(was&^now, ^uint16(0))
		c.followHeights(i, at, was, now)
		c.followTicks(i, at, now)
	}
	return before, true
}

func (c *Column) followTicks(section, at int, now uint8) {
	switch {
	case c.Sec[section].Ticking == 0:
		c.ticking[section] = 0
	case now&ticks != 0:
		c.ticking[section] |= 1 << (at >> 8)
	}
}

// findTicks is followTicks for a section that was filled.
func (c *Column) findTicks(section int, cells *[Volume]uint16) {
	s, m, layers := &c.Sec[section], &c.Dim.mem, uint16(0)
	switch traits := &m.states.traits; {
	case s.Ticking == 0:
	case s.Kind == fourBit:
		p := (*slot4)(m.at(s.Blocks))
		for k, v := range p.pal[:s.Single] {
			if traits[v]&ticks != 0 {
				layers |= p.layersWith(k)
			}
		}
	default:
		for i, v := range cells {
			layers |= uint16(traits[v]/ticks&1) << (i >> 8)
		}
	}
	c.ticking[section] = layers
}

func (c *Column) followHeights(section, at int, was, now uint8) {
	if differ := (was ^ now) & heightTypes; differ != 0 {
		c.raiseOrLower(int32(at&15), int32((section-1)<<4|at>>8), int32(at>>4&15), differ, now)
	}
}

// fewCells is how many changes are cheaper one by one than with the whole section.
const fewCells = 64

// Replace gives all blocks of section i new states and counts as a single change. It returns how many blocks were different.
// It is false, and nothing has changed, when a state is unknown or no memory is left.
func (c *Column) Replace(i int, cells *[Volume]uint16) (n int, ok bool) {
	if i < 1 || i > len(c.Sec)-2 {
		return 0, false
	}
	m := &c.Dim.mem
	sc := scratches.Get().(*scratch)
	defer scratches.Put(sc)
	old := &sc.cells
	c.Sec[i].blocks(m).Unpack(old[:])
	var differ, relight Cells
	for at, v := range cells {
		if v != old[at] {
			if int(v) >= m.states.count {
				return 0, false
			}
			n++
			differ.add(at)
			if m.states.light[v] != m.states.light[old[at]] {
				relight.add(at)
			}
		}
	}
	if n == 0 {
		return 0, true
	}
	if n <= fewCells {
		ok = true
		differ.Each(func(at int) {
			if ok {
				_, ok = c.put(i, at, cells[at])
			}
		})
		if !ok {
			differ.Each(func(at int) { c.put(i, at, old[at]) })
			c.seen(i) // another process may have seen some of them
			return 0, false
		}
		c.seen(i)
	} else {
		r := c.row(i)
		if c.Sec[i].fill(m, r, cells) != nil {
			return 0, false
		}
		c.seen(i) // before the blocks are, so that nobody takes an older copy for right after having seen them
		r.changed(&c.Sec[i])
		c.findTicks(i, cells)
		differ.Each(func(at int) { c.followHeights(i, at, m.states.traits[old[at]], m.states.traits[cells[at]]) })
	}
	c.Sec[i].Rev++
	c.changedMany(i, &differ, &relight)
	switch {
	case !c.changes.minded.Has(i):
	case n <= fewCells:
		differ.Each(func(at int) { c.noted(i, at, old[at], cells[at]) })
	default:
		c.changes.world.mindful.Lost(c.Pos)
	}
	return n, true
}

// Fill replaces the blocks of section i of a column that is not in a world yet and leaves the height maps alone. It can fail with ErrFull.
func (c *Column) Fill(i int, cells *[Volume]uint16) error {
	if err := c.fillable(i); err != nil {
		return err
	}
	if err := c.Sec[i].fill(&c.Dim.mem, nil, cells); err != nil {
		return err
	}
	c.findTicks(i, cells)
	return nil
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

// Compact drops the palette entries that no block needs any more and moves sections to smaller slots. Only those that were written to
// since the last time cost anything, some microseconds each. Call it now and then, but not after every write: what comes and goes
// all the time would need the larger slot again at once.
func (c *Column) Compact() {
	for c.changes.worn.Any() {
		i := c.changes.worn.Pop()
		r := c.row(i)
		r.begin()
		c.Sec[i].compact(&c.Dim.mem)
		c.Sec[i].compactBiomes(&c.Dim.mem)
		r.changed(&c.Sec[i])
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
	c.Dim, c.Sec, c.ticking, c.changes = nil, nil, nil, changes{}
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
