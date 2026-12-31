package building

import (
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["woodland_mansion"] = readMansion }

// mansion is a house with three floors whose rooms are laid out on a grid of eight blocks.
type mansion struct{ files map[string]*template }

func readMansion(p *Planner, _ json.RawMessage) (layout, error) {
	m := &mansion{map[string]*template{}}
	names := []string{
		"entrance", "wall_flat", "wall_window", "wall_corner", "roof", "roof_front", "roof_corner", "roof_inner_corner", "small_wall", "small_wall_corner",
		"corridor_floor", "carpet_north", "carpet_east", "carpet_south_1", "carpet_south_2", "carpet_west_1", "carpet_west_2", "indoors_wall_1", "indoors_wall_2",
		"indoors_door_1", "indoors_door_2", "1x2_c_stairs", "1x2_d_stairs", "2x2_s1",
	}
	for _, floor := range [2][7]roomFiles{firstFloor, upperFloor} {
		for _, k := range floor {
			if k.n > 1 || k.prefix == "1x2_se" {
				names = append(names, count(k.prefix, int(k.n))...)
			}
		}
	}
	for _, n := range names {
		t, err := p.template("minecraft:woodland_mansion/" + n)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		m.files[n] = t
	}
	return m, nil
}

// roomFiles are the files of one kind of room, numbered from 1.
type roomFiles struct {
	prefix string
	n      int32
}

// Kinds of rooms by their size in cells. A side entrance is on the long side.
const (
	room1 = iota
	room1Secret
	room2Side
	room2Front
	room2Secret
	room4
	room4Secret
)

var (
	firstFloor = [7]roomFiles{{"1x1_a", 5}, {"1x1_as", 4}, {"1x2_a", 9}, {"1x2_b", 5}, {"1x2_s", 2}, {"2x2_a", 4}, {"2x2_s1", 0}}
	upperFloor = [7]roomFiles{{"1x1_b", 5}, {"1x1_as", 4}, {"1x2_c", 4}, {"1x2_d", 5}, {"1x2_se", 1}, {"2x2_b", 5}, {"2x2_s1", 0}}
)

const cells = 11 // of the grid in each direction

// What a cell of a floor is.
const (
	outside   = iota
	corridor  // also a door to the outside
	roomCell  // a part of a room
	entryCell // the hall behind the entrance, and the stairs of the third floor
	_
	forbidden
)

// Flags of a cell of a room. The lowest 16 bits are the number of the room.
const (
	size1    = 0x10000
	size2    = 0x20000
	size4    = 0x40000
	sizes    = 0xF0000
	origin   = 0x100000 // the cell that the room begins with
	hasDoor  = 0x200000
	upstairs = 0x400000
	isStairs = 0x800000
)

type floorGrid [cells][cells]int32 // by y and x

func (g *floorGrid) get(x, y int32) int32 {
	if uint32(x) >= cells || uint32(y) >= cells {
		return forbidden
	}
	return g[y][x]
}

func (g *floorGrid) set(x, y, v int32) {
	if uint32(x) < cells && uint32(y) < cells {
		g[y][x] = v
	}
}

func (g *floorGrid) fill(x0, y0, x1, y1, v int32) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			g.set(x, y, v)
		}
	}
}

func (g *floorGrid) swap(x, y, old, v int32) {
	if g.get(x, y) == old {
		g.set(x, y, v)
	}
}

func (g *floorGrid) beside(x, y, v int32) bool {
	return g.get(x-1, y) == v || g.get(x+1, y) == v || g.get(x, y+1) == v || g.get(x, y-1) == v
}

func (g *floorGrid) house(x, y int32) bool {
	v := g.get(x, y)
	return v >= 1 && v <= 4
}

// blueprint is the plan of a mansion.
type blueprint struct {
	r           *random.WorldGen
	base, third floorGrid
	rooms       [3]floorGrid
}

const doorX, doorY = 7, 4 // of the entrance

func step(f geom.Face) (x, z int32) {
	d := block.Next(geom.BlockPos{}, f)
	return d.X, d.Z
}

