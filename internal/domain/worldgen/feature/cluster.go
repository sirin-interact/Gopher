package feature

// Measured with src/measure/clu2.py to clu6.py, clumean.py, clulow.py and clusim3.py of the oracle: plain clusters on floors, in halls with
// ceilings of many heights and in low ones, and worlds in which one value at a time was another. Clusters that only hang: lich_i1.py to
// lich_i8.py with 18,600 in ice full of holes, among lumps of water and lava, with and without water allowed.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["speleothem_cluster"] = (*Book).spikeCluster }

// spikeCluster covers a floor and the ceiling above it with rock, spikes and pools, more of them in the middle than at the edge.
type spikeCluster struct {
	speleothem
	height, radius, layers    ints
	density, wetness          floats
	search, apart, near, edge int32
	spread, atEdge            float32
	bed                       *Set // what may lie beside a pool and below it
	pool                      State
	lava                      *Set
	dry                       bool    // water is no open place but ends the room, and nothing hangs from it
	free                      *Set    // what a column is free of blocks in: open places, without water if it is dry
	hanging                   bool    // without anything on the floor, and nothing at all where there is no ceiling
	first                     []State // what the block at the foot of a spike is instead, by state, or nil
}

func (b *Book) spikeCluster(o *object) (Feature, error) {
	s, err := b.spikes(o)
	o.fail(err)
	c := &spikeCluster{
		height: o.sizes("height"), radius: o.sizes("radius"), layers: o.sizes("speleothem_block_layer_thickness"),
		density: o.floats("density"), wetness: o.floats("wetness"),
		search: o.integer("floor_to_ceiling_search_range"), apart: o.integer("max_stalagmite_stalactite_height_diff"),
		near: o.integer("max_distance_from_center_affecting_height_bias"), edge: o.integer("max_distance_from_edge_affecting_chance_of_speleothem"),
		spread: float32(o.integer("height_deviation")), atEdge: float32(o.number("chance_of_speleothem_at_max_distance_from_center")),
	}
	if o.has("placement_options") {
		c.options(b, o)
	}
	if o.err != nil {
		return nil, o.end()
	}
	c.speleothem = *s
	c.free = c.open
	if c.dry {
		c.free = b.merge(c.open, c.water, func(p, q uint64) uint64 { return p &^ q })
	}
	c.bed = b.merge(b.Tag("minecraft:base_stone_overworld"), b.springs(), func(p, q uint64) uint64 { return p | q })
	c.pool, err = b.Parse("minecraft:water")
	o.fail(err)
	c.lava, err = b.Named("lava")
	o.fail(err)
	return c, o.end()
}

// options reads what icicles have on their own.
func (c *spikeCluster) options(b *Book, o *object) {
	p := open(o.raw("placement_options"), "")
	c.dry = !p.flag("allow_water_placement")
	switch mode := p.text("placement_mode"); mode {
	case "ceiling_only":
		c.hanging = true
	default:
		p.fail(fmt.Errorf("placement_mode %q: %w", mode, ErrUnsupported))
	}
	switch how := p.text("base_block_transformer"); how {
	case "set_attached":
		c.first = make([]State, len(b.Data.States))
		for i := range c.first {
			c.first[i] = b.With(State(i), "attached", "true")
		}
	default:
		p.fail(fmt.Errorf("base_block_transformer %q: %w", how, ErrUnsupported))
	}
	o.fail(p.end())
}

func (c *spikeCluster) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !c.open.Has(a.Get(x, y, z)) {
		return false
	}
	height := c.height.draw(r)
	wetness, density := c.wetness.draw(r), c.density.draw(r)
	wide, deep := c.radius.draw(r), c.radius.draw(r)
	for dx := -wide; dx <= wide; dx++ {
		for dz := -deep; dz <= deep; dz++ {
			edge := min(wide-max(dx, -dx), deep-max(dz, -dz))
			chance := min(max(c.atEdge+(1-c.atEdge)*float32(edge)/float32(c.edge), c.atEdge), 1)
			c.column(a, r, x+dx, y, z+dz, max(dx, -dx)+max(dz, -dz), height, wetness, density, chance)
		}
	}
	return true
}

