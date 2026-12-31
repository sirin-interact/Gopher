package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["vines"] = (*Book).vines }

// vines hangs one vine to the first side that holds it: above, then north, south, west and east. All 72 vines that were looked at did so.
type vines [5]State

var vineSides = [5]geom.Face{geom.Up, geom.North, geom.South, geom.West, geom.East}

func (b *Book) vines(o *object) (Feature, error) {
	bare, err := b.Parse("minecraft:vine[east=false,north=false,south=false,up=false,west=false]")
	o.fail(err)
	v := &vines{}
	for i, name := range [5]string{"up", "north", "south", "west", "east"} {
		if o.err == nil {
			v[i] = b.With(bare, name, "true")
		}
	}
	return v, o.end()
}

func (v *vines) Place(a *Area, _ random.Source, x, y, z int32) bool {
	if !a.IsAir(a.Get(x, y, z)) {
		return false
	}
	for i, side := range vineSides {
		if a.clings(x, y, z, side) {
			return a.Set(x, y, z, v[i])
		}
	}
	return false
}
