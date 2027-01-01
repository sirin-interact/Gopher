package feature

// What the Nether of 1.21.11 to 26.2 had as features of their own, which 26.3 puts together from others. They draw other numbers, or in another order, so the
// files of 26.3 cannot say them. Measured with 26.2 and src/measure/n_old_lab.py of the oracle, one feature in each chunk of a world of holes, block by block:
// 178 pillars (n_opil2.py), 60 pieces of glowstone (n_oglo.py), 209 clusters of columns (n_obas.py), 151 patches of plants (n_veg.py), 148 patches of twisting
// vines (n_otwi2.py, 13 more are only wrong from a column on that a neighbour reaches too) and 162 of weeping vines (n_owee.py). No other reading that was tried
// fits all of them, but for those that are the same.
// What they begin at, hold on to and stand on is what the files of 26.3 say. The labs showed it for netherrack, warped nylium, basalt, blackstone, bedrock and lava
// and that glowstone does not begin below soul sand, and the land of the game agrees with the rest as far as it has it.
// not measured: these at the lowest and the highest block of the world, and other fields than those that the game has for plants and twisting vines.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["glowstone_blob"] = (*Book).codedGlowstone
	kinds["basalt_columns"] = (*Book).codedColumns
	kinds["basalt_pillar"] = (*Book).codedPillar
	kinds["nether_forest_vegetation"] = (*Book).codedPlants
	kinds["twisting_vines"] = (*Book).twistingVines
	kinds["weeping_vines"] = (*Book).weepingVines
}

// less is the difference of two numbers, the first below plus and the second below minus.
type less struct{ plus, minus int32 }

func (l less) draw(r random.Source) int32 { n := r.IntN(l.plus); return n - r.IntN(l.minus) }
func (l less) span() (low, high int32)    { return 1 - l.minus, l.plus - 1 }

// below is a number from 0 down, of as many as it says.
type below int32

func (n below) draw(r random.Source) int32 { return -r.IntN(int32(n)) }
func (n below) span() (low, high int32)    { return 1 - int32(n), 0 }

// airs are all kinds of air.
func (b *Book) airs() *Set {
	return b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 })
}

// only fails when a field has another value than the one that was measured.
func (o *object) only(name string, want int32) {
	if n := o.integer(name); n != want {
		o.fail(fmt.Errorf("%w: %s with %s %d", ErrUnsupported, o.kind, name, n))
	}
}

// parsed takes the state of a name.
func (b *Book) parsed(o *object, name string) State {
	s, err := b.Parse("minecraft:" + name)
	o.fail(err)
	return s
}

func (b *Book) namedFor(o *object, names ...string) *Set {
	s, err := b.Named(names...)
	if o.fail(err); err != nil {
		return b.Blocks(nil)
	}
	return s
}

// codedBlob spreads below a roof of some kinds of rock.
type codedBlob struct {
	roof, air *Set
	spread
}

func (b *Book) codedGlowstone(o *object) (Feature, error) {
	glow := b.parsed(o, "glowstone")
	air := b.airs()
	return &codedBlob{b.namedFor(o, "netherrack", "basalt", "blackstone"), air,
		spread{of: single(glow), free: b.is(air, 0, 0, 0), near: b.Only(glow), xz: less{8, 8}, y: below(12), tries: 1500}}, o.end()
}

func (g *codedBlob) Place(a *Area, r random.Source, x, y, z int32) bool {
	return g.air.Has(a.Get(x, y, z)) && g.roof.Has(a.Get(x, y+1, z)) && g.spread.Place(a, r, x, y, z)
}

// codedColumns are of two kinds, but how high they are is drawn before the kind.
type codedColumns struct{ *columns }

func (b *Book) codedColumns(o *object) (Feature, error) {
	air, lava := b.airs(), b.namedFor(o, "lava")
	basalt := b.namedFor(o, "basalt")
	free := heightSets{within: b.merge(air, lava, func(p, q uint64) uint64 { return p | q }), beyond: air, heights: &heightRange{low: anchor{bottom: 1}, high: anchor{sea: 1}}}
	c := &columns{block: b.parsed(o, "basalt[axis=y]"), free: free, through: heightSets{within: basalt, beyond: basalt}, air: air, wide: o.sizes("reach"), tall: o.sizes("height"),
		shaky: b.namedFor(o, "lava", "bedrock", "magma_block", "soul_sand", "nether_bricks", "nether_brick_fence", "nether_brick_stairs", "nether_wart", "chest", "spawner")}
	return codedColumns{c}, o.end()
}

func (c codedColumns) Place(a *Area, r random.Source, x, y, z int32) bool {
	free, through, ok := c.starts(a, x, y, z)
	if !ok {
		return false
	}
	tall := c.tall.draw(r)
	if r.Float() < 0.9 {
		return c.groups(a, r, x, y, z, tall, 5, 50, &free, &through)
	}
	return c.groups(a, r, x, y, z, tall, 8, 15, &free, &through)
}

// codedPillar goes down from a roof with four thinner ones at its sides, each of which ends by luck, and stands on a heap.
type codedPillar struct {
	basalt State
	air    *Set
}

func (b *Book) codedPillar(o *object) (Feature, error) {
	return &codedPillar{b.parsed(o, "basalt[axis=y]"), b.airs()}, o.end()
}

