package world

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Reader reads blocks that are close to each other faster than Blocks. Nobody may add or remove chunks as long as it is used.
type Reader struct {
	blocks Blocks
	world  *World // nil for other kinds of blocks
	col    *Column
	at     geom.ChunkPos
	known  bool
}

func ReaderOf(b Blocks) Reader {
	w, _ := b.(*World)
	return Reader{blocks: b, world: w}
}

// Get is Blocks.Get.
func (r *Reader) Get(p geom.BlockPos) (registry.State, bool) {
	if r.world == nil {
		return r.blocks.Get(p)
	}
	if at := p.Chunk(); !r.known || at != r.at {
		r.at, r.col, r.known = at, r.world.Column(at), true
	}
	if r.col == nil {
		return 0, false
	}
	return r.col.Get(p.X, p.Y, p.Z), true
}