func draw(r *random.WorldGen) *blueprint {
	b := &blueprint{r: r}
	g := &b.base
	g.fill(doorX, doorY, doorX+1, doorY+1, entryCell)
	g.fill(doorX-1, doorY, doorX-1, doorY+1, roomCell)
	g.fill(doorX+2, doorY-2, doorX+3, doorY+3, forbidden)
	g.fill(doorX+1, doorY-2, doorX+1, doorY-1, corridor)
	g.fill(doorX+1, doorY+2, doorX+1, doorY+3, corridor)
	g.set(doorX-1, doorY-1, corridor)
	g.set(doorX-1, doorY+2, corridor)
	g.fill(0, 0, cells, 1, forbidden)
	g.fill(0, 9, cells, cells, forbidden)
	b.corridor(g, doorX, doorY-2, geom.West, 6)
	b.corridor(g, doorX, doorY+3, geom.West, 6)
	b.corridor(g, doorX-2, doorY-1, geom.West, 3)
	b.corridor(g, doorX-2, doorY+2, geom.West, 3)
	for b.round(g) {
	}
	b.divide(g, &b.rooms[0])
	b.divide(g, &b.rooms[1])
	b.rooms[0].fill(doorX+1, doorY, doorX+1, doorY+1, isStairs)
	b.rooms[1].fill(doorX+1, doorY, doorX+1, doorY+1, isStairs)
	b.raise()
	b.divide(&b.third, &b.rooms[2])
	return b
}

var byData = [4]geom.Face{geom.South, geom.West, geom.North, geom.East}

func (b *blueprint) corridor(g *floorGrid, x, y int32, to geom.Face, left int32) {
	if left <= 0 {
		return
	}
	dx, dy := step(to)
	g.set(x, y, corridor)
	g.swap(x+dx, y+dy, outside, corridor)
	for range 8 {
		n := byData[b.r.IntN(4)]
		if n == block.Opposite(to) || n == geom.East && b.r.Bool() {
			continue
		}
		nx, ny := step(n)
		if g.get(x+dx+nx, y+dy+ny) == outside && g.get(x+dx+nx*2, y+dy+ny*2) == outside {
			b.corridor(g, x+dx+nx, y+dy+ny, n, left-1)
			break
		}
	}
	rx, ry := step(block.Right(to))
	lx, ly := step(block.Left(to))
	for _, p := range [7][2]int32{{rx, ry}, {lx, ly}, {dx + rx, dy + ry}, {dx + lx, dy + ly}, {dx * 2, dy * 2}, {rx * 2, ry * 2}, {lx * 2, ly * 2}} {
		g.swap(x+p[0], y+p[1], outside, roomCell)
	}
}

// round fills corners that stick into the house, and reports whether there were some.
func (b *blueprint) round(g *floorGrid) (some bool) {
	n := func(x, y int32) int {
		if g.house(x, y) {
			return 1
		}
		return 0
	}
	for y := range int32(cells) {
		for x := range int32(cells) {
			if g.get(x, y) != outside {
				continue
			}
			sides := n(x+1, y) + n(x-1, y) + n(x, y+1) + n(x, y-1)
			if sides >= 3 || sides == 2 && n(x+1, y+1)+n(x-1, y+1)+n(x+1, y-1)+n(x-1, y-1) <= 1 {
				g.set(x, y, roomCell)
				some = true
			}
		}
	}
	return some
}

