package feature

// Measured with src/measure/sto_ge1.py to sto_ge23.py of the oracle (the whole rule is in sto_gelib.py): 8,968 places with every field of the JSON changed, in rock, among
// 24 kinds of blocks and fluids, at both ends of the world and with two seeds, all the same block by block and in how many numbers they take, and the fluids that 485 cracks wake.
// not measured: cells of the box that lie outside of the nine chunks, where the game sees the ground of chunks that it happens to have already.

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["geode"] = (*Book).geode }

// The layers of a geode from the inside out, and what does not belong to it.
const (
	geodeRock = iota
	geodeFilling
	geodeInner
	geodeMiddle
	geodeOuter
	geodeCrack
)

// widestGeode is how many cells the box of a geode may be wide. Those of the game are 33.
const widestGeode = 128

// mostGeodePoints is how many points the game allows.
const mostGeodePoints = 20

// geode is a hollow with layers around it, which may have a crack. How near a cell is to some points together, and a noise, say which layer it is in.
type geode struct {
	points, wall, offset ints
	farthest             int32 // that a point can be away from the place
	low, high            int32 // the corners of the box that is looked at
	limits               [geodeOuter + 1]float64
	roughness            float64
	unwanted             *Set // blocks that end it when too many points lie in them
	tolerated            int32
	stays                *Set

	cracks      float32 // the chance
	crackSize   float64
	crackOffset int32

	blocks         [geodeOuter + 1]provider
	other          provider // in place of some blocks of the inner layer
	others, growth float32
	onOther        bool          // only that one lets something grow
	grows          [][2][6]State // what may grow: dry and in water, by the side of allSides that it looks to
	open           *Set          // where it may grow
	wet            *Set          // those of them that are water

	noise atomic.Pointer[geodeNoise]
	rooms sync.Pool
}

// geodeNoise is the noise of the geodes of a world. All chunks of a world ask for the same.
type geodeNoise struct {
	seed int64
	of   *noise.Normal
}

var geodeNoiseParams = noise.Params{BaseAmplitude: 0.955388882960065, BaseOctave: -4, Modifiers: []float64{1}}

// geodeRoom is the memory for making a geode. It belongs to one goroutine at a time.
type geodeRoom struct {
	room  noise.Room
	noise []float32 // by x, z and y
	cells []uint8   // what each cell is, by z, y and x
	buds  [][3]int32
}

// inverseRoots are 1/sqrt(n) for the distances that occur most.
var inverseRoots = func() (l [2048]float64) {
	for i := range l {
		l[i] = 1 / math.Sqrt(float64(i))
	}
	return l
}()

func inverseRoot(n int32) float64 {
	if uint32(n) < uint32(len(inverseRoots)) {
		return inverseRoots[n]
	}
	return 1 / math.Sqrt(float64(n))
}

func (b *Book) geode(o *object) (Feature, error) {
	// What the files leave out stands in those of 1.21.11, and the values for a chance of cracks, for the other block and for the walls come from sto_ge22.py.
	between := func(name string, low, high int32) ints {
		if o.has(name) {
			return o.ints(name)
		}
		return intUniform{low, high}
	}
	g := &geode{
		points: between("distribution_points", 3, 4), wall: between("outer_wall_distance", 4, 5), offset: between("point_offset", 1, 2),
		low: o.integer("min_gen_offset", -16), high: o.integer("max_gen_offset", 16), roughness: o.number("noise_multiplier", 0.05),
		tolerated: o.integer("invalid_blocks_threshold"), others: float32(o.number("use_alternate_layer0_chance", 0)),
		growth: float32(o.number("use_potential_placements_chance", 0.35)), onOther: o.flag("placements_require_layer0_alternate", true),
	}
	if g.low > g.high {
		g.low, g.high = g.high, g.low
	}
	if int64(g.high)-int64(g.low) >= widestGeode {
		o.fail(fmt.Errorf("geode: a box from %d to %d: %w", g.low, g.high, ErrUnsupported))
	}
	switch w := g.wall.(type) {
	case constInt:
		g.farthest = w.value
	case intUniform:
		g.farthest = w.max
	default:
		o.fail(fmt.Errorf("geode: outer_wall_distance of this kind: %w", ErrUnsupported))
	}

	l := open(o.raw("layers"), "")
	g.limits = [...]float64{0, l.number("filling", 1.7), l.number("inner_layer", 2.2), l.number("middle_layer", 3.2), l.number("outer_layer", 4.2)}
	o.fail(l.end())
	l = open(o.raw("crack"), "")
	g.cracks, g.crackSize, g.crackOffset = float32(l.number("generate_crack_chance", 1)), l.number("base_crack_size", 2), l.integer("crack_point_offset", 2)
	o.fail(l.end())

	l = open(o.raw("blocks"), "")
	for i, name := range [...]string{geodeFilling: "filling_provider", geodeInner: "inner_layer_provider", geodeMiddle: "middle_layer_provider", geodeOuter: "outer_layer_provider"} {
		if name != "" {
			g.blocks[i] = b.providerOf(l, name)
		}
	}
	g.other = b.providerOf(l, "alternate_inner_layer_provider")
	for _, raw := range l.list("inner_placements") {
		s, err := b.state(raw)
		if l.fail(err); err == nil {
			g.grows = append(g.grows, b.lookingAround(s))
		}
	}
	if len(g.grows) == 0 {
		l.fail(fmt.Errorf("inner_placements: nothing: %w", ErrUnsupported))
	}
	var err error
	g.unwanted, err = b.NamedIn(l.raw("invalid_blocks"))
	l.fail(err)
	g.stays, err = b.NamedIn(l.raw("cannot_replace"))
	l.fail(err)
	o.fail(l.end())
	water, err := b.Named("water")
	o.fail(err)
	if o.err != nil {
		return nil, o.end()
	}
	either, both := func(p, q uint64) uint64 { return p | q }, func(p, q uint64) uint64 { return p & q }
	air := b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 })
	g.unwanted = b.merge(g.unwanted, air, either)
	g.wet = b.merge(water, b.Where(func(s *registry.StateInfo) bool { return b.Data.Fluids[s.Fluid].Amount == 8 }), both)
	g.open = b.merge(air, g.wet, either)
	return g, o.end()
}

