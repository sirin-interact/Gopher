package building

// End cities, measured with src/measure/tem_city*.py of the oracle.
//   - The start: 880 of 880 begin where the lowest corner of the first floor is at 60 or above, none of 8 737 other chunks does (tem_city11.py,
//     tem_city12.py).
//   - The numbers: every one of a tower, a thick tower, a bridge and a house was read by itself (tem_city4.py to tem_city9.py). The last number of a
//     city is saved with its pieces, so it is known how many there are.
//   - How branches nest, how deep they go and when they are refused: twelve questions with 2 to 7 answers each, asked of whole cities. The search
//     began with the wrong ones and ended with 880 of 880 cities and their count of numbers (tem_city10.py). Which of several pieces that are in the way
//     is looked at makes no difference (tem_city14.py: 32 400 more cities).
//   - Blocks (tem_city13.py, tem_city15.py), loot, shulkers and frames (tem_city16.py: 349 chests, 2 269 and 49 of them, none is different).

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["end_city"] = readCity }

// city is a town of the end: towers with houses, joined by bridges.
type city struct{ files [len(cityFiles)]*sheet }

// cityFile is the number of a file.
type cityFile uint8

const (
	baseFloor cityFile = iota
	baseRoof
	secondFloor1
	secondFloor2
	secondRoof
	thirdFloor1
	thirdFloor2
	thirdRoof
	towerBase
	towerPiece
	towerTop
	thickBase
	thickMiddle
	thickTop
	bridgeEnd
	bridgePiece
	bridgeSteep
	bridgeGentle
	ship
)

// cityFiles are their names, and whether the air in them counts.
var cityFiles = [...]struct {
	name string
	air  bool
}{
	{"base_floor", true}, {"base_roof", true}, {"second_floor_1", false}, {"second_floor_2", false}, {"second_roof", false}, {"third_floor_1", false},
	{"third_floor_2", false}, {"third_roof", true}, {"tower_base", true}, {"tower_piece", true}, {"tower_top", true}, {"fat_tower_base", true},
	{"fat_tower_middle", true}, {"fat_tower_top", true}, {"bridge_end", true}, {"bridge_piece", true}, {"bridge_steep_stairs", true},
	{"bridge_gentle_stairs", true}, {"ship", true},
}

const (
	cityLowest  = 60 // ground that a city needs
	cityDeepest = 8  // so many branches come out of each other, and no more
	cityLast    = 7  // a tower as deep as this does not get thick
)

func readCity(p *Planner, _ json.RawMessage) (layout, error) {
	markers, err := p.Book.Named("structure_block")
	if err != nil {
		return nil, err
	}
	absent, err := p.Book.Named("structure_block", "air")
	if err != nil {
		return nil, err
	}
	c := &city{}
	for i, f := range cityFiles {
		t, err := p.template("minecraft:end_city/" + f.name)
		if err != nil {
			return nil, err
		}
		without := absent
		if f.air {
			without = markers
		}
		c.files[i] = p.sheet(t, without)
	}
	return c, nil
}

func (c *city) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	turn := structure.Turn(s.r.IntN(4))
	at := geom.BlockPos{X: s.x<<4 + 7, Z: s.z<<4 + 7}
	to := structure.Pose{Turn: turn}.Block(geom.BlockPos{X: 5, Z: 5})
	// not measured: at which height and column the biome counts. It is the same in all of a chunk (tem_city12.py).
	if at.Y = s.lowest(at.X, at.Z, to.X, to.Z); at.Y < cityLowest {
		return at, nil, false
	}
	return at, func() []Piece {
		b := &cityPlan{r: s.r, city: c, made: make([]cityPiece, 0, 64)}
		b.add(baseFloor, turn, at)
		b.on(0, secondFloor1, -1, 0, -1, 0)
		b.on(1, thirdFloor1, -1, 4, -1, 0)
		b.on(2, thirdRoof, -1, 8, -1, 0)
		b.grow(tower, 1, 0, 3, 0)
		l := make([]Piece, len(b.made))
		for i := range b.made {
			l[i] = &b.made[i]
		}
		return l
	}, true
}

// cityPiece is one file of a city.
type cityPiece struct {
	sheet *sheet
	file  cityFile
	turn  structure.Turn
	at    geom.BlockPos
	box   Box
	group int32 // a number that the pieces of a branch share
}