// raise plans the third floor, which begins at one of the rooms of the second.
func (b *blueprint) raise() {
	second := &b.rooms[1]
	var l [][2]int32
	for y := range int32(cells) {
		for x := range int32(cells) {
			if v := second.get(x, y); v&sizes == size2 && v&hasDoor != 0 {
				l = append(l, [2]int32{x, y})
			}
		}
	}
	if len(l) == 0 {
		b.third.fill(0, 0, cells, cells, forbidden)
		return
	}
	at := l[b.r.IntN(int32(len(l)))]
	was := second.get(at[0], at[1])
	second.set(at[0], at[1], was|upstairs)
	other, _ := b.other(at[0], at[1], 1, was&0xFFFF)
	dx, dy := step(other)
	ox, oy := at[0]+dx, at[1]+dy
	for y := range int32(cells) {
		for x := range int32(cells) {
			switch {
			case !b.base.house(x, y):
				b.third.set(x, y, forbidden)
			case x == at[0] && y == at[1]:
				b.third.set(x, y, entryCell)
			case x == ox && y == oy:
				b.third.set(x, y, entryCell)
				b.rooms[2].set(x, y, isStairs)
			}
		}
	}
	var ways []geom.Face
	for _, f := range block.Sides {
		if dx, dy := step(f); b.third.get(ox+dx, oy+dy) == outside {
			ways = append(ways, f)
		}
	}
	if len(ways) == 0 {
		b.third.fill(0, 0, cells, cells, forbidden)
		second.set(at[0], at[1], was)
		return
	}
	to := ways[b.r.IntN(int32(len(ways)))]
	dx, dy = step(to)
	b.corridor(&b.third, ox+dx, oy+dy, to, 4)
	for b.round(&b.third) {
	}
}

// same reports whether a cell belongs to a room.
func (b *blueprint) same(x, y int32, floor int, room int32) bool {
	return b.rooms[floor].get(x, y)&0xFFFF == room
}

// other returns where the second cell of a room is.
func (b *blueprint) other(x, y int32, floor int, room int32) (geom.Face, bool) {
	for _, f := range block.Sides {
		if dx, dy := step(f); b.same(x+dx, y+dy, floor, room) {
			return f, true
		}
	}
	return geom.Down, false
}

// divide makes rooms of one, two or four cells.
func (b *blueprint) divide(g, rooms *floorGrid) {
	var l [][2]int32
	for y := range int32(cells) {
		for x := range int32(cells) {
			if g.get(x, y) == roomCell {
				l = append(l, [2]int32{x, y})
			}
		}
	}
	random.Shuffle(b.r, l)
	free := func(x, y int32) bool { return rooms.get(x, y) == 0 && g.get(x, y) == roomCell }
	number := int32(10)
	for _, at := range l {
		x, y := at[0], at[1]
		if rooms.get(x, y) != 0 {
			continue
		}
		x0, x1, y0, y1, size := x, x, y, y, int32(size1)
		switch {
		case free(x+1, y) && free(x, y+1) && free(x+1, y+1):
			x1, y1, size = x+1, y+1, size4
		case free(x-1, y) && free(x, y+1) && free(x-1, y+1):
			x0, y1, size = x-1, y+1, size4
		case free(x-1, y) && free(x, y-1) && free(x-1, y-1):
			x0, y0, size = x-1, y-1, size4
		case free(x+1, y):
			x1, size = x+1, size2
		case free(x, y+1):
			y1, size = y+1, size2
		case free(x-1, y):
			x0, size = x-1, size2
		case free(x, y-1):
			y0, size = y-1, size2
		}
		ox, oy, door := x1, y1, int32(hasDoor)
		if b.r.Bool() {
			ox = x0
		}
		if b.r.Bool() {
			oy = y0
		}
		if !g.beside(ox, oy, corridor) { // look at the other corners
			ox, oy = x0+x1-ox, y0+y1-oy
			if !g.beside(ox, oy, corridor) {
				oy = y0 + y1 - oy
				if !g.beside(ox, oy, corridor) {
					ox, oy = x0+x1-ox, y0+y1-oy
					if !g.beside(ox, oy, corridor) {
						ox, oy, door = x0, y0, 0
					}
				}
			}
		}
		for v := y0; v <= y1; v++ {
			for u := x0; u <= x1; u++ {
				if u == ox && v == oy {
					rooms.set(u, v, origin|door|size|number)
				} else {
					rooms.set(u, v, size|number)
				}
			}
		}
		number++
	}
}

