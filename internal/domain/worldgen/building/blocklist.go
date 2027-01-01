package building

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

// blockList has the blocks of a file in the order in which they are put down. The files of a version have more than a million of them, which stay in memory, so each takes six bytes.
type blockList struct {
	places []uint32        // x, z and y, see packed
	kinds  []uint16        // in the palettes of the file
	data   []*nbt.Compound // what the last ones hold, as those with data come after all others
}

const (
	packedBits = 10 // of x and of z
	packedWide = 1 << packedBits
	packedTall = 1 << (32 - 2*packedBits)
)

// add puts a block behind the others.
func (c *blockList) add(at geom.BlockPos, kind int32, data *nbt.Compound) error {
	if at.X < 0 || at.X >= packedWide || at.Z < 0 || at.Z >= packedWide || at.Y < 0 || at.Y >= packedTall || kind > 1<<16-1 {
		return fmt.Errorf("%w: a block at %v of kind %d in a file", ErrUnsupported, at, kind)
	}
	c.places = append(c.places, uint32(at.X)|uint32(at.Z)<<packedBits|uint32(at.Y)<<(2*packedBits))
	c.kinds = append(c.kinds, uint16(kind))
	if data != nil || len(c.data) > 0 {
		c.data = append(c.data, data)
	}
	return nil
}

func (c *blockList) len() int { return len(c.places) }

// place returns where a block is in the file.
func (c *blockList) place(i int) geom.BlockPos { return unpacked(c.places[i]) }

func unpacked(p uint32) geom.BlockPos {
	return geom.BlockPos{X: int32(p & (packedWide - 1)), Y: int32(p >> (2 * packedBits)), Z: int32(p >> packedBits & (packedWide - 1))}
}

// holds returns the data of a block, or nil.
func (c *blockList) holds(i int) *nbt.Compound {
	if k := i - len(c.places) + len(c.data); k >= 0 {
		return c.data[k]
	}
	return nil
}

// cellsOf takes the blocks of a file over.
func (p *Planner) cellsOf(s *structure.Structure) (c blockList, err error) {
	c.places, c.kinds = make([]uint32, 0, len(s.Cells)), make([]uint16, 0, len(s.Cells))
	for i := range s.Cells {
		k := &s.Cells[i]
		if err := c.add(k.At, k.Kind, p.once(k.Data)); err != nil {
			return c, err
		}
	}
	return c, nil
}

// once returns data that says the same and was there before. Most of it are jigsaw blocks, and thousands of those have the same names.
func (p *Planner) once(data *nbt.Compound) *nbt.Compound {
	if data == nil {
		return nil
	}
	p.room = nbt.Encode(p.room[:0], "", data)
	if known, ok := p.data[string(p.room)]; ok {
		return known
	}
	if p.data == nil {
		p.data = map[string]*nbt.Compound{}
	}
	p.data[string(p.room)] = data
	return data
}