func (p *cityPiece) how() posture { return posture{Pose: turned(p.turn)} }

func (p *cityPiece) Box() Box { return p.box }

func (p *cityPiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:ecp").Put("BB", p.box.save()).Put("O", int32(2)).Put("GD", p.group).
		Put("TPX", p.at.X).Put("TPY", p.at.Y).Put("TPZ", p.at.Z).Put("Template", cityFiles[p.file].name).
		Put("Rot", turnNames[p.turn]).Put("OW", flag(cityFiles[p.file].air))
}

func (p *cityPiece) place(j *job) {
	j.press(p.sheet, p.how(), p.at, 1, nil, nil)
	if len(p.sheet.t.marks) == 0 {
		return
	}
	j.markers(p.sheet.t, p.how(), p.at, func(name string, at geom.BlockPos) {
		switch name {
		case "Chest":
			at.Y--
			j.loot(at, "minecraft:chests/end_city_treasure")
		case "Sentry":
			j.being("shulker", at, false)
		case "Elytra":
			j.wings(at, turned(p.turn).Face(geom.South))
		}
	})
}

// wings hangs a frame with an elytra at the wall behind it.
func (j *job) wings(at geom.BlockPos, way geom.Face) {
	d := block.Toward(way)
	x, y, z := float64(at.X)+0.5-d.X*0.46875, float64(at.Y)+0.5, float64(at.Z)+0.5-d.Z*0.46875
	j.a.PutBody(x, z, nbt.NewCompound().Put("id", "minecraft:item_frame").Put("Pos", nbt.NewList(nbt.Double, x, y, z)).Put("Facing", int8(way)).
		Put("Rotation", nbt.NewList(nbt.Float, float32(block.Quarter(way)*90), float32(0))).
		Put("Item", nbt.NewCompound().Put("id", "minecraft:elytra").Put("count", int32(1))).Put("block_pos", []int32{at.X, at.Y, at.Z}))
}

// cityPlan is a city while it grows. Pieces are named by their places in the list.
type cityPlan struct {
	*city
	r    random.Source
	made []cityPiece
	ship bool // there is one at most. One that went away with its bridge counts too
}

func (b *cityPlan) add(file cityFile, turn structure.Turn, at geom.BlockPos) int {
	s := b.files[file]
	b.made = append(b.made, cityPiece{sheet: s, file: file, turn: turn, at: at, box: posture{Pose: turned(turn)}.box(s.t.Size, at)})
	return len(b.made) - 1
}

// on adds a piece at a place of another one, turned further than that.
func (b *cityPlan) on(old int, file cityFile, x, y, z int32, turn structure.Turn) int {
	p := &b.made[old]
	d := turned(p.turn).Block(geom.BlockPos{X: x, Y: y, Z: z})
	return b.add(file, (p.turn+turn)&3, geom.BlockPos{X: p.at.X + d.X, Y: p.at.Y + d.Y, Z: p.at.Z + d.Z})
}

// branch is a part of a city that comes or stays away as a whole, with all that grows out of it.
type branch uint8

const (
	tower branch = iota
	thick
	bridge
	house
)

// grow lets a branch come out of the piece on. older is where the branch begins that this one is a part of. What is in the way of the new pieces has to
// belong to the piece that they come out of. Otherwise they go away again, and only the numbers that they took are missing.
func (b *cityPlan) grow(kind branch, depth int32, older, on int, up int32) bool {
	if depth > cityDeepest {
		return false
	}
	from, ok := len(b.made), true
	switch kind {
	case tower:
		ok = b.tower(depth, from, on)
	case thick:
		b.thick(depth, from, on)
	case bridge:
		ok = b.bridge(depth, from, on)
	case house:
		b.house(depth, from, on, up)
	}
	if ok {
		group := b.r.Int()
		if ok = b.fits(older, from, b.made[on].group); ok {
			for i := range b.made[from:] {
				b.made[from+i].group = group
			}
			return true
		}
	}
	b.made = b.made[:from]
	return false
}

