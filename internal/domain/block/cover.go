package block

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// squares tells which of the 16 by 16 squares of a face something covers, one bit for each.
type squares [4]uint64

// Patch is a piece of a face that is asked for often.
type Patch struct {
	rect Rect
	in   squares
}

// Side is a complete face.
var Side = PatchOf(Whole)

// PatchOf prepares a rect for Table.Hides. Its edges have to be at sixteenths.
func PatchOf(r Rect) Patch {
	p := Patch{rect: r}
	if !p.in.add(r) || p.in == (squares{}) {
		panic(fmt.Sprintf("block: %v is no part of a face", r))
	}
	return p
}

// add reports whether all edges of r are at sixteenths. What lies outside of the face does not count.
func (q *squares) add(r Rect) bool {
	a0, b0, a1, b1 := max(r.A0, 0)*16, max(r.B0, 0)*16, min(r.A1, 1)*16, min(r.B1, 1)*16
	if a0 >= a1 || b0 >= b1 {
		return true
	}
	left, low, right, high := int(a0), int(b0), int(a1), int(b1)
	if float64(left) != a0 || float64(low) != b0 || float64(right) != a1 || float64(high) != b1 {
		return false
	}
	row := uint64(1)<<right - uint64(1)<<left
	for b := low; b < high; b++ {
		q[b/4] |= row << (b % 4 * 16)
	}
	return true
}

// Values of Table.faces. All others are places in Table.covers.
const (
	bare  = 0             // no box reaches the face
	full  = 1             // the face is hidden
	rough = 1<<16 - 1     // the boxes have edges between the squares, so their rects have to be compared
	every = 1<<64 - 1     // squares of a quarter of a face
	sides = geom.East + 1 // faces of a block
)

// cover prepares what every shape hides of each face.
func (t *Table) cover() {
	t.covers = []squares{bare: {}, full: {every, every, every, every}}
	known := map[squares]uint16{t.covers[bare]: bare, t.covers[full]: full}
	t.faces = make([]uint16, len(t.Data.Shapes)*int(sides))
	for i, boxes := range t.Data.Shapes {
		for side := range sides {
			var q squares
			even := true
			for _, b := range boxes {
				if r, ok := touching(b, side); ok {
					even = q.add(r) && even
				}
			}
			face, ok := known[q]
			switch {
			case !even && Covers(Whole, side, boxes, nil):
				face = full
			case !even, !ok && len(t.covers) == rough:
				face = rough
			case !ok:
				face = uint16(len(t.covers))
				known[q] = face
				t.covers = append(t.covers, q)
			}
			t.faces[i*int(sides)+int(side)] = face
		}
	}
}

func (t *Table) face(shape uint16, side geom.Face) uint16 {
	return t.faces[int(shape)*int(sides)+int(side)]
}

// Hides is Covers for one of Data.Shapes.
func (t *Table) Hides(shape uint16, side geom.Face, p *Patch) bool {
	switch f := t.face(shape, side); f {
	case bare:
		return false
	case full:
		return true
	case rough:
		return Covers(p.rect, side, t.Data.Shapes[shape], nil)
	default:
		q := &t.covers[f]
		return p.in[0]&^q[0]|p.in[1]&^q[1]|p.in[2]&^q[2]|p.in[3]&^q[3] == 0
	}
}

// Sealed reports whether nothing flows between a block and its neighbour at a side.
func (t *Table) Sealed(s, beside registry.State, side geom.Face) bool {
	a, b := t.face(t.Data.States[s].Collision, side), t.face(t.Data.States[beside].Collision, Opposite(side))
	switch {
	case a == full || b == full:
		return true
	case a == bare || b == bare:
		return false
	case a == rough || b == rough:
		return Covers(Whole, side, t.Walls(s), t.Walls(beside))
	}
	p, q := &t.covers[a], &t.covers[b]
	return (p[0]|q[0])&(p[1]|q[1])&(p[2]|q[2])&(p[3]|q[3]) == every
}
