package feature

// What the overworld of 1.21.11 to 26.2 had as features of their own, which 26.3 puts together from others that draw other numbers. Measured with 26.2 and
// src/measure/old_sea.py of the oracle, one feature in each chunk on hilly ground of 12 kinds: 1600 places of kelp (old_kelp2.py), 1444 of seagrass and 784 of sea
// pickles (old_grass.py), 502 coral trees, 467 claws and 445 mushrooms (old_coral.py), and 642 desert wells (old_well.py, old_well2.py). All are the same block by
// block, and no other reading that was tried fits all of them but for those that say the same.
// The chance of tall seagrass and the first number of a kelp were decided by natural land, as only the next plant shows how many numbers the one before took: 4 wrong
// blocks of 14,155,776 in nine places by the sea, 11,302 with a float for the chance and 15,924 when kelp draws before it is known to stay.

import (
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["kelp"] = (*Book).codedKelp
	kinds["seagrass"] = (*Book).codedSeagrass
	kinds["sea_pickle"] = (*Book).codedPickles
	kinds["coral_mushroom"] = (*Book).coralMushroom
	kinds["desert_well"] = (*Book).codedWell
}

// water are the states that are nothing but water.
func (b *Book) water(o *object) *Set { return b.namedFor(o, "water") }

// codedKelp is a row of plants with a tip, whose age is drawn.
type codedKelp struct {
	body  State
	tips  [4]State // of the ages 20 to 23
	water *Set
}

func (b *Book) codedKelp(o *object) (Feature, error) {
	k := &codedKelp{body: b.parsed(o, "kelp_plant"), water: b.water(o)}
	for i := range k.tips {
		k.tips[i] = b.parsed(o, "kelp[age="+string(rune('2'))+string(rune('0'+i))+"]")
	}
	return k, o.end()
}

// Place puts it on the floor as it is by then, which a geode may have changed since the map that the file names was made: three chunks of 26.2 with one in the floor of the sea
// (src/measure/old_luk.py of the oracle).
func (k *codedKelp) Place(a *Area, r random.Source, x, _, z int32) bool {
	y := a.Height(Floor, x, z)
	if !k.water.Has(a.Get(x, y, z)) || !a.survives(k.body, x, y, z) {
		return false
	}
	long := 1 + r.IntN(10)
	// There is one more block of water above the tip where there can be.
	for ; long > 0 && k.water.Has(a.Get(x, y+2, z)); long-- {
		a.Set(x, y, z, k.body)
		y++
	}
	a.Set(x, y, z, k.tips[r.IntN(4)])
	return true
}

// codedSeagrass is one plant somewhere around its place, at the bottom of the sea.
type codedSeagrass struct {
	chance           float64 // that it is a tall one
	short, low, high State
	water            *Set
}

func (b *Book) codedSeagrass(o *object) (Feature, error) {
	s := &codedSeagrass{o.number("probability"), b.parsed(o, "seagrass"), b.parsed(o, "tall_seagrass[half=lower]"), b.parsed(o, "tall_seagrass[half=upper]"), b.water(o)}
	return s, o.end()
}

func (s *codedSeagrass) Place(a *Area, r random.Source, x, _, z int32) bool {
	x += less{8, 8}.draw(r)
	z += less{8, 8}.draw(r)
	y := a.Height(Floor, x, z)
	if !s.water.Has(a.Get(x, y, z)) {
		return false
	}
	if r.Double() >= s.chance {
		return a.survives(s.short, x, y, z) && a.Set(x, y, z, s.short)
	}
	if !a.survives(s.low, x, y, z) || !s.water.Has(a.Get(x, y+1, z)) {
		return false
	}
	return a.Set(x, y, z, s.low) && a.Set(x, y+1, z, s.high)
}

// pickles are the states of one to four sea pickles in water.
func (b *Book) pickles(o *object) (l [4]State) {
	for i := range l {
		l[i] = b.parsed(o, "sea_pickle[waterlogged=true,pickles="+string(rune('1'+i))+"]")
	}
	return l
}

// codedPickles are as many tries around a place. How many pickles come together is drawn for each try.
type codedPickles struct {
	tries   ints
	pickles [4]State
	water   *Set
}

func (b *Book) codedPickles(o *object) (Feature, error) {
	return &codedPickles{o.ints("count"), b.pickles(o), b.water(o)}, o.end()
}

func (p *codedPickles) Place(a *Area, r random.Source, x, _, z int32) bool {
	any := false
	for range p.tries.draw(r) {
		px := x + less{8, 8}.draw(r)
		pz := z + less{8, 8}.draw(r)
		y, s := a.Height(Floor, px, pz), p.pickles[r.IntN(4)]
		if p.water.Has(a.Get(px, y, pz)) && a.survives(s, px, y, pz) {
			any = a.Set(px, y, pz, s) || any
		}
	}
	return any
}

// codedCoral is what the corals have in common: a colour for all blocks of one, and what may grow on each of them.
type codedCoral struct {
	blocks, plants []State
	walls          [4][]State // by side, from the north on
	pickles        [4]State
	water, gives   *Set // gives is what a block takes the place of
}

// coralShape is how the blocks lie.
type coralShape uint8

const (
	treeShape coralShape = iota
	clawShape
	mushroomShape
)

type codedCorals struct {
	codedCoral
	shape coralShape
}

func (b *Book) coralMushroom(o *object) (Feature, error) { return b.codedCoral(o, mushroomShape) }