func (m *mansion) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	turn := structure.Turn(s.r.IntN(4))
	at := geom.BlockPos{X: s.x<<4 + 7, Z: s.z<<4 + 7}
	to := structure.Pose{Turn: turn}.Block(geom.BlockPos{X: 5, Z: 5})
	if at.Y = s.lowest(at.X, at.Z, to.X, to.Z); at.Y < 60 {
		return at, nil, false
	}
	return at, func() []Piece {
		b := &builder{of: m, blueprint: draw(s.r)}
		b.build(cursor{at, turn})
		return b.made
	}, true
}

// cursor is a place with a direction.
type cursor struct {
	geom.BlockPos
	turn structure.Turn
}

// go so many blocks to a side, as seen after the turn.
func (c cursor) to(f geom.Face, n int32) cursor {
	c.BlockPos = block.Far(c.BlockPos, structure.Pose{Turn: c.turn}.Face(f), n)
	return c
}

func (c cursor) up(n int32) cursor { c.Y += n; return c }

func (c cursor) turned(n structure.Turn) cursor { c.turn = (c.turn + n) & 3; return c }

type builder struct {
	*blueprint
	of   *mansion
	made []Piece
}

func (b *builder) put(name string, c cursor) { b.mirrored(name, c, structure.Unmirrored) }

func (b *builder) mirrored(name string, c cursor, mirror structure.Mirror) {
	b.made = append(b.made, &filePiece{
		posture: posture{Pose: structure.Pose{Mirror: mirror, Turn: c.turn}}, kind: "minecraft:wmp", name: name, t: b.of.files[name], at: c.BlockPos,
		more: []field{{"Rot", turnNames[c.turn]}, {"Mi", [3]string{"NONE", "LEFT_RIGHT", "FRONT_BACK"}[mirror]}},
	})
}

// cell returns the corner of a cell.
func cell(c cursor, x, y int32) cursor {
	return c.to(geom.South, 8+(y-doorY-1)*8).to(geom.East, (x-doorX-1)*8)
}

func (b *builder) build(at cursor) {
	b.put("entrance", at.to(geom.West, 9))
	low := at.to(geom.South, 16)
	b.walls("wall_flat", low, &b.base, doorX+1, doorY+1, doorX+1, doorY)
	b.walls("wall_window", low.up(8), &b.base, doorX+1, doorY+1, doorX+1, doorY)
third:
	for y := range int32(cells) {
		for x := int32(cells - 1); x >= 0; x-- {
			if b.third.house(x, y) {
				c := b.wall("wall_window", cell(at.up(19), x, y))
				b.walls("wall_window", c, &b.third, x, y, x, y)
				break third
			}
		}
	}
	b.roof(at.up(16), &b.base, &b.third)
	b.roof(at.up(27), &b.third, nil)
	for floor := range 3 {
		c := at.up(int32(8 * floor))
		g, suffix, files := &b.base, "_2", &upperFloor
		switch floor {
		case 0:
			suffix, files = "_1", &firstFloor
		case 2:
			c, g = c.up(3), &b.third
		}
		b.corridors(c, g, &b.rooms[floor], suffix)
		b.furnish(c, g, floor, suffix, files)
	}
}

func (b *builder) wall(name string, c cursor) cursor {
	b.put(name, c.to(geom.East, 7))
	return c.to(geom.South, 8)
}

// walls goes around the house, from one cell until it is at another one and looks to the south again.
func (b *builder) walls(name string, c cursor, g *floorGrid, x, y, endX, endY int32) {
	to := geom.South
	for {
		dx, dy := step(to)
		lx, ly := step(block.Left(to))
		switch {
		case !g.house(x+dx, y+dy): // around a corner
			c = c.to(geom.South, -1)
			b.put("wall_corner", c)
			c = c.to(geom.South, -7).to(geom.West, -6).turned(structure.Clockwise)
			to = block.Right(to)
			if x != endX || y != endY || to != geom.South {
				c = b.wall(name, c)
			}
		case g.house(x+dx+lx, y+dy+ly): // into a corner
			c = c.to(geom.South, 6).to(geom.East, 8).turned(structure.Counterclockwise)
			x, y, to = x+dx, y+dy, block.Left(to)
		default:
			x, y = x+dx, y+dy
			if x != endX || y != endY || to != geom.South {
				c = b.wall(name, c)
			}
		}
		if x == endX && y == endY && to == geom.South {
			return
		}
	}
}

