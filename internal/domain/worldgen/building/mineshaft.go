package building

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	layouts["mineshaft"] = func(_ *Planner, raw json.RawMessage) (layout, error) {
		var f struct {
			Type string `json:"mineshaft_type"`
		}
		err := json.Unmarshal(raw, &f)
		return mineshaft{f.Type == "mesa"}, err
	}
}

// mineshaft grows from a room into corridors, crossings and stairs.
type mineshaft struct{ mesa bool }

// Kinds of pieces of a mineshaft.
const (
	mineRoom = iota
	mineCorridor
	mineCrossing
	mineStairs
)

type mine struct {
	maze
	wood int32
	exit [][6]int32 // where corridors leave the room
}

func (k mineshaft) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	r := s.r
	r.Double()
	m := &mine{maze: maze{r: r}}
	if k.mesa {
		m.wood = 1
	}
	x, z := s.x<<4+2, s.z<<4+2
	b := Box{x, 50, z, 0, 0, 0}
	b.X1 = x + 7 + r.IntN(6)
	b.Y1 = 54 + r.IntN(6)
	b.Z1 = z + 7 + r.IntN(6)
	first := &hall{id: "minecraft:msroom", kind: mineRoom, box: b, still: true}
	m.made = append(m.made, first)
	m.leaveRoom(first)
	up := int32(0)
	if k.mesa {
		b := m.box()
		cx, cy, cz := b.X0+(b.X1-b.X0+1)/2, b.Y0+(b.Y1-b.Y0+1)/2, b.Z0+(b.Z1-b.Z0+1)/2
		to := s.SeaLevel
		if top := s.land.Free(cx, cz, false); top > to {
			to = random.Between(r, to, top)
		}
		up = to - cy
	} else {
		up = m.below(s, 10)
	}
	return geom.BlockPos{X: s.x<<4 + 8, Y: 50 + up, Z: s.z << 4}, func() []Piece {
		l := nbt.NewList(nbt.IntArray)
		for _, e := range m.exit {
			l.Items = append(l.Items, []int32{e[0], e[1] + up, e[2], e[3], e[4] + up, e[5]})
		}
		first.more = append(first.more, field{"Entrances", l})
		for _, h := range m.made {
			h.more = append(h.more, field{"MST", m.wood})
		}
		l2 := m.pieces(up)
		for i, h := range m.made {
			p := &minePiece{hall: h}
			if i == 0 {
				for _, e := range m.exit {
					p.exits = append(p.exits, [6]int32{e[0], e[1] + up, e[2], e[3], e[4] + up, e[5]})
				}
			}
			l2[i] = p
		}
		return l2
	}, true
}

func (m *mine) leaveRoom(h *hall) {
	r, b := m.r, h.box
	high := max(b.tall()-4, 1)
	for _, to := range [4]geom.Face{geom.North, geom.South, geom.West, geom.East} {
		wide := b.X1 - b.X0 + 1
		if to >= geom.West {
			wide = b.Z1 - b.Z0 + 1
		}
		for k := int32(0); k < wide; k += 4 {
			if k += r.IntN(wide); k+3 > wide {
				break
			}
			y := b.Y0 + r.IntN(high) + 1
			var n *hall
			switch to {
			case geom.North:
				n = m.add(b.X0+k, y, b.Z0-1, to, 0)
			case geom.South:
				n = m.add(b.X0+k, y, b.Z1+1, to, 0)
			case geom.West:
				n = m.add(b.X0-1, y, b.Z0+k, to, 0)
			default:
				n = m.add(b.X1+1, y, b.Z0+k, to, 0)
			}
			if n == nil {
				continue
			}
			e := n.box
			switch to {
			case geom.North:
				e.Z0, e.Z1 = b.Z0, b.Z0+1
			case geom.South:
				e.Z0, e.Z1 = b.Z1-1, b.Z1
			case geom.West:
				e.X0, e.X1 = b.X0, b.X0+1
			default:
				e.X0, e.X1 = b.X1-1, b.X1
			}
			m.exit = append(m.exit, [6]int32{e.X0, e.Y0, e.Z0, e.X1, e.Y1, e.Z1})
		}
	}
}

