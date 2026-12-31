package world

import (
	"iter"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Extent is a box of whole blocks with both corners in it.
type Extent struct{ Min, Max geom.BlockPos }

func (b Extent) Has(p geom.BlockPos) bool {
	return p.X >= b.Min.X && p.X <= b.Max.X && p.Y >= b.Min.Y && p.Y <= b.Max.Y && p.Z >= b.Min.Z && p.Z <= b.Max.Z
}

// Ruin is a structure of the land as its chunk describes it.
type Ruin struct {
	Name   string // in the registry
	Box    Extent
	Pieces []Extent
}

const (
	savedStructures = "structures"
	savedStarts     = "starts"
	savedReferences = "References"
	shortestRuin    = 6 // numbers of a box
)

// Pieces yields the boxes of the structure of a name that begins in a chunk.
func (c *Column) Pieces(name string) iter.Seq[Extent] {
	return func(yield func(Extent) bool) {
		all, _ := c.Extra.Compound(savedStructures)
		starts, _ := all.Compound(savedStarts)
		start, _ := starts.Compound(name)
		pieces, _ := start.List("Children")
		for i := range pieces.Len() {
			piece, _ := pieces.Items[i].(*nbt.Compound)
			raw, _ := piece.Get("BB")
			b, _ := raw.([]int32)
			if len(b) != shortestRuin {
				continue
			}
			if !yield(Extent{geom.BlockPos{X: b[0], Y: b[1], Z: b[2]}, geom.BlockPos{X: b[3], Y: b[4], Z: b[5]}}) {
				return
			}
		}
	}
}

// Ruin returns the structure of a name that begins in a chunk.
func (c *Column) Ruin(name string) (r Ruin, ok bool) {
	r.Name = name
	for box := range c.Pieces(name) {
		if r.Pieces == nil {
			r.Box = box
		}
		r.Box.Min = geom.BlockPos{X: min(r.Box.Min.X, box.Min.X), Y: min(r.Box.Min.Y, box.Min.Y), Z: min(r.Box.Min.Z, box.Min.Z)}
		r.Box.Max = geom.BlockPos{X: max(r.Box.Max.X, box.Max.X), Y: max(r.Box.Max.Y, box.Max.Y), Z: max(r.Box.Max.Z, box.Max.Z)}
		r.Pieces = append(r.Pieces, box)
	}
	return r, len(r.Pieces) > 0
}

// RuinsAround returns where the structures begin that reach into a chunk, by their names. wanted may be nil.
func (c *Column) RuinsAround(wanted func(name string) bool) iter.Seq2[string, geom.ChunkPos] {
	return func(yield func(string, geom.ChunkPos) bool) {
		all, _ := c.Extra.Compound(savedStructures)
		references, _ := all.Compound(savedReferences)
		for name, v := range references.All() {
			places, _ := v.([]int64)
			if len(places) == 0 || wanted != nil && !wanted(name) {
				continue
			}
			for _, p := range places {
				if !yield(name, geom.ChunkPos{X: int32(p), Z: int32(p >> 32)}) {
					return
				}
			}
		}
	}
}

// RuinsAt returns the structures of which a piece is at a place, as far as the chunks where they begin are loaded. wanted may be nil.
func RuinsAt(b Blocks, at geom.BlockPos, wanted func(name string) bool) (list []Ruin) {
	c := b.Column(at.Chunk())
	if c == nil {
		return nil
	}
	for name, p := range c.RuinsAround(wanted) {
		from := b.Column(p)
		if from == nil {
			continue
		}
		for piece := range from.Pieces(name) { // before anything is made of them, because most are somewhere else
			if piece.Has(at) {
				r, _ := from.Ruin(name)
				list = append(list, r)
				break
			}
		}
	}
	return list
}
