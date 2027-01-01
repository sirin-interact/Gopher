package feature

// Small islands, gateways and the platform were read from samples of the game.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["end_island"] = (*Book).endIsland
	kinds["end_platform"] = (*Book).endPlatform
	kinds["end_gateway"] = (*Book).endGateway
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
