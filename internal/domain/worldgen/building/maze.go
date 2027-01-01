package building

import (
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// hall is a piece of a maze: strongholds and fortresses grow from one room to the next.
type hall struct {
	id     string
	kind   int // of the piece, as its maze numbers them
	box    Box
	facing geom.Face
	still  bool  // it has no direction
	depth  int32 // how many pieces are between it and the first
	more   []field
	spent  atomic.Bool // what comes once in the whole piece is there already
}

func (h *hall) Box() Box { return h.box }

func (h *hall) Save() *nbt.Compound {
	o := quarter(h.facing)
	if h.still {
		o = -1
	}
	c := nbt.NewCompound().Put("id", h.id).Put("BB", h.box.save()).Put("O", o).Put("GD", h.depth)
	for _, f := range h.more {
		c.Put(f.name, f.value)
	}
	return c
}

// value returns what a piece saves under a name, or nil.
func (h *hall) value(name string) any {
	for _, f := range h.more {
		if f.name == name {
			return f.value
		}
	}
	return nil
}

// maze is what strongholds and fortresses have in common while they grow.
type maze struct {
	r    *random.WorldGen
	made []*hall
}

// free reports whether no piece touches a box.
func (m *maze) free(b Box) bool { return m.hit(b) == nil }

func (m *maze) hit(b Box) *hall {
	for _, h := range m.made {
		if h.box.meets(b) {
			return h
		}
	}
	return nil
}

func (m *maze) pieces(up int32) []Piece {
	l := make([]Piece, len(m.made))
	for i, h := range m.made {
		h.box = h.box.move(0, up, 0)
		l[i] = h
	}
	return l
}

func (m *maze) box() Box {
	b := m.made[0].box
	for _, h := range m.made[1:] {
		b = b.with(h.box)
	}
	return b
}

// below returns how far everything has to move to lie somewhere below the sea.
func (m *maze) below(s *site, offset int32) int32 {
	b, most := m.box(), s.SeaLevel-offset
	top := b.tall() + s.Bottom + 1
	if top < most {
		top += m.r.IntN(most - top)
	}
	return top - b.Y1
}

// ahead returns the box of a piece that begins at a door: so far to the side and up, and so wide, tall and deep as seen through the door.
func ahead(x, y, z int32, dx, dy int32, wide, tall, deep int32, to geom.Face) Box {
	y += dy
	switch to {
	case geom.North:
		return Box{x + dx, y, z - deep + 1, x + dx + wide - 1, y + tall - 1, z}
	case geom.West:
		return Box{x - deep + 1, y, z + dx, x, y + tall - 1, z + dx + wide - 1}
	case geom.East:
		return Box{x, y, z + dx, x + deep - 1, y + tall - 1, z + dx + wide - 1}
	}
	return Box{x + dx, y, z, x + dx + wide - 1, y + tall - 1, z + deep - 1}
}

// exits of a piece, as seen by someone who comes in.
const (
	straight = iota
	leftward // the side with the lower coordinate, whichever way the piece faces
	rightward
)

// door returns the place in front of a door of a piece, so far to the side or into it and so far up, and where it leads.
func (h *hall) door(way int, along, up int32) (x, y, z int32, to geom.Face) {
	b, sideways := &h.box, h.facing >= geom.West
	y = b.Y0 + up
	switch {
	case way == straight:
		switch h.facing {
		case geom.North:
			return b.X0 + along, y, b.Z0 - 1, h.facing
		case geom.South:
			return b.X0 + along, y, b.Z1 + 1, h.facing
		case geom.West:
			return b.X0 - 1, y, b.Z0 + along, h.facing
		}
		return b.X1 + 1, y, b.Z0 + along, h.facing
	case way == leftward && sideways:
		return b.X0 + along, y, b.Z0 - 1, geom.North
	case way == leftward:
		return b.X0 - 1, y, b.Z0 + along, geom.West
	case sideways:
		return b.X0 + along, y, b.Z1 + 1, geom.South
	}
	return b.X1 + 1, y, b.Z0 + along, geom.East
}

// far reports whether a place is too far from the first piece.
func (m *maze) far(x, z, most int32) bool {
	dx, dz := x-m.made[0].box.X0, z-m.made[0].box.Z0
	return max(dx, -dx) > most || max(dz, -dz) > most
}
