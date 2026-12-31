package building

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// swap replaces a block by another, always or by chance, and may hide something in it.
func (p *Planner) swap(from string, chance float32, to, loot string) rules {
	in, err := p.book.Named(from)
	if err != nil {
		return nil
	}
	out, err := p.book.Parse("minecraft:" + to)
	if err != nil {
		return nil
	}
	return rules{{input: feature.Matching(in, chance), place: feature.Anything(p.book.Facts), out: out, loot: loot}}
}

type (
	// aging lets stone crack and gather moss.
	aging struct {
		moss                                         float32
		full, stairs, slabs, walls, obsidian         *feature.Set
		cracked, mossy, crying, mossySlab, mossyWall uint16
		brickStairs, mossyStairs                     uint16
		slab, brickSlab                              uint16
	}
	// sunken leaves lava where a block would not fill its place.
	sunken struct{ j *job }
	// blacken makes blackstone of stone.
	blacken struct{ p *Planner }
)

func newAging(j *job, moss float32) *aging {
	b := j.p.book
	full, _ := b.Named("stone_bricks", "stone", "chiseled_stone_bricks")
	obsidian, _ := b.Named("obsidian")
	return &aging{
		moss: moss, full: full, obsidian: obsidian, stairs: b.Tag("minecraft:stairs"), slabs: b.Tag("minecraft:slabs"), walls: b.Tag("minecraft:walls"),
		cracked: j.state("cracked_stone_bricks"), mossy: j.state("mossy_stone_bricks"), crying: j.state("crying_obsidian"), mossySlab: j.state("mossy_stone_brick_slab"),
		mossyWall: j.state("mossy_stone_brick_wall"), brickStairs: j.state("stone_brick_stairs"), mossyStairs: j.state("mossy_stone_brick_stairs"),
		slab: j.state("stone_slab"), brickSlab: j.state("stone_brick_slab"),
	}
}

func (p *aging) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	r, t := seeded(b.at), j.a.Table
	anyStairs := func(s uint16) uint16 {
		n := t.Turn(registry.State(s), side(r))
		return uint16(t.With(n, block.Half, [2]int{block.Upper, block.Lower}[r.IntN(2)]))
	}
	choose := func(plain, mossy [2]uint16) uint16 {
		if r.Float() < p.moss {
			return mossy[r.IntN(2)]
		}
		return plain[r.IntN(2)]
	}
	switch s := b.state; {
	case p.full.Has(s):
		if r.Float() < 0.5 {
			plain := [2]uint16{p.cracked, anyStairs(p.brickStairs)}
			b.state = choose(plain, [2]uint16{p.mossy, anyStairs(p.mossyStairs)})
		}
	case p.stairs.Has(s):
		if r.Float() < 0.5 {
			b.state = choose([2]uint16{p.slab, p.brickSlab}, [2]uint16{uint16(t.Copy(registry.State(s), registry.State(p.mossyStairs))), p.mossySlab})
		}
	case p.slabs.Has(s):
		if r.Float() < p.moss {
			b.state = uint16(t.Copy(registry.State(s), registry.State(p.mossySlab)))
		}
	case p.walls.Has(s):
		if r.Float() < p.moss {
			b.state = uint16(t.Copy(registry.State(s), registry.State(p.mossyWall)))
		}
	case p.obsidian.Has(s):
		if r.Float() < 0.15 {
			b.state = p.crying
		}
	}
	return true
}

func (p sunken) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	f := j.a.Fluid(j.a.Get(b.at.X, b.at.Y, b.at.Z))
	if f.Amount > 0 && j.a.Table.Liquid(f.Block) == block.Lava && !fills(j.a.Facts, b.state) {
		b.state, b.data = j.state("lava"), nil
	}
	return true
}

// fills reports whether the outline of a block is a whole cube.
func fills(f *feature.Facts, s uint16) bool {
	l := f.Data.Shapes[f.Info(s).Outline]
	return len(l) == 1 && l[0].Min == geom.Vec3{} && l[0].Max == geom.Vec3{X: 1, Y: 1, Z: 1}
}

var black = map[string]string{
	"cobblestone": "blackstone", "mossy_cobblestone": "blackstone", "stone": "polished_blackstone", "stone_bricks": "polished_blackstone_bricks",
	"mossy_stone_bricks": "polished_blackstone_bricks", "cobblestone_stairs": "blackstone_stairs", "mossy_cobblestone_stairs": "blackstone_stairs",
	"stone_stairs": "polished_blackstone_stairs", "stone_brick_stairs": "polished_blackstone_brick_stairs", "mossy_stone_brick_stairs": "polished_blackstone_brick_stairs",
	"cobblestone_slab": "blackstone_slab", "mossy_cobblestone_slab": "blackstone_slab", "smooth_stone_slab": "polished_blackstone_slab", "stone_slab": "polished_blackstone_slab",
	"stone_brick_slab": "polished_blackstone_brick_slab", "mossy_stone_brick_slab": "polished_blackstone_brick_slab", "stone_brick_wall": "polished_blackstone_brick_wall",
	"mossy_stone_brick_wall": "polished_blackstone_brick_wall", "cobblestone_wall": "blackstone_wall", "mossy_cobblestone_wall": "blackstone_wall",
	"chiseled_stone_bricks": "chiseled_polished_blackstone", "cracked_stone_bricks": "cracked_polished_blackstone_bricks", "iron_bars": "iron_chain",
}

