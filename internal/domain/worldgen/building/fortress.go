package building

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func init() {
	layouts["fortress"] = func(p *Planner, _ json.RawMessage) (layout, error) {
		shapes, err := p.draw("fortress")
		return fortress{shapes}, err
	}
}

// fortress is a net of bridges in the nether, with a castle that has corridors of its own.
type fortress struct{ shapes map[string]*shape }

// Kinds of pieces of a fortress: first those of the bridges and then those of the castle, each in the order in which they are chosen.
const (
	fortBridge = iota
	fortCrossing
	fortRoom
	fortStairsRoom
	fortThrone
	fortEntrance
	fortCorridor
	fortCorridorCrossing
	fortRight
	fortLeft
	fortStairs
	fortBalcony
	fortStalks
	fortEnd
)

var fortPlans = [...]plan{
	fortBridge:           {id: "minecraft:nebs", weight: 30, dx: -1, dy: -3, wide: 5, tall: 10, deep: 19, inRow: true},
	fortCrossing:         {id: "minecraft:nebcr", weight: 10, most: 4, dx: -8, dy: -3, wide: 19, tall: 10, deep: 19},
	fortRoom:             {id: "minecraft:nerc", weight: 10, most: 4, dx: -2, wide: 7, tall: 9, deep: 7},
	fortStairsRoom:       {id: "minecraft:nesr", weight: 10, most: 3, dx: -2, wide: 7, tall: 11, deep: 7},
	fortThrone:           {id: "minecraft:nemt", weight: 5, most: 2, dx: -2, wide: 7, tall: 8, deep: 9},
	fortEntrance:         {id: "minecraft:nece", weight: 5, most: 1, dx: -5, dy: -3, wide: 13, tall: 14, deep: 13},
	fortCorridor:         {id: "minecraft:nesc", weight: 25, dx: -1, wide: 5, tall: 7, deep: 5, inRow: true},
	fortCorridorCrossing: {id: "minecraft:nescsc", weight: 15, most: 5, dx: -1, wide: 5, tall: 7, deep: 5},
	fortRight:            {id: "minecraft:nescrt", weight: 5, most: 10, dx: -1, wide: 5, tall: 7, deep: 5},
	fortLeft:             {id: "minecraft:nesclt", weight: 5, most: 10, dx: -1, wide: 5, tall: 7, deep: 5},
	fortStairs:           {id: "minecraft:neccs", weight: 10, most: 3, dx: -1, dy: -7, wide: 5, tall: 14, deep: 10, inRow: true},
	fortBalcony:          {id: "minecraft:nectb", weight: 7, most: 2, dx: -3, wide: 9, tall: 7, deep: 9},
	fortStalks:           {id: "minecraft:necsr", weight: 5, most: 2, dx: -5, dy: -3, wide: 13, tall: 14, deep: 13},
	fortEnd:              {id: "minecraft:nebef", dx: -1, dy: -3, wide: 5, tall: 10, deep: 8},
}

type fort struct {
	maze
	bridges, castle *quotas
	last            *quota
	wait            []*hall
}

func (d fortress) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.corner(64), func() []Piece {
		r := s.r
		f := &fort{maze: maze{r: r}, bridges: newQuotas(fortPlans[:fortCorridor], 0), castle: newQuotas(fortPlans[fortCorridor:fortEnd], fortCorridor)}
		x, z := s.x<<4+2, s.z<<4+2
		first := &hall{id: "minecraft:nebcr", kind: fortCrossing, box: Box{x, 64, z, x + 18, 73, z + 18}, facing: side(r)}
		f.made = append(f.made, first)
		f.leave(first)
		for len(f.wait) > 0 {
			k := r.IntN(int32(len(f.wait)))
			next := f.wait[k]
			f.wait = append(f.wait[:k], f.wait[k+1:]...)
			f.leave(next)
		}
		const low, high = 48, 70
		b, y := f.box(), int32(low)
		if room := high - low + 1 - b.tall(); room > 1 {
			y += r.IntN(room)
		}
		l := f.pieces(y - b.Y0)
		for i, h := range f.made {
			l[i] = drawn{h, d.shapes[h.id], "blaze"}
		}
		return l
	}, true
}

func (f *fort) add(p *hall, way int, along, up int32, castle bool) {
	x, y, z, to := p.door(way, along, up)
	if f.far(x, z, 112) {
		f.put(fortEnd, x, y, z, to) // it draws, and nobody takes it
		return
	}
	q, depth := f.bridges, p.depth+1
	if castle {
		q = f.castle
	}
	var n *hall
	if sum := q.total(); sum > 0 && depth <= 30 {
		n = q.choose(f.r, sum, depth, &f.last, func(kind int) *hall { return f.put(kind, x, y, z, to) })
	}
	if n == nil {
		n = f.put(fortEnd, x, y, z, to)
	}
	if n == nil {
		return
	}
	n.depth, n.facing = depth, to
	f.made = append(f.made, n)
	f.wait = append(f.wait, n)
}

func (f *fort) put(kind int, x, y, z int32, to geom.Face) *hall {
	p := &fortPlans[kind]
	b := ahead(x, y, z, p.dx, p.dy, p.wide, p.tall, p.deep, to)
	if b.Y0 <= 10 || !f.free(b) {
		return nil
	}
	n := &hall{id: p.id, kind: kind, box: b}
	switch kind {
	case fortThrone:
		n.more = []field{{"Mob", int8(0)}}
	case fortRight, fortLeft:
		n.more = []field{{"Chest", flag(f.r.IntN(3) == 0)}}
	case fortEnd:
		n.more = []field{{"Seed", f.r.Int()}}
	}
	return n
}

func (f *fort) leave(p *hall) {
	switch p.kind {
	case fortBridge:
		f.add(p, straight, 1, 3, false)
	case fortCrossing:
		f.add(p, straight, 8, 3, false)
		f.add(p, leftward, 8, 3, false)
		f.add(p, rightward, 8, 3, false)
	case fortRoom:
		f.add(p, straight, 2, 0, false)
		f.add(p, leftward, 2, 0, false)
		f.add(p, rightward, 2, 0, false)
	case fortStairsRoom:
		f.add(p, rightward, 2, 6, false)
	case fortEntrance:
		f.add(p, straight, 5, 3, true)
	case fortStalks:
		f.add(p, straight, 5, 3, true)
		f.add(p, straight, 5, 11, true)
	case fortCorridor, fortStairs:
		f.add(p, straight, 1, 0, true)
	case fortCorridorCrossing:
		f.add(p, straight, 1, 0, true)
		f.add(p, leftward, 1, 0, true)
		f.add(p, rightward, 1, 0, true)
	case fortRight:
		f.add(p, rightward, 1, 0, true)
	case fortLeft:
		f.add(p, leftward, 1, 0, true)
	case fortBalcony:
		along := int32(1)
		if p.facing == geom.West || p.facing == geom.North {
			along = 5
		}
		f.add(p, leftward, along, 0, f.r.IntN(8) > 0)
		f.add(p, rightward, along, 0, f.r.IntN(8) > 0)
	}
}
