package building

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// How mineshafts grow was read from the 14904 of six worlds that the game made (chunks -400 to 400 of the seeds 101 to 106), number by
// number: each choice was looked for among all the next numbers and all bounds up to 200. The scripts are mine_*.py with the notes
// NOTES-mine.md beside them. All 1897855 pieces come out the same, and no other reading of a choice that was tried keeps more than a part
// of the trees.

func init() {
	layouts["mineshaft"] = func(_ *Planner, raw json.RawMessage) (layout, error) {
		var f struct {
			Type string `json:"mineshaft_type"`
		}
		err := json.Unmarshal(raw, &f)
		return mineshaft{f.Type == "mesa"}, err
	}
}

// mineshaft is a room with tunnels that go on from it, each from the end of the one before.
type mineshaft struct{ mesa bool }

// The ways that a piece can lead, by the numbers that the tags of the game have for them.
const (
	toSouth int8 = iota
	toWest
	toNorth
	toEast
	nowhereTo int8 = -1 // of the room
)

// back is the way that leads to where one came from.
func back(way int8) int8 { return way ^ 2 }

const (
	mineDeep = 9  // no piece is further from the room, counted in pieces
	mineFar  = 80 // nor begins more blocks away from its corner
	five     = 5  // corridors are made of parts of so many blocks
)

// mineKind is what a piece of a mineshaft is.
type mineKind uint8

const (
	mineRoom mineKind = iota
	mineCorridor
	mineCrossing
	mineStairs
)

// mineNames are the names of the kinds in the tags.
var mineNames = [...]string{"minecraft:msroom", "minecraft:mscorridor", "minecraft:mscrossing", "minecraft:msstairs"}

// minePart is a piece while the mineshaft grows.
type minePart struct {
	box         Box
	kind        mineKind
	way         int8  // in which it leads away from the piece before it
	depth       int8  // how many pieces are between it and the room, with itself
	fives       int8  // how long a corridor is
	high        bool  // a crossing has a second floor
	rails, webs bool  // a corridor is full of them
	mesa        bool  // it is made of dark oak
	doors       []Box // where the room is open
}

// burrow is a mineshaft that grows.
type burrow struct {
	r     *random.WorldGen
	parts []minePart
	boxes []Box // of the parts, side by side, since each new one is held against all of them
}

func (k mineshaft) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	r := s.r
	r.Consume(2) // no piece goes by these two. The first of them has let the mineshaft be here
	b := &burrow{r: r, parts: make([]minePart, 0, 128), boxes: make([]Box, 0, 128)}
	x, z := s.x<<4+2, s.z<<4+2
	room := Box{X0: x, Z0: z}
	room.X1 = x + 7 + r.IntN(6)
	room.Y1 = 4 + r.IntN(6)
	room.Z1 = z + 7 + r.IntN(6)
	b.keep(minePart{box: room, kind: mineRoom, way: nowhereTo})
	b.openRoom()
	up := k.height(s, b)
	return geom.BlockPos{X: s.x<<4 + 8, Y: up, Z: s.z << 4}, func() []Piece { return b.pieces(up, k.mesa) }, true
}

// height returns how high the room lies, which has grown at 0. The number for it comes after those of all pieces.
func (k mineshaft) height(s *site, b *burrow) int32 {
	all := b.boxes[0]
	for _, c := range b.boxes[1:] {
		all = all.with(c)
	}
	tall := all.tall()
	if !k.mesa {
		// Anywhere between the second block of the world and ten below the sea.
		low := s.Bottom + 2
		if free := s.SeaLevel - 11 - low - tall + 2; free > 0 {
			low += b.r.IntN(free)
		}
		return low - all.Y0
	}
	// The middle is at the sea, or anywhere between the sea and the ground above it.
	middle := s.SeaLevel
	if top := s.land.Free((all.X0+all.X1+1)>>1, (all.Z0+all.Z1+1)>>1, false); top > middle {
		middle += b.r.IntN(top - middle + 1)
	}
	return middle - tall/2 - all.Y0
}

func (b *burrow) keep(p minePart) {
	b.parts = append(b.parts, p)
	b.boxes = append(b.boxes, p.box)
}

