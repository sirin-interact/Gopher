package publish

import (
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// sides are the chunks whose blocks touch those of another chunk.
var sides = [4]geom.ChunkPos{{X: -1}, {X: 1}, {Z: -1}, {Z: 1}}

// mask is what clients may have wrong about a chunk. It exists once a chunk was sent in disguise.
type mask struct {
	veil   *veil
	wrong  []*world.Cells   // by section, nil when there is nothing
	beside [4]*world.Column // by side, nil when it was not loaded. Only to be compared.
	due    uint16           // the chunks around that may uncover something, by direction, and byTouch
}

// has reports whether clients may have a block wrong. The place is in the chunk of the mask.
func (m *mask) has(p geom.BlockPos) bool {
	up := p.Y - m.veil.lowest
	i := int(up>>4) + 1
	return up >= 0 && i < len(m.wrong) && m.wrong[i] != nil && m.wrong[i].Has(int(up&15)<<8|int(p.Z&15)<<4|int(p.X&15))
}

// hiding is what a worker needs to disguise and uncover blocks.
type hiding struct {
	planes   [3]plane // of the section at hand and those next to it
	shadow   world.Column
	entities map[uint32]*world.BlockEntity
	picks    rand.ChaCha8
	shown    [32]world.Cells // by section, empty between uses. A world has at most 31.
}

// plane is a section taken apart.
type plane struct {
	section       int // in Column.Sec, -1 for none
	cells         [world.Volume]uint16
	solid, secret world.Cells
}

func (w *worker) tools() *hiding {
	if w.hiding == nil {
		w.hiding = &hiding{entities: map[uint32]*world.BlockEntity{}}
	}
	return w.hiding
}

func setBit(s *world.Cells, i int) { s[i>>6] |= 1 << (i & 63) }

// border has the cells of word w that touch a side.
func border(side, w int) uint64 {
	switch {
	case side == 0:
		return 0x0001000100010001
	case side == 1:
		return 0x8000800080008000
	case side == 2 && w&3 == 0:
		return 0xFFFF
	case side == 3 && w&3 == 3:
		return 0xFFFF << 48
	}
	return 0
}

// across returns the cell on the other side of the chunk border.
func across(side, at int) int {
	if side < 2 {
		return at ^ 15
	}
	return at ^ 15<<4
}
