package feature

// Measured with src/measure/lichp1.py to lichp18.py on 38,000 patches (labs lichp to lichx); lichp7 to lichp12 asked every block of the game.
// not measured: patches of depth 0, pools under a ceiling, and what Place reports.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["vegetation_patch"] = (*Book).patch
	kinds["waterlogged_vegetation_patch"] = (*Book).patch
}

// patch turns the floor or the ceiling of a rectangle into other ground with plants on it, or into a pool with plants in it.
type patch struct {
	wide, depth         ints
	edge, extra, chance float32 // of a column at the edge, of one block more, and of a plant
	reach               int32   // how far up or down the ground may be
	up                  int32   // from the ground to the air: 1 for a floor, -1 for a ceiling
	ground              provider
	over                *Set // what may become ground
	faces               *Set // blocks that are whole on the side of the air
	plants              *Placed
	pool                *pool // or nil
}

// pool is what a patch needs to fill itself with water.
type pool struct {
	water State
	walls [6]*Set // by side, blocks that are whole towards the water, or nil for the side above
	wet   []State // by state, the one that holds water, or 0
}

func (b *Book) patch(o *object) (Feature, error) {
	p := &patch{
		wide: o.ints("xz_radius"), depth: o.ints("depth"), reach: o.integer("vertical_range"),
		edge: float32(o.number("extra_edge_column_chance")), extra: float32(o.number("extra_bottom_block_chance")), chance: float32(o.number("vegetation_chance")),
		ground: b.providerOf(o, "ground_state"), over: b.named(o, "replaceable"),
	}
	switch s := o.text("surface"); s {
	case "floor":
		p.up, p.faces = 1, b.wholeTo(geom.Up)
	case "ceiling":
		p.up, p.faces = -1, b.wholeTo(geom.Down)
	default:
		o.fail(fmt.Errorf("unknown surface %q", s))
	}
	plants, err := b.Placed(o.raw("vegetation_feature"))
	o.fail(err)
	p.plants = plants
	if o.kind == "waterlogged_vegetation_patch" {
		if p.up < 0 {
			return nil, fmt.Errorf("%w: a pool under a ceiling", ErrUnsupported)
		}
		p.pool = &pool{wet: b.waterlogged()[1]}
		p.pool.water, err = b.Parse("minecraft:water[level=0]")
		o.fail(err)
		for side := range p.pool.walls {
			if geom.Face(side) != geom.Up {
				p.pool.walls[side] = b.wholeTo(block.Opposite(geom.Face(side)))
			}
		}
	}
	return p, o.end()
}

// wholeTo returns the blocks with a whole face on a side.
func (b *Book) wholeTo(side geom.Face) *Set {
	return b.Where(func(s *registry.StateInfo) bool { return s.Sturdy>>(3*uint(side)+uint(block.Full))&1 != 0 })
}

func (p *patch) Place(a *Area, r random.Source, x, y, z int32) bool {
	// The columns go on the end of a list that the area keeps, since the plants may be a patch again.
	from := len(a.grown.patch)
	p.dig(a, r, x, y, z)
	if p.pool != nil {
		p.pool.fill(a, from)
	}
	copy(a.grown.patch[from:], a.onceInJava(a.grown.patch[from:]))
	n := len(a.grown.patch)
	for i := from; i < n && p.chance > 0; i++ {
		if at := a.grown.patch[i]; r.Float() < p.chance {
			p.plant(a, r, at[0], at[1], at[2])
		}
	}
	a.grown.patch = a.grown.patch[:from]
	return n > from
}

// dig looks for the ground in every column of the rectangle, by x and z, and notes those that have the new ground on top. The outermost ones are
// taken by chance and the corners never.
func (p *patch) dig(a *Area, r random.Source, x, y, z int32) {
	wx := p.wide.draw(r) + 1
	wz := p.wide.draw(r) + 1
	for dx := -wx; dx <= wx; dx++ {
		for dz := -wz; dz <= wz; dz++ {
			if side, end := dx == wx || dx == -wx, dz == wz || dz == -wz; side && end || (side || end) && (p.edge == 0 || r.Float() >= p.edge) {
				continue
			}
			h, ok := p.surface(a, x+dx, y, z+dz)
			if !ok {
				continue
			}
			depth := p.depth.draw(r)
			if p.extra > 0 && r.Float() < p.extra {
				depth++
			}
			if p.replace(a, r, x+dx, h, z+dz, depth) {
				a.grown.patch = append(a.grown.patch, [3]int32{x + dx, h, z + dz})
			}
		}
	}
}

// surface returns the ground that a column has nearby: through air towards it, or out of the rock to the first air.
func (p *patch) surface(a *Area, x, y, z int32) (int32, bool) {
	air := a.IsAir(a.Get(x, y, z))
	for range p.reach {
		if !air {
			break
		}
		y -= p.up
		air = a.IsAir(a.Get(x, y, z))
	}
	for range p.reach {
		if air {
			break
		}
		y += p.up
		air = a.IsAir(a.Get(x, y, z))
	}
	return y - p.up, air && p.faces.Has(a.Get(x, y-p.up, z))
}

// replace makes ground of the blocks of a column, and reports whether the top one is ground now. It ends at the first that may not be replaced.
// At one that is the same block as the new ground it stays for the rest of the depth, which matters when the ground is drawn each time.
func (p *patch) replace(a *Area, r random.Source, x, y, z, depth int32) (done bool) {
	for range depth {
		s, ok := p.ground.at(a, r, x, y, z)
		was := a.Get(x, y, z)
		if ok && a.Block(was) == a.Block(s) {
			done = true
			continue
		}
		if !ok || !p.over.Has(was) {
			return done
		}
		a.Set(x, y, z, s)
		y -= p.up
		done = true
	}
	return done
}

// fill keeps the columns from a place in the list on that are closed on all sides but above, and puts water there once all are known.
func (p *pool) fill(a *Area, from int) {
	n := from
	for _, at := range a.onceInJava(a.grown.patch[from:]) {
		if p.closed(a, at[0], at[1], at[2]) {
			a.grown.patch[n] = at
			n++
		}
	}
	a.grown.patch = a.grown.patch[:n]
	for _, at := range a.grown.patch[from:] {
		a.Set(at[0], at[1], at[2], p.water)
	}
}

func (p *pool) closed(a *Area, x, y, z int32) bool {
	for side, walls := range p.walls {
		if d := allSides[side]; walls != nil && !walls.Has(a.Get(x+d[0], y+d[1], z+d[2])) {
			return false
		}
	}
	return true
}

// plant puts one plant on the ground, or into the water, which stays in it if it can.
func (p *patch) plant(a *Area, r random.Source, x, y, z int32) {
	if p.pool == nil {
		p.plants.Place(a, r, x, y+p.up, z)
		return
	}
	if p.plants.Place(a, r, x, y, z) {
		if wet := p.pool.wet[a.Get(x, y, z)]; wet != 0 {
			a.Set(x, y, z, wet)
		}
	}
}
