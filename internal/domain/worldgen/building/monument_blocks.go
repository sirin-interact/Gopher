package building

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// The marks of the drawing of a monument. The solid ones come first.
const (
	markPrismarine = iota
	markBricks
	markDark
	markLantern
	markGold
	markSponge
	markNone  // nothing beyond the water that fills the house at first
	markWater // water in the place of something solid
	markRoof  // prismarine, but only where water is
	markOther // a place of the house that belongs to a room, or the other way round
	marks
)

const monumentMarks = "pBDLGs.:w?"

// The rooms take this part of the house.
const (
	roomsX, roomsY, roomsZ          = 9, 1, 22
	roomsWide, roomsTall, roomsDeep = 5 * cellWide, 3 * cellTall, 4 * cellWide
)

type (
	cellMarks [cellTall][cellWide][cellWide]uint8 // by y, z and x
	roomMarks [roomsTall][roomsDeep][roomsWide]uint8
)

// monumentHouse is the drawing of everything that a monument may have, with the blocks for its marks.
type monumentHouse struct {
	blocks [marks]uint16
	stays  *feature.Set                                    // what the first water leaves: ice and water itself
	marks  [monumentTall][monumentWide][monumentWide]uint8 // by y, z and x, with one of the two sides of the wings
	wings  []markBox                                       // what these wings put over the rooms
	rooms  [monumentRooms]roomDrawing
}

// roomDrawing is a room as with all of its sides open, and what comes over it.
type roomDrawing struct {
	cells []cellMarks
	over  []overlay
}

// overlay comes when a side of a cell is closed, or when no cell lies above it.
type overlay struct {
	cell, side int8 // or roofless for the side
	box        markBox
	in         int8 // the cell that the box lies in
}

const roofless = cellSides

type markBox struct{ x0, y0, z0, x1, y1, z1, mark uint8 }

var monumentRoomNames = [monumentRooms]string{"gold", "entrance", "tallwide", "talldeep", "deep", "wide", "tall", "lamps", "posts", "dark", "sponge"}

var cellSideNames = [cellSides]string{"down", "up", "back", "front", "left", "right"}

func drawMonument(b *feature.Book) (*monumentHouse, error) {
	raw, err := drawings.ReadFile("shapes/monument.txt")
	if err != nil {
		return nil, err
	}
	h := &monumentHouse{}
	for m, name := range [marks]string{"prismarine", "prismarine_bricks", "dark_prismarine", "sea_lantern", "gold_block", "wet_sponge", "water", "water", "prismarine", "water"} {
		if h.blocks[m], err = b.Parse("minecraft:" + name); err != nil {
			return nil, err
		}
	}
	if h.stays, err = b.Named("ice", "packed_ice", "blue_ice", "water"); err != nil {
		return nil, err
	}
	d := &monumentDrawing{house: h, lines: strings.Split(strings.TrimRight(string(raw), "\n"), "\n")}
	for d.at < len(d.lines) {
		if err := d.line(); err != nil {
			return nil, fmt.Errorf("drawing of the monument, line %d: %w", d.at+1, err)
		}
		d.at++
	}
	if d.layers != monumentTall {
		return nil, errors.New("the drawing of the monument is too short")
	}
	return h, nil
}

// monumentDrawing is the drawing that is being read.
type monumentDrawing struct {
	house  *monumentHouse
	lines  []string
	at     int
	layers int
	room   *roomDrawing
	cells  int // of the room
}

func markOf(c byte) (uint8, error) {
	if i := strings.IndexByte(monumentMarks, c); i >= 0 {
		return uint8(i), nil
	}
	return 0, fmt.Errorf("unknown mark %q", c)
}

func (d *monumentDrawing) next() (string, error) {
	if d.at++; d.at >= len(d.lines) {
		return "", errors.New("lines are missing")
	}
	return d.lines[d.at], nil
}