const (
	cw   = structure.Clockwise
	half = structure.Half
	ccw  = structure.Counterclockwise
)

// roof covers what has no other floor above.
func (b *builder) roof(at cursor, g, above *floorGrid) {
	each := func(do func(c cursor, east, west, north, south bool, x, y int32), covered bool) {
		for y := range int32(cells) {
			for x := range int32(cells) {
				if g.house(x, y) && (above != nil && above.house(x, y)) == covered {
					do(cell(at, x, y), g.house(x+1, y), g.house(x-1, y), g.house(x, y-1), g.house(x, y+1), x, y)
				}
			}
		}
	}
	each(func(c cursor, east, west, north, south bool, _, _ int32) {
		b.put("roof", c.up(3))
		if !east {
			b.put("roof_front", c.to(geom.East, 6))
		}
		if !west {
			b.put("roof_front", c.to(geom.South, 7).turned(half))
		}
		if !north {
			b.put("roof_front", c.to(geom.West, 1).turned(ccw))
		}
		if !south {
			b.put("roof_front", c.to(geom.East, 6).to(geom.South, 6).turned(cw))
		}
	}, false)
	if above != nil {
		each(func(c cursor, east, west, north, south bool, _, _ int32) {
			if !east {
				b.put("small_wall", c.to(geom.East, 7))
			}
			if !west {
				b.put("small_wall", c.to(geom.West, 1).to(geom.South, 6).turned(half))
			}
			if !north {
				b.put("small_wall", c.to(geom.North, 1).turned(ccw))
			}
			if !south {
				b.put("small_wall", c.to(geom.East, 6).to(geom.South, 7).turned(cw))
			}
			if !east && !north {
				b.put("small_wall_corner", c.to(geom.East, 7).to(geom.North, 2))
			}
			if !east && !south {
				b.put("small_wall_corner", c.to(geom.East, 8).to(geom.South, 7).turned(cw))
			}
			if !west && !north {
				b.put("small_wall_corner", c.to(geom.West, 2).to(geom.North, 1).turned(ccw))
			}
			if !west && !south {
				b.put("small_wall_corner", c.to(geom.West, 1).to(geom.South, 8).turned(half))
			}
		}, true)
	}
	each(func(c cursor, east, west, north, south bool, x, y int32) {
		if !east {
			if !south {
				b.put("roof_corner", c.to(geom.East, 6).to(geom.South, 6))
			} else if g.house(x+1, y+1) {
				b.put("roof_inner_corner", c.to(geom.East, 6).to(geom.South, 5))
			}
			if !north {
				b.put("roof_corner", c.to(geom.East, 6).turned(ccw))
			} else if g.house(x+1, y-1) {
				b.put("roof_inner_corner", c.to(geom.East, 9).to(geom.North, 2).turned(cw))
			}
		}
		if !west {
			if !south {
				b.put("roof_corner", c.to(geom.South, 6).turned(cw))
			} else if g.house(x-1, y+1) {
				b.put("roof_inner_corner", c.to(geom.South, 8).to(geom.West, 3).turned(ccw))
			}
			if !north {
				b.put("roof_corner", c.turned(half))
			} else if g.house(x-1, y-1) {
				b.put("roof_inner_corner", c.to(geom.South, 1).turned(half))
			}
		}
	}, false)
}

