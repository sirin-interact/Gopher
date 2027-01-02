// Package path finds ways for beings that walk.
package path

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Kind is what a block means to somebody who walks.
type Kind uint8

const (
	Open Kind = iota
	Walkable
	Blocked
	Fence // too high to climb
	WoodenDoor
	IronDoor
	OpenDoor
	Trapdoor
	Leaves
	Rail
	Sticky
	Snow   // powder
	OnSnow // on top of it
	Water
	Lava
	Fire
	Thorns
	NearWater
	NearFire
	NearThorns
	Kinds
)

// Costs says how much of a detour somebody takes to avoid a kind. Below 0 it never goes there.
type Costs [Kinds]float32

// Plain are the costs of most beings.
var Plain = Costs{
	Blocked: -1, Fence: -1, WoodenDoor: -1, IronDoor: -1, Leaves: -1, Rail: -1, Sticky: 8, Snow: -1, Water: 8, Lava: -1, Fire: 16, Thorns: -1,
	NearWater: 8, NearFire: 8, NearThorns: 8,
}

// Terrain knows the blocks of one version. Only Renew changes it after NewTerrain.
type Terrain struct {
	data  *registry.Data
	kinds []Kind    // by state
	tops  []float32 // height of the solid part, by state
}

func NewTerrain(d *registry.Data) *Terrain {
	t := &Terrain{data: d, kinds: make([]Kind, len(d.States)), tops: make([]float32, len(d.States))}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		of := t.classify(b, registry.ID(i))
		for s := b.First; s < b.First+b.Count(); s++ {
			t.kinds[s] = of(s)
			for _, box := range d.Shapes[d.States[s].Collision] {
				t.tops[s] = max(t.tops[s], float32(box.Max.Y))
			}
		}
	}
	return t
}

// Renew follows the tags as they are now. Nobody else may look at the terrain meanwhile.
func (t *Terrain) Renew() { *t = *NewTerrain(t.data) }

const blocks = "minecraft:block"

func always(k Kind) func(registry.State) Kind { return func(registry.State) Kind { return k } }

// classify returns what tells the kind of the states of a block.
func (t *Terrain) classify(b *registry.Block, id registry.ID) func(registry.State) Kind {
	d := t.data
	tagged := func(tag key.Key) bool { return d.Tagged(blocks, tag, id) }
	is := func(s registry.State, name string) bool { v, _ := b.Value(s, name); return v == "true" }
	named := d.Knows(blocks, "minecraft:pathfinding/damaging") // since 26.4 tags say what these are
	if named {
		for _, w := range [...]struct {
			tag  key.Key
			kind Kind
		}{{"minecraft:pathfinding/powder_snow", Snow}, {"minecraft:pathfinding/damaging", Thorns}, {"minecraft:pathfinding/sticky", Sticky}, {"minecraft:pathfinding/rails", Rail}} {
			if tagged(w.tag) {
				return always(w.kind)
			}
		}
		switch b.Class {
		case "PowderSnowBlock", "CactusBlock", "SweetBerryBushBlock", "HoneyBlock":
			return t.plain
		}
	}
	switch b.Class {
	case "PowderSnowBlock":
		return always(Snow)
	case "CactusBlock", "SweetBerryBushBlock":
		return always(Thorns)
	case "HoneyBlock":
		return always(Sticky)
	case "MagmaBlock", "LavaCauldronBlock", "FireBlock", "SoulFireBlock":
		return always(Fire)
	case "WaterlilyBlock", "LilyPadBlock", "BigDripleafBlock":
		return always(Trapdoor)
	case "CampfireBlock":
		return func(s registry.State) Kind {
			if is(s, "lit") {
				return Fire
			}
			return t.plain(s)
		}
	case "FenceGateBlock":
		return func(s registry.State) Kind {
			if is(s, "open") {
				return Open
			}
			return Fence
		}
	case "DoorBlock", "WeatheringCopperDoorBlock":
		closed := IronDoor
		if tagged("minecraft:mob_interactable_doors") || tagged("minecraft:wooden_doors") {
			closed = WoodenDoor
		}
		return func(s registry.State) Kind {
			if is(s, "open") {
				return OpenDoor
			}
			return closed
		}
	}
	switch {
	case tagged("minecraft:trapdoors"):
		return always(Trapdoor)
	case tagged("minecraft:rails") && !named:
		return always(Rail)
	case tagged("minecraft:leaves"):
		return always(Leaves)
	case tagged("minecraft:fences"), tagged("minecraft:walls"):
		return always(Fence)
	}
	return t.plain
}

func (t *Terrain) plain(s registry.State) Kind {
	info := &t.data.States[s]
	if f := &t.data.Fluids[info.Fluid]; f.Amount > 0 {
		if t.data.Tagged("minecraft:fluid", "minecraft:lava", f.Fluid) {
			return Lava
		}
		if info.Flags&registry.PathLand != 0 {
			return Water
		}
	}
	if info.Flags&(registry.Air|registry.PathLand) != 0 {
		return Open
	}
	return Blocked
}

// kindsIn returns the kinds of the states that a section has room for in its palette, or all kinds when it has none.
func (t *Terrain) kindsIn(blocks world.Packed) (kinds uint32) {
	switch {
	case blocks.Bits == 0:
		return 1 << t.kinds[blocks.Single]
	case blocks.Palette == nil:
		return anyKind
	}
	for _, s := range blocks.Palette {
		kinds |= 1 << t.kinds[s]
	}
	return kinds
}

// Kind returns what a state alone means. Whether one can stand somewhere depends on the block below as well.
func (t *Terrain) Kind(s registry.State) Kind { return t.kinds[s] }

// Top returns how high the solid part of a state is.
func (t *Terrain) Top(s registry.State) float32 { return t.tops[s] }

func up(p geom.BlockPos, n int32) geom.BlockPos {
	p.Y += n
	return p
}
