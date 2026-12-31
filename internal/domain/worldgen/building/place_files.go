package building

import (
	"math"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// settled is the height that a piece gets from the first of its chunks that is decorated. The others follow it.
type settled struct {
	sync.Mutex
	known bool
	y     int32
}

func (s *settled) at(find func() int32) int32 {
	s.Lock()
	defer s.Unlock()
	if !s.known {
		s.y, s.known = find(), true
	}
	return s.y
}

func (p *filePiece) place(j *job) {
	o := &order{at: p.at, how: p.posture, loose: true}
	switch p.kind {
	case "minecraft:iglu":
		p.placeIgloo(j, o)
	case "minecraft:shipwreck":
		o.procs = []processor{j.p.noAir}
		o.at.Y = p.settled.at(func() int32 { return p.wreckHeight(j) })
		j.lay(p.t, o)
		j.markers(p.t, o, func(name string, at geom.BlockPos) {
			if of, ok := strings.CutSuffix(name, "_chest"); ok {
				at.Y--
				j.loot(at, "minecraft:chests/shipwreck_"+of)
			}
		})
	case "minecraft:nefos":
		o.procs = []processor{j.p.noAir}
		k := *j
		k.box = k.box.with(p.Box())
		k.lay(p.t, o)
		p.driedGhast(j)
	case "minecraft:orp":
		p.placeRuin(j, o)
	case "minecraft:rupo":
		p.placePortal(j, o)
	case "minecraft:ecp":
		p.placeCity(j, o)
	case "minecraft:wmp":
		p.placeMansion(j, o)
	}
}

// markers goes through the structure blocks of a template that stand for something else.
func (j *job) markers(t *template, o *order, do func(name string, at geom.BlockPos)) {
	for i := range t.Cells {
		c := &t.Cells[i]
		if c.Data == nil {
			continue
		}
		name, ok := c.Data.String("metadata")
		if !ok {
			continue
		}
		at := o.how.block(c.At)
		at.X, at.Y, at.Z = at.X+o.at.X, at.Y+o.at.Y, at.Z+o.at.Z
		if j.box.has(at.X, at.Y, at.Z) {
			do(name, at)
		}
	}
}

// loot fills a chest that is there already.
func (j *job) loot(at geom.BlockPos, table string) bool {
	if !j.p.containers.Has(j.a.Get(at.X, at.Y, at.Z)) {
		return false
	}
	j.fill(at, table, j.r.Long())
	return true
}

// fill gives a block that can hold something its table and the seed for it.
func (j *job) fill(at geom.BlockPos, table string, seed int64) {
	s := j.a.Get(at.X, at.Y, at.Z)
	c := j.a.Tile(at.X, at.Y, at.Z)
	if c == nil {
		c = nbt.NewCompound().Put("id", string(j.p.Data.Reg["minecraft:block_entity_type"].Key(j.p.Data.Blocks[j.a.Block(s)].Entity)))
	} else {
		c = c.Copy()
	}
	j.a.PutTile(at.X, at.Y, at.Z, c.Put("LootTable", table).Put("LootTableSeed", seed))
}

func (j *job) state(name string) uint16 {
	s, err := j.p.book.Parse("minecraft:" + name)
	if err != nil {
		return j.a.Air
	}
	return s
}

// being puts a mob into the middle of a block. The game gives it the rest when it comes into the world.
func (j *job) being(name string, at geom.BlockPos, stays bool) *nbt.Compound {
	x, z := float64(at.X)+0.5, float64(at.Z)+0.5
	c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", nbt.NewList(nbt.Double, x, float64(at.Y), z)).Put("Rotation", nbt.NewList(nbt.Float, float32(0), float32(0)))
	if stays {
		c.Put("PersistenceRequired", int8(1))
	}
	j.a.PutBody(x, z, c)
	return c
}

func (p *filePiece) placeIgloo(j *job, o *order) {
	o.procs, o.dry = []processor{j.p.noMarkers}, true
	offset := geom.BlockPos{}
	switch p.name {
	case "minecraft:igloo/middle":
		offset = geom.BlockPos{X: 2, Z: 4}
	case "minecraft:igloo/bottom":
		offset = geom.BlockPos{Z: -2}
	}
	door := p.block(geom.BlockPos{X: 3 - offset.X, Z: -offset.Z})
	o.at.Y += j.a.Height(feature.SurfaceOfGround, p.at.X+door.X, p.at.Z+door.Z) - 90 - 1
	j.lay(p.t, o)
	j.markers(p.t, o, func(name string, at geom.BlockPos) {
		if name == "chest" {
			j.a.Set(at.X, at.Y, at.Z, j.a.Air)
			at.Y--
			j.loot(at, "minecraft:chests/igloo_chest")
		}
	})
	if p.name == "minecraft:igloo/top" {
		at := p.block(geom.BlockPos{X: 3, Z: 5})
		at.X, at.Y, at.Z = at.X+o.at.X, at.Y+o.at.Y, at.Z+o.at.Z
		if below := j.a.Get(at.X, at.Y-1, at.Z); !j.a.IsAir(below) && j.a.Block(below) != j.a.Block(j.state("ladder")) {
			j.a.Set(at.X, at.Y, at.Z, j.state("snow_block"))
		}
	}
}

func (p *filePiece) wreckHeight(j *job) int32 {
	size, kind, beached := p.t.Size, feature.FloorOfGround, p.saved("isBeached") == int8(1)
	if beached {
		kind = feature.SurfaceOfGround
	}
	lowest, sum := int32(math.MaxInt32), int32(0)
	for x := p.at.X; x < p.at.X+size.X; x++ {
		for z := p.at.Z; z < p.at.Z+size.Z; z++ {
			h := j.a.Height(kind, x, z)
			lowest, sum = min(lowest, h), sum+h
		}
	}
	if beached {
		return lowest - size.Y/2 - j.r.IntN(3)
	}
	return sum / (size.X * size.Z)
}

func (p *filePiece) saved(name string) any {
	for _, f := range p.more {
		if f.name == name {
			return f.value
		}
	}
	return nil
}

// driedGhast lies beside every other fossil.
func (p *filePiece) driedGhast(j *job) {
	ghast := j.state("dried_ghast")
	if ghast == j.a.Air {
		return
	}
	b := p.Box()
	r := random.NewLegacy(j.a.Seed).ForkPositional().At(b.X0+(b.X1-b.X0+1)/2, b.Y0+(b.Y1-b.Y0+1)/2, b.Z0+(b.Z1-b.Z0+1)/2)
	if r.Float() >= 0.5 {
		return
	}
	x := b.X0 + r.IntN(b.X1-b.X0+1)
	z := b.Z0 + r.IntN(b.Z1-b.Z0+1)
	if j.a.IsAir(j.a.Get(x, b.Y0, z)) && j.box.has(x, b.Y0, z) {
		j.a.Set(x, b.Y0, z, uint16(turned(structure.Turn(r.IntN(4))).State(&j.p.Data.Turns, registry.State(ghast))))
	}
}

func (p *filePiece) placeRuin(j *job, o *order) {
	a := j.a
	o.at.Y = a.Height(feature.FloorOfGround, p.at.X, p.at.Z)
	far := p.block(geom.BlockPos{X: p.t.Size.X - 1, Z: p.t.Size.Z - 1})
	o.at.Y = ruinHeight(j, o.at, geom.BlockPos{X: p.at.X + far.X, Z: p.at.Z + far.Z})
	from, to, table := "gravel", "suspicious_gravel", "minecraft:archaeology/ocean_ruin_cold"
	if p.saved("BiomeType") == "WARM" {
		from, to, table = "sand", "suspicious_sand", "minecraft:archaeology/ocean_ruin_warm"
	}
	whole, _ := p.saved("Integrity").(float32)
	o.procs = []processor{&rot{integrity: whole}, j.p.noAir, &capped{most: 5, least: 5, of: j.p.swap(from, 1, to, table)}}
	j.lay(p.t, o)
	j.markers(p.t, o, func(name string, at geom.BlockPos) {
		wet := j.isWater(a.Fluid(a.Get(at.X, at.Y, at.Z))) && a.Fluid(a.Get(at.X, at.Y, at.Z)).Amount > 0
		switch name {
		case "chest":
			a.Set(at.X, at.Y, at.Z, uint16(a.Table.Put(registry.State(j.state("chest")), block.Waterlogged, wet)))
			size := "small"
			if p.saved("IsLarge") == int8(1) {
				size = "big"
			}
			j.loot(at, "minecraft:chests/underwater_ruin_"+size)
		case "drowned":
			j.being("drowned", at, true)
			if at.Y > j.p.SeaLevel {
				a.Set(at.X, at.Y, at.Z, a.Air)
			} else {
				a.Set(at.X, at.Y, at.Z, j.state("water"))
			}
		}
	})
}

// ruinHeight lets a ruin sink when much of it would float.
func ruinHeight(j *job, at, far geom.BlockPos) int32 {
	a, ice := j.a, j.a.Tag("minecraft:ice")
	lowest, below, floats := int32(512), at.Y-1, int32(0)
	for x := min(at.X, far.X); x <= max(at.X, far.X); x++ {
		for z := min(at.Z, far.Z); z <= max(at.Z, far.Z); z++ {
			y := below
			for s := a.Get(x, y, z); (a.IsAir(s) || a.Fluid(s).Amount > 0 && j.isWater(a.Fluid(s)) || ice.Has(s)) && y > a.Bottom+1; s = a.Get(x, y, z) {
				y--
			}
			lowest = min(lowest, y)
			if y < below-2 {
				floats++
			}
		}
	}
	wide := max(at.X-far.X, far.X-at.X)
	if below-lowest > 2 && floats > wide-2 {
		return lowest + 1
	}
	return at.Y
}

func (p *filePiece) placeCity(j *job, o *order) {
	o.procs = []processor{j.p.noAir}
	if p.saved("OW") == int8(1) {
		o.procs = []processor{j.p.noMarkers}
	}
	j.lay(p.t, o)
	j.markers(p.t, o, func(name string, at geom.BlockPos) {
		switch {
		case strings.HasPrefix(name, "Chest"):
			at.Y--
			if j.box.has(at.X, at.Y, at.Z) {
				j.loot(at, "minecraft:chests/end_city_treasure")
			}
		case strings.HasPrefix(name, "Sentry"):
			j.being("shulker", at, false)
		case strings.HasPrefix(name, "Elytra"):
			way := p.Face(geom.South)
			d := block.Toward(way)
			x, y, z := float64(at.X)+0.5-d.X*0.46875, float64(at.Y)+0.5, float64(at.Z)+0.5-d.Z*0.46875
			c := nbt.NewCompound().Put("id", "minecraft:item_frame").Put("Pos", nbt.NewList(nbt.Double, x, y, z)).Put("Facing", int8(way)).
				Put("Rotation", nbt.NewList(nbt.Float, float32(block.Quarter(way)*90), float32(0))).
				Put("Item", nbt.NewCompound().Put("id", "minecraft:elytra").Put("count", int32(1))).Put("block_pos", []int32{at.X, at.Y, at.Z})
			j.a.PutBody(x, z, c)
		}
	})
}

func (p *filePiece) placeMansion(j *job, o *order) {
	o.procs = []processor{j.p.noMarkers}
	j.lay(p.t, o)
	j.markers(p.t, o, func(name string, at geom.BlockPos) {
		if side, ok := strings.CutPrefix(name, "Chest"); ok {
			way := turned(p.Turn).Face(faces[strings.ToLower(side)])
			if j.p.chests.Has(j.a.Get(at.X, at.Y, at.Z)) {
				return
			}
			j.a.Set(at.X, at.Y, at.Z, uint16(j.a.Table.Turn(registry.State(j.state("chest")), way)))
			j.loot(at, "minecraft:chests/woodland_mansion")
			return
		}
		n, kind := int32(1), ""
		switch name {
		case "Mage":
			kind = "evoker"
		case "Warrior":
			kind = "vindicator"
		case "Group of Allays":
			n, kind = j.r.IntN(3)+1, "allay"
		default:
			return
		}
		for range n {
			j.being(kind, at, true)
		}
		j.a.Set(at.X, at.Y, at.Z, j.a.Air)
	})
}

func (p *filePiece) placePortal(j *job, o *order) {
	b := p.Box()
	if !j.box.has(b.X0+(b.X1-b.X0+1)/2, max(b.Y0+(b.Y1-b.Y0+1)/2, j.box.Y0), b.Z0+(b.Z1-b.Z0+1)/2) {
		return
	}
	k := *j
	k.box = k.box.with(b)
	how, _ := p.saved("Properties").(*nbt.Compound)
	is := func(name string) bool { v, _ := how.Bool(name); return v }
	moss, _ := how.Float64("mossiness")
	cold, floor := is("cold"), p.saved("VerticalPlacement") == "on_ocean_floor"
	o.procs = []processor{j.p.noAir}
	if is("air_pocket") {
		o.procs[0] = j.p.noMarkers
	}
	swaps := j.p.swap("gold_block", 0.3, "air", "")
	switch {
	case floor:
		swaps = append(swaps, j.p.swap("lava", 1, "magma_block", "")...)
	case cold:
		swaps = append(swaps, j.p.swap("lava", 1, "netherrack", "")...)
	default:
		swaps = append(swaps, j.p.swap("lava", 0.2, "magma_block", "")...)
	}
	if !cold {
		swaps = append(swaps, j.p.swap("netherrack", 0.07, "magma_block", "")...)
	}
	o.procs = append(o.procs, swaps, newAging(j, float32(moss)), protect{j.a.Tag("minecraft:features_cannot_replace")}, sunken{j})
	if is("replace_with_blackstone") {
		o.procs = append(o.procs, blacken{j.p})
	}
	k.lay(p.t, o)
	k.spreadNetherrack(b, p.saved("VerticalPlacement").(string), cold, is("overgrown"))
	k.dripNetherrack(b, cold, p.saved("VerticalPlacement") == "in_nether")
	if vines, leaves := is("vines"), is("overgrown"); vines || leaves {
		for z := b.Z0; z <= b.Z1; z++ {
			for y := b.Y0; y <= b.Y1; y++ {
				for x := b.X0; x <= b.X1; x++ {
					if vines {
						k.vine(x, y, z)
					}
					if leaves {
						k.leaves(x, y, z)
					}
				}
			}
		}
	}
}
