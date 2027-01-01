package building

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func init() {
	layouts["stronghold"] = func(p *Planner, _ json.RawMessage) (layout, error) {
		shapes, err := p.draw("stronghold")
		return stronghold{shapes}, err
	}
}

// stronghold begins with stairs and a crossing behind them, and always has one portal room.
type stronghold struct{ shapes map[string][]*shape }

// holdKinds are the pieces in the order in which the number below the sum of their weights goes through them.
var holdKinds = [...]mazeKind{
	{id: "minecraft:shs", weight: 40, wide: 5, tall: 5, long: 7},
	{id: "minecraft:shph", weight: 5, most: 5, wide: 9, tall: 5, long: 11},
	{id: "minecraft:shlt", weight: 20, wide: 5, tall: 5, long: 5},
	{id: "minecraft:shrt", weight: 20, wide: 5, tall: 5, long: 5},
	{id: "minecraft:shrc", weight: 10, most: 6, wide: 11, tall: 7, long: 11, before: 3},
	{id: "minecraft:shssd", weight: 5, most: 5, wide: 5, tall: 11, long: 8, down: 6},
	{id: "minecraft:shsd", weight: 5, most: 5, wide: 5, tall: 11, long: 5, down: 6},
	{id: "minecraft:sh5c", weight: 5, most: 5, wide: 10, tall: 9, long: 11, before: 3, down: 2},
	{id: "minecraft:shcc", weight: 5, most: 4, wide: 5, tall: 5, long: 7},
	{id: "minecraft:shli", weight: 10, most: 2, wide: 14, tall: 11, long: 15, before: 3, low: 6, from: 4},
	{id: "minecraft:shpr", weight: 20, most: 1, wide: 11, tall: 8, long: 16, before: 3, from: 5},
}

const holdFork = 7 // the crossing in holdKinds

var holdSpan = reachOf(holdKinds[:])

// hold is a stronghold that grows.
type hold struct {
	maze
	kinds [len(holdKinds)]mazeKind
}

func (d stronghold) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	// not measured: where its biome counts, as all biomes of the overworld have strongholds.
	return geom.BlockPos{X: s.x << 4, Z: s.z << 4}, func() []Piece {
		for again := int64(0); ; again++ { // until there is a portal room, with the seed of the next world
			if again > 0 {
				s.r.SetLargeFeatureSeed(s.seed+again, s.x, s.z)
			}
			h := &hold{maze: maze{r: s.r, lowest: -53, deepest: 50}, kinds: holdKinds}
			h.begin(s.x<<4+2, s.z<<4+2)
			if h.kinds[len(h.kinds)-1].used > 0 {
				h.lift(s.Bottom+2, s.SeaLevel-11)
				return dress(d.shapes, h.made, "silverfish")
			}
		}
	}, true
}

func (h *hold) begin(x, z int32) {
	first := &hall{id: "minecraft:shstart", box: Box{x, 0, z, x + 4, 10, z + 4}, facing: wayFaces[anyWay(h.r)], more: []field{{"EntryDoor", "OPENING"}, {"Source", int8(1)}}}
	h.keep(first)
	h.waiting = h.waiting[:0]
	fork, d := &h.kinds[holdFork], first.door(onward, 0, 0)
	fork.used++
	h.settle(&hall{id: fork.id, box: fork.box(d), facing: first.facing, depth: 1, kind: fork})
	h.grow(h.leave)
}

