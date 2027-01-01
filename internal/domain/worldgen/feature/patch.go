package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["vegetation_patch"] = (*Book).patch
	kinds["waterlogged_vegetation_patch"] = (*Book).patch
}

// patch is other ground around a place, on the floor or at the ceiling, with plants on it.
type patch struct {
	replace       *Set
	ground        provider
	plant         Feature
	ceiling       bool
	depth, radius ints
	deeper        float32 // chance of one more block below
	edge          float32 // chance of each place at the rim
	plants        float32
	vertical      int32
	pool          State   // water in the ground where nothing flows out, or 0
	watered       []State // what stands in it, by state, or 0 for the same
}

func (b *Book) patch(o *object) (Feature, error) {
	p := &patch{ground: b.providerOf(o, "ground_state"), depth: o.ints("depth"), radius: o.ints("xz_radius"), deeper: float32(o.number("extra_bottom_block_chance")),
		edge: float32(o.number("extra_edge_column_chance")), plants: float32(o.number("vegetation_chance")), vertical: o.integer("vertical_range")}
	switch s := o.text("surface"); s {
	case "floor":
	case "ceiling":
		p.ceiling = true
	default:
		o.fail(o.unknown("surface " + s))
	}
	var err error
	p.replace, err = b.NamedIn(o.raw("replaceable"))
	o.fail(err)
	p.plant, err = b.Placed(o.raw("vegetation_feature"))
	o.fail(err)
	if o.kind == "waterlogged_vegetation_patch" {
		p.pool, err = b.Parse("minecraft:water[level=0]")
		o.fail(err)
		if o.err == nil {
			p.watered = b.waterlogged()[1]
		}
	}
	return p, o.end()
}

func (p *patch) Place(a *Area, r random.Source, x, y, z int32) bool {
	g := &a.grown
	g.patch = g.patch[:0]
	wide, deep := p.radius.draw(r)+1, p.radius.draw(r)+1
	up, ahead, side := int32(1), int32(-1), geom.Down // the way out of the ground and into it
	if p.ceiling {
		up, ahead, side = -1, 1, geom.Up
	}
	for dx := -wide; dx <= wide; dx++ {
		for dz := -deep; dz <= deep; dz++ {
			rimX, rimZ := dx == -wide || dx == wide, dz == -deep || dz == deep
			if rimX && rimZ || (rimX || rimZ) && r.Float() > p.edge {
				continue
			}
			h := y
			for k := int32(0); k < p.vertical && a.IsAir(a.Get(x+dx, h, z+dz)); k++ {
				h += ahead
			}
			for k := int32(0); k < p.vertical && !a.IsAir(a.Get(x+dx, h, z+dz)); k++ {
				h += up
			}
			if !a.IsAir(a.Get(x+dx, h, z+dz)) || !a.holds(x+dx, h, z+dz, side, block.Full) {
				continue
			}
			thick := p.depth.draw(r)
			if p.deeper > 0 && r.Float() < p.deeper {
				thick++
			}
			if p.dig(a, r, x+dx, h+ahead, z+dz, ahead, thick) {
				g.patch = append(g.patch, [3]int32{x + dx, h + ahead, z + dz})
			}
		}
	}
	if len(g.patch) == 0 {
		return false
	}
	places := slices.Clone(a.asInJava(g.patch))
	if p.pool != 0 {
		places = p.flood(a, places)
		up = 0
	}
	for _, q := range places {
		if p.plants > 0 && r.Float() < p.plants {
			if p.plant.Place(a, r, q[0], q[1]+up, q[2]) && p.pool != 0 {
				if s := a.Get(q[0], q[1], q[2]); p.watered[s] != 0 {
					a.Set(q[0], q[1], q[2], p.watered[s])
				}
			}
		}
	}
	return true
}

// dig puts the ground and says whether there is any.
func (p *patch) dig(a *Area, r random.Source, x, y, z, ahead, thick int32) bool {
	for k := range thick {
		s, _ := p.ground.at(a, r, x, y, z)
		if b := a.Get(x, y, z); a.Block(b) != a.Block(s) {
			if !p.replace.Has(b) {
				return k > 0
			}
			a.Set(x, y, z, s)
			y += ahead // where the ground is there already, it goes no deeper
		}
	}
	return true
}

// flood fills those places with water from which none can run out, and returns them.
func (p *patch) flood(a *Area, places [][3]int32) [][3]int32 {
	g := &a.grown
	g.patch = g.patch[:0]
	for _, q := range places {
		closed := a.holds(q[0], q[1], q[2], geom.Down, block.Full)
		for _, side := range block.Sides {
			closed = closed && a.holds(q[0], q[1], q[2], side, block.Full)
		}
		if closed {
			g.patch = append(g.patch, q)
		}
	}
	wet := slices.Clone(a.asInJava(g.patch))
	for _, q := range wet {
		a.Set(q[0], q[1], q[2], p.pool)
	}
	return wet
}