// lookingAround returns what a block is that grows to each side, outside of water and in it. Only a block that can look to all six sides is turned.
func (b *Book) lookingAround(s State) (l [2][6]State) {
	turns := b.Value(b.With(s, "facing", "up"), "facing") == "up" && b.Value(b.With(s, "facing", "down"), "facing") == "down"
	for i, side := range [6]string{"down", "up", "north", "south", "west", "east"} {
		t := s
		if turns {
			t = b.With(s, "facing", side)
		}
		l[0][i], l[1][i] = b.With(t, "waterlogged", "false"), b.With(t, "waterlogged", "true")
	}
	return l
}

// geodePoint is one of the points that a geode lies around. Its offset makes it weaker.
type geodePoint struct{ x, y, z, offset int32 }

func (g *geode) Place(a *Area, r random.Source, x, y, z int32) bool {
	var some [mostGeodePoints]geodePoint
	n := min(g.points.draw(r), int32(len(some)))
	split := r.Double() / 2 // how much wider than usual a crack is
	cracked := r.Float() < g.cracks
	points, wrong := some[:0], int32(0)
	for range n {
		p := geodePoint{x: g.wall.draw(r), y: g.wall.draw(r), z: g.wall.draw(r)}
		if g.unwanted.Has(a.Get(x+p.x, y+p.y, z+p.z)) {
			if wrong++; wrong > g.tolerated {
				return false
			}
		}
		p.offset = g.offset.draw(r)
		points = append(points, p)
	}
	room, _ := g.rooms.Get().(*geodeRoom)
	if room == nil {
		room = &geodeRoom{}
	}
	defer g.rooms.Put(room)

	// More points make the outer layers wider, and cracks from the fourth point on.
	wider := float64(n) / float64(g.farthest)
	at := [3]geodePoint{{y: 1}, {y: 5}, {y: 7}} // where a crack is
	reach := math.Inf(1)
	if cracked {
		way, far := r.IntN(4), 2*n+1
		for i := range at {
			if way == 0 || way == 2 {
				at[i].x = far
			}
			if way == 1 || way == 2 {
				at[i].z = far
			}
		}
		if n > 3 {
			split += wider
		}
		reach = 1 / math.Sqrt(g.crackSize+split)
	}
	g.look(a.Seed, room, points, &at, reach, wider, x, y, z)
	g.fill(a, r, room, x, y, z)
	g.grow(a, r, room.buds)
	return true
}

