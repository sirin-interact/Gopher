package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: chorus plants, the towers and the shuffle of their sizes; small islands, gateways and the platform were read from samples.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["end_island"] = (*Book).endIsland
	kinds["end_platform"] = (*Book).endPlatform
	kinds["end_gateway"] = (*Book).endGateway
	kinds["end_spike"] = (*Book).endSpike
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

// endSpike is the ring of ten towers around the middle of the end. Where they stand is always the same; which one is how high depends on the
// world. It agrees with five worlds.
type endSpike struct {
	obsidian, bedrock, fire State
	bars                    [2][2][2][2]State // by north, east, south and west
}

func (b *Book) endSpike(o *object) (Feature, error) {
	f := &endSpike{obsidian: o.parse(b, "minecraft:obsidian"), bedrock: o.parse(b, "minecraft:bedrock"), fire: o.parse(b, "minecraft:fire")}
	bar := o.parse(b, "minecraft:iron_bars[waterlogged=false]")
	if len(o.list("spikes")) > 0 {
		o.fail(o.unknown("spikes of its own"))
	}
	if o.err != nil {
		return nil, o.err
	}
	word := [2]string{"false", "true"}
	for n := range 2 {
		for e := range 2 {
			for s := range 2 {
				for w := range 2 {
					f.bars[n][e][s][w] = b.With(b.With(b.With(b.With(bar, "north", word[n]), "east", word[e]), "south", word[s]), "west", word[w])
				}
			}
		}
	}
	if o.has("crystal_invulnerable") {
		if o.flag("crystal_invulnerable") {
			o.fail(o.unknown("crystals that cannot be hurt"))
		}
	}
	return f, o.end()
}

const spikes = 10

// endSpikes returns the sizes of the towers of a world.
func endSpikes(seed int64) (order [spikes]int32) {
	for i := range order {
		order[i] = int32(i)
	}
	random.Shuffle(random.NewLegacy(random.NewLegacy(seed).Long()&0xFFFF), order[:])
	return order
}

func (f *endSpike) Place(a *Area, r random.Source, x, _, z int32) bool {
	sizes := endSpikes(a.Seed)
	for i, size := range sizes {
		way := 2 * (-math.Pi + math.Pi/spikes*float64(i))
		px, pz := int32(math.Floor(42*math.Cos(way))), int32(math.Floor(42*math.Sin(way)))
		if px>>4 == x>>4 && pz>>4 == z>>4 {
			f.tower(a, r, px, pz, 2+size/3, 76+size*3, size == 1 || size == 2)
		}
	}
	return true
}

func (f *endSpike) tower(a *Area, r random.Source, x, z, wide, height int32, caged bool) {
	for dz := -wide; dz <= wide; dz++ {
		for dx := -wide; dx <= wide; dx++ {
			for y := a.Bottom; y <= height+10; y++ {
				if dx*dx+dz*dz <= wide*wide+1 && y < height {
					a.Set(x+dx, y, z+dz, f.obsidian)
				} else if y > 65 {
					a.Set(x+dx, y, z+dz, a.Air)
				}
			}
		}
	}
	if caged {
		one := func(b bool) int {
			if b {
				return 1
			}
			return 0
		}
		for dx := int32(-2); dx <= 2; dx++ {
			for dz := int32(-2); dz <= 2; dz++ {
				for dy := range int32(4) {
					alongZ, alongX := dx*dx == 4 || dy == 3, dz*dz == 4 || dy == 3
					if alongZ || alongX {
						a.Set(x+dx, height+dy, z+dz, f.bars[one(alongZ && dz != -2)][one(alongX && dx != 2)][one(alongZ && dz != 2)][one(alongX && dx != -2)])
					}
				}
			}
		}
	}
	at := nbt.NewList(nbt.Double)
	at.Items = append(at.Items, float64(x)+0.5, float64(height)+1, float64(z)+0.5)
	look := nbt.NewList(nbt.Float)
	look.Items = append(look.Items, r.Float()*360, float32(0))
	a.PutBody(float64(x), float64(z), nbt.NewCompound().Put("id", "minecraft:end_crystal").Put("Pos", at).Put("Rotation", look).PutBool("ShowBottom", true))
	a.Set(x, height, z, f.bedrock)
	a.Set(x, height+1, z, f.fire)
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