func (b *Book) codedCoral(o *object, shape coralShape) (Feature, error) {
	c := &codedCorals{shape: shape, codedCoral: codedCoral{water: b.water(o), pickles: b.pickles(o)}}
	all := func(tag string) (l []State) {
		ids, err := b.idsOf("#minecraft:" + tag)
		o.fail(err)
		for _, id := range ids {
			l = append(l, State(b.Data.Blocks[id].Default))
		}
		return l
	}
	c.blocks, c.plants = all("coral_blocks"), all("corals")
	for i, side := range [4]string{"north", "east", "south", "west"} {
		for _, s := range all("wall_corals") {
			c.walls[i] = append(c.walls[i], b.With(s, "facing", side))
		}
	}
	c.gives = b.merge(c.water, b.Tag("minecraft:corals"), func(p, q uint64) uint64 { return p | q })
	if o.err == nil && (len(c.blocks) == 0 || len(c.plants) == 0 || len(c.walls[0]) == 0) {
		return nil, o.unknown("coral without blocks for")
	}
	return c, o.end()
}

// painted is a coral with its colour.
type painted struct {
	*codedCoral
	block State
}

func (c *codedCorals) Place(a *Area, r random.Source, x, y, z int32) bool {
	p := painted{&c.codedCoral, c.blocks[r.IntN(int32(len(c.blocks)))]}
	switch c.shape {
	case treeShape:
		return growCoralTree(p, a, r, x, y, z)
	case clawShape:
		return growCoralClaw(p, a, r, x, y, z)
	}
	// The mushroom is the shell of a box without its edges and with some holes, and hangs a little below the place.
	tall := 3 + r.IntN(3)
	wide := 3 + r.IntN(3)
	deep := 3 + r.IntN(3)
	y -= 1 + r.IntN(3)
	for dx := range wide + 1 {
		for dy := range tall + 1 {
			for dz := range deep + 1 {
				ends := 0
				if dx == 0 || dx == wide {
					ends++
				}
				if dy == 0 || dy == tall {
					ends++
				}
				if dz == 0 || dz == deep {
					ends++
				}
				if ends == 1 && r.Float() >= 0.1 {
					p.Place(a, r, x+dx, y+dy, z+dz)
				}
			}
		}
	}
	return true
}

// Place puts one block where there is water, also above it, and lets something grow on it.
func (p painted) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !p.gives.Has(a.Get(x, y, z)) || !p.water.Has(a.Get(x, y+1, z)) {
		return false
	}
	a.Set(x, y, z, p.block)
	if r.Float() < 0.25 {
		a.Set(x, y+1, z, p.plants[r.IntN(int32(len(p.plants)))])
	} else if r.Float() < 0.05 {
		a.Set(x, y+1, z, p.pickles[r.IntN(4)])
	}
	for i, side := range compass {
		if px, pz := x+side[0], z+side[1]; r.Float() < 0.2 && p.water.Has(a.Get(px, y, pz)) {
			a.Set(px, y, pz, p.walls[i][r.IntN(int32(len(p.walls[i])))])
		}
	}
	return true
}

// codedWell is a well in the desert.
type codedWell struct {
	states     [256]State // by the letters of wellLayers
	sand, air  *Set
	suspicious State
}

// wellLayers are the blocks of a well from three below its place on, each layer from the north west: S is sandstone, s a slab of it, w water and d sand.
var wellLayers = [7]string{
	"SSSSSSSSSSSSSSSSSSSSSSSSS",
	"SSSSSSSdSSSdddSSSdSSSSSSS",
	"SSSSSSSwSSSwwwSSSwSSSSSSS",
	"SSsSSSS SSs   sSS SSSSsSS",
	"      S S       S S      ",
	"      S S       S S      ",
	"      sss  sSs  sss      ",
}

// wellSand are the places for the block that hides something, in the layer with sand and in the one below it.
var wellSand = [5][2]int32{{0, 0}, {1, 0}, {0, 1}, {-1, 0}, {0, -1}}

func (b *Book) codedWell(o *object) (Feature, error) {
	w := &codedWell{air: b.airs(), sand: b.namedFor(o, "sand"), suspicious: b.parsed(o, "suspicious_sand")}
	w.states['S'], w.states['s'] = b.parsed(o, "sandstone"), b.parsed(o, "sandstone_slab")
	w.states['w'], w.states['d'] = b.parsed(o, "water"), b.parsed(o, "sand")
	return w, o.end()
}

func (w *codedWell) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !w.sand.Has(a.Get(x, y-1, z)) {
		return false
	}
	for dx := int32(-2); dx <= 2; dx++ {
		for dz := int32(-2); dz <= 2; dz++ {
			if w.air.Has(a.Get(x+dx, y-2, z+dz)) && w.air.Has(a.Get(x+dx, y-3, z+dz)) {
				return false // it would hang over a hole
			}
		}
	}
	for layer, blocks := range wellLayers {
		for i := range len(blocks) {
			if c := blocks[i]; c != ' ' {
				a.Set(x+int32(i%5)-2, y+int32(layer)-3, z+int32(i/5)-2, w.states[c])
			}
		}
	}
	for dy := int32(-2); dy >= -3; dy-- {
		at := wellSand[r.IntN(5)]
		px, py, pz := x+at[0], y+dy, z+at[1]
		a.Set(px, py, pz, w.suspicious)
		// The seed of what it hides is the place itself, in the form in which the game keeps places.
		seed := int64(px)<<38 | int64(pz)&(1<<26-1)<<12 | int64(py)&(1<<12-1)
		a.PutTile(px, py, pz, nbt.NewCompound().Put("LootTable", "minecraft:archaeology/desert_well").Put("LootTableSeed", seed))
	}
	return true
}
