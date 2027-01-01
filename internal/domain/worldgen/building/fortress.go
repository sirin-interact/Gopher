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

// fortress has bridges, which grow from a crossing, and castles behind their entries.
type fortress struct{ shapes map[string][]*shape }

// The pieces of the bridges and of the castles, in the order in which the number below the sum of their weights goes through them.
var (
	bridgeKinds = [...]mazeKind{
		{id: "minecraft:nebs", weight: 30, wide: 5, tall: 10, long: 19, again: true},
		{id: "minecraft:nebcr", weight: 10, most: 4, wide: 19, tall: 10, long: 19, before: 7},
		{id: "minecraft:nerc", weight: 10, most: 4, wide: 7, tall: 9, long: 7, before: 1, down: -3},
		{id: "minecraft:nesr", weight: 10, most: 3, wide: 7, tall: 11, long: 7, before: 1, down: -3},
		{id: "minecraft:nemt", weight: 5, most: 2, wide: 7, tall: 8, long: 9, before: 1, down: -3},
		{id: "minecraft:nece", weight: 5, most: 1, wide: 13, tall: 14, long: 13, before: 4},
	}
	castleKinds = [...]mazeKind{
		{id: "minecraft:nesc", weight: 25, wide: 5, tall: 7, long: 5, again: true},
		{id: "minecraft:nescsc", weight: 15, most: 5, wide: 5, tall: 7, long: 5},
		{id: "minecraft:nescrt", weight: 5, most: 10, wide: 5, tall: 7, long: 5},
		{id: "minecraft:nesclt", weight: 5, most: 10, wide: 5, tall: 7, long: 5},
		{id: "minecraft:neccs", weight: 10, most: 3, wide: 5, tall: 14, long: 10, down: 7, again: true},
		{id: "minecraft:nectb", weight: 7, most: 2, wide: 9, tall: 7, long: 9, before: 2},
		{id: "minecraft:necsr", weight: 5, most: 2, wide: 13, tall: 14, long: 13, before: 4, down: 3},
	}
)

var bridgeSpan, castleSpan = reachOf(bridgeKinds[:]), reachOf(castleKinds[:])

// fort is a fortress that grows.
type fort struct {
	maze
	bridges [len(bridgeKinds)]mazeKind
	castles [len(castleKinds)]mazeKind
}

func (d fortress) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	// not measured: where its biome counts, as all biomes of the nether have fortresses.
	return geom.BlockPos{X: s.x << 4, Y: 64, Z: s.z << 4}, func() []Piece {
		f := &fort{maze: maze{r: s.r, lowest: -1 << 20, deepest: 29}, bridges: bridgeKinds, castles: castleKinds}
		x, z := s.x<<4+2, s.z<<4+2
		f.keep(&hall{id: "minecraft:nebcr", box: Box{x, 0, z, x + 18, 9, z + 18}, facing: wayFaces[anyWay(s.r)]})
		f.leave(f.made[0])
		f.waiting = append(f.waiting[:0], f.waiting[1:]...) // the first has been left already
		f.grow(f.leave)
		f.lift(48, 69)
		return dress(d.shapes, f.made, "blaze")
	}, true
}

// leave goes on from a piece. Thrones and ends have no other way out.
func (f *fort) leave(p *hall) {
	on := func(side int, off, up int32, castle bool) { f.next(p.door(side, off, up), p.depth, castle) }
	switch p.id {
	case "minecraft:nebs":
		on(onward, 0, 0, false)
	case "minecraft:nebcr":
		on(onward, 7, 0, false)
		on(smaller, 7, 0, false)
		on(larger, 7, 0, false)
	case "minecraft:nerc":
		on(onward, 1, -3, false)
		on(smaller, 1, -3, false)
		on(larger, 1, -3, false)
	case "minecraft:nesr":
		on(larger, 1, 3, false)
	case "minecraft:nece":
		on(onward, 4, 3, true)
	case "minecraft:nesc", "minecraft:neccs":
		on(onward, 0, 0, true)
	case "minecraft:nescsc":
		on(onward, 0, 0, true)
		on(smaller, 0, 0, true)
		on(larger, 0, 0, true)
	case "minecraft:nescrt":
		on(larger, 0, 0, true)
	case "minecraft:nesclt":
		on(smaller, 0, 0, true)
	case "minecraft:necsr":
		on(onward, 4, 3, true)
		on(onward, 4, 11, true)
	case "minecraft:nectb": // one way out in eight leads back to a bridge, three blocks lower
		for side := smaller; side <= larger; side++ {
			if f.r.IntN(8) > 0 {
				on(side, 0, 0, true)
			} else {
				on(side, 0, -3, false)
			}
		}
	}
}

func (f *fort) next(d doorway, depth int32, castle bool) {
	list, reach := f.bridges[:], &bridgeSpan
	if castle {
		list, reach = f.castles[:], &castleSpan
	}
	f.look(d, reach)
	far := f.far(d)
	if !far {
		if p := f.choose(list, d, depth); p != nil {
			if p.id == "minecraft:nesclt" || p.id == "minecraft:nescrt" {
				p.more = []field{{"Chest", oneIn(f.r, 3)}}
			} else if p.id == "minecraft:nemt" {
				p.more = []field{{"Mob", int8(0)}}
			}
			f.keep(p)
			return
		}
	}
	// Otherwise the bridge ends here. Too far away nothing comes, but the number of the end is drawn all the same.
	if castle {
		d.y -= 3
	}
	if b := bore(d.x, d.y, d.z, d.way, 0, 5, 10, 8); f.clear(b) {
		if seed := f.r.Int(); !far {
			f.keep(&hall{id: "minecraft:nebef", box: b, facing: wayFaces[d.way], depth: depth + 1, more: []field{{"Seed", seed}}})
		}
	}
}
