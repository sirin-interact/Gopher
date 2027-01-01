package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["fallen_tree"] = (*Book).fallenTree }

// fallenTree is a stump with a log that lies some blocks away from it. Found from fallen trees of every kind on a meadow, over pits and on
// hills: 1152 and 1568 of them had to lie as the rules say.
type fallenTree struct {
	wood       tree // only the wood and what gives way to it
	length     ints // together with the stump and what lies between
	stump, log []decorator
}

// deepest is how far below the stump the log may lie.
const deepest = 5

func (b *Book) fallenTree(o *object) (Feature, error) {
	f := &fallenTree{length: o.ints("log_length")}
	f.wood.wood = b.providerOf(o, "trunk_provider")
	b.trunkRoom(&f.wood, o)
	for _, l := range []struct {
		name string
		to   *[]decorator
	}{{"stump_decorators", &f.stump}, {"log_decorators", &f.log}} {
		for _, raw := range o.list(l.name) {
			*l.to = append(*l.to, b.decorator(raw, o))
		}
	}
	return f, o.end()
}

func (f *fallenTree) local() {}

func (f *fallenTree) Place(a *Area, r random.Source, x, y, z int32) bool {
	g := &a.grown
	g.clear()
	if s, ok := f.wood.wood.at(a, r, x, y, z); ok {
		a.Set(x, y, z, s)
		g.logs = append(g.logs, [3]int32{x, y, z})
		g.trunk = append(g.trunk, [3]int32{x, y, z})
	}
	for _, d := range f.stump {
		d.dress(nil, a, r)
	}
	way := r.IntN(4)
	length := f.length.draw(r) - 2
	gap := 2 + r.IntN(2)
	dx, dz := compass[way][0], compass[way][1]
	x, z = x+dx*gap, z+dz*gap
	low := y - deepest
	for y++; y > low && !f.lies(a, x, y, z); y-- {
	}
	if !f.fits(a, x, y, z, dx, dz, length) {
		return true
	}
	g.clear()
	axis := uint8(0)
	if dz != 0 {
		axis = 2
	}
	for i := range length {
		f.wood.logAlong(a, r, axis, x+dx*i, y, z+dz*i)
	}
	for _, d := range f.log {
		d.dress(nil, a, r)
	}
	return true
}

func (f *fallenTree) lies(a *Area, x, y, z int32) bool {
	return f.wood.free.Has(a.Get(x, y, z)) && a.Is(a.Get(x, y-1, z), registry.SolidRender)
}

// fits reports whether nothing is in the way of the log and no more than two blocks of it in a row hang in the air.
func (f *fallenTree) fits(a *Area, x, y, z, dx, dz, length int32) bool {
	hang := 0
	for range length {
		if !f.wood.free.Has(a.Get(x, y, z)) {
			return false
		}
		if a.Is(a.Get(x, y-1, z), registry.SolidRender) {
			hang = 0
		} else if hang++; hang > 2 {
			return false
		}
		x, z = x+dx, z+dz
	}
	return true
}