func (d *monumentDrawing) line() error {
	f := strings.Fields(d.lines[d.at])
	if len(f) == 0 {
		return nil
	}
	switch f[0] {
	case "#", "house":
		return nil
	case "layer":
		return d.layer()
	case "wing":
		b, err := boxOf(f[1:])
		d.house.wings = append(d.house.wings, b)
		return err
	case "room":
		for k, name := range monumentRoomNames {
			if len(f) == 3 && f[1] == name {
				d.room = &d.house.rooms[k]
				n, err := strconv.Atoi(f[2])
				d.cells = n
				return err
			}
		}
		return errors.New("unknown room")
	}
	if d.room == nil {
		return errors.New("no room yet")
	}
	switch f[0] {
	case "cell":
		return d.cell()
	case "closed", "roof":
		o, rest := overlay{side: roofless}, f[1:]
		c, err := strconv.Atoi(rest[0])
		if err != nil {
			return err
		}
		o.cell = int8(c)
		if rest = rest[1:]; f[0] == "closed" {
			o.side = -1
			for s, name := range cellSideNames {
				if rest[0] == name {
					o.side = int8(s)
				}
			}
			rest = rest[1:]
		}
		if c, err = strconv.Atoi(rest[0]); err != nil || c >= d.cells || int(o.cell) >= d.cells || o.side < 0 {
			return errors.New("an overlay for nothing")
		}
		o.in = int8(c)
		o.box, err = boxOf(rest[1:])
		d.room.over = append(d.room.over, o)
		return err
	}
	return fmt.Errorf("unknown word %q", f[0])
}

// layer reads rows of counts and marks. A number before a row says how often it comes.
func (d *monumentDrawing) layer() error {
	if d.layers >= monumentTall {
		return errors.New("too many layers")
	}
	l := &d.house.marks[d.layers]
	d.layers++
	for z := 0; z < monumentWide; {
		s, err := d.next()
		if err != nil {
			return err
		}
		often := 1
		if n, row, ok := strings.Cut(s, " "); ok {
			if often, err = strconv.Atoi(n); err != nil {
				return err
			}
			s = row
		}
		var row [monumentWide]uint8
		x, n := 0, 0
		for i := range len(s) {
			if s[i] >= '0' && s[i] <= '9' {
				n = n*10 + int(s[i]-'0')
				continue
			}
			m, err := markOf(s[i])
			if err != nil {
				return err
			}
			for n = max(n, 1); n > 0; n-- {
				if x == monumentWide {
					return errors.New("the row is too long")
				}
				row[x] = m
				x++
			}
		}
		if x != monumentWide || z+often > monumentWide {
			return errors.New("the row does not fit")
		}
		for ; often > 0; often-- {
			l[z] = row
			z++
		}
	}
	return nil
}

// cell reads the four layers of a cell, which stand side by side.
func (d *monumentDrawing) cell() error {
	var c cellMarks
	for z := range cellWide {
		s, err := d.next()
		if err != nil {
			return err
		}
		f := strings.Fields(s)
		if len(f) != cellTall {
			return errors.New("a cell has four layers")
		}
		for y, row := range f {
			if len(row) != cellWide {
				return errors.New("a row of a cell has eight places")
			}
			for x := range cellWide {
				if c[y][z][x], err = markOf(row[x]); err != nil {
					return err
				}
			}
		}
	}
	d.room.cells = append(d.room.cells, c)
	return nil
}

func boxOf(f []string) (b markBox, err error) {
	if len(f) != 7 || len(f[0]) != 1 {
		return b, errors.New("a box has a mark and two corners")
	}
	if b.mark, err = markOf(f[0][0]); err != nil {
		return b, err
	}
	for i, to := range [6]*uint8{&b.x0, &b.y0, &b.z0, &b.x1, &b.y1, &b.z1} {
		v, err := strconv.ParseUint(f[i+1], 10, 8)
		if err != nil {
			return b, err
		}
		*to = uint8(v)
	}
	return b, nil
}