// add puts a piece to a door and goes on from there at once.
func (m *mine) add(x, y, z int32, to geom.Face, depth int32) *hall {
	if depth > 8 || m.far(x, z, 80) {
		return nil
	}
	h := m.choose(x, y, z, to)
	if h == nil {
		return nil
	}
	h.depth, h.facing = depth+1, to
	m.made = append(m.made, h)
	switch h.kind {
	case mineCorridor:
		m.leaveCorridor(h)
	case mineCrossing:
		m.leaveCrossing(h)
	default:
		x, y, z, to := h.door(straight, 0, 0)
		m.add(x, y, z, to, h.depth)
	}
	return h
}

func (m *mine) choose(x, y, z int32, to geom.Face) *hall {
	r := m.r
	switch k := r.IntN(100); {
	case k >= 80:
		tall := int32(3)
		if r.IntN(4) == 0 {
			tall = 7
		}
		b := ahead(x, y, z, -1, 0, 5, tall, 5, to)
		if !m.free(b) {
			return nil
		}
		return &hall{id: "minecraft:mscrossing", kind: mineCrossing, box: b, still: true, more: []field{{"tf", flag(tall > 3)}, {"D", int8(quarter(to))}}}
	case k >= 70:
		b := ahead(x, y, z, 0, -5, 3, 8, 9, to)
		if !m.free(b) {
			return nil
		}
		return &hall{id: "minecraft:msstairs", kind: mineStairs, box: b}
	}
	for n := r.IntN(3) + 2; n > 0; n-- {
		b := ahead(x, y, z, 0, 0, 3, 3, n*5, to)
		if !m.free(b) {
			continue
		}
		rails := r.IntN(3) == 0
		webs := !rails && r.IntN(23) == 0
		return &hall{id: "minecraft:mscorridor", kind: mineCorridor, box: b, more: []field{{"hr", flag(rails)}, {"sc", flag(webs)}, {"hps", int8(0)}, {"Num", n}}}
	}
	return nil
}

func (m *mine) leaveCorridor(h *hall) {
	r, b := m.r, &h.box
	way := r.IntN(4)
	y := b.Y0 - 1 + r.IntN(3)
	x, z, to := b.X0, b.Z0, h.facing
	switch { // straight on, or around the corner at its end
	case way <= 1:
		x, _, z, _ = h.door(straight, 0, 0)
	case h.facing == geom.North, h.facing == geom.South:
		if h.facing == geom.South {
			z = b.Z1 - 3
		}
		x, to = b.X0-1, geom.West
		if way == 3 {
			x, to = b.X1+1, geom.East
		}
	default:
		if h.facing == geom.East {
			x = b.X1 - 3
		}
		z, to = b.Z0-1, geom.North
		if way == 3 {
			z, to = b.Z1+1, geom.South
		}
	}
	m.add(x, y, z, to, h.depth)
	if h.depth >= 8 {
		return
	}
	if h.facing >= geom.West {
		for x := b.X0 + 3; x+3 <= b.X1; x += 5 {
			switch r.IntN(5) {
			case 0:
				m.add(x, b.Y0, b.Z0-1, geom.North, h.depth+1)
			case 1:
				m.add(x, b.Y0, b.Z1+1, geom.South, h.depth+1)
			}
		}
		return
	}
	for z := b.Z0 + 3; z+3 <= b.Z1; z += 5 {
		switch r.IntN(5) {
		case 0:
			m.add(b.X0-1, b.Y0, z, geom.West, h.depth+1)
		case 1:
			m.add(b.X1+1, b.Y0, z, geom.East, h.depth+1)
		}
	}
}

func (m *mine) leaveCrossing(h *hall) {
	b := &h.box
	leave := func(to geom.Face, y int32) {
		switch to {
		case geom.North:
			m.add(b.X0+1, y, b.Z0-1, to, h.depth)
		case geom.South:
			m.add(b.X0+1, y, b.Z1+1, to, h.depth)
		case geom.West:
			m.add(b.X0-1, y, b.Z0+1, to, h.depth)
		default:
			m.add(b.X1+1, y, b.Z0+1, to, h.depth)
		}
	}
	for _, to := range [6][3]geom.Face{
		geom.North: {geom.North, geom.West, geom.East}, geom.South: {geom.South, geom.West, geom.East},
		geom.West: {geom.North, geom.South, geom.West}, geom.East: {geom.North, geom.South, geom.East},
	}[h.facing] {
		leave(to, b.Y0)
	}
	if b.tall() > 3 {
		for _, to := range [4]geom.Face{geom.North, geom.West, geom.East, geom.South} {
			if m.r.Bool() {
				leave(to, b.Y0+4)
			}
		}
	}
}
