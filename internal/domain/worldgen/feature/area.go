// Package feature decorates the ground of chunks: ores, trees, plants, lakes and all else that Minecraft calls a feature.
package feature

import (
	"math"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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
	States  []State  // by y, z and x from the lowest block
	Biomes  []uint16 // of each block, in the same order
	Heights [maps][256]int32
	Tiles   []Tile
	Ticks   []Tick
	Beings  []*nbt.Compound
	Loose   []geom.BlockPos // blocks that have to look at their neighbours once the chunk is done

	alive    bool // the maps that follow changes are made
	biomesIn *Set // of the biomes of the chunk, made on first use
}

// biomeSet returns a set of the biomes that occur in the chunk. It is made once.
func (c *Chunk) biomeSet() *Set {
	if c.biomesIn == nil {
		var top uint16
		for _, b := range c.Biomes {
			top = max(top, b)
		}
		s := &Set{make([]uint64, (int(top)>>6)+1)}
		for _, b := range c.Biomes {
			s.words[b>>6] |= 1 << (b & 63)
		}
		c.biomesIn = s
	}
	return c.biomesIn
}

// Tile is what a block holds, such as the loot of a chest.
type Tile struct {
	X, Y, Z int32
	Data    *nbt.Compound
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
	X, Z        int32 // of the chunk in the middle
	Chunks      [9]*Chunk
	Warm        func(biome uint16, x, y, z int32) float32 // how warm a place of a biome is

	visits []*visit // that nobody uses now
	blob   blob
	grown  grown

	Lists       func(biome uint16, p *Placed) bool // whether a biome lists a feature, nil for any
	layerPlaces [][3]int32                         // of count_on_every_layer, used again
}

// NewArea puts the chunk in the middle and its neighbours together, by z and x from the lowest.
func NewArea(f *Facts, seed int64, bottom, top, sea int32, chunks [9]*Chunk) *Area {
	a := &Area{Facts: f, Seed: seed, Bottom: bottom, Top: top, Roof: top, SeaLevel: sea, X: chunks[4].X, Z: chunks[4].Z, Chunks: chunks}
	for _, c := range chunks {
		a.wake(c)
	}
	return a
}

// Measure makes the two maps of the ground.
func (a *Facts) Measure(c *Chunk, bottom int32) {
	a.measure(c, bottom, 1<<SurfaceOfGround|1<<FloorOfGround)
}

func (a *Area) wake(c *Chunk) {
	if !c.alive {
		a.measure(c, a.Bottom, living)
		c.alive = true
	}
}

// measure finds the first place above everything that each map counts.
func (a *Facts) measure(c *Chunk, bottom int32, kinds uint8) {
	for i := range 256 {
		left := kinds
		for y := len(c.States)>>8 - 1; y >= 0 && left != 0; y-- {
			for found := a.counts(c.States[y<<8|i]) & left; found != 0; found &= found - 1 {
				kind := bits.TrailingZeros8(found)
				c.Heights[kind][i] = bottom + int32(y) + 1
				left &^= 1 << kind
			}
		}
		for ; left != 0; left &= left - 1 {
			c.Heights[bits.TrailingZeros8(left)][i] = bottom
		}
	}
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
func (a *Area) Inside(x, y, z int32) bool { return y >= a.Bottom && y < a.Top && a.chunk(x, z) != nil }

// Get returns the state of a place. Above and below the world and too far away there is air.
func (a *Area) Get(x, y, z int32) State {
	c := a.chunk(x, z)
	if c == nil || y < a.Bottom || y >= a.Top {
		return a.Nothing
	}
	return c.States[(y-a.Bottom)<<8|z&15<<4|x&15]
}

// Set changes the state of a place and reports whether it could.
func (a *Area) Set(x, y, z int32, s State) bool {
	c := a.chunk(x, z)
	if c == nil || y < a.Bottom || y >= a.Top {
		return false
	}
	column := z&15<<4 | x&15
	at := &c.States[(y-a.Bottom)<<8|column]
	before := *at
	*at = s
	if a.Tall[before] && len(c.Tiles) > 0 && a.Block(before) != a.Block(s) {
		c.dropTile(x, y, z)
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
			*top = h + 1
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

// PutTile gives a block what it holds.
func (a *Area) PutTile(x, y, z int32, data *nbt.Compound) {
	if c := a.chunk(x, z); c != nil {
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
		return a.Bottom
	}
	return c.Heights[kind][z&15<<4|x&15]
}

// Biome returns the number of the biome of a place. Places above and below the world have that of the nearest block.
func (a *Area) Biome(x, y, z int32) uint16 {
	c := a.chunk(x, z)
	if c == nil {
		return 0
	}
	y = min(max(y, a.Bottom), a.Top-1)
	return c.Biomes[(y-a.Bottom)<<8|z&15<<4|x&15]
}