// paint puts the marks of all rooms together. The edges of the two roofs, which belong to the house, lie over the rooms.
func (h *monumentHouse) paint(p *monumentPlan) {
	for y := range p.marks {
		for z := range p.marks[y] {
			copy(p.marks[y][z][:], h.marks[roomsY+y][roomsZ+z][roomsX:])
		}
	}
	for i := range p.list[:p.rooms] {
		r := &p.list[i]
		d := &h.rooms[r.kind]
		for k := range d.cells {
			c := d.cells[k] // a copy
			for _, o := range d.over {
				if int(o.in) != k {
					continue
				}
				if at := r.cells[o.cell]; o.side == roofless && cellBeside[at][sideUp] >= 0 || o.side != roofless && p.ways(at)>>o.side&1 != 0 {
					continue
				}
				for y := o.box.y0; y <= o.box.y1; y++ {
					for z := o.box.z0; z <= o.box.z1; z++ {
						for x := o.box.x0; x <= o.box.x1; x++ {
							c[y][z][x] = o.box.mark
						}
					}
				}
			}
			p.fit(&c, r.cells[k])
		}
	}
	for _, b := range h.wings {
		x0, x1 := b.x0, b.x1
		if p.wing {
			x0, x1 = monumentWide-1-b.x1, monumentWide-1-b.x0
		}
		for y := b.y0; y <= b.y1; y++ {
			for z := b.z0; z <= b.z1; z++ {
				for x := x0; x <= x1; x++ {
					p.marks[y-roomsY][z-roomsZ][x-roomsX] = b.mark
				}
			}
		}
	}
}

// fit puts a cell into the rooms.
func (p *monumentPlan) fit(c *cellMarks, number int8) {
	at := cellPlaces[number]
	x0, y0, z0 := int(at.x)*cellWide, int(at.level)*cellTall, int(at.z)*cellWide
	for y := range c {
		for z := range c[y] {
			row := p.marks[y0+y][z0+z][x0:][:cellWide]
			for x, m := range c[y][z] {
				if row[x] == markOther {
					row[x] = m
				}
			}
		}
	}
}

// across turns a place of the piece in the world, from the corner of its box, into one of the drawing, or back.
func (p *monumentPiece) across(x, z int32) (int32, int32) {
	switch p.facing {
	case geom.North:
		return x, monumentWide - 1 - z
	case geom.West:
		return z, monumentWide - 1 - x
	case geom.East:
		return z, x
	}
	return x, z
}

// back is the other way.
func (p *monumentPiece) back(x, z int32) (int32, int32) {
	if p.facing == geom.West {
		return monumentWide - 1 - z, x
	}
	return p.across(x, z)
}

// The water around the house is one block wide at its feet, two above that and three from there up to the level of the sea of the usual world, whatever the level is here.
const (
	moatTop  = 62 - 39
	houseTop = 64 // as high the water or the air goes that fills the house at first, or up to the level of the sea
)

func (p *monumentPiece) place(j *job) {
	b, h, a := &p.box, p.house, j.a
	sea := a.SeaLevel
	for x := max(j.box.X0, b.X0-3); x <= min(j.box.X1, b.X1+3); x++ {
		for z := max(j.box.Z0, b.Z0-3); z <= min(j.box.Z1, b.Z1+3); z++ {
			px, pz := p.across(x-b.X0, z-b.Z0)
			away := max(-px, px-monumentWide+1, -pz, pz-monumentWide+1)
			low, high := int32(0), int32(moatTop)
			if away > 1 {
				low = 2 * (away - 1)
			}
			if px >= 0 && pz >= 0 && px <= monumentWide && pz <= monumentWide { // the filled box is one wider than the house
				high = max(houseTop, sea) - b.Y0
			}
			for y := low; y <= high; y++ {
				wy := b.Y0 + y
				was := a.Get(x, wy, z)
				now := was
				if !h.stays.Has(was) {
					now = a.Air
					if wy < sea {
						now = h.blocks[markWater]
						p.flow(j, x, wy, z)
					}
				}
				if away <= 0 && y < monumentTall {
					switch m := p.mark(px, y, pz); {
					case m < markNone:
						now = h.blocks[m]
					case m == markRoof && now == h.blocks[markWater]:
						now = h.blocks[m]
					case m == markWater:
						now = a.Air
						if wy < sea {
							now = h.blocks[m]
							p.flow(j, x, wy, z)
						}
					}
				}
				if now != was {
					a.Set(x, wy, z, now)
				}
			}
			if away <= 0 && stands(px, pz) {
				for y := b.Y0 - 1; j.p.soft.Has(a.Get(x, y, z)) && y > a.Bottom+1; y-- {
					a.Set(x, y, z, h.blocks[markBricks])
				}
			}
		}
	}
	p.furnish(j)
}

