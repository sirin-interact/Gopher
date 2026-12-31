package building

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

func init() { layouts["end_city"] = readCity }

// city is a town of the end: towers with houses, joined by bridges.
type city struct{ files map[string]*template }

func readCity(p *Planner, _ json.RawMessage) (layout, error) {
	c := &city{map[string]*template{}}
	for _, n := range []string{
		"base_floor", "base_roof", "second_floor_1", "second_floor_2", "second_roof", "third_floor_1", "third_floor_2", "third_roof", "tower_base", "tower_piece",
		"tower_top", "bridge_end", "bridge_piece", "bridge_steep_stairs", "bridge_gentle_stairs", "ship", "fat_tower_base", "fat_tower_middle", "fat_tower_top",
	} {
		t, err := p.template("minecraft:end_city/" + n)
		if err != nil {
			return nil, err
		}
		c.files[n] = t
	}
	return c, nil
}

func (c *city) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	turn := structure.Turn(s.r.IntN(4))
	at := geom.BlockPos{X: s.x<<4 + 7, Z: s.z<<4 + 7}
	to := structure.Pose{Turn: turn}.Block(geom.BlockPos{X: 5, Z: 5})
	if at.Y = s.lowest(at.X, at.Z, to.X, to.Z); at.Y < 60 {
		return at, nil, false
	}
	return at, func() []Piece {
		b := &cityPlan{site: s, city: c}
		p := b.piece("base_floor", at, turn, true)
		b.made = append(b.made, p)
		p = b.on(&b.made, p, -1, 0, -1, "second_floor_1", turn, false)
		p = b.on(&b.made, p, -1, 4, -1, "third_floor_1", turn, false)
		p = b.on(&b.made, p, -1, 8, -1, "third_roof", turn, true)
		b.grow(b.tower, 1, p, geom.BlockPos{})
		l := make([]Piece, len(b.made))
		for i, p := range b.made {
			l[i] = p
		}
		return l
	}, true
}

// cityPlan is a city while it grows.
type cityPlan struct {
	*site
	*city
	made []*filePiece
	ship bool // there is one at most
}

// part adds a group of pieces to a list.
type part func(depth int32, on *filePiece, at geom.BlockPos, l *[]*filePiece) bool

func (b *cityPlan) piece(name string, at geom.BlockPos, turn structure.Turn, whole bool) *filePiece {
	return &filePiece{
		posture: posture{Pose: structure.Pose{Turn: turn}}, kind: "minecraft:ecp", name: name, t: b.files[name], at: at,
		more: []field{{"Rot", turnNames[turn]}, {"OW", flag(whole)}},
	}
}

// on adds a piece whose corner is somewhere in another one.
func (b *cityPlan) on(l *[]*filePiece, p *filePiece, x, y, z int32, name string, turn structure.Turn, whole bool) *filePiece {
	d := p.block(geom.BlockPos{X: x, Y: y, Z: z})
	n := b.piece(name, geom.BlockPos{X: p.at.X + d.X, Y: p.at.Y + d.Y, Z: p.at.Z + d.Z}, turn, whole)
	*l = append(*l, n)
	return n
}

// grow adds a part unless one of its pieces would touch an older one that does not belong to the piece it stands on.
func (b *cityPlan) grow(p part, depth int32, on *filePiece, at geom.BlockPos) bool {
	return b.growIn(&b.made, p, depth, on, at)
}

func (b *cityPlan) growIn(all *[]*filePiece, p part, depth int32, on *filePiece, at geom.BlockPos) bool {
	if depth > 8 {
		return false
	}
	var l []*filePiece
	if !p(depth, on, at, &l) {
		return false
	}
	number := b.r.Int()
	for _, n := range l {
		n.depth = number
		for _, old := range *all {
			if old.Box().meets(n.Box()) {
				if old.depth != on.depth {
					return false
				}
				break
			}
		}
	}
	*all = append(*all, l...)
	return true
}

var (
	towerBridges = [4][4]int32{{0, 1, -1, 0}, {1, 6, -1, 1}, {3, 0, -1, 5}, {2, 5, -1, 6}} // turn and place
	fatBridges   = [4][4]int32{{0, 4, -1, 0}, {1, 12, -1, 4}, {3, 0, -1, 8}, {2, 8, -1, 12}}
)