// bore returns the box of a piece that begins at a place: so wide, beginning so many blocks before the place, and so long in its way.
func bore(x, y, z int32, way int8, before, wide, tall, long int32) Box {
	b := Box{x - before, y, z - before, x - before + wide - 1, y + tall - 1, z - before + wide - 1}
	switch way {
	case toSouth:
		b.Z0, b.Z1 = z, z+long-1
	case toWest:
		b.X0, b.X1 = x-long+1, x
	case toNorth:
		b.Z0, b.Z1 = z-long+1, z
	case toEast:
		b.X0, b.X1 = x, x+long-1
	}
	return b
}

// free reports whether nothing is in a box.
func (b *burrow) free(c Box) bool {
	for i := range b.boxes {
		if b.boxes[i].meets(c) {
			return false
		}
	}
	return true
}

// shorten returns how many parts of a corridor have room: it ends before the first piece in its way.
func (b *burrow) shorten(c Box, way int8, fives int32) int32 {
	for i := range b.boxes {
		o := &b.boxes[i]
		if !o.meets(c) {
			continue
		}
		gap := int32(0) // the free blocks before the piece
		switch way {
		case toSouth:
			gap = o.Z0 - c.Z0
		case toWest:
			gap = c.X1 - o.X1
		case toNorth:
			gap = c.Z1 - o.Z1
		case toEast:
			gap = o.X0 - c.X0
		}
		fives = min(fives, max(gap, 0)/five)
	}
	return fives
}

// grow tries to put a piece where another one has an end, and then whatever goes on from it. It reports whether there is one.
func (b *burrow) grow(x, y, z int32, way, depth int8) bool {
	r, room := b.r, &b.boxes[0]
	if depth > mineDeep || apart(x, room.X0) > mineFar || apart(z, room.Z0) > mineFar {
		return false // without a number
	}
	p := minePart{way: way, depth: depth}
	switch n := r.IntN(100); {
	case n < 70:
		p.kind = mineCorridor
		fives := r.IntN(3) + 2
		if fives = b.shorten(bore(x, y, z, way, 0, 3, 3, fives*five), way, fives); fives == 0 {
			return false
		}
		p.box, p.fives = bore(x, y, z, way, 0, 3, 3, fives*five), int8(fives)
		p.rails = r.IntN(3) == 0
		p.webs = !p.rails && r.IntN(23) == 0
	case n < 80:
		p.kind, p.box = mineStairs, bore(x, y-5, z, way, 0, 3, 8, 9)
	default:
		p.kind, p.high = mineCrossing, r.IntN(4) == 0
		tall := int32(3)
		if p.high {
			tall = 7
		}
		p.box = bore(x, y, z, way, 1, 5, tall, 5)
	}
	if p.kind != mineCorridor && !b.free(p.box) {
		return false
	}
	b.keep(p)
	b.goOn(&p)
	return true
}

func apart(a, b int32) int32 { return max(a-b, b-a) }

// from goes on behind one side of a piece, so many blocks from its corner with the smaller coordinate.
func (b *burrow) from(p *minePart, side int8, y, off int32, depth int8) bool {
	c := &p.box
	switch side {
	case toSouth:
		return b.grow(c.X0+off, y, c.Z1+1, side, depth)
	case toWest:
		return b.grow(c.X0-1, y, c.Z0+off, side, depth)
	case toNorth:
		return b.grow(c.X0+off, y, c.Z0-1, side, depth)
	}
	return b.grow(c.X1+1, y, c.Z0+off, side, depth)
}

// sides returns the two ways to the sides of another one, the one to the smaller coordinate first.
func sides(way int8) [2]int8 {
	if way == toSouth || way == toNorth {
		return [2]int8{toWest, toEast}
	}
	return [2]int8{toNorth, toSouth}
}

