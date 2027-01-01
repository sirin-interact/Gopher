package feature

// Measured with jig42.py to jig48.py of the oracle: 400 piles on a flat ground with 28,976 cells, and piles on mixtures of 17 blocks.

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["block_pile"] = (*Book).pile }

// pile is a heap of two layers, such as the hay and the pumpkins of villages.
type pile struct {
	of    provider
	holds *Set // what it may lie on
	path  *Set // what holds it only now and then
}

func (b *Book) pile(o *object) (Feature, error) {
	p := &pile{of: b.providerOf(o, "state_provider"), holds: b.Where(func(s *registry.StateInfo) bool { return s.Sturdy>>(3*uint(geom.Up))&1 != 0 })}
	var err error
	p.path, err = b.Named("dirt_path")
	o.fail(err)
	return p, o.end()
}

func (p *pile) Place(a *Area, r random.Source, x, y, z int32) bool {
	wide, deep := 2+r.IntN(2), 2+r.IntN(2)
	for dz := -deep; dz <= deep; dz++ {
		for dy := range int32(2) {
			for dx := -wide; dx <= wide; dx++ {
				// Near the middle a cell is likely, and anywhere else there is a small chance. Both are the same for the upper layer.
				far := float32(dx*dx + dz*dz)
				if in := r.Float() * 10; float32(in-float32(r.Float()*6)) < far && r.Float() >= 0.031 {
					continue
				}
				p.put(a, r, x+dx, y+dy, z+dz)
			}
		}
	}
	return true
}

// put lays one block where there is air above something that holds it. Every second block over a path is missing.
func (p *pile) put(a *Area, r random.Source, x, y, z int32) {
	if !a.IsAir(a.Get(x, y, z)) {
		return
	}
	if below := a.Get(x, y-1, z); p.path.Has(below) {
		if !r.Bool() {
			return
		}
	} else if !p.holds.Has(below) {
		return
	}
	if s, ok := p.of.at(a, r, x, y, z); ok {
		a.Set(x, y, z, s)
	}
}