// column fills one column of a cluster, whose distance from the middle is away.
func (c *spikeCluster) column(a *Area, r random.Source, x, y, z, away, height int32, wetness, density, chance float32) {
	if !c.free.Has(a.Get(x, y, z)) {
		return
	}
	floor, below := c.end(a, x, y, z, -1)
	ceiling, above := c.end(a, x, y, z, 1)
	if !above && (!below || c.hanging) {
		return
	}
	under, over := a.Get(x, floor, z), a.Get(x, ceiling, z)
	if c.dry && above && c.water.Has(over) {
		return
	}
	// Lava ends the room as rock does, but nothing grows on it.
	firmBelow, firmAbove := below && !c.lava.Has(under), above && !c.lava.Has(over)
	// A pool takes the place of the floor, and what stands there stands in it. The number is drawn even where there can be none.
	if r.Float() < wetness && below && !c.hanging && c.holdsWater(a, x, floor, z) {
		a.Set(x, floor, z, c.pool)
		floor--
	}
	room, tallest := ceiling-floor-1, height
	switch {
	case !below || !above:
	case !c.hanging:
		tallest = min(height, room+1)
	case !c.water.Has(under): // water below cuts an icicle, but does not make it grow less
		tallest = min(height, room)
	}
	hangs, stands := int32(0), int32(0)
	if r.Double() < float64(chance) && firmAbove {
		c.cover(a, x, ceiling, z, 1, c.layers.draw(r))
		hangs = c.grown(r, tallest, away, density)
	}
	if r.Double() < float64(chance) && firmBelow && !c.hanging {
		c.cover(a, x, floor, z, -1, c.layers.draw(r))
		if above {
			stands = max(0, hangs+random.Between(r, -c.apart, c.apart))
		} else {
			stands = c.grown(r, tallest, away, density)
		}
	}
	if c.hanging {
		if below { // nothing there takes part, and no number is drawn for it
			hangs = min(hangs, room)
		}
	} else if below && above && hangs+stands > room {
		stands = random.Between(r, max(room-hangs, 0), min(stands, room))
		hangs = room - stands
	}
	meet := r.Bool() && hangs > 0 && stands > 0 && hangs+stands == room
	c.row(a, x, ceiling-1, z, -1, hangs, meet)
	c.row(a, x, floor+1, z, 1, stands, meet)
}

// end goes up or down through what is free and returns where it ends, if that is near enough.
func (c *spikeCluster) end(a *Area, x, y, z, step int32) (int32, bool) {
	for n := int32(1); n < c.search; n++ {
		if y += step; !c.free.Has(a.Get(x, y, z)) {
			return y, true
		}
	}
	return y, false
}

// grown draws the height of a spike that looks at no other.
func (c *spikeCluster) grown(r random.Source, tallest, away int32, density float32) int32 {
	if r.Float() >= density {
		return 0
	}
	mean := float32(tallest) / 2 * (1 - float32(min(away, c.near))/float32(c.near))
	return int32(min(max(mean+float32(r.Gaussian())*c.spread, 0), float32(tallest)))
}

// holdsWater says whether a pool may take a place: where there is neither rock of its own kind nor a pool above, and that is closed all
// around.
func (c *spikeCluster) holdsWater(a *Area, x, y, z int32) bool {
	if a.Block(a.Get(x, y, z)) == a.Block(c.rock) || c.water.Has(a.Get(x, y+1, z)) || !c.bed.Has(a.Get(x, y-1, z)) {
		return false
	}
	for _, d := range compass {
		if !c.bed.Has(a.Get(x+d[0], y, z+d[1])) {
			return false
		}
	}
	return true
}

// cover turns some layers into rock, up to the first block that does not give way.
func (c *spikeCluster) cover(a *Area, x, y, z, step, layers int32) {
	for range layers {
		if !c.turns.Has(a.Get(x, y, z)) {
			return
		}
		a.Set(x, y, z, c.rock)
		y += step
	}
}

// row puts a spike of some blocks, of which the first one is at y, when there is rock of its kind to hold it.
func (c *spikeCluster) row(a *Area, x, y, z, step, length int32, meet bool) {
	if !c.holds.Has(a.Get(x, y-step, z)) {
		return
	}
	way := 0
	if step > 0 {
		way = 1
	}
	for i := range length {
		c.put(a, x, y+i*step, z, way, formOf(i, length, meet))
	}
	if c.first != nil && length > 0 {
		a.Set(x, y, z, c.first[a.Get(x, y, z)])
	}
}

// formOf is the form of a block of a row, counted from its foot.
func formOf(i, length int32, meet bool) int {
	switch {
	case i == length-1 && meet:
		return spikeMerged
	case i == length-1:
		return spikeTip
	case i == length-2:
		return spikeFrustum
	case i == 0:
		return spikeBase
	}
	return spikeMiddle
}