// look says what each cell of the box is.
func (g *geode) look(seed int64, room *geodeRoom, points []geodePoint, crack *[3]geodePoint, reach, wider float64, x, y, z int32) {
	size := int(g.high - g.low + 1)
	all := size * size * size
	if cap(room.cells) < all {
		room.cells, room.noise = make([]uint8, all), make([]float32, all)
	}
	room.cells = room.cells[:all]
	clear(room.cells)
	rough := g.roughness > 0
	if rough {
		g.noiseOf(seed).Fill(&room.room, room.noise[:all], &noise.Volume{X: x + g.low, Y: y + g.low, Z: z + g.low, SX: int32(size), SY: int32(size), SZ: int32(size), DX: 1, DY: 1, DZ: 1}, 1, 1)
	}
	var limits [geodeOuter + 1]float64
	for i := geodeFilling; i <= geodeOuter; i++ {
		limits[i] = 1 / math.Sqrt(g.limits[i]+wider)
	}
	limits[geodeFilling] = 1 / math.Sqrt(g.limits[geodeFilling])
	// A cell is as near as the sum of the inverse roots of its distances, each of them with the noise.
	near := func(points []geodePoint, sides *[mostGeodePoints]int32, cy int32, more float64) (sum float64) {
		for i := range points {
			dy := cy - points[i].y
			sum += inverseRoot(sides[i]+dy*dy) + more
		}
		return sum
	}
	var sides, splits [mostGeodePoints]int32 // the squared distances of a column
	for cx := g.low; cx <= g.high; cx++ {
		for cz := g.low; cz <= g.high; cz++ {
			most := 0.0 // that the distances give in this column
			for i, p := range points {
				sides[i] = (cx-p.x)*(cx-p.x) + (cz-p.z)*(cz-p.z) + p.offset
				most += inverseRoot(sides[i])
			}
			for i, p := range crack {
				splits[i] = (cx-p.x)*(cx-p.x) + (cz-p.z)*(cz-p.z) + g.crackOffset
			}
			// What the noise has to add to each of them for the outermost layer. It is a little less, as sums are rounded.
			needed := (limits[geodeOuter]-most)/float64(len(points)) - 1e-9
			if !rough && needed > 0 {
				continue
			}
			ix, iz := int(cx-g.low), int(cz-g.low)
			column := room.noise[(ix*size+iz)*size:][:size]
			for iy := range size {
				more := 0.0
				if rough {
					more = float64(float64(column[iy]) * g.roughness)
				}
				if more < needed {
					continue
				}
				cy := g.low + int32(iy)
				sum := near(points, &sides, cy, more)
				if sum < limits[geodeOuter] { // whatever the other limits are
					continue
				}
				kind := uint8(geodeOuter)
				switch {
				case sum >= limits[geodeFilling]:
					kind = geodeFilling
				case sum >= limits[geodeInner]:
					kind = geodeInner
				case sum >= limits[geodeMiddle]:
					kind = geodeMiddle
				}
				if kind != geodeFilling && near(crack[:], &splits, cy, more) >= reach {
					kind = geodeCrack
				}
				room.cells[(iz*size+iy)*size+ix] = kind
			}
		}
	}
}

// fill puts the layers, and finds the cells on which something grows.
func (g *geode) fill(a *Area, r random.Source, room *geodeRoom, x, y, z int32) {
	room.buds = room.buds[:0]
	i := 0
	for cz := z + g.low; cz <= z+g.high; cz++ {
		for cy := y + g.low; cy <= y+g.high; cy++ {
			for cx := x + g.low; cx <= x+g.high; cx++ {
				kind := room.cells[i]
				if i++; kind == geodeRock {
					continue
				}
				if kind == geodeCrack {
					g.crack(a, cx, cy, cz)
					continue
				}
				of, other := g.blocks[kind], false
				if kind == geodeInner {
					if other = r.Float() < g.others; other {
						of = g.other
					}
				}
				if s, ok := of.at(a, r, cx, cy, cz); ok && !g.stays.Has(a.Get(cx, cy, cz)) {
					a.Set(cx, cy, cz, s)
				}
				if kind == geodeInner && (other || !g.onOther) && r.Float() < g.growth {
					room.buds = append(room.buds, [3]int32{cx, cy, cz})
				}
			}
		}
	}
}

// crack opens a cell and wakes the fluids around it, even when the cell stays as it is.
func (g *geode) crack(a *Area, x, y, z int32) {
	if !g.stays.Has(a.Get(x, y, z)) {
		a.Set(x, y, z, a.Air)
	}
	for _, d := range allSides {
		if f := a.Fluid(a.Get(x+d[0], y+d[1], z+d[2])); f.Amount > 0 {
			a.Later(x+d[0], y+d[1], z+d[2], true, f.Fluid, 0)
		}
	}
}

// grow puts something at the first open side of each cell.
func (g *geode) grow(a *Area, r random.Source, buds [][3]int32) {
	for _, p := range buds {
		kind := &g.grows[r.IntN(int32(len(g.grows)))]
		for side, d := range allSides {
			x, y, z := p[0]+d[0], p[1]+d[1], p[2]+d[2]
			was := a.Get(x, y, z)
			if !g.open.Has(was) {
				continue
			}
			if !g.stays.Has(was) {
				wet := 0
				if g.wet.Has(was) {
					wet = 1
				}
				a.Set(x, y, z, kind[wet][side])
			}
			break
		}
	}
}

func (g *geode) noiseOf(seed int64) *noise.Normal {
	if n := g.noise.Load(); n != nil && n.seed == seed {
		return n.of
	}
	n := &geodeNoise{seed, noise.NewNormal(random.NewLegacy(seed), geodeNoiseParams)}
	g.noise.Store(n)
	return n.of
}