// goOn tries everything that goes on from a piece.
func (b *burrow) goOn(p *minePart) {
	r, y := b.r, p.box.Y0
	switch p.kind {
	case mineStairs:
		b.from(p, p.way, y, 0, p.depth+1)
	case mineCrossing:
		for _, side := range [4]int8{toNorth, toSouth, toWest, toEast} {
			if side != back(p.way) {
				b.from(p, side, y, 1, p.depth+1)
			}
		}
		if p.high {
			for _, side := range [4]int8{toNorth, toWest, toEast, toSouth} {
				if r.Bool() {
					b.from(p, side, y+4, 1, p.depth+1)
				}
			}
		}
	case mineCorridor:
		// One piece goes on from the end: in two of four cases straight on, else to a side.
		turn, step := r.IntN(4), r.IntN(3)-1
		if turn < 2 {
			b.from(p, p.way, y+step, 0, p.depth+1)
		} else {
			off := int32(0)
			if p.way == toSouth || p.way == toEast {
				off = int32(p.fives)*five - 4 // one block further from the end than where the corridor leads to the smaller coordinates
			}
			b.from(p, sides(p.way)[turn-2], y+step, off, p.depth+1)
		}
		// Others begin along the sides, one at most for each five blocks but the last. They count as two pieces further.
		if p.depth+2 > mineDeep {
			return
		}
		for k := range int32(p.fives) - 1 {
			if n := r.IntN(5); n < 2 {
				b.from(p, sides(p.way)[n], y, 3+k*five, p.depth+2)
			}
		}
	}
}

// openRoom goes around the four walls of the room. Along each, a number says how far it is to the next door, until three blocks have no
// room any more.
func (b *burrow) openRoom() {
	p := b.parts[0]
	c := &p.box
	for _, side := range [4]int8{toNorth, toSouth, toWest, toEast} {
		wide := c.X1 - c.X0 + 1
		if side == toWest || side == toEast {
			wide = c.Z1 - c.Z0 + 1
		}
		for off := int32(0); off < wide; off += 4 {
			if off += b.r.IntN(wide); off+3 > wide {
				break
			}
			y := c.Y0 + 1 + b.r.IntN(c.tall()-4)
			if at := len(b.parts); b.from(&p, side, y, off, 1) {
				p.doors = append(p.doors, door(c, b.boxes[at], side))
			}
		}
	}
	b.parts[0].doors = p.doors
}

// door returns the two blocks of a room that a piece opens in its wall.
func door(room *Box, behind Box, side int8) Box {
	switch side {
	case toSouth:
		behind.Z0, behind.Z1 = room.Z1-1, room.Z1
	case toWest:
		behind.X0, behind.X1 = room.X0, room.X0+1
	case toNorth:
		behind.Z0, behind.Z1 = room.Z0, room.Z0+1
	case toEast:
		behind.X0, behind.X1 = room.X1-1, room.X1
	}
	return behind
}

// pieces moves everything to its height.
func (b *burrow) pieces(up int32, mesa bool) []Piece {
	made, l := make([]minePiece, len(b.parts)), make([]Piece, len(b.parts))
	for i := range made {
		p := &made[i]
		p.minePart = b.parts[i]
		p.box, p.mesa = p.box.move(0, up, 0), mesa
		for k := range p.doors {
			p.doors[k] = p.doors[k].move(0, up, 0)
		}
		l[i] = p
	}
	return l
}

func (p *minePiece) Box() Box { return p.box }

func (p *minePiece) Save() *nbt.Compound {
	bit := func(b bool) int8 {
		if b {
			return 1
		}
		return 0
	}
	wood, way := int32(bit(p.mesa)), int32(p.way)
	if p.kind == mineCrossing {
		way = int32(nowhereTo)
	}
	c := nbt.NewCompound().Put("id", mineNames[p.kind]).Put("BB", p.box.save()).Put("O", way).Put("GD", int32(p.depth)).Put("MST", wood)
	switch p.kind {
	case mineRoom:
		l := nbt.NewList(nbt.IntArray)
		for _, d := range p.doors {
			l.Items = append(l.Items, d.save())
		}
		c.Put("Entrances", l)
	case mineCorridor:
		c.Put("Num", int32(p.fives)).Put("hr", bit(p.rails)).Put("sc", bit(p.webs)).Put("hps", bit(p.nest.Load()))
	case mineCrossing:
		c.Put("D", p.way).Put("tf", bit(p.high))
	}
	return c
}