// corridors lays floors and carpets.
func (b *builder) corridors(at cursor, g, rooms *floorGrid, suffix string) {
	for y := range int32(cells) {
		for x := range int32(cells) {
			if g.get(x, y) != corridor {
				continue
			}
			c := cell(at, x, y)
			on := func(x, y int32) bool { return g.get(x, y) == corridor || rooms.get(x, y)&isStairs != 0 }
			b.put("corridor_floor", c)
			if on(x, y-1) {
				b.put("carpet_north", c.to(geom.East, 1).up(1))
			}
			if on(x+1, y) {
				b.put("carpet_east", c.to(geom.South, 1).to(geom.East, 5).up(1))
			}
			if on(x, y+1) {
				b.put("carpet_south"+suffix, c.to(geom.South, 5).to(geom.West, 1))
			}
			if on(x-1, y) {
				b.put("carpet_west"+suffix, c.to(geom.West, 1).to(geom.North, 1))
			}
		}
	}
}

// furnish puts the rooms with their walls and doors.
func (b *builder) furnish(at cursor, g *floorGrid, floor int, suffix string, files *[7]roomFiles) {
	for y := range int32(cells) {
		for x := range int32(cells) {
			top := floor == 2 && g.get(x, y) == entryCell
			if g.get(x, y) != roomCell && !top {
				continue
			}
			v := b.rooms[floor].get(x, y)
			number := v & 0xFFFF
			top = top && v&isStairs != 0
			door := geom.Down // for none
			if v&hasDoor != 0 {
				var l []geom.Face
				for _, f := range block.Sides {
					if dx, dy := step(f); g.get(x+dx, y+dy) == corridor {
						l = append(l, f)
					}
				}
				if len(l) > 0 {
					door = l[b.r.IntN(int32(len(l)))]
				}
			}
			if door == geom.Down && v&origin != 0 {
				door = geom.Up // a secret room
			}
			c := cell(at, x, y).to(geom.East, -1)
			wall := func(side geom.Face, c cursor) {
				if door == side {
					b.put("indoors_door"+suffix, c)
				} else {
					b.put("indoors_wall"+suffix, c)
				}
			}
			if g.house(x-1, y) && !b.same(x-1, y, floor, number) {
				wall(geom.West, c)
			}
			if g.get(x+1, y) == corridor && !top {
				wall(geom.East, c.to(geom.East, 8))
			}
			if g.house(x, y+1) && !b.same(x, y+1, floor, number) {
				wall(geom.South, c.to(geom.South, 7).to(geom.East, 7).turned(cw))
			}
			if g.get(x, y-1) == corridor && !top {
				wall(geom.North, c.to(geom.North, 1).to(geom.East, 7).turned(cw))
			}
			switch size := v & sizes; {
			case size == size1:
				b.single(c, door, files)
			case size == size2 && door != geom.Down:
				other, _ := b.other(x, y, floor, number)
				b.double(c, other, door, files, v&upstairs != 0)
			case size == size4 && door == geom.Up:
				b.put("2x2_s1", c.to(geom.East, 1))
			case size == size4 && door != geom.Down:
				side := block.Right(door)
				if dx, dy := step(side); !b.same(x+dx, y+dy, floor, number) {
					side = block.Opposite(side)
				}
				b.large(c, side, door, files)
			}
		}
	}
}

func (b *builder) name(f roomFiles) string { return f.prefix + string('1'+rune(b.r.IntN(f.n))) }

func (b *builder) single(c cursor, door geom.Face, files *[7]roomFiles) {
	name := b.name(files[room1])
	at, turn := geom.BlockPos{X: 1}, structure.Unturned
	switch door {
	case geom.East:
	case geom.North:
		at, turn = geom.BlockPos{X: 1, Z: 6}, ccw
	case geom.West:
		at, turn = geom.BlockPos{X: 7, Z: 6}, half
	case geom.South:
		at, turn = geom.BlockPos{X: 7}, cw
	default:
		name = b.name(files[room1Secret])
	}
	to := structure.Pose{Turn: c.turn}.Block(at)
	c.X += to.X
	c.Z += to.Z
	b.put(name, c.turned(turn))
}