// fits reports whether the pieces from a place on are in the way of none between older and there, but those of a group.
func (b *cityPlan) fits(older, from int, group int32) bool {
	around := b.made[from].box
	for i := range b.made[from:] {
		around = around.with(b.made[from+i].box)
	}
	for i := range b.made[older:from] {
		old := &b.made[older+i]
		if old.group == group || !old.box.meets(around) {
			continue
		}
		for k := range b.made[from:] {
			if b.made[from+k].box.meets(old.box) {
				return false
			}
		}
	}
	return true
}

// cityGate is where a bridge begins at a tower: how far it is turned, and its place.
type cityGate struct {
	turn structure.Turn
	x, z int32
}

var (
	towerGates = [4]cityGate{{0, 1, 0}, {1, 6, 1}, {3, 0, 5}, {2, 5, 6}}
	thickGates = [4]cityGate{{0, 4, 0}, {1, 12, 4}, {3, 0, 8}, {2, 8, 12}}
)

func (b *cityPlan) bridges(depth int32, from, on int, gates *[4]cityGate) {
	for _, g := range gates {
		if b.r.Bool() {
			end := b.on(on, bridgeEnd, g.x, -1, g.z, g.turn)
			b.grow(bridge, depth+1, from, end, 0) // the end stays also where no bridge fits
		}
	}
}

func (b *cityPlan) tower(depth int32, from, on int) bool {
	x := 3 + b.r.IntN(2)
	z := 3 + b.r.IntN(2)
	top := b.on(b.on(on, towerBase, x, -3, z, 0), towerPiece, 0, 7, 0, 0)
	open := -1 // the piece that bridges go out from, the last one that is chosen
	if b.r.IntN(3) == 0 {
		open = top
	}
	for left := b.r.IntN(3); left >= 0; left-- {
		top = b.on(top, towerPiece, 0, 4, 0, 0)
		if left > 0 && b.r.Bool() {
			open = top
		}
	}
	if open >= 0 {
		b.bridges(depth, from, open, &towerGates)
	} else if depth != cityLast {
		return b.grow(thick, depth+1, from, top, 0)
	}
	b.on(top, towerTop, -1, 4, -1, 0)
	return true
}

// thick is the upper part of a tower without bridges of its own.
func (b *cityPlan) thick(depth int32, from, on int) {
	top := b.on(b.on(on, thickBase, -3, 4, -3, 0), thickMiddle, 0, 4, 0, 0)
	for i := 0; i < 2 && b.r.IntN(3) != 0; i++ {
		top = b.on(top, thickMiddle, 0, 8, 0, 0)
		b.bridges(depth, from, top, &thickGates)
	}
	b.on(top, thickTop, -2, 8, -2, 0)
}

// bridge leads to a ship or to a house, and goes away when there is no room for the house.
func (b *cityPlan) bridge(depth int32, from, on int) bool {
	last := b.on(on, bridgePiece, 0, 0, -4, 0)
	up := int32(0) // by how much the last piece rises
	for left := b.r.IntN(4); left >= 0; left-- {
		switch {
		case b.r.Bool():
			last, up = b.on(last, bridgePiece, 0, up, -4, 0), 0
		case b.r.Bool():
			last, up = b.on(last, bridgeSteep, 0, up, -4, 0), 4
		default:
			last, up = b.on(last, bridgeGentle, 0, up, -8, 0), 4
		}
	}
	if !b.ship && b.r.IntN(10-depth) == 0 {
		x := b.r.IntN(8) - 8
		b.on(last, ship, x, up, b.r.IntN(10)-70, 0)
		b.ship = true
	} else if !b.grow(house, depth+1, from, last, up+1) {
		return false
	}
	b.on(last, bridgeEnd, 4, up, 0, structure.Half)
	return true
}

func (b *cityPlan) house(depth int32, from, on int, up int32) {
	floor := b.on(on, baseFloor, -3, up, -11, 0)
	floors := b.r.IntN(3)
	if floors == 0 {
		b.on(floor, baseRoof, -1, 4, -1, 0)
		return
	}
	floor = b.on(floor, secondFloor2, -1, 0, -1, 0)
	if floors == 1 {
		floor = b.on(floor, secondRoof, -1, 8, -1, 0)
	} else {
		floor = b.on(b.on(floor, thirdFloor2, -1, 4, -1, 0), thirdRoof, -1, 8, -1, 0)
	}
	b.grow(tower, depth+1, from, floor, 0)
}
