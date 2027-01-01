package feature

// The platform and the gateways of the end, measured with src/measure/e_misc.py of the oracle: 768 platforms and 1,536 gateways among 30 kinds of
// blocks, in the ground and at both ends of the world, with and without an exit. They replace everything and take no number.

import (
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["end_platform"] = (*Book).endPlatform
	kinds["end_gateway"] = (*Book).endGateway
}

func (o *object) parse(b *Book, name string) State {
	s, err := b.Parse(name)
	o.fail(err)
	return s
}

// endPlatform is where one arrives in the end: a floor below the place, with air over it.
type endPlatform struct{ floor State }

const (
	platformReach = 2 // steps from the middle to the edge
	platformAir   = 3 // how high it is
)

func (b *Book) endPlatform(o *object) (Feature, error) {
	return &endPlatform{o.parse(b, "minecraft:obsidian")}, o.end()
}

func (f *endPlatform) Place(a *Area, _ random.Source, x, y, z int32) bool {
	for dz := int32(-platformReach); dz <= platformReach; dz++ {
		for dx := int32(-platformReach); dx <= platformReach; dx++ {
			a.Set(x+dx, y-1, z+dz, f.floor)
			a.Stack(x+dx, z+dz, y, y+platformAir, a.Air)
		}
	}
	return true
}

// endGateway is the block that takes one far away, in a cage of bedrock and air.
type endGateway struct {
	cells [gateTall * gateWide * gateWide]State // by y, z and x
	exit  []int32                               // or nil when that is found out later
	exact bool
}

const (
	gateWide = 3
	gateTall = 5
)

// gateShape has the layers from below, each by z and x: bedrock, air and the gateway.
const gateShape = "...|.B.|..." + "/.B.|BBB|.B." + "/...|.G.|..." + "/.B.|BBB|.B." + "/...|.B.|..."

func (b *Book) endGateway(o *object) (Feature, error) {
	f := &endGateway{exact: o.flag("exact")}
	if o.has("exit") {
		p := o.place("exit")
		f.exit = p[:]
	}
	of := map[rune]State{'.': b.Air, 'B': o.parse(b, "minecraft:bedrock"), 'G': o.parse(b, "minecraft:end_gateway")}
	i := 0
	for _, c := range gateShape {
		if s, ok := of[c]; ok {
			f.cells[i] = s
			i++
		}
	}
	return f, o.end()
}

func (f *endGateway) Place(a *Area, _ random.Source, x, y, z int32) bool {
	for i, s := range f.cells {
		i := int32(i)
		a.Set(x+i%gateWide-gateWide/2, y+i/(gateWide*gateWide)-gateTall/2, z+i/gateWide%gateWide-gateWide/2, s)
	}
	if !a.Inside(x, y, z) {
		return true
	}
	holds := nbt.NewCompound().Put("id", "minecraft:end_gateway")
	if f.exit != nil { // without an exit it holds nothing yet
		holds.Put("Age", int64(0)).Put("exit_portal", f.exit)
		if f.exact {
			holds.PutBool("ExactTeleport", true)
		}
	}
	a.PutTile(x, y, z, holds)
	return true
}
