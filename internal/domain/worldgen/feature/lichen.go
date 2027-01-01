package feature

// Measured with src/measure/lich1.py to lich25.py on 235,000 places (labs licha to lichi); lich17 to lich25 asked every block of the game.
// not measured: growth at the very top and bottom of the world, and what Place reports.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["multiface_growth"] = (*Book).lichen }

// lichen is a thin growth on the sides of blocks: glow lichen, or a vein of sculk. It begins with one side, which may bring a second one.
type lichen struct {
	first  State       // the states of its own block begin here
	with   [6][]State  // by side and own state, the state with that side too
	fresh  [6][2]State // by side, the state with that side alone, dry and wet
	ways   []geom.Face // the sides that it may begin with. It looks around in the same directions
	listed *Set        // the blocks that it may begin on
	holds  [6]*Set     // by side, the blocks with a face that holds it
	grips  [6]*Set     // the same for spreading
	open   *Set        // where it may begin
	room   *Set        // what it may replace when it spreads
	wet    *Set        // what leaves water in it
	chance float32     // that it spreads
}

// The order of the sides before they are shuffled, for the beginning and for spreading.
var (
	lichenWays    = [6]geom.Face{geom.Up, geom.Down, geom.North, geom.East, geom.South, geom.West}
	lichenSpreads = [6]geom.Face{geom.Down, geom.Up, geom.North, geom.South, geom.West, geom.East}
)

func (b *Book) lichen(o *object) (Feature, error) {
	name := o.text("block")
	f := &lichen{listed: b.named(o, "can_be_placed_on"), chance: float32(o.number("chance_of_spreading", 0.5))}
	o.integer("search_range", 1) // it never looks further than one block, whatever the range is
	floor, ceiling, wall := o.flag("can_place_on_floor", false), o.flag("can_place_on_ceiling", false), o.flag("can_place_on_wall", false)
	for _, side := range lichenWays {
		if side == geom.Down && floor || side == geom.Up && ceiling || side > geom.Up && wall {
			f.ways = append(f.ways, side)
		}
	}
	if err := o.end(); err != nil {
		return nil, err
	}
	if name != "minecraft:glow_lichen" && name != "minecraft:sculk_vein" { // the game refuses resin_clump
		return nil, fmt.Errorf("%w: growth of %s", ErrUnsupported, name)
	}
	bare, err := b.Parse(name + "[down=false,east=false,north=false,south=false,up=false,waterlogged=false,west=false]")
	if err != nil {
		return nil, err
	}
	own := b.Data.BlockOf(registry.State(bare))
	f.first = State(own.First)
	for i, side := range [6]string{"down", "up", "north", "south", "west", "east"} {
		one := b.With(bare, side, "true")
		f.fresh[i] = [2]State{one, b.With(one, "waterlogged", "true")}
		for s := own.First; s < own.First+own.Count(); s++ {
			f.with[i] = append(f.with[i], b.With(State(s), side, "true"))
		}
		f.holds[i] = b.holdsGrowth(geom.Face(i))
		f.grips[i] = f.holds[i]
	}
	vein := name == "minecraft:sculk_vein"
	if vein { // veins begin on sculk when they may, but never spread to it
		sculk, err := b.Named("minecraft:sculk", "minecraft:sculk_catalyst")
		if err != nil {
			return nil, err
		}
		for i, s := range f.holds {
			f.grips[i] = b.merge(s, sculk, func(p, q uint64) uint64 { return p &^ q })
		}
	}
	return f, b.lichenRoom(f, vein)
}

// holdsGrowth returns the blocks that hold a growth on one of its sides: with a full face, or with walls that cover the face.
func (b *Book) holdsGrowth(side geom.Face) *Set {
	face := block.Opposite(side)
	s := b.empty()
	for i := range b.Data.States {
		if at := registry.State(i); b.Table.Sturdy(at, face, block.Full) || block.Covers(block.Whole, face, b.Table.Walls(at), nil) {
			s.words[i>>6] |= 1 << (i & 63)
		}
	}
	return b.one(s)
}

