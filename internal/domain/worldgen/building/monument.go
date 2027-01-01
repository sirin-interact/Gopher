package building

// PROVENANCE: src/measure/mon*.py with 864 monuments of the labs mon_a to mon_f in water and again in ice, judged by 432 others (mon_g, mon_h, mon_j) and 84 natural ones, notes in
// NOTES-mon.md. 26.3, 26.2, 26.1.2 and 1.21.11 build the same house at two places each.

import (
	"encoding/json"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["ocean_monument"] = readMonument }

// monument is the temple of the guardians: a house that is always the same, with two wings and a maze of rooms in it.
type monument struct {
	around []bool // by biome, those that may lie around it
	house  *monumentHouse
}

func readMonument(p *Planner, _ json.RawMessage) (layout, error) {
	of, err := p.biomes(json.RawMessage(`"#minecraft:required_ocean_monument_surrounding"`))
	if err != nil {
		return nil, err
	}
	h, err := drawMonument(p.Book)
	return &monument{of, h}, err
}

func (m *monument) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	const reach = 29
	x, z := s.x<<4+9, s.z<<4+9
	for i := (x - reach) >> 2; i <= (x+reach)>>2; i++ {
		for k := (z - reach) >> 2; k <= (z+reach)>>2; k++ {
			for y := (s.SeaLevel - reach) >> 2; y <= (s.SeaLevel+reach)>>2; y++ {
				if !m.around[s.land.Biome(i, y, k)] {
					return geom.BlockPos{}, nil, false
				}
			}
		}
	}
	return s.center(true), func() []Piece {
		x, z := s.x<<4-reach, s.z<<4-reach
		facing := side(s.r)
		return []Piece{&monumentPiece{Box{x, 39, z, x + monumentWide - 1, 39 + monumentTall - 1, z + monumentWide - 1}, facing, m.house, m.house.plan(s.r)}}
	}, true
}

// The rooms are made of cells of 8 blocks to each side and 4 upwards: two levels of 5 times 4 and a third one of 3 times 2 above the middle of their front. They are
// numbered by level, then from the front to the back (z), then from left to right (x).
const (
	monumentWide  = 58
	monumentTall  = 23
	monumentCells = 46
	cellWide      = 8
	cellTall      = 4
)

// The sides of a cell, as the number that closes them names them. Two sides across from each other differ in the lowest bit.
const (
	sideDown = iota
	sideUp
	sideBack
	sideFront
	sideLeft
	sideRight
	cellSides
)

// cellAt is the place of a cell among the others.
type cellAt struct{ x, z, level int8 }

var (
	cellPlaces [monumentCells]cellAt
	cellBeside [monumentCells][cellSides]int8 // the cell at each side, or -1
)

const (
	entranceCell = 2 // in the middle of the front, which leads outside
	topCell      = 41
	leftWing     = 20 // the cells of the second level whose front leads to the wings
	rightWing    = 24
)

func cellNumber(x, z, level int8) int8 {
	switch {
	case level < 0 || level > 2 || z < 0:
		return -1
	case level < 2 && x >= 0 && x < 5 && z < 4:
		return level*20 + z*5 + x
	case level == 2 && x >= 1 && x < 4 && z < 2:
		return 40 + z*3 + x - 1
	}
	return -1
}

func init() {
	for level := range int8(3) {
		for z := range int8(4) {
			for x := range int8(5) {
				n := cellNumber(x, z, level)
				if n < 0 {
					continue
				}
				cellPlaces[n] = cellAt{x, z, level}
				cellBeside[n] = [cellSides]int8{
					sideDown: cellNumber(x, z, level-1), sideUp: cellNumber(x, z, level+1), sideBack: cellNumber(x, z+1, level), sideFront: cellNumber(x, z-1, level),
					sideLeft: cellNumber(x-1, z, level), sideRight: cellNumber(x+1, z, level),
				}
			}
		}
	}
}

// maze knows which sides of the cells are open, a bit for each.
type cellMaze struct{ open [monumentCells]uint8 }

// reaches reports whether there is still a way between two cells.
func (m *cellMaze) reaches(from, to int8) bool {
	seen, wait := uint64(1)<<from, uint64(1)<<from
	for wait != 0 {
		c := bits.TrailingZeros64(wait)
		wait &= wait - 1
		for left := m.open[c]; left != 0; left &= left - 1 {
			n := cellBeside[c][bits.TrailingZeros8(left)]
			if n == to {
				return true
			}
			if seen>>n&1 == 0 {
				seen |= 1 << n
				wait |= 1 << n
			}
		}
	}
	return false
}

func (m *cellMaze) turn(c int8, side int, n int8) {
	m.open[c] ^= 1 << side
	m.open[n] ^= 1 << (side ^ 1)
}