// settle draws the numbers of a piece itself and keeps it.
func (h *hold) settle(p *hall) {
	r, entry := h.r, "OPENING"
	p.more = make([]field, 0, 5)
	if p.id != "minecraft:shpr" {
		entry = [5]string{"OPENING", "OPENING", "WOOD_DOOR", "GRATES", "IRON_DOOR"}[r.IntN(5)]
		p.more = append(p.more, field{"EntryDoor", entry})
	} else {
		p.more = append(p.more, field{"EntryDoor", entry}, field{"Mob", int8(0)})
	}
	switch p.id {
	case "minecraft:shs":
		p.more = append(p.more, field{"Left", oneIn(r, 2)}, field{"Right", oneIn(r, 2)})
	case "minecraft:sh5c":
		p.more = append(p.more, field{"leftLow", 1 - oneIn(r, 2)}, field{"leftHigh", 1 - oneIn(r, 2)}, field{"rightLow", 1 - oneIn(r, 2)}, field{"rightHigh", 1 - oneIn(r, 3)})
	case "minecraft:shrc":
		p.more = append(p.more, field{"Type", r.IntN(5)})
	case "minecraft:shsd":
		p.more = append(p.more, field{"Source", int8(0)})
	case "minecraft:shcc":
		p.more = append(p.more, field{"Chest", int8(0)})
	case "minecraft:shli":
		tall := int8(0)
		if p.box.tall() == p.kind.tall {
			tall = 1
		}
		p.more = append(p.more, field{"Tall", tall})
	}
	h.keep(p)
}

// leave goes on from a piece. Rooms, libraries and fillers have no other way out.
func (h *hold) leave(p *hall) {
	on := func(side int, off, up int32) { h.next(p.door(side, off, up), p.depth) }
	switch p.id {
	case "minecraft:shs":
		on(onward, 0, 0)
		if p.has("Left") {
			on(smaller, 1, 0)
		}
		if p.has("Right") {
			on(larger, 1, 0)
		}
	case "minecraft:shlt", "minecraft:shrt": // to the left and to the right of someone who walks through
		left := p.facing == geom.North || p.facing == geom.East // where the left side is that of the smaller coordinate
		if left == (p.id == "minecraft:shlt") {
			on(smaller, 0, 0)
		} else {
			on(larger, 0, 0)
		}
	case "minecraft:shph", "minecraft:shssd", "minecraft:shsd", "minecraft:shcc":
		on(onward, 0, 0)
	case "minecraft:shrc":
		on(onward, 3, 0)
		on(smaller, 3, 0)
		on(larger, 3, 0)
	case "minecraft:sh5c":
		on(onward, 4, 0)
		low, high := [2]int32{0, 2}, [2]int32{6, 4} // along and up
		if p.facing == geom.North || p.facing == geom.West {
			low, high = high, low
		}
		for _, e := range [4]struct {
			name string
			side int
			at   [2]int32
		}{{"leftLow", smaller, low}, {"leftHigh", smaller, high}, {"rightLow", larger, low}, {"rightHigh", larger, high}} {
			if p.has(e.name) {
				on(e.side, e.at[0], e.at[1])
			}
		}
	}
}

func (h *hold) next(d doorway, depth int32) {
	if depth > h.deepest || h.far(d) {
		return
	}
	h.look(d, &holdSpan)
	if p := h.choose(h.kinds[:], d, depth); p != nil {
		h.settle(p)
	} else if h.kindsLeft() {
		h.fill(d, depth)
	}
}

// kindsLeft reports whether any kind with a limit may still come. When none may, no filler comes either.
func (h *hold) kindsLeft() bool {
	for i := range h.kinds {
		if k := &h.kinds[i]; k.most > 0 && k.left() {
			return true
		}
	}
	return false
}

// fill closes the gap to a piece that stands in the way on the same floor, three blocks away at most. Of several it is the one that came
// first, and not the nearest.
func (h *hold) fill(d doorway, depth int32) {
	probe := bore(d.x, d.y, d.z, d.way, 0, 5, 5, 4)
	for i := range h.near {
		b := &h.near[i]
		if !b.meets(probe) {
			continue
		}
		if b.Y0 != d.y {
			return
		}
		for long := int32(2); long > 0; long-- {
			if !b.meets(bore(d.x, d.y, d.z, d.way, 0, 5, 5, long)) {
				h.keep(&hall{id: "minecraft:shfc", box: bore(d.x, d.y, d.z, d.way, 0, 5, 5, long+1), facing: wayFaces[d.way], depth: depth + 1,
					more: []field{{"EntryDoor", "OPENING"}, {"Steps", long + 1}}})
				return
			}
		}
		return
	}
}
