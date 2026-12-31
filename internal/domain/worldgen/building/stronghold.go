package building

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	layouts["stronghold"] = func(p *Planner, _ json.RawMessage) (layout, error) {
		shapes, err := p.draw("stronghold")
		return stronghold{shapes}, err
	}
}

// stronghold has the portal to the end somewhere.
type stronghold struct{ shapes map[string][]*shape }

// Kinds of pieces of a stronghold, in the order in which they are chosen.
const (
	holdStraight = iota
	holdPrison
	holdLeft
	holdRight
	holdRoom
	holdStraightStairs
	holdStairs
	holdFive
	holdChest
	holdLibrary
	holdPortal
	holdFiller
)

// plan says what a kind of piece needs. Its door is so far from its corner, so many blocks up.
type plan struct {
	id               string
	weight, most     int32 // most is how many there can be, or 0
	dx, dy           int32
	wide, tall, deep int32
	least            int32 // how deep it has to be at least
	inRow            bool  // it may follow itself
}

var holdPlans = [...]plan{
	holdStraight:       {id: "minecraft:shs", weight: 40, dx: -1, dy: -1, wide: 5, tall: 5, deep: 7},
	holdPrison:         {id: "minecraft:shph", weight: 5, most: 5, dx: -1, dy: -1, wide: 9, tall: 5, deep: 11},
	holdLeft:           {id: "minecraft:shlt", weight: 20, dx: -1, dy: -1, wide: 5, tall: 5, deep: 5},
	holdRight:          {id: "minecraft:shrt", weight: 20, dx: -1, dy: -1, wide: 5, tall: 5, deep: 5},
	holdRoom:           {id: "minecraft:shrc", weight: 10, most: 6, dx: -4, dy: -1, wide: 11, tall: 7, deep: 11},
	holdStraightStairs: {id: "minecraft:shssd", weight: 5, most: 5, dx: -1, dy: -7, wide: 5, tall: 11, deep: 8},
	holdStairs:         {id: "minecraft:shsd", weight: 5, most: 5, dx: -1, dy: -7, wide: 5, tall: 11, deep: 5},
	holdFive:           {id: "minecraft:sh5c", weight: 5, most: 4, dx: -4, dy: -3, wide: 10, tall: 9, deep: 11},
	holdChest:          {id: "minecraft:shcc", weight: 5, most: 4, dx: -1, dy: -1, wide: 5, tall: 5, deep: 7},
	holdLibrary:        {id: "minecraft:shli", weight: 10, most: 2, dx: -4, dy: -1, wide: 14, tall: 11, deep: 15, least: 5},
	holdPortal:         {id: "minecraft:shpr", weight: 20, most: 1, dx: -4, dy: -1, wide: 11, tall: 8, deep: 16, least: 6},
}

// quota is a kind of piece with how many there are already.
type quota struct {
	*plan
	kind int
	n    int32
}

// quotas are the kinds that may still come, and the last one that did.
type quotas struct {
	left []*quota
	last *quota
}

func newQuotas(plans []plan, from int) *quotas {
	q := &quotas{}
	for i := range plans {
		q.left = append(q.left, &quota{plan: &plans[i], kind: from + i})
	}
	return q
}

// total returns the sum of the weights, or 0 when nothing with a limit is left.
func (q *quotas) total() (sum int32) {
	some := false
	for _, k := range q.left {
		some = some || k.most > 0 && k.n < k.most
		sum += k.weight
	}
	if !some {
		return 0
	}
	return sum
}

// choose draws kinds until one can be put to the door.
func (q *quotas) choose(r random.Source, sum, depth int32, last **quota, put func(kind int) *hall) *hall {
	for range 5 {
		k := r.IntN(sum)
		for i, one := range q.left {
			if k -= one.weight; k >= 0 {
				continue
			}
			if one.most > 0 && one.n >= one.most || depth < one.least || one == *last && !one.inRow {
				break
			}
			if h := put(one.kind); h != nil {
				one.n++
				*last = one
				if one.most > 0 && one.n >= one.most {
					q.left = append(q.left[:i:i], q.left[i+1:]...)
				}
				return h
			}
		}
	}
	return nil
}

type hold struct {
	maze
	quotas
	five   bool // the next piece is a crossing with five ways
	portal bool
	wait   []*hall
}

func (d stronghold) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.corner(0), func() []Piece {
		for i := int64(0); ; i++ {
			s.r.SetLargeFeatureSeed(s.seed+i, s.x, s.z)
			h := &hold{maze: maze{r: s.r}, quotas: *newQuotas(holdPlans[:], 0)}
			x, z := s.x<<4+2, s.z<<4+2
			first := &hall{id: "minecraft:shstart", kind: holdStairs, box: Box{x, 64, z, x + 4, 74, z + 4}, facing: side(s.r), more: []field{{"EntryDoor", "OPENING"}, {"Source", int8(1)}}}
			h.made = append(h.made, first)
			h.five = true
			h.leave(first)
			for len(h.wait) > 0 {
				k := s.r.IntN(int32(len(h.wait)))
				next := h.wait[k]
				h.wait = append(h.wait[:k], h.wait[k+1:]...)
				h.leave(next)
			}
			up := h.below(s, 10)
			if h.portal {
				h.pieces(up)
				return dress(d.shapes, h.made, "silverfish")
			}
		}
	}, true
}