// close gives each cell in the order of the list five tries to close a side, until it has closed two. A side that no cell is at or that is closed costs a try, and so does
// one that would cut the maze in two.
func (m *cellMaze) close(list *[monumentCells]int8, r random.Source) {
	for _, c := range list {
		closed := 0
		for try := 0; try < 5 && closed < 2; try++ {
			side := int(r.IntN(cellSides))
			if m.open[c]>>side&1 == 0 {
				continue
			}
			n := cellBeside[c][side]
			if m.turn(c, side, n); m.reaches(c, n) {
				closed++
			} else {
				m.turn(c, side, n)
			}
		}
	}
}

// Kinds of rooms, as the drawings name them.
const (
	goldRoom     = iota // eight cells around the gold
	entranceRoom        //
	tallWideRoom        // two cells from left to right, on two levels
	tallDeepRoom        // two from the front to the back, on two levels
	deepRoom
	wideRoom
	tallRoom
	lampRoom // one cell with thick walls and lamps, or ...
	postRoom // four posts, or ...
	darkRoom // dark walls
	spongeRoom
	monumentRooms
)

// cellRoom is a room of a monument. Its cells are numbered by level, then from the front, then from the left.
type cellRoom struct {
	kind  uint8
	cells [8]int8
}

// monumentPlan is what the numbers of a start say about a monument.
type monumentPlan struct {
	maze  cellMaze
	list  [monumentCells]cellRoom // in the order in which they take numbers from a chunk
	rooms int
	gold  int8 // how far from the left the gold room is, in cells
	wing  bool // which of the two looks the wings have
	marks roomMarks
}

func (p *monumentPlan) add(kind uint8, cells ...int8) {
	p.list[p.rooms].kind = kind
	copy(p.list[p.rooms].cells[:], cells)
	p.rooms++
}

// ways are the sides of a cell that lead somewhere, which the front of four cells and the ceiling of one do although no cell is there.
func (p *monumentPlan) ways(c int8) uint8 {
	switch open := p.maze.open[c]; c {
	case entranceCell, leftWing, rightWing:
		return open | 1<<sideFront
	case topCell:
		return open | 1<<sideUp
	default:
		return open
	}
}

// largeRooms are tried in this order for each cell that has no room yet: the cells that a room takes besides, by the sides that lead to them.
var largeRooms = [...]struct {
	kind uint8
	ways []int // from the first cell one after the other
}{
	{tallWideRoom, []int{sideRight, sideUp}}, {tallDeepRoom, []int{sideBack, sideUp}}, {deepRoom, []int{sideBack}}, {wideRoom, []int{sideRight}}, {tallRoom, []int{sideUp}},
}

func (h *monumentHouse) plan(r random.Source) *monumentPlan {
	p := &monumentPlan{gold: int8(r.IntN(4))}
	var list [monumentCells]int8
	for c := range list {
		list[c] = int8(c)
		for side, n := range cellBeside[c] {
			if n >= 0 {
				p.maze.open[c] |= 1 << side
			}
		}
	}
	for i := int32(monumentCells); i > 1; i-- {
		k := r.IntN(i)
		list[i-1], list[k] = list[k], list[i-1]
	}
	p.maze.close(&list, r)

	first := cellNumber(p.gold, 2, 0)
	p.add(goldRoom, first, first+1, first+5, first+6, first+20, first+21, first+25, first+26)
	p.add(entranceRoom, entranceCell)
	taken := uint64(0)
	for _, c := range p.list[0].cells {
		taken |= 1 << c
	}
	taken |= 1 << entranceCell
	for _, c := range list {
		if taken>>c&1 == 0 {
			p.give(c, &taken, r)
		}
	}
	p.wing = r.Int()&1 != 0
	h.paint(p)
	return p
}

// give finds the room of a cell that has none.
func (p *monumentPlan) give(c int8, taken *uint64, r random.Source) {
	for _, l := range &largeRooms {
		cells, n := [4]int8{c}, 1
		for _, side := range l.ways {
			for _, from := range cells[:n] { // the second way goes up from both cells; whether the upper two are open to each other does not matter
				to := cellBeside[from][side]
				if p.maze.open[from]>>side&1 == 0 || *taken>>to&1 != 0 {
					n = 0
					break
				}
				cells[n] = to
				n++
			}
			if n == 0 {
				break
			}
		}
		if n > 0 {
			for _, c := range cells[:n] {
				*taken |= 1 << c
			}
			p.add(l.kind, cells[:n]...)
			return
		}
	}
	*taken |= 1 << c
	if p.ways(c) == 1<<sideDown {
		p.add(spongeRoom, c)
		return
	}
	p.add(lampRoom+uint8(r.IntN(3)), c)
}

type monumentPiece struct {
	box    Box
	facing geom.Face
	house  *monumentHouse
	plan   *monumentPlan
}

func (p *monumentPiece) Box() Box { return p.box }

func (p *monumentPiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:omb").Put("BB", p.box.save()).Put("O", quarter(p.facing)).Put("GD", int32(0))
}
