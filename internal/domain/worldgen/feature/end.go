package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: chorus plants. Small islands, gateways and the
// platform were read from samples. It has to be derived from measurements anew, see README of the oracle.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["end_island"] = (*Book).endIsland
	kinds["end_platform"] = (*Book).endPlatform
	kinds["end_gateway"] = (*Book).endGateway
	kinds["chorus_plant"] = (*Book).chorusPlant
}

func (o *object) parse(b *Book, name string) State {
	s, err := b.Parse(name)
	o.fail(err)
	return s
}

// endIsland is a small island of round layers, each narrower than the one above it. All of 529 followed its numbers.
type endIsland struct{ stone State }

func (b *Book) endIsland(o *object) (Feature, error) {
	return &endIsland{o.parse(b, "minecraft:end_stone")}, o.end()
}

func (f *endIsland) Place(a *Area, r random.Source, x, y, z int32) bool {
	for wide := float32(r.IntN(3)) + 4; wide > 0.5; wide -= float32(r.IntN(2)) + 0.5 {
		reach, most := int32(math.Ceil(float64(wide))), float32((wide+1)*(wide+1))
		for dx := -reach; dx <= reach; dx++ {
			for dz := -reach; dz <= reach; dz++ {
				if float32(dx*dx+dz*dz) <= most {
					a.Set(x+dx, y, z+dz, f.stone)
				}
			}
		}
		y--
	}
	return true
}

// endPlatform is where one arrives in the end.
type endPlatform struct{ floor State }

func (b *Book) endPlatform(o *object) (Feature, error) {
	return &endPlatform{o.parse(b, "minecraft:obsidian")}, o.end()
}

func (f *endPlatform) Place(a *Area, _ random.Source, x, y, z int32) bool {
	for dz := int32(-2); dz <= 2; dz++ {
		for dx := int32(-2); dx <= 2; dx++ {
			a.Set(x+dx, y-1, z+dz, f.floor)
			for dy := range int32(3) {
				a.Set(x+dx, y+dy, z+dz, a.Air)
			}
		}
	}
	return true
}

// endGateway is the block that takes one far away, between two small pyramids of bedrock.
type endGateway struct {
	gate, wall State
	exact      bool
	exit       []int32
}

func (b *Book) endGateway(o *object) (Feature, error) {
	f := &endGateway{gate: o.parse(b, "minecraft:end_gateway"), wall: o.parse(b, "minecraft:bedrock"), exact: o.flag("exact")}
	if o.has("exit") {
		p := o.place("exit")
		f.exit = p[:]
	}
	return f, o.end()
}

func (f *endGateway) Place(a *Area, _ random.Source, x, y, z int32) bool {
	for dz := int32(-1); dz <= 1; dz++ {
		for dy := int32(-2); dy <= 2; dy++ {
			for dx := int32(-1); dx <= 1; dx++ {
				s := a.Air
				switch {
				case dx == 0 && dy == 0 && dz == 0:
					s = f.gate
				case dy == 0:
				case dx == 0 && dz == 0, (dy == 1 || dy == -1) && (dx == 0 || dz == 0):
					s = f.wall
				}
				a.Set(x+dx, y+dy, z+dz, s)
			}
		}
	}
	data := nbt.NewCompound().Put("id", "minecraft:end_gateway").Put("Age", int64(0))
	if f.exit != nil {
		data.Put("exit_portal", f.exit)
		if f.exact {
			data.PutBool("ExactTeleport", true)
		}
	}
	a.PutTile(x, y, z, data)
	return true
}

// chorusPlant branches upwards and to the sides until its ends are flowers.
type chorusPlant struct {
	plant  [64]State // by bits for the sides in the order of allSides
	flower State
	is     *Set // the plant with its flowers
	ground *Set // what it stands on
}

func (b *Book) chorusPlant(o *object) (Feature, error) {
	f := &chorusPlant{flower: o.parse(b, "minecraft:chorus_flower[age=5]")}
	s := o.parse(b, "minecraft:chorus_plant")
	var err error
	f.is, err = b.Named("chorus_plant", "chorus_flower")
	o.fail(err)
	f.ground = b.group("supports_chorus_plant", "end_stone")
	if o.err != nil {
		return nil, o.err
	}
	for i := range f.plant {
		f.plant[i] = s
		for k, side := range [6]string{"down", "up", "north", "south", "west", "east"} {
			word := "false"
			if i>>k&1 != 0 {
				word = "true"
			}
			f.plant[i] = b.With(f.plant[i], side, word)
		}
	}
	return f, o.end()
}

func (f *chorusPlant) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !a.IsAir(a.Get(x, y, z)) || !f.ground.Has(a.Get(x, y-1, z)) {
		return false
	}
	f.join(a, x, y, z)
	f.grow(a, r, x, y, z, x, z, 0)
	return true
}

// join puts the plant with arms to what it holds on to.
func (f *chorusPlant) join(a *Area, x, y, z int32) {
	arms := 0
	for i, s := range allSides {
		b := a.Get(x+s[0], y+s[1], z+s[2])
		if f.is.Has(b) || i == 0 && f.ground.Has(b) {
			arms |= 1 << i
		}
	}
	a.Set(x, y, z, f.plant[arms])
}

// alone reports whether the four places beside one are empty, without the one that the plant comes from.
func alone(a *Area, x, y, z int32, from int32) bool {
	for i, c := range compass {
		if int32(i) != from && !a.IsAir(a.Get(x+c[0], y, z+c[1])) {
			return false
		}
	}
	return true
}

func (f *chorusPlant) grow(a *Area, r random.Source, x, y, z, midX, midZ int32, depth int) {
	tall := r.IntN(4) + 1
	if depth == 0 {
		tall++
	}
	for h := int32(1); h <= tall; h++ {
		if !alone(a, x, y+h, z, -1) {
			return
		}
		f.join(a, x, y+h, z)
		f.join(a, x, y+h-1, z)
	}
	y += tall
	branched := false
	if depth < 4 {
		n := r.IntN(4)
		if depth == 0 {
			n++
		}
		for range n {
			way := r.IntN(4)
			px, pz := x+compass[way][0], z+compass[way][1]
			if max(px-midX, midX-px) < 8 && max(pz-midZ, midZ-pz) < 8 && a.IsAir(a.Get(px, y, pz)) && a.IsAir(a.Get(px, y-1, pz)) && alone(a, px, y, pz, (way+2)%4) {
				branched = true
				f.join(a, px, y, pz)
				f.join(a, x, y, z)
				f.grow(a, r, px, y, pz, midX, midZ, depth+1)
			}
		}
	}
	if !branched {
		a.Set(x, y, z, f.flower)
	}
}