// lichenRoom finds where the growth may be. It begins in air and in water of every level. It spreads into air and still water, and a vein also
// over everything that gives way to blocks, such as grass and glow lichen, unless that holds another fluid than still water.
func (b *Book) lichenRoom(f *lichen, vein bool) error {
	water, err := b.Parse("minecraft:water[level=0]")
	if err != nil {
		return err
	}
	pool, fluid := b.Block(water), b.Fluid(water).Fluid
	still := func(s *registry.StateInfo) bool { l := &b.Data.Fluids[s.Fluid]; return l.Source && l.Fluid == fluid }
	f.wet = b.Where(still)
	f.open = b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 || s.Block == pool })
	f.room = b.Where(func(s *registry.StateInfo) bool {
		dry := b.Data.Fluids[s.Fluid].Amount == 0
		return s.Flags&registry.Air != 0 || still(s) && s.Block == pool || vein && s.Flags&registry.Replaceable != 0 && (dry || still(s))
	})
	return nil
}

// own reports whether a state is growth of the same block.
func (f *lichen) own(s State) bool { return int(s)-int(f.first) < len(f.with[0]) && s >= f.first }

// has reports whether growth of the same block has a side already.
func (f *lichen) has(s State, side geom.Face) bool { return f.own(s) && f.with[side][s-f.first] == s }

func (f *lichen) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !f.open.Has(a.Get(x, y, z)) {
		return false
	}
	var few [6]geom.Face
	ways := few[:copy(few[:], f.ways)]
	random.Shuffle(r, ways)
	if side, ok := f.hold(a, ways, x, y, z); ok {
		f.begin(a, r, x, y, z, side)
		return true
	}
	for _, way := range ways {
		var few [6]geom.Face
		sides := few[:0]
		for _, side := range f.ways {
			if side != block.Opposite(way) {
				sides = append(sides, side)
			}
		}
		random.Shuffle(r, sides)
		d := allSides[way]
		px, py, pz := x+d[0], y+d[1], z+d[2]
		s := a.Get(px, py, pz)
		if !f.open.Has(s) && !f.own(s) {
			continue
		}
		if side, ok := f.hold(a, sides, px, py, pz); ok && !f.has(s, side) {
			f.begin(a, r, px, py, pz, side)
			return true
		}
	}
	return false
}

// hold returns the first side with a block that the growth may begin on, and whether that holds it. The sides after it are not tried.
func (f *lichen) hold(a *Area, sides []geom.Face, x, y, z int32) (geom.Face, bool) {
	for _, side := range sides {
		d := allSides[side]
		if s := a.Get(x+d[0], y+d[1], z+d[2]); f.listed.Has(s) {
			return side, f.holds[side].Has(s)
		}
	}
	return 0, false
}

// begin grows the first side and, by chance, a second one: the first of the shuffled ways across that has room. This is another side of the same
// place, the same side of the place beside, or around the edge a side of the block that holds the first one.
func (f *lichen) begin(a *Area, r random.Source, x, y, z int32, side geom.Face) {
	f.grow(a, x, y, z, side)
	if r.Float() >= f.chance {
		return
	}
	ways, e := lichenSpreads, allSides[side]
	random.Shuffle(r, ways[:])
	for _, way := range ways {
		if way>>1 == side>>1 {
			continue
		}
		d := allSides[way]
		bx, by, bz := x+d[0], y+d[1], z+d[2]
		if f.spread(a, x, y, z, way) || f.spread(a, bx, by, bz, side) || f.spread(a, bx+e[0], by+e[1], bz+e[2], block.Opposite(way)) {
			return
		}
	}
}

// spread grows a side where there is room and a hold for it.
func (f *lichen) spread(a *Area, x, y, z int32, side geom.Face) bool {
	s, d := a.Get(x, y, z), allSides[side]
	if f.own(s) && f.has(s, side) || !f.own(s) && !f.room.Has(s) || !f.grips[side].Has(a.Get(x+d[0], y+d[1], z+d[2])) {
		return false
	}
	return f.grow(a, x, y, z, side)
}

// grow adds a side to what is there.
func (f *lichen) grow(a *Area, x, y, z int32, side geom.Face) bool {
	s := a.Get(x, y, z)
	switch {
	case f.own(s):
		s = f.with[side][s-f.first]
	case f.wet.Has(s):
		s = f.fresh[side][1]
	default:
		s = f.fresh[side][0]
	}
	return a.Set(x, y, z, s)
}