func (p blacken) process(j *job, _ geom.BlockPos, b *tileBlock) bool {
	name := strings.TrimPrefix(string(p.p.Data.Blocks[j.a.Block(b.state)].Key), "minecraft:")
	to, ok := black[name]
	if !ok {
		return true
	}
	t, from := j.a.Table, registry.State(b.state)
	s := registry.State(j.state(to))
	for _, k := range [...]block.Property{block.Facing, block.Half, block.Type} {
		if t.Has(from, k) && t.Has(s, k) {
			s = t.With(s, k, t.Get(from, k))
		}
	}
	b.state = uint16(s)
	return true
}

// rackOrMagma reports whether there was something that it could take the place of. It draws in any case.
func (j *job) rackOrMagma(x, y, z int32, cold, nether bool) bool {
	s := "netherrack"
	if !cold && j.r.Float() < 0.07 {
		s = "magma_block"
	}
	a := j.a
	k := a.Get(x, y, z)
	if a.IsAir(k) || a.Block(k) == a.Block(j.state("obsidian")) || a.Tag("minecraft:features_cannot_replace").Has(k) || !nether && a.Block(k) == a.Block(j.state("lava")) {
		return false
	}
	return a.Set(x, y, z, j.state(s))
}

// drip lets a column of netherrack hang down, as far as there is ground.
func (j *job) drip(x, y, z int32, cold, nether bool) {
	if !j.rackOrMagma(x, y, z, cold, nether) {
		return
	}
	for n := 8; n > 0 && j.r.Float() < 0.5; n-- {
		if y--; !j.rackOrMagma(x, y, z, cold, nether) {
			return
		}
	}
}

func (j *job) spreadNetherrack(b Box, where string, cold, overgrown bool) {
	a, r := j.a, j.r
	never, obsidian := a.Tag("minecraft:features_cannot_replace"), a.Block(j.state("obsidian"))
	chances := [...]float32{1, 1, 1, 1, 1, 1, 1, 0.9, 0.9, 0.8, 0.7, 0.6, 0.4, 0.2}
	const reach = int32(len(chances))
	kind := feature.SurfaceOfGround
	if where == "on_ocean_floor" {
		kind = feature.FloorOfGround
	}
	mx, mz := b.X0+(b.X1-b.X0+1)/2, b.Z0+(b.Z1-b.Z0+1)/2
	less := r.IntN(max(1, 8-(b.X1-b.X0+1+b.Z1-b.Z0+1)/2/2))
	for x := mx - reach; x <= mx+reach; x++ {
		for z := mz - reach; z <= mz+reach; z++ {
			far := max(x-mx, mx-x) + max(z-mz, mz-z) + less
			if far >= reach || r.Double() >= float64(chances[far]) {
				continue
			}
			y := a.Height(kind, x, z) - 1
			if where != "on_land_surface" && where != "on_ocean_floor" {
				y = min(b.Y0, y)
			}
			if max(y-b.Y0, b.Y0-y) > 3 {
				continue
			}
			s := a.Get(x, y, z)
			f := a.Fluid(s)
			if s == a.Air || a.Block(s) == obsidian || never.Has(s) || where != "in_nether" && a.Table.Liquid(f.Block) == block.Lava && a.Is(s, registry.Liquid) {
				continue
			}
			j.rackOrMagma(x, y, z, cold, where == "in_nether")
			if overgrown {
				j.leaves(x, y, z)
			}
			j.drip(x, y-1, z, cold, where == "in_nether")
		}
	}
}

func (j *job) dripNetherrack(b Box, cold, nether bool) {
	rack := j.a.Block(j.state("netherrack"))
	for x := b.X0 + 1; x < b.X1; x++ {
		for z := b.Z0 + 1; z < b.Z1; z++ {
			if j.a.Block(j.a.Get(x, b.Y0, z)) == rack {
				j.drip(x, b.Y0-1, z, cold, nether)
			}
		}
	}
}

func (j *job) vine(x, y, z int32) {
	a := j.a
	s, vine := a.Get(x, y, z), registry.State(j.state("vine"))
	if a.IsAir(s) || a.Block(s) == a.Block(uint16(vine)) {
		return
	}
	to := side(j.r)
	n := block.Next(geom.BlockPos{X: x, Y: y, Z: z}, to)
	if a.IsAir(a.Get(n.X, n.Y, n.Z)) && block.Covers(block.Whole, to, a.Table.Walls(registry.State(s)), nil) {
		a.Set(n.X, n.Y, n.Z, uint16(a.Table.Put(vine, block.SideProperty(block.Opposite(to)), true)))
	}
}

func (j *job) leaves(x, y, z int32) {
	a := j.a
	if j.r.Float() < 0.5 && a.Block(a.Get(x, y, z)) == a.Block(j.state("netherrack")) && a.IsAir(a.Get(x, y+1, z)) {
		a.Set(x, y+1, z, uint16(a.Table.Put(registry.State(j.state("jungle_leaves")), block.Persistent, true)))
	}
}
