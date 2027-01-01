package building

import (
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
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
	switch p.kind {
	case "minecraft:nefos":
		p.placeFossil(j)
	case "minecraft:ecp":
		p.placeCity(j)
	case "minecraft:wmp":
		p.placeMansion(j)
	}
}

func (p *filePiece) placeFossil(j *job) {
	k := *j
	k.box = k.box.with(p.Box())
	k.lay(p.t, p.posture, p.at, j.p.airOnly, false, true)
	p.driedGhast(j)
}

// markers goes through the cells of a template that stand for something else.
func (j *job) markers(t *template, how posture, at geom.BlockPos, do func(name string, at geom.BlockPos)) {
	for i := range t.marks {
		m := &t.marks[i]
		place := how.block(t.cells.place(int(m.cell)))
		place.X, place.Y, place.Z = place.X+at.X, place.Y+at.Y, place.Z+at.Z
		if j.box.has(place.X, place.Y, place.Z) {
			do(m.name, place)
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
	ghast := j.p.known.driedGhast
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

func (p *filePiece) placeCity(j *job) {
	procs := j.p.airOnly
	if p.saved("OW") == int8(1) {
		procs = j.p.marked
	}
	j.lay(p.t, p.posture, p.at, procs, false, true)
	j.markers(p.t, p.posture, p.at, func(name string, at geom.BlockPos) {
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

func (p *filePiece) placeMansion(j *job) {
	j.lay(p.t, p.posture, p.at, j.p.marked, false, true)
	j.markers(p.t, p.posture, p.at, func(name string, at geom.BlockPos) {
		if side, ok := strings.CutPrefix(name, "Chest"); ok {
			way := turned(p.Turn).Face(faces[strings.ToLower(side)])
			if j.p.chests.Has(j.a.Get(at.X, at.Y, at.Z)) {
				return
			}
			j.a.Set(at.X, at.Y, at.Z, uint16(j.a.Table.Turn(registry.State(j.p.known.chest), way)))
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
