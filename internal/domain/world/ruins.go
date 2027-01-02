package world

import (
	"iter"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Extent is a box of whole blocks with both corners in it.
type Extent struct{ Min, Max geom.BlockPos }

func (b Extent) Has(p geom.BlockPos) bool { return b.near(p, 0) }

// near reports whether a block is in the box or at most so many blocks away from it along each axis.
func (b Extent) near(p geom.BlockPos, far int32) bool {
	return p.X >= b.Min.X-far && p.X <= b.Max.X+far && p.Y >= b.Min.Y-far && p.Y <= b.Max.Y+far && p.Z >= b.Min.Z-far && p.Z <= b.Max.Z+far
}

// with returns the smallest box around both.
func (b Extent) with(o Extent) Extent {
	return Extent{
		geom.BlockPos{X: min(b.Min.X, o.Min.X), Y: min(b.Min.Y, o.Min.Y), Z: min(b.Min.Z, o.Min.Z)},
		geom.BlockPos{X: max(b.Max.X, o.Max.X), Y: max(b.Max.Y, o.Max.Y), Z: max(b.Max.Z, o.Max.Z)},
	}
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

// Ruins returns the structures that begin in a chunk.
func (c *Column) Ruins() (list []Ruin) {
	all, _ := c.Extra.Compound(savedStructures)
	starts, _ := all.Compound(savedStarts)
	for name := range starts.All() {
		if r, ok := c.Ruin(name); ok {
			list = append(list, r)
		}
	}
	return list
}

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
		r.Box = r.Box.with(box)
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

// ruinFrom returns the structure of a name that begins in a chunk, which need not be loaded.
func ruinFrom(b Blocks, start geom.ChunkPos, name string) (r Ruin, ok bool) {
	if c := b.Column(start); c != nil && c.Status == Full {
		return c.Ruin(name)
	}
	if r := far(b, start, name); r != nil {
		return *r, true
	}
	return Ruin{}, false
}

// far finds a structure that begins in a chunk that is not loaded. Only a World knows those, see refer.
func far(b Blocks, start geom.ChunkPos, name string) *Ruin {
	w, _ := b.(*World)
	if w == nil || w.begun[start] == nil {
		return nil
	}
	x := w.begun[start]
	for i := range x.ruins {
		if x.ruins[i].Name == name {
			return &x.ruins[i]
		}
	}
	if x.ruins == nil && !x.sought.Swap(true) {
		w.seeks.Store(true)
	}
	return nil
}

// Sought returns, each once, the chunks in which structures begin that somebody has asked about while nobody here knew them.
func (w *World) Sought() (list []geom.ChunkPos) {
	if !w.seeks.Swap(false) {
		return nil
	}
	for p, x := range w.begun {
		if x.sought.Load() && !x.told {
			x.told = true
			list = append(list, p)
		}
	}
	return list
}

// Reaches reports whether a piece of the structure of a name that begins in a chunk, loaded or not, is at a place, and whether the place is
// at most margin blocks away from the box around all pieces.
func Reaches(b Blocks, start geom.ChunkPos, name string, at geom.BlockPos, margin int32) (piece, box bool) {
	c := b.Column(start)
	if c == nil || c.Status != Full {
		r := far(b, start, name)
		if r == nil || !r.Box.near(at, margin) {
			return false, false
		}
		return slices.ContainsFunc(r.Pieces, func(x Extent) bool { return x.Has(at) }), true
	}
	var all Extent
	none := true
	for x := range c.Pieces(name) {
		if x.Has(at) {
			return true, true
		}
		if none {
			all, none = x, false
		}
		all = all.with(x)
	}
	return false, !none && all.near(at, margin)
}

// RuinsAt returns the structures of which a piece is at a place. wanted may be nil.
func RuinsAt(b Blocks, at geom.BlockPos, wanted func(name string) bool) (list []Ruin) {
	c := b.Column(at.Chunk())
	if c == nil {
		return nil
	}
	for name, p := range c.RuinsAround(wanted) {
		if here, _ := Reaches(b, p, name, at, 0); here { // before anything is made of it, because most are somewhere else
			r, _ := ruinFrom(b, p, name)
			list = append(list, r)
		}
	}
	return list
}

// begun is what a world knows of a chunk in which structures begin, for as long as loaded chunks refer to it. Many structures are larger than
// what a player with a short view has loaded.
type begun struct {
	users  int // loaded chunks that refer to it
	ruins  []Ruin
	sought atomic.Bool // somebody has asked for them in vain
	told   bool        // by Sought
}

// Learn tells a column that is not in a world yet which structures begin in another chunk, to which it refers.
func (c *Column) Learn(start geom.ChunkPos, all []Ruin) {
	if c.changes.learnt == nil {
		c.changes.learnt = map[geom.ChunkPos][]Ruin{}
	}
	c.changes.learnt[start] = all
}

// refer remembers where the structures begin that reach into a new column.
func (w *World) refer(c *Column) {
	for _, p := range c.RuinsAround(nil) {
		if p == c.Pos || slices.Contains(c.changes.refers, p) {
			continue
		}
		c.changes.refers = append(c.changes.refers, p)
		x := w.begun[p]
		if x == nil {
			if w.begun == nil {
				w.begun = map[geom.ChunkPos]*begun{}
			}
			x = &begun{}
			w.begun[p] = x
		}
		if x.users++; x.ruins == nil {
			x.ruins = c.changes.learnt[p]
		}
	}
	c.changes.learnt = nil
}

// unrefer forgets what only a column that leaves has referred to, and keeps what begins in it if others do.
func (w *World) unrefer(c *Column) {
	for _, p := range c.changes.refers {
		if x := w.begun[p]; x.users > 1 {
			x.users--
		} else {
			delete(w.begun, p)
		}
	}
	if x := w.begun[c.Pos]; x != nil && c.Status == Full {
		x.ruins = c.Ruins()
	}
}
