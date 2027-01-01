package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["multiface_growth"] = (*Book).lichen }

// lichen clings to the sides of blocks: it looks for a place beside the ground and from there may spread once more.
type lichen struct {
	block  registry.ID
	water  registry.ID
	state  State // dry and without any face
	faces  []int // of allSides, to which it may cling
	search int32
	chance float32
	on     *Set
	with   [6][]State // a state of it with one more face, by the order of allSides
	wet    []State    // the same in water
	vein   bool
}

func (b *Book) lichen(o *object) (Feature, error) {
	f := &lichen{search: o.integer("search_range", 10), chance: float32(o.number("chance_of_spreading", 0.5))}
	s, err := b.Parse(o.text("block"))
	o.fail(err)
	if o.flag("can_place_on_ceiling", false) {
		f.faces = append(f.faces, 1)
	}
	if o.flag("can_place_on_floor", false) {
		f.faces = append(f.faces, 0)
	}
	if o.flag("can_place_on_wall", false) {
		f.faces = append(f.faces, 2, 5, 3, 4) // north, east, south, west
	}
	f.on, err = b.NamedIn(o.raw("can_be_placed_on"))
	o.fail(err)
	if o.err != nil {
		return nil, o.err
	}
	f.block = b.Block(s)
	wet, err := b.Parse("minecraft:water")
	o.fail(err)
	f.water = b.Block(wet)
	names := [6]string{"down", "up", "north", "south", "west", "east"}
	for _, n := range names {
		s = b.With(s, n, "false")
	}
	f.state = b.With(s, "waterlogged", "false")
	f.vein = b.Data.Blocks[f.block].Class == "SculkVeinBlock"
	f.wet = make([]State, len(b.Data.States))
	for i, n := range names {
		f.with[i] = make([]State, len(b.Data.States))
		for s := range f.with[i] {
			if b.Block(State(s)) == f.block {
				f.with[i][s] = b.With(State(s), n, "true")
				f.wet[s] = b.With(State(s), "waterlogged", "true")
			}
		}
	}
	return f, o.end()
}

func (f *lichen) room(a *Area, s State) bool {
	return a.IsAir(s) || a.Block(s) == f.water
}

func (f *lichen) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !f.room(a, a.Get(x, y, z)) {
		return false
	}
	var few, other [6]int
	first := few[:copy(few[:], f.faces)]
	random.Shuffle(r, first)
	if f.begin(a, r, x, y, z, first) {
		return true
	}
	for _, way := range first {
		rest := other[:0]
		for _, k := range f.faces {
			if k != way^1 {
				rest = append(rest, k)
			}
		}
		random.Shuffle(r, rest)
		d := allSides[way]
		for k := range f.search {
			px, py, pz := x+d[0]*(k+1), y+d[1]*(k+1), z+d[2]*(k+1)
			if s := a.Get(px, py, pz); !f.room(a, s) && a.Block(s) != f.block {
				break
			}
			if f.begin(a, r, px, py, pz, rest) {
				return true
			}
		}
	}
	return false
}

// begin puts the first face.
func (f *lichen) begin(a *Area, r random.Source, x, y, z int32, faces []int) bool {
	for _, k := range faces {
		d := allSides[k]
		if !f.on.Has(a.Get(x+d[0], y+d[1], z+d[2])) {
			continue
		}
		if !f.cling(a, x, y, z, k) {
			return false
		}
		if r.Float() < f.chance {
			f.goOn(a, r, x, y, z, k)
		}
		return true
	}
	return false
}

func (f *lichen) may(a *Area, x, y, z int32, face int) bool {
	s := a.Get(x, y, z)
	return (a.Block(s) != f.block || f.with[face][s] != s) && a.clings(x, y, z, geom.Face(face))
}

// cling adds a face at a place, if it finds a hold there.
func (f *lichen) cling(a *Area, x, y, z int32, face int) bool {
	if !f.may(a, x, y, z, face) {
		return false
	}
	s := a.Get(x, y, z)
	if a.Block(s) != f.block {
		wet := a.Fluid(s).Source
		if s = f.state; wet {
			s = f.wet[s]
		}
	}
	a.Set(x, y, z, f.with[face][s])
	return true
}

// goOn spreads from a face to the first of its shuffled sides that has room: to another side of the same place, to the next block of the same
// ground, or around the edge of it.
func (f *lichen) goOn(a *Area, r random.Source, x, y, z int32, face int) {
	ways := [6]int{0, 1, 2, 3, 4, 5}
	random.Shuffle(r, ways[:])
	here, n := a.Get(x, y, z), allSides[face]
	for _, way := range ways {
		if way>>1 == face>>1 || f.with[way][here] == here {
			continue
		}
		d := allSides[way]
		for _, to := range [3]struct {
			x, y, z int32
			face    int
		}{{x, y, z, way}, {x + d[0], y + d[1], z + d[2], face}, {x + d[0] + n[0], y + d[1] + n[1], z + d[2] + n[2], way ^ 1}} {
			s := a.Get(to.x, to.y, to.z)
			if (a.IsAir(s) || a.Block(s) == f.block || a.Block(s) == f.water && a.Fluid(s).Source) && f.may(a, to.x, to.y, to.z, to.face) {
				f.cling(a, to.x, to.y, to.z, to.face)
				return
			}
		}
	}
}