func (p *monumentPiece) flow(j *job, x, y, z int32) {
	j.a.Later(x, y, z, true, registry.ID(j.a.Fluid(p.house.blocks[markWater]).Fluid), 0)
}

func (p *monumentPiece) mark(x, y, z int32) uint8 {
	if rx, ry, rz := x-roomsX, y-roomsY, z-roomsZ; uint32(rx) < roomsWide && uint32(ry) < roomsTall && uint32(rz) < roomsDeep {
		return p.plan.marks[ry][rz][rx]
	}
	if p.plan.wing { // the other side is the same in a mirror
		x = monumentWide - 1 - x
	}
	return p.house.marks[y][z][x]
}

// stands reports whether a pillar goes down from a place of the house. There is one at each ninth place along its edge, but none below the entrance.
func stands(x, z int32) bool {
	i, k := x/9, z/9
	return x%9 < 4 && z%9 < 4 && (i == 0 || i == 6 || k == 0 || k == 6) && (i != 3 || k != 0)
}

// furnish does what the numbers of the chunk decide: pillars in some rooms and sponges in others. Each room that touches the chunk takes all of its numbers there.
func (p *monumentPiece) furnish(j *job) {
	for i := range p.plan.list[:p.plan.rooms] {
		r := &p.plan.list[i]
		if r.kind < postRoom {
			continue
		}
		at := cellPlaces[r.cells[0]]
		x0, y0, z0 := roomsX+int32(at.x)*cellWide, p.box.Y0+roomsY+int32(at.level)*cellTall, roomsZ+int32(at.z)*cellWide
		if !p.touches(j, x0, z0) {
			continue
		}
		if r.kind != spongeRoom {
			ways := p.plan.ways(r.cells[0])
			if j.r.Bool() && ways&(1<<sideDown|1<<sideUp) == 0 && ways&(ways-1) != 0 { // two sides at least are open
				for x := x0 + 3; x < x0+5; x++ {
					for z := z0 + 3; z < z0+5; z++ {
						p.put(j, x, y0, z, markBricks)
						p.put(j, x, y0+1, z, markPrismarine)
						p.put(j, x, y0+2, z, markBricks)
					}
				}
			}
			continue
		}
		for x := x0 + 1; x < x0+cellWide-1; x++ {
			for z := z0 + 1; z < z0+cellWide-1; z++ {
				if j.r.IntN(3) == 0 {
					continue
				}
				p.put(j, x, y0+2, z, markSponge)
				if j.r.IntN(4) == 0 {
					p.put(j, x, y0+1, z, markSponge)
				}
			}
		}
	}
	guards := [3][3]int32{{28, 14, 28}, {12, 3, 17}, {45, 6, 14}}
	if p.plan.wing {
		guards[1][0], guards[2][0] = monumentWide-1-guards[1][0], monumentWide-1-guards[2][0]
	}
	for _, g := range guards {
		x, z := p.back(g[0], g[2])
		if x, y, z := p.box.X0+x, p.box.Y0+g[1], p.box.Z0+z; j.box.has(x, y, z) {
			j.being("elder_guardian", geom.BlockPos{X: x, Y: y, Z: z}, true)
		}
	}
}

// touches reports whether a cell that begins at a place of the drawing has a part in the chunk.
func (p *monumentPiece) touches(j *job, x, z int32) bool {
	x0, z0 := p.back(x, z)
	x1, z1 := p.back(x+cellWide-1, z+cellWide-1)
	x0, x1, z0, z1 = min(x0, x1)+p.box.X0, max(x0, x1)+p.box.X0, min(z0, z1)+p.box.Z0, max(z0, z1)+p.box.Z0
	return x1 >= j.box.X0 && x0 <= j.box.X1 && z1 >= j.box.Z0 && z0 <= j.box.Z1
}

func (p *monumentPiece) put(j *job, x, y, z int32, mark uint8) {
	x, z = p.back(x, z)
	if x, z = x+p.box.X0, z+p.box.Z0; j.box.has(x, y, z) {
		j.a.Set(x, y, z, p.house.blocks[mark])
	}
}
