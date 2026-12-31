package building

import (
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

// posture is how a file is put down: mirrored at its corner, then turned around a pivot.
type posture struct {
	structure.Pose
	pivot geom.BlockPos
}

// block returns where a block of the file goes, as seen from the place of the file.
func (p posture) block(at geom.BlockPos) geom.BlockPos {
	at = structure.Pose{Mirror: p.Mirror}.Block(at)
	at = structure.Pose{Turn: p.Turn}.Block(geom.BlockPos{X: at.X - p.pivot.X, Y: at.Y, Z: at.Z - p.pivot.Z})
	at.X += p.pivot.X
	at.Z += p.pivot.Z
	return at
}

func (p posture) box(size, at geom.BlockPos) Box {
	a, b := p.block(geom.BlockPos{}), p.block(geom.BlockPos{X: size.X - 1, Y: size.Y - 1, Z: size.Z - 1})
	return Box{at.X + min(a.X, b.X), at.Y + min(a.Y, b.Y), at.Z + min(a.Z, b.Z), at.X + max(a.X, b.X), at.Y + max(a.Y, b.Y), at.Z + max(a.Z, b.Z)}
}

// filePiece is a piece that is one file.
type filePiece struct {
	posture
	kind  string // as it is saved
	name  string // of the file, as it is saved
	t     *template
	at    geom.BlockPos
	depth int32
	more  []field
	settled

	once sync.Once   // for the processors of the piece, which are the same in each chunk
	ruin []processor // of a ruin
}

// field is something else that is saved with a piece.
type field struct {
	name  string
	value any
}

func (p *filePiece) Box() Box { return p.box(p.t.Size, p.at) }

func (p *filePiece) Save() *nbt.Compound {
	c := nbt.NewCompound().Put("id", p.kind).Put("BB", p.Box().save()).Put("O", int32(2)).Put("GD", p.depth).
		Put("TPX", p.at.X).Put("TPY", p.at.Y).Put("TPZ", p.at.Z).Put("Template", p.name)
	for _, f := range p.more {
		c.Put(f.name, f.value)
	}
	return c
}

func flag(b bool) int8 {
	if b {
		return 1
	}
	return 0
}
