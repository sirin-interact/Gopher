package building

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Strongholds and fortresses grow in the same way. That was read from 3600 of each, which the game made in worlds of their own, number by
// number: 551527 and 432684 pieces. The scripts are mine_h*.py and mine_f*.py with the notes NOTES-mine.md beside them; mine_halt.py and
// mine_falt.py turn every part of the rule the other way, and nothing but this has all trees right.

// hall is a piece of a maze.
type hall struct {
	id     string
	box    Box
	facing geom.Face
	depth  int32 // how many pieces are between it and the first
	more   []field
	kind   *mazeKind
}

func (h *hall) Box() Box { return h.box }

func (h *hall) Save() *nbt.Compound {
	c := nbt.NewCompound().Put("id", h.id).Put("BB", h.box.save()).Put("O", quarter(h.facing)).Put("GD", h.depth)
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

func (h *hall) has(name string) bool { return h.value(name) == int8(1) }

// mazeKind is a kind of piece. The doorway that it stands behind is five blocks wide; before and down say how far its box begins from
// there, towards the smaller coordinate and below.
type mazeKind struct {
	id               string
	weight, most     int32 // how often it comes, and how many of it there are at most, or 0 for any number
	wide, tall, long int32
	before, down     int32
	low              int32 // how tall it is where the tall one has no room, or 0
	from             int32 // only behind a piece that is at least so deep
	again            bool  // it may come right after itself
	used             int32
}

// box returns what the piece covers behind a doorway.
func (k *mazeKind) box(d doorway) Box {
	return bore(d.x, d.y-k.down, d.z, d.way, k.before, k.wide, k.tall, k.long)
}

// reach is a box that holds what any kind of a list covers behind a doorway.
type reach struct{ before, down, wide, tall, long int32 }

func reachOf(list []mazeKind) (s reach) {
	for i := range list {
		k := &list[i]
		s.before, s.down, s.long = max(s.before, k.before), max(s.down, k.down), max(s.long, k.long)
	}
	for i := range list {
		k := &list[i]
		s.wide, s.tall = max(s.wide, s.before+k.wide-k.before), max(s.tall, s.down+k.tall-k.down)
	}
	return s
}

// look finds the pieces near a doorway. A piece tries many kinds there, and nearly all others are far away from every one of them.
func (m *maze) look(d doorway, s *reach) {
	b := bore(d.x, d.y-s.down, d.z, d.way, s.before, s.wide, s.tall, s.long)
	m.near = m.near[:0]
	for i := range m.boxes {
		if m.boxes[i].meets(b) {
			m.near = append(m.near, m.boxes[i])
		}
	}
}

// doorway is a place where a piece may go on: the block with the smallest coordinates of the first five behind the last piece.
type doorway struct {
	x, y, z int32
	way     int8
}

// maze is a structure that grows.
type maze struct {
	r       *random.WorldGen
	made    []*hall
	boxes   []Box   // of those, side by side, since each new piece is held against all of them
	near    []Box   // of those, what may be in the way behind the doorway that is tried now, in the order in which they came
	waiting []*hall // pieces whose ways out were not tried yet
	last    *mazeKind
	lowest  int32 // no piece begins below it
	deepest int32 // nothing follows a piece that is deeper
}

// mazeFar is how many blocks away from the corner of the first piece another one may begin.
const mazeFar = 112

// wayFaces has the face for each way.
var wayFaces = [4]geom.Face{toSouth: geom.South, toWest: geom.West, toNorth: geom.North, toEast: geom.East}

// anyWay draws the way in which the first piece leads.
func anyWay(r *random.WorldGen) int8 { return [4]int8{toNorth, toEast, toSouth, toWest}[r.IntN(4)] }

func (m *maze) keep(h *hall) {
	m.made = append(m.made, h)
	m.boxes = append(m.boxes, h.box)
	m.waiting = append(m.waiting, h)
}

// grow tries the ways out of the pieces that wait, each time of any of them, until none is left.
func (m *maze) grow(leave func(h *hall)) {
	for n := int32(len(m.waiting)); n > 0; n = int32(len(m.waiting)) {
		i := m.r.IntN(n)
		h := m.waiting[i]
		m.waiting = append(m.waiting[:i], m.waiting[i+1:]...)
		leave(h)
	}
}

// clear reports whether nothing is in a box near the doorway that look was asked for.
func (m *maze) clear(b Box) bool { return clearOf(m.near, b) }

func clearOf(l []Box, b Box) bool {
	for i := range l {
		if l[i].meets(b) {
			return false
		}
	}
	return true
}

// far reports whether a doorway is too far away. It is the second of its five blocks that counts.
func (m *maze) far(d doorway) bool {
	x, z := d.x, d.z
	if d.way == toSouth || d.way == toNorth {
		x++
	} else {
		z++
	}
	return apart(x, m.boxes[0].X0) > mazeFar || apart(z, m.boxes[0].Z0) > mazeFar
}

// choose puts a piece of a list behind a doorway and returns it, or nil. A number picks the kind. One that is not allowed there lets draw
// again, up to five times; one without room hands over to the next in the list. Kinds that are used up do not count, and when nothing is
// left but kinds without a limit, the maze ends without drawing anything. look comes first.
func (m *maze) choose(list []mazeKind, d doorway, depth int32) *hall {
	total, limited := int32(0), false
	for i := range list {
		if k := &list[i]; k.left() {
			total += k.weight
			limited = limited || k.most > 0
		}
	}
	if !limited || depth > m.deepest {
		return nil
	}
	for range 5 {
		n := m.r.IntN(total)
		for i := range list {
			k := &list[i]
			if !k.left() {
				continue
			}
			if n -= k.weight; n >= 0 {
				continue
			}
			if k == m.last && !k.again || depth < k.from {
				break
			}
			b := k.box(d)
			if b.Y0 < m.lowest {
				continue
			}
			if !m.clear(b) {
				if k.low == 0 {
					continue
				}
				if b.Y1 = b.Y0 + k.low - 1; !m.clear(b) {
					continue
				}
			}
			k.used++
			m.last = k
			return &hall{id: k.id, box: b, facing: wayFaces[d.way], depth: depth + 1, kind: k}
		}
	}
	return nil
}

func (k *mazeKind) left() bool { return k.most == 0 || k.used < k.most }

// The sides of a piece at which others go on.
const (
	onward  = iota
	smaller // the side of the smaller coordinate
	larger
)

// door returns a doorway of a piece: so many blocks aside for one that leads onward, or along from the entry for one at a side, and up.
func (h *hall) door(side int, off, up int32) doorway {
	b, way := &h.box, int8(quarter(h.facing))
	long := b.Z1 - b.Z0 + 1
	if way == toWest || way == toEast {
		long = b.X1 - b.X0 + 1
	}
	if side != onward {
		if way == toWest || way == toNorth {
			off = long - off - 5
		}
		way = sides(way)[side-smaller]
	}
	switch way {
	case toSouth:
		return doorway{b.X0 + off, b.Y0 + up, b.Z1 + 1, way}
	case toWest:
		return doorway{b.X0 - 1, b.Y0 + up, b.Z0 + off, way}
	case toNorth:
		return doorway{b.X0 + off, b.Y0 + up, b.Z0 - 1, way}
	}
	return doorway{b.X1 + 1, b.Y0 + up, b.Z0 + off, way}
}

// around returns the lowest and the highest block of all pieces.
func (m *maze) around() (low, high int32) {
	low, high = m.boxes[0].Y0, m.boxes[0].Y1
	for i := range m.boxes {
		low, high = min(low, m.boxes[i].Y0), max(high, m.boxes[i].Y1)
	}
	return low, high
}

// lift moves everything so that it lies anywhere from one height up to another, or begins at the lower one when it is taller than that.
func (m *maze) lift(from, to int32) {
	low, high := m.around()
	up := from - low
	if room := to - from - (high - low) + 1; room > 0 {
		up += m.r.IntN(room)
	}
	for _, h := range m.made {
		h.box = h.box.move(0, up, 0)
	}
}

// oneIn draws whether something comes one time in so many, as the tags have it: 1 when it does.
func oneIn(r *random.WorldGen, times int32) int8 {
	if r.IntN(times) == 0 {
		return 1
	}
	return 0
}
