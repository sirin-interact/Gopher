package flora

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// stand grows the roots below a trunk that begins lift blocks above the foot g.at. It is false when the tree cannot stand.
func (g *growth) stand(x *stilts, lift int32) ([]geom.BlockPos, bool) {
	for y := range lift {
		if !g.lets(x, block.Add(g.at, 0, y, 0)) {
			return nil, false
		}
	}
	trunk := block.Add(g.at, 0, lift, 0)
	places := []geom.BlockPos{block.Add(trunk, 0, -1, 0)}
	for _, side := range block.Sides {
		leg, ok := g.leg(x, trunk, side)
		if !ok {
			return nil, false
		}
		places = append(places, leg...)
	}
	return slices.DeleteFunc(places, func(p geom.BlockPos) bool { return !g.root(x, p) }), true
}

// leg lists the roots of one side. A place counts once for each way that reaches it.
func (g *growth) leg(x *stilts, trunk geom.BlockPos, side geom.Face) (places []geom.BlockPos, ok bool) {
	type tip struct{ out, down, steps int32 }
	place := func(t tip) geom.BlockPos { return block.Add(block.Far(trunk, side, t.out), 0, -t.down, 0) }
	reached := int32(0)
	for tips := []tip{{1, 0, 1}}; len(tips) > 0; {
		t := tips[len(tips)-1]
		tips = tips[:len(tips)-1]
		if reached++; reached > x.longest+1 || t.steps > x.longest {
			return nil, false
		}
		if p := place(t); !slices.Contains(places, p) {
			places = append(places, p)
		}
		next := []tip{{t.out, t.down + 1, t.steps + 1}}
		switch far := t.out + t.down; {
		case far > x.widest:
		case far <= x.widest-3:
			if g.chance((1 - x.skew) / 2) {
				next[0] = tip{t.out + 1, t.down, t.steps + 1}
			}
		case g.chance(x.skew):
			next = append(next, tip{t.out + 1, t.down + 1, t.steps + 1})
		}
		for _, n := range next {
			if g.lets(x, place(n)) {
				tips = append(tips, n)
			}
		}
	}
	return places, true
}

// lets reports whether roots grow through a place.
func (g *growth) lets(x *stilts, p geom.BlockPos) bool {
	s, ok := g.get(p)
	return ok && (g.fits(p) || g.table.In(s, x.through))
}

// root puts a root in a place that lets it.
func (g *growth) root(x *stilts, p geom.BlockPos) bool {
	if !g.lets(x, p) {
		return false
	}
	s := x.root
	if there, _ := g.get(p); g.table.In(there, x.mud) {
		s = x.muddy
	} else if g.table.Liquid(there) == block.Water {
		s = g.table.Put(s, block.Waterlogged, true)
	}
	g.put(p, s)
	return true
}