// go on through a door.
func (h *hold) add(p *hall, way int, along, up int32) {
	x, y, z, to := p.door(way, along, up)
	if p.depth > 50 || h.far(x, z, 112) {
		return
	}
	n := h.next(x, y, z, to, p.depth+1)
	if n == nil {
		return
	}
	n.depth, n.facing = p.depth+1, to
	h.made = append(h.made, n)
	h.wait = append(h.wait, n)
}

func (h *hold) next(x, y, z int32, to geom.Face, depth int32) *hall {
	sum := h.total()
	if sum == 0 {
		return nil
	}
	put := func(kind int) *hall { return h.put(kind, x, y, z, to) }
	if h.five {
		h.five = false
		if n := put(holdFive); n != nil {
			return n
		}
	}
	if n := h.choose(h.r, sum, depth, &h.last, put); n != nil {
		return n
	}
	// A short corridor closes the gap to what is in the way.
	hit := h.hit(ahead(x, y, z, -1, -1, 5, 5, 4, to))
	if hit == nil || hit.box.Y0 != y-1 || y-1 <= 1 {
		return nil
	}
	for n := int32(2); n >= 1; n-- {
		if !hit.box.meets(ahead(x, y, z, -1, -1, 5, 5, n, to)) {
			return &hall{id: "minecraft:shfc", kind: holdFiller, box: ahead(x, y, z, -1, -1, 5, 5, n+1, to), more: []field{{"EntryDoor", "OPENING"}, {"Steps", n + 1}}}
		}
	}
	return nil
}

func (h *hold) put(kind int, x, y, z int32, to geom.Face) *hall {
	r, p := h.r, &holdPlans[kind]
	b := ahead(x, y, z, p.dx, p.dy, p.wide, p.tall, p.deep, to)
	fits := b.Y0 > 10 && h.free(b)
	if !fits && kind == holdLibrary {
		b.Y1 = b.Y0 + 5
		fits = b.Y0 > 10 && h.free(b)
	}
	if !fits {
		return nil
	}
	n := &hall{id: p.id, kind: kind, box: b}
	door := "OPENING"
	if kind != holdPortal {
		door = [5]string{"OPENING", "OPENING", "WOOD_DOOR", "GRATES", "IRON_DOOR"}[r.IntN(5)]
	}
	add := func(name string, v any) { n.more = append(n.more, field{name, v}) }
	add("EntryDoor", door)
	switch kind {
	case holdStraight:
		add("Left", flag(r.IntN(2) == 0))
		add("Right", flag(r.IntN(2) == 0))
	case holdRoom:
		add("Type", r.IntN(5))
	case holdStairs:
		add("Source", int8(0))
	case holdFive:
		add("leftLow", flag(r.Bool()))
		add("leftHigh", flag(r.Bool()))
		add("rightLow", flag(r.Bool()))
		add("rightHigh", flag(r.IntN(3) > 0))
	case holdChest:
		add("Chest", int8(0))
	case holdLibrary:
		add("Tall", flag(b.tall() > 6))
	case holdPortal:
		add("Mob", int8(0))
	}
	return n
}

// has reports whether a flag of a piece is set.
func (h *hall) has(name string) bool {
	for _, f := range h.more {
		if f.name == name {
			return f.value == int8(1)
		}
	}
	return false
}

func (h *hold) leave(p *hall) {
	north := p.facing == geom.North || p.facing == geom.West
	switch p.kind {
	case holdStraight:
		h.add(p, straight, 1, 1)
		if p.has("Left") {
			h.add(p, leftward, 2, 1)
		}
		if p.has("Right") {
			h.add(p, rightward, 2, 1)
		}
	case holdPrison, holdStraightStairs, holdStairs, holdChest:
		h.add(p, straight, 1, 1)
	case holdLeft, holdRight:
		way := rightward
		if (p.facing == geom.North || p.facing == geom.East) == (p.kind == holdLeft) {
			way = leftward
		}
		h.add(p, way, 1, 1)
	case holdRoom:
		h.add(p, straight, 4, 1)
		h.add(p, leftward, 4, 1)
		h.add(p, rightward, 4, 1)
	case holdFive:
		low, high := int32(3), int32(5)
		if north {
			low, high = high, low
		}
		h.add(p, straight, 5, 1)
		for _, e := range []struct {
			name      string
			way       int
			along, up int32
		}{{"leftLow", leftward, 1, low}, {"leftHigh", leftward, 7, high}, {"rightLow", rightward, 1, low}, {"rightHigh", rightward, 7, high}} {
			if p.has(e.name) {
				h.add(p, e.way, e.along, e.up)
			}
		}
	case holdPortal:
		h.portal = true
	}
}