func (b *cityPlan) bridges(l *[]*filePiece, p *filePiece, depth int32, ends [4][4]int32) {
	for _, e := range ends {
		if b.r.Bool() {
			end := b.on(l, p, e[1], e[2], e[3], "bridge_end", (p.Turn+structure.Turn(e[0]))&3, true)
			b.growIn(l, b.bridge, depth+1, end, geom.BlockPos{})
		}
	}
}

func (b *cityPlan) tower(depth int32, on *filePiece, _ geom.BlockPos, l *[]*filePiece) bool {
	r, turn := b.r, on.Turn
	x := 3 + r.IntN(2)
	p := b.on(l, on, x, -3, 3+r.IntN(2), "tower_base", turn, true)
	p = b.on(l, p, 0, 7, 0, "tower_piece", turn, true)
	var from *filePiece
	if r.IntN(3) == 0 {
		from = p
	}
	n := 1 + r.IntN(3)
	for i := range n {
		p = b.on(l, p, 0, 4, 0, "tower_piece", turn, true)
		if i < n-1 && r.Bool() {
			from = p
		}
	}
	if from != nil {
		b.bridges(l, from, depth, towerBridges)
	} else if depth != 7 {
		return b.growIn(l, b.fat, depth+1, p, geom.BlockPos{})
	}
	b.on(l, p, -1, 4, -1, "tower_top", turn, true)
	return true
}

func (b *cityPlan) fat(depth int32, on *filePiece, _ geom.BlockPos, l *[]*filePiece) bool {
	turn := on.Turn
	p := b.on(l, on, -3, 4, -3, "fat_tower_base", turn, true)
	p = b.on(l, p, 0, 4, 0, "fat_tower_middle", turn, true)
	for i := 0; i < 2 && b.r.IntN(3) != 0; i++ {
		p = b.on(l, p, 0, 8, 0, "fat_tower_middle", turn, true)
		b.bridges(l, p, depth, fatBridges)
	}
	b.on(l, p, -2, 8, -2, "fat_tower_top", turn, true)
	return true
}

func (b *cityPlan) bridge(depth int32, on *filePiece, _ geom.BlockPos, l *[]*filePiece) bool {
	r, turn := b.r, on.Turn
	n := r.IntN(4) + 1
	p := b.on(l, on, 0, 0, -4, "bridge_piece", turn, true)
	p.depth = -1
	up := int32(0)
	for range n {
		switch {
		case r.Bool():
			p = b.on(l, p, 0, up, -4, "bridge_piece", turn, true)
			up = 0
			continue
		case r.Bool():
			p = b.on(l, p, 0, up, -4, "bridge_steep_stairs", turn, true)
		default:
			p = b.on(l, p, 0, up, -8, "bridge_gentle_stairs", turn, true)
		}
		up = 4
	}
	if !b.ship && r.IntN(10-depth) == 0 {
		x := -8 + r.IntN(8)
		b.on(l, p, x, up, -70+r.IntN(10), "ship", turn, true)
		b.ship = true
	} else if !b.growIn(l, b.house, depth+1, p, geom.BlockPos{X: -3, Y: up + 1, Z: -11}) {
		return false
	}
	p = b.on(l, p, 4, up, 0, "bridge_end", (turn+2)&3, true)
	p.depth = -1
	return true
}

func (b *cityPlan) house(depth int32, on *filePiece, at geom.BlockPos, l *[]*filePiece) bool {
	turn := on.Turn
	p := b.on(l, on, at.X, at.Y, at.Z, "base_floor", turn, true)
	switch b.r.IntN(3) {
	case 0:
		b.on(l, p, -1, 4, -1, "base_roof", turn, true)
	case 1:
		p = b.on(l, p, -1, 0, -1, "second_floor_2", turn, false)
		p = b.on(l, p, -1, 8, -1, "second_roof", turn, false)
		b.growIn(l, b.tower, depth+1, p, geom.BlockPos{})
	default:
		p = b.on(l, p, -1, 0, -1, "second_floor_2", turn, false)
		p = b.on(l, p, -1, 4, -1, "third_floor_2", turn, false)
		p = b.on(l, p, -1, 8, -1, "third_roof", turn, true)
		b.growIn(l, b.tower, depth+1, p, geom.BlockPos{})
	}
	return true
}