// pillarSides are north, south, west and east.
var pillarSides = [4][2]int32{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

func (p *codedPillar) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !p.air.Has(a.Get(x, y, z)) || p.air.Has(a.Get(x, y+1, z)) {
		return false
	}
	on := [4]bool{true, true, true, true}
	for ; y >= a.Bottom && p.air.Has(a.Get(x, y, z)); y-- {
		a.Set(x, y, z, p.basalt)
		for i, side := range pillarSides {
			if on[i] = on[i] && r.IntN(10) != 0; on[i] {
				a.Set(x+side[0], y, z+side[1], p.basalt) // whatever is there
			}
		}
	}
	for _, side := range pillarSides { // feet beside the last block
		if r.Bool() {
			a.Set(x+side[0], y+1, z+side[1], p.basalt)
		}
	}
	for dx := int32(-3); dx <= 3; dx++ {
		for dz := int32(-3); dz <= 3; dz++ {
			if r.IntN(10) >= 10-max(dx*dz, -dx*dz) {
				continue
			}
			h := y
			for y-h < 3 && p.air.Has(a.Get(x+dx, h-1, z+dz)) {
				h--
			}
			if !p.air.Has(a.Get(x+dx, h-1, z+dz)) {
				a.Set(x+dx, h, z+dz, p.basalt)
			}
		}
	}
	return true
}

// codedPlants grow around a place on nylium. Which plant it is is drawn for each place, also where none can be.
type codedPlants struct {
	of          provider
	air, nylium *Set
}

func (b *Book) codedPlants(o *object) (Feature, error) {
	o.only("spread_width", 8)
	o.only("spread_height", 4)
	return &codedPlants{b.providerOf(o, "state_provider"), b.airs(), b.Tag("minecraft:nylium")}, o.end()
}

func (p *codedPlants) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !p.nylium.Has(a.Get(x, y-1, z)) {
		return false
	}
	any := false
	for range 64 {
		px := x + less{8, 8}.draw(r)
		py := y + less{4, 4}.draw(r)
		pz := z + less{8, 8}.draw(r)
		if s, ok := p.of.at(a, r, px, py, pz); ok && p.air.Has(a.Get(px, py, pz)) && a.survives(s, px, py, pz) {
			any = a.Set(px, py, pz, s) || any
		}
	}
	return any
}

// codedVine is a row of plants with a tip, whose age is drawn.
type codedVine struct {
	body  State
	tips  [9]State // of the ages 17 to 25
	air   *Set
	holds *Set // what it grows from
}

func (b *Book) codedVine(o *object, name string) codedVine {
	v := codedVine{body: b.parsed(o, name+"_plant"), air: b.airs()}
	for i := range v.tips {
		v.tips[i] = b.parsed(o, fmt.Sprintf("%s[age=%d]", name, 17+i))
	}
	return v
}

// length is mostly 1 to 8, sometimes twice that, and often only 1.
func (v *codedVine) length(r random.Source) int32 {
	n := 1 + r.IntN(8)
	if r.IntN(6) == 0 {
		n *= 2
	}
	if r.IntN(5) == 0 {
		n = 1
	}
	return n
}

// grow puts as much of a vine as there is room for.
func (v *codedVine) grow(a *Area, r random.Source, x, y, z, step, long int32) {
	for ; v.air.Has(a.Get(x, y, z)); y += step {
		if long--; long == 0 || !v.air.Has(a.Get(x, y+step, z)) {
			a.Set(x, y, z, v.tips[r.IntN(9)])
			return
		}
		a.Set(x, y, z, v.body)
	}
}

type twistingVines struct{ codedVine }

func (b *Book) twistingVines(o *object) (Feature, error) {
	o.only("spread_width", 8)
	o.only("spread_height", 4)
	o.only("max_height", 8)
	v := &twistingVines{b.codedVine(o, "twisting_vines")}
	v.holds = b.namedFor(o, "netherrack", "warped_nylium", "warped_wart_block")
	return v, o.end()
}

func (v *twistingVines) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !v.air.Has(a.Get(x, y, z)) || !v.holds.Has(a.Get(x, y-1, z)) {
		return false
	}
	for range 64 {
		px := x + random.Between(r, -8, 8)
		py := y + random.Between(r, -4, 4)
		pz := z + random.Between(r, -8, 8)
		for py > a.Bottom && v.air.Has(a.Get(px, py-1, pz)) {
			py--
		}
		if v.air.Has(a.Get(px, py, pz)) && v.holds.Has(a.Get(px, py-1, pz)) {
			v.grow(a, r, px, py, pz, 1, v.length(r))
		}
	}
	return true
}

// weepingVines are warts below a roof, and vines that hang from them and from the roof.
type weepingVines struct {
	codedVine
	warts spread
}

func (b *Book) weepingVines(o *object) (Feature, error) {
	v := &weepingVines{codedVine: b.codedVine(o, "weeping_vines")}
	v.holds = b.namedFor(o, "netherrack", "nether_wart_block")
	v.warts = spread{of: single(b.parsed(o, "nether_wart_block")), free: b.is(v.air, 0, 0, 0), near: v.holds, xz: less{6, 6}, y: less{2, 5}, tries: 200}
	return v, o.end()
}

func (v *weepingVines) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !v.air.Has(a.Get(x, y, z)) || !v.holds.Has(a.Get(x, y+1, z)) {
		return false
	}
	v.warts.Place(a, r, x, y, z)
	for range 100 {
		px := x + less{8, 8}.draw(r)
		py := y + less{2, 7}.draw(r)
		pz := z + less{8, 8}.draw(r)
		if v.air.Has(a.Get(px, py, pz)) && v.holds.Has(a.Get(px, py+1, pz)) {
			v.grow(a, r, px, py, pz, -1, v.length(r)+1)
		}
	}
	return true
}
