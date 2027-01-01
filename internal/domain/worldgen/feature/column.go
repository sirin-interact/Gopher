package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the procedure.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["block_column"] = (*Book).column }

// column puts blocks in a line, layer after layer, as far as there is room.
type column struct {
	layers  []columnLayer
	dx, dy  int32
	dz      int32
	allowed predicate
	tip     bool // when the room is short the first layers get shorter and not the last ones
}

type columnLayer struct {
	height ints
	of     provider
}

func (b *Book) column(o *object) (Feature, error) {
	c := &column{allowed: b.predicateOf(o, "allowed_placement", nil), tip: o.flag("prioritize_tip")}
	for _, raw := range o.list("layers") {
		l := open(raw, "")
		c.layers = append(c.layers, columnLayer{l.ints("height"), b.providerOf(l, "provider")})
		o.fail(l.end())
	}
	way, ok := sideOf[o.text("direction")]
	if !ok {
		o.fail(o.unknown("direction"))
	}
	c.dx, c.dy, c.dz = way[0], way[1], way[2]
	return c, o.end()
}

func (c *column) Place(a *Area, r random.Source, x, y, z int32) bool {
	var few [8]int32
	heights, total := few[:0], int32(0)
	for i := range c.layers {
		h := c.layers[i].height.draw(r)
		heights, total = append(heights, h), total+h
	}
	if total == 0 {
		return false
	}
	room := int32(0)
	for room < total && c.allowed.test(a, x+c.dx*(room+1), y+c.dy*(room+1), z+c.dz*(room+1)) {
		room++
	}
	for left, i := total-room, 0; left > 0 && i < len(heights); i++ {
		k := i
		if !c.tip {
			k = len(heights) - 1 - i
		}
		less := min(left, heights[k])
		heights[k], left = heights[k]-less, left-less
	}
	for i := range c.layers {
		for range heights[i] {
			if s, ok := c.layers[i].of.at(a, r, x, y, z); ok {
				a.Set(x, y, z, s)
			}
			x, y, z = x+c.dx, y+c.dy, z+c.dz
		}
	}
	return true
}