func (b *builder) double(c cursor, other, door geom.Face, files *[7]roomFiles, stairs bool) {
	name := func(kind int) string {
		if stairs {
			return files[kind].prefix + "_stairs"
		}
		return b.name(files[kind])
	}
	const plain, leftRight, frontBack = structure.Unmirrored, structure.LeftRight, structure.FrontBack
	type way struct{ door, other geom.Face }
	for _, p := range [14]struct {
		way
		kind        int
		east, south int32
		turn        structure.Turn
		mirror      structure.Mirror
	}{
		{way{geom.East, geom.South}, room2Side, 1, 0, 0, plain},
		{way{geom.East, geom.North}, room2Side, 1, 6, 0, leftRight},
		{way{geom.West, geom.North}, room2Side, 7, 6, half, plain},
		{way{geom.West, geom.South}, room2Side, 7, 0, 0, frontBack},
		{way{geom.South, geom.East}, room2Side, 1, 0, cw, leftRight},
		{way{geom.South, geom.West}, room2Side, 7, 0, cw, plain},
		{way{geom.North, geom.West}, room2Side, 7, 6, cw, frontBack},
		{way{geom.North, geom.East}, room2Side, 1, 6, ccw, plain},
		{way{geom.South, geom.North}, room2Front, 1, -8, 0, plain},
		{way{geom.North, geom.South}, room2Front, 7, 14, half, plain},
		{way{geom.West, geom.East}, room2Front, 15, 0, cw, plain},
		{way{geom.East, geom.West}, room2Front, -7, 6, ccw, plain},
		{way{geom.Up, geom.East}, room2Secret, 15, 0, cw, plain},
		{way{geom.Up, geom.South}, room2Secret, 1, 0, 0, plain},
	} {
		if (p.way != way{door, other}) {
			continue
		}
		n := ""
		if p.kind == room2Secret {
			n = b.name(files[p.kind])
		} else {
			n = name(p.kind)
		}
		b.mirrored(n, c.to(geom.East, p.east).to(geom.South, p.south).turned(p.turn), p.mirror)
		return
	}
}

func (b *builder) large(c cursor, side, door geom.Face, files *[7]roomFiles) {
	east, south, turn, mirror := int32(0), int32(0), structure.Unturned, structure.Unmirrored
	switch {
	case door == geom.East && side == geom.South:
		east = -7
	case door == geom.East && side == geom.North:
		east, south, mirror = -7, 6, structure.LeftRight
	case door == geom.North && side == geom.East:
		east, south, turn = 1, 14, ccw
	case door == geom.North && side == geom.West:
		east, south, turn, mirror = 7, 14, ccw, structure.LeftRight
	case door == geom.South && side == geom.West:
		east, south, turn = 7, -8, cw
	case door == geom.South && side == geom.East:
		east, south, turn, mirror = 1, -8, cw, structure.LeftRight
	case door == geom.West && side == geom.North:
		east, south, turn = 15, 6, half
	case door == geom.West && side == geom.South:
		east, mirror = 15, structure.FrontBack
	}
	b.mirrored(b.name(files[room4]), c.to(geom.East, east).to(geom.South, south).turned(turn), mirror)
}

// finish lets the mansion stand on cobblestone down to the ground.
func (m *mansion) finish(j *job, s *Start) {
	a, all := j.a, encase(s.Pieces)
	stone, y := j.state("cobblestone"), all.Y0
	for x := max(j.box.X0, all.X0); x <= min(j.box.X1, all.X1); x++ {
	column:
		for z := max(j.box.Z0, all.Z0); z <= min(j.box.Z1, all.Z1); z++ {
			if a.IsAir(a.Get(x, y, z)) {
				continue
			}
			for _, p := range s.Pieces {
				if !p.Box().has(x, y, z) {
					continue
				}
				for h := y - 1; h > a.Bottom; h-- {
					if k := a.Get(x, h, z); !a.IsAir(k) && !a.Is(k, registry.Liquid) {
						break
					}
					a.Set(x, h, z, stone)
				}
				continue column
			}
		}
	}
}
