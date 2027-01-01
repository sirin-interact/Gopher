package feature

// Measured with src/measure/n_col2.py to n_col4.py of the oracle: 2480 columns in a world of holes, in six directions, with four kinds of layers
// and six rules for the places, and 1192 with marks after them. One of 144 readings fits all of them, the next one 2421.
// not measured: a column that leaves the nine chunks.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["block_column"] = (*Book).column }

// column is a row of blocks in one direction, made of layers such as the stem and the head of a plant.
type column struct {
	free   predicate
	step   [3]int32
	layers []columnLayer
	tip    bool // where there is no room for all, the blocks at the foot are left out, otherwise those at the end
}

type columnLayer struct {
	height ints
	of     provider
}

// side takes a field with one of the six directions.
func (o *object) side(name string) [3]int32 {
	text := o.text(name)
	way, ok := sideOf[text]
	if !ok {
		o.fail(fmt.Errorf("%s: the direction %q: %w", o.kind, text, ErrUnsupported))
	}
	return way
}

func (b *Book) column(o *object) (Feature, error) {
	c := &column{free: b.predicateOf(o, "allowed_placement", nil), tip: o.flag("prioritize_tip"), step: o.side("direction")}
	for _, raw := range o.list("layers") {
		l := open(raw, "")
		c.layers = append(c.layers, columnLayer{l.ints("height"), b.providerOf(l, "provider")})
		o.fail(l.end())
	}
	return c, o.end()
}

func (c *column) Place(a *Area, r random.Source, x, y, z int32) bool {
	var few [4]int32 // as the game has no more than two layers
	heights, all := few[:0], int32(0)
	for i := range c.layers {
		h := c.layers[i].height.draw(r)
		heights = append(heights, h)
		all += h
	}
	if all == 0 {
		return false
	}
	// The place itself is taken whatever is there. Behind the last block there has to be a free one too.
	dx, dy, dz, room := c.step[0], c.step[1], c.step[2], int32(0)
	for room < all && c.free.test(a, x+dx*(room+1), y+dy*(room+1), z+dz*(room+1)) {
		room++
	}
	first := int32(0) // of the blocks that there is room for
	if c.tip {
		first = all - room
	}
	layer, end := -1, int32(0)
	for n := first; n < first+room; n++ {
		for n >= end {
			layer++
			end += heights[layer]
		}
		if s, ok := c.layers[layer].of.at(a, r, x, y, z); ok {
			a.Set(x, y, z, s)
		}
		x, y, z = x+dx, y+dy, z+dz
	}
	return true
}
