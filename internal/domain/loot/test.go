package loot

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Placed is an Entity that also knows where it is. For others, conditions about that fail.
type Placed interface {
	Entity
	// Place returns nil without a world. Distances are measured from origin.
	Place() (w World, at, origin geom.Vec3)
	Passengers() []Entity
}

// Site is a World that knows more than blocks. In others, conditions about that fail.
type Site interface {
	World
	Dimension() key.Key
	Smokey(geom.BlockPos) bool // above a campfire
	Within(at geom.BlockPos, structures []registry.ID) bool
}

// The conditions of other data files. A mistake is in the error of the file.

func (t *Tables) When(n datafile.Node) func(*Context) bool {
	p := t.parser
	return p.needed(n)
}
func (t *Tables) Hurts(n datafile.Node) func(*Context) bool  { return t.damageSource(n) }
func (t *Tables) Item(n datafile.Node) func(item.Stack) bool { return t.itemTest(n) }
func (t *Tables) Entity(n datafile.Node) func(Entity) bool   { return t.entityTest(n) }
func (t *Tables) Place(n datafile.Node) func(World, geom.Vec3) bool {
	return t.placeTest(n)
}
func (t *Tables) State(blocks, state datafile.Node) func(registry.State) bool {
	return t.stateTest(blocks, state)
}

func (t *Tables) Potion(n datafile.Node) func(item.Stack) bool {
	test := t.potionTest(n)
	return func(s item.Stack) bool {
		v, ok := t.items.Get(s, t.items.Types.PotionContents)
		return ok && test(v)
	}
}

// Within reads a number or a range.
func Within(n datafile.Node) func(float64) bool { return readBounds(n).has }

// Ranges reads the named fields of an object, each a number or a range. A missing one has every number.
func Ranges(n datafile.Node, known ...string) []func(float64) bool {
	list := make([]func(float64) bool, len(known))
	for i := range list {
		list[i] = bounds{}.has
	}
	names, values := n.Fields()
	for i, name := range names {
		if at := slices.Index(known, name); at >= 0 {
			list[at] = Within(values[i])
		} else {
			values[i].Failf("unknown condition")
		}
	}
	return list
}

// Distance reads a condition about two places.
func Distance(n datafile.Node) func(a, b geom.Vec3) bool { return distanceTest(n) }

func distanceTest(n datafile.Node) func(a, b geom.Vec3) bool {
	r := Ranges(n, "x", "y", "z", "horizontal", "absolute")
	return func(a, b geom.Vec3) bool {
		dx, dy, dz := math.Abs(a.X-b.X), math.Abs(a.Y-b.Y), math.Abs(a.Z-b.Z)
		flat := math.Hypot(dx, dz)
		return r[0](dx) && r[1](dy) && r[2](dz) && r[3](flat) && r[4](math.Hypot(flat, dy))
	}
}

func blockAt(v geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: int32(math.Floor(v.X)), Y: int32(math.Floor(v.Y)), Z: int32(math.Floor(v.Z))}
}
