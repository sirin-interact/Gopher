// Package feature decorates the ground of chunks: ores, trees, plants, lakes and all else that Minecraft calls a feature.
package feature

import (
	"math"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// State is a block state as chunks hold it.
type State = uint16

// Kinds of height maps, as the game numbers them. Those of the ground stay as they were before the features.
const (
	SurfaceOfGround = iota // the highest block or fluid of the ground alone
	Surface                // the highest block or fluid
	FloorOfGround          // the highest block of the ground alone that stops movement
	Floor                  // the highest block that stops movement
	Blocking               // the highest block that stops movement, or fluid
	BlockingNoLeaves
	maps
)

// The maps that follow each change. The other two belong to the ground.
const living = 1<<Surface | 1<<Floor | 1<<Blocking | 1<<BlockingNoLeaves

// Chunk is a chunk under construction.
type Chunk struct {
	X, Z    int32
	States  []State         // by y, z and x from the lowest block
	Biomes  []uint16        // of each block, in the same order. Other chunks may have the same slice, so nobody writes to it
	Learn   func() []uint16 // returns the biomes for somebody who asks for one while there are none, which few features do. Or nil
	Cubes   []uint16        // the biome of each cube of four blocks for versions that keep no more, by y, z and x, or nil
	Plain   bool            // all blocks have the same biome. If it is not set they may have too
	Heights [maps][256]int32
	Above   int32 // there is only air from this height on when the chunk is measured, or 0 if nobody knows
	Tiles   []Tile
	Ticks   []Tick
	Beings  []*nbt.Compound
	Loose   []geom.BlockPos // blocks that have to look at their neighbours once the chunk is done
	Ruins   *nbt.Compound   // what the chunk is saved with about structures, for whoever gets it in the end

	late     uint8 // the maps of the ground that nobody has asked for yet, in a chunk of a living world
	alive    bool  // the maps that follow changes are made
	biomesIn *Set  // of the biomes of the chunk, made on first use
	firm     int   // where in the states a block was that is no air, which hollow asks first
}

// biomeSet returns a set of the biomes that occur in the chunk. It is made once.
func (c *Chunk) biomeSet() *Set {
	if c.biomesIn == nil {
		if c.Biomes == nil {
			c.learn()
		}
		some := c.Biomes
		if c.Plain {
			some = some[:1]
		}
		c.biomesIn = makeBiomeSet(some)
	}
	return c.biomesIn
}

func (c *Chunk) learn() {
	if c.Learn != nil {
		c.Biomes = c.Learn()
	}
}

// makeBiomeSet looks at four blocks at a time, as neighbours nearly always have the same biome.
func makeBiomeSet(biomes []uint16) *Set {
	s := &Set{words: make([]uint64, 1)}
	if len(biomes) == 0 {
		return s // as wide as the set of no biome at all
	}
	b := biomes[0]
	if w := int(b) >> 6; w > 0 {
		s.words = make([]uint64, w+1)
	}
	s.words[b>>6] |= 1 << (b & 63)
	n := len(biomes)
	i := 1
	for ; i+3 < n; i += 4 {
		n0, n1, n2, n3 := biomes[i], biomes[i+1], biomes[i+2], biomes[i+3]
		if (n0^b)|(n1^b)|(n2^b)|(n3^b) == 0 {
			continue // the four have the biome of the block before, as nearly always
		}
		top := max(max(n0, n1), max(n2, n3))
		if w := int(top) >> 6; w >= len(s.words) {
			wide := make([]uint64, w+1)
			copy(wide, s.words)
			s.words = wide
		}
		for _, g := range [...]uint16{n0, n1, n2, n3} {
			s.words[g>>6] |= 1 << (g & 63)
		}
		b = n3
	}
	for ; i < n; i++ {
		n := biomes[i]
		if n != b {
			if w := int(n) >> 6; w >= len(s.words) {
				wide := make([]uint64, w+1)
				copy(wide, s.words)
				s.words = wide
			}
			s.words[n>>6] |= 1 << (n & 63)
			b = n
		}
	}
	return s
}

// Tile is what a block holds, such as the loot of a chest.
type Tile struct {
	X, Y, Z int32
	Data    *nbt.Compound // nil for what a block of its kind holds when it is new
}

// Tick is a block or fluid that wants to be looked at when the chunk is part of the world.
type Tick struct {
	X, Y, Z int32
	Fluid   bool
	Kind    registry.ID
	Delay   int32
}

// Area is a chunk with the eight around it. Features of the middle one may change all of them.
type Area struct {
	*Facts
	Seed        int64
	Bottom, Top int32 // the lowest block and the one above the highest
	Roof        int32 // the height up to which ground is made, from which heights below the top count. In the nether it is lower than Top
	SeaLevel    int32
	X, Z        int32                                     // of the chunk in the middle
	Chunks      [9]*Chunk                                 // some may be nil in a part of living land, see IsLocal
	Beyond      bool                                      // somebody asked for a block that the area does not have
	Oldest      bool                                      // the world draws its numbers from the oldest generator, as the nether and the end do
	Warm        func(biome uint16, x, y, z int32) float32 // how warm a place of a biome is
	Scrambled   int64                                     // what climate.Scramble makes of the seed, for versions whose chunks keep biomes of cubes
	Older       bool                                      // the version is one before 26.4
	Bright      bool                                      // every place counts as lit by the sky while the land is made, also in caves: in the overworld before 26.4

	visits []*visit // that nobody uses now
	blob   blob
	grown  grown
	shared random.Place // see Shared
	begun  bool

	charges []sculkCharge // of a patch of sculk, used again

	Lists       func(biome uint16, p *Placed) bool // whether a biome lists a feature, nil for any
	layerPlaces [][3]int32                         // of count_on_every_layer, used again
}

// NewArea puts the chunk in the middle and its neighbours together, by z and x from the lowest.
func NewArea(f *Facts, seed int64, bottom, top, sea int32, chunks [9]*Chunk) *Area {
	a := &Area{Facts: f, Seed: seed, Bottom: bottom, Top: top, Roof: top, SeaLevel: sea, X: chunks[4].X, Z: chunks[4].Z, Chunks: chunks}
	for _, c := range chunks {
		if c != nil {
			a.wake(c)
		}
	}
	return a
}

// local is how a feature says that it only reads and changes blocks around its place, and each of them by Get and Set. Then it may try in a part
// of the land first, which is much faster in a living world: Beyond says whether it has to begin again in all of it.
type local interface{ local() }

// IsLocal reports whether a feature may try in a part of the land first.
func IsLocal(f Feature) bool { _, is := f.(local); return is }

// Measure makes the two maps of the ground.
func (a *Facts) Measure(c *Chunk, bottom int32) {
	a.measure(c, bottom, 1<<SurfaceOfGround|1<<FloorOfGround)
}

// MeasureLiving makes a chunk one of a living world whose maps nobody has at hand.
func (a *Facts) MeasureLiving(c *Chunk, bottom int32) {
	a.measure(c, bottom, living)
	c.Living()
}

func (a *Area) wake(c *Chunk) {
	if !c.alive {
		a.measure(c, a.Bottom, living)
		c.alive = true
	}
}

// measure finds the first place above everything that each map counts. It reads whole layers from the top, as they lie in memory, and
// stops when no column waits for anything.
func (a *Facts) measure(c *Chunk, bottom int32, kinds uint8) {
	var open [256]uint8 // the maps that each column still waits for
	for i := range open {
		open[i] = kinds
	}
	left, top := 256, len(c.States)>>8
	if c.Above != 0 {
		top = min(top, int(c.Above-bottom))
	}
	for y := top - 1; y >= 0 && left > 0; y-- {
		layer, height := c.States[y<<8:][:256], bottom+int32(y)+1
		for x := 0; x < 256; x += 4 {
			s := layer[x]
			if s == layer[x+1] && s == layer[x+2] && s == layer[x+3] && a.maps[s]&kinds == 0 {
				continue // as the air above the ground
			}
			for i := x; i < x+4; i++ {
				if found := a.maps[layer[i]] & open[i]; found != 0 {
					if open[i] &^= found; open[i] == 0 {
						left--
					}
					for ; found != 0; found &= found - 1 {
						c.Heights[bits.TrailingZeros8(found)][i] = height
					}
				}
			}
		}
	}
	for i, rest := range open {
		for ; rest != 0; rest &= rest - 1 {
			c.Heights[bits.TrailingZeros8(rest)][i] = bottom
		}
	}
}

// Living says that the chunk is part of a living world, which has the maps that follow changes, but none of the ground. Those become what the
// others are when somebody asks for them first, and stay so, as the paintings of the game in such land say (TestDrawn of chunks).
func (c *Chunk) Living() { c.alive, c.late = true, 1<<SurfaceOfGround|1<<FloorOfGround }

// settle makes a late map. The two kinds count the same blocks as those one further, in all states.
func (c *Chunk) settle(kind int) {
	c.Heights[kind] = c.Heights[kind+1]
	c.late &^= 1 << kind
}

// chunk returns the chunk of a place, or nil when it is too far away.
func (a *Area) chunk(x, z int32) *Chunk {
	i, k := x>>4-a.X+1, z>>4-a.Z+1
	if uint32(i) > 2 || uint32(k) > 2 {
		return nil
	}
	return a.Chunks[k*3+i]
}

// Inside reports whether features may read and change a place.
func (a *Area) Inside(x, y, z int32) bool {
	is := y >= a.Bottom && y < a.Top && a.chunk(x, z) != nil
	a.Beyond = a.Beyond || !is
	return is
}

// Get returns the state of a place. Above and below the world and too far away there is air.
func (a *Area) Get(x, y, z int32) State {
	c := a.chunk(x, z)
	if c == nil || y < a.Bottom || y >= a.Top {
		a.Beyond = true
		return a.Nothing
	}
	return c.States[(y-a.Bottom)<<8|z&15<<4|x&15]
}

// seen returns the state that the game sees where s stands. A section of 16 blocks in each direction that has nothing but kinds of air is plain air for it, whatever kind
// it is, and plain air put there changes nothing (measured with src/measure/e_odd.py, e_oddn.py and e_odd2.py of the oracle, and 432 cells in labf/e_blank_*.json). It only
// matters to those who tell the kinds apart.
func (a *Area) seen(s State, x, y, z int32) State {
	if s == a.CaveAir || s == a.Nothing {
		if c := a.chunk(x, z); c != nil && y >= a.Bottom && y < a.Top {
			for _, other := range c.States[(y-a.Bottom)>>4<<12:][:1<<12] {
				if !a.IsAir(other) {
					return s
				}
			}
			return a.Air
		}
	}
	return s
}

// picky reports whether a set tells plain air from that of caves.
func (a *Facts) picky(s *Set) bool {
	return s.Has(a.Air) != s.Has(a.CaveAir) || s.Has(a.Air) != s.Has(a.Nothing)
}

// Set changes the state of a place and reports whether it could.
func (a *Area) Set(x, y, z int32, s State) bool {
	c := a.chunk(x, z)
	if c == nil || y < a.Bottom || y >= a.Top {
		a.Beyond = true
		return false
	}
	column := z&15<<4 | x&15
	at := &c.States[(y-a.Bottom)<<8|column]
	before := *at
	if s == a.Air && before != s && a.IsAir(before) && a.hollow(c, int(y-a.Bottom)>>4) {
		return true
	}
	*at = s
	if (a.Tall[before] || a.Tall[s]) && a.Block(before) != a.Block(s) {
		c.dropTile(x, y, z)
		if a.Tall[s] {
			c.Tiles = append(c.Tiles, Tile{X: x, Y: y, Z: z}) // it holds what every new one does, until PutTile gives it more
		}
	}
	was, now := a.counts(before), a.counts(s)
	for differ := (was ^ now) & living; differ != 0; differ &= differ - 1 {
		kind := bits.TrailingZeros8(differ)
		top := &c.Heights[kind][column]
		if now>>kind&1 != 0 {
			*top = max(*top, y+1)
		} else if *top == y+1 {
			h := y - 1 // y stays what it is for the other maps
			for h >= a.Bottom && a.counts(c.States[(h-a.Bottom)<<8|column])>>kind&1 == 0 {
				h--
			}
			a.Beyond = a.Beyond || h < a.Bottom
			*top = h + 1
		}
	}
	return true
}

// hollow reports whether a section of a chunk holds nothing but air of any kind. Then the usual air does not replace another kind: at a bastion of 26.2 two cells stay cave_air below the air
// of a template, which puts ice there when it has that in place of air (ost_two.py). The air of caves comes in such a section too (49 cells of a mineshaft).
func (a *Area) hollow(c *Chunk, section int) bool {
	if c.firm>>12 == section && !a.IsAir(c.States[c.firm]) {
		return false
	}
	for i, s := range c.States[section<<12 : min((section+1)<<12, len(c.States))] {
		if !a.IsAir(s) {
			c.firm = section<<12 | i
			return false
		}
	}
	return true
}

func (c *Chunk) dropTile(x, y, z int32) {
	for i := range c.Tiles {
		if t := &c.Tiles[i]; t.X == x && t.Y == y && t.Z == z {
			c.Tiles = append(c.Tiles[:i], c.Tiles[i+1:]...)
			return
		}
	}
}

// Tile returns what a block holds, or nil.
func (a *Area) Tile(x, y, z int32) *nbt.Compound {
	if c := a.chunk(x, z); c != nil {
		for i := range c.Tiles {
			if t := &c.Tiles[i]; t.X == x && t.Y == y && t.Z == z {
				return t.Data
			}
		}
	}
	return nil
}

// PutTile gives a block what it holds, which takes the name of its kind from the block when it has none. Without data it holds
// what every new one does.
func (a *Area) PutTile(x, y, z int32, data *nbt.Compound) {
	if c := a.chunk(x, z); c != nil {
		// Files of structures and lists of changes may leave it out. A name that is there stays, as a block may hold what one before it did.
		if kind := a.Data.Blocks[a.Block(a.Get(x, y, z))].Entity; data != nil && !data.Has("id") && kind != registry.None {
			data = data.Copy().Put("id", string(a.Data.Reg["minecraft:block_entity_type"].Key(kind))) // a copy, as it may belong to many
		}
		c.dropTile(x, y, z)
		c.Tiles = append(c.Tiles, Tile{x, y, z, data})
	}
}

// PutBody puts an entity into the chunk that it stands in.
func (a *Area) PutBody(x, z float64, data *nbt.Compound) {
	if c := a.chunk(int32(math.Floor(x)), int32(math.Floor(z))); c != nil {
		c.Beings = append(c.Beings, data)
	}
}

// FitLater has a block look at its neighbours once the chunk is done.
func (a *Area) FitLater(x, y, z int32) {
	if c := a.chunk(x, z); c != nil {
		c.Loose = append(c.Loose, geom.BlockPos{X: x, Y: y, Z: z})
	}
}

// WakeOnce forgets blocks and fluids that are to be looked at more than once, as the game has each of them once.
func (c *Chunk) WakeOnce() {
	if len(c.Ticks) < 2 {
		return
	}
	type mark struct {
		x, y, z int32
		fluid   bool
		kind    registry.ID
	}
	known, kept := make(map[mark]struct{}, len(c.Ticks)), c.Ticks[:0]
	for _, t := range c.Ticks {
		m := mark{t.X, t.Y, t.Z, t.Fluid, t.Kind}
		if _, twice := known[m]; !twice {
			known[m] = struct{}{}
			kept = append(kept, t)
		}
	}
	c.Ticks = kept
}

// Later has a block or fluid looked at once the chunk is part of the world.
func (a *Area) Later(x, y, z int32, fluid bool, kind registry.ID, delay int32) {
	if c := a.chunk(x, z); c != nil {
		c.Ticks = append(c.Ticks, Tick{x, y, z, fluid, kind, delay})
	}
}

// Height returns the first place above everything that a map counts.
func (a *Area) Height(kind int, x, z int32) int32 {
	c := a.chunk(x, z)
	if c == nil {
		a.Beyond = true
		return a.Bottom
	}
	if c.late>>kind&1 != 0 {
		c.settle(kind)
	}
	return c.Heights[kind][z&15<<4|x&15]
}

// Biome returns the number of the biome of a place. Places above and below the world have that of the nearest block. In versions that keep biomes for cubes only, they
// have that of the nearest cube for their own height: src/measure/old_who.py of the oracle has 32 wrong blocks of emerald, whose places go up to 480, in 15 areas of 26.3
// with the nearest block, and none so.
func (a *Area) Biome(x, y, z int32) uint16 {
	c := a.chunk(x, z)
	if c == nil {
		a.Beyond = true
		return 0
	}
	if c.Cubes != nil && (y < a.Bottom || y >= a.Top) {
		qx, qy, qz := climate.Zoom(a.Scrambled, x, y, z)
		if by := a.chunk(qx<<2, qz<<2); by != nil && by.Cubes != nil {
			qy = min(max(qy, a.Bottom>>2), a.Top>>2-1) - a.Bottom>>2
			return by.Cubes[qy<<4|qz&3<<2|qx&3]
		}
	}
	if c.Biomes == nil {
		if c.learn(); c.Biomes == nil {
			a.Beyond = true
			return 0
		}
	}
	y = min(max(y, a.Bottom), a.Top-1)
	return c.Biomes[(y-a.Bottom)<<8|z&15<<4|x&15]
}
