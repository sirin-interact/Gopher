package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestBoatsAreSetAsFarAsBlocks has what players of the official servers could do from so many blocks away.
func TestBoatsAreSetAsFarAsBlocks(t *testing.T) {
	for _, x := range []struct {
		mode  Mode
		reach float64 // 0 for the usual one
		far   float64
		works bool
	}{
		{Survival, 0, 4.4, true}, {Survival, 0, 4.6, false}, {Creative, 0, 4.9, true}, {Creative, 0, 5.1, false},
		{Survival, 3, 2.9, true}, {Survival, 3, 3.1, false}, {Survival, 8, 7.9, true}, {Survival, 8, 8.1, false}, {Creative, 3, 3.4, true}, {Creative, 3, 3.6, false},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.place(-4, 63, -4, 4, 63, 4, "stone")
		p, _ := b.join("Anna", 0.5, 64+x.far-1.62, 0.5)
		if b.SetMode(p, x.mode); x.reach > 0 {
			p.Attributes.SetBase(b.known.blockReach, x.reach)
		}
		b.Look(p.Entity, geom.Rot{Pitch: 90})
		b.hold(p, "oak_boat", 1)
		b.UseItem(p, false)
		if works := len(b.byClass("Boat")) == 1; works != x.works {
			t.Errorf("%+v: the boat is there: %t", x, works)
		}
	}
}

func TestOnlyFuelTurnsFurnaceCarts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-4, 63, -4, 4, 63, 4, "stone")
	cart := b.load(t, "furnace_minecart", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Fuel", int16(28396), "PushX", 1.0, "PushZ", 0.0)
	x := cart.Logic.(*Cart)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	for _, st := range []string{"", "stick"} {
		if b.hold(p, "stick", 1); st == "" {
			b.hold(p, "stick", 0)
		}
		b.Interact(p, cart, Touch{})
		equal(t, "push after a click with "+st, x.Push, geom.Vec3{X: 1})
	}
	b.hold(p, "coal", 2)
	b.Interact(p, cart, Touch{})
	equal(t, "push after coal", x.Push, geom.Vec3{Z: -2})
	equal(t, "fuel", x.Fuel, 31996)
	x.Push = geom.Vec3{X: 1}
	b.Interact(p, cart, Touch{})
	equal(t, "push of a full one after coal", x.Push, geom.Vec3{X: 1})
	equal(t, "coal that is left", p.Inventory.Get(p.Held).Count, 1)
}

// TestPushesOfFurnaceCarts has speeds and pushes along z from the official server, on rails from north to south and beside them.
func TestPushesOfFurnaceCarts(t *testing.T) {
	const wet, floats = "rail[shape=north_south,waterlogged=true]", "floats"
	for _, x := range []struct {
		on           string
		fuel         int16
		x, z, v      float64
		ticks        int
		fast, pushes float64
		left         int32
	}{
		{"rail", 100, 0, 0.1, 0.1, 1, 0.1659, 0.0928, 99}, {"rail", 100, 0, 0.1, 0.1, 5, 0.3238, 0.0991, 95}, {"rail", 100, 0, -0.1, 0.1, 1, -0.0123, -0.0928, 99}, {"rail", 100, 0, -0.1, 0.1, 5, -0.2632, -0.0984, 95},
		{"rail", 100, 0.5, -0.1, 0.1, 5, -1.5052, -0.5097, 95}, {"rail", 100, 0.1, 0, 0.1, 1, 0.0768, 0, 99}, {"rail", 100, 1, 0, 0, 5, 0.6139, 0, 95}, {"rail", 100, 0, 0.1, 0.03, 1, 0.119, 0.1, 99},
		{wet, 100, 0, 0.1, 0.1, 2, 0.0212, 0.0999, 98}, {wet, 100, 0, 0.1, 0.1, 3, 0.0107, 0.1, 97}, {floats, 100, 0, 0.1, 0.1, 1, 0.1728, 0.1, 99},
		{"rail", 0, 0, 0.1, 0, 1, 0.096, 0, 0}, {"rail", 1, 0, 0.1, 0.1, 1, 0.1659, 0, 0}, {"rail", 2, 0, 0.1, 0, 1, 0.096, 0.1, 1}, {"air", 1, 0, 0.1, 0, 1, 0, 0, 0}, {"air", 100, 0, 0.1, 0, 5, 0, 0.1, 95},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.place(-1, 63, -8, 1, 63, 8, "stone")
		on, y := x.on, 64.0625
		switch on {
		case "rail", floats:
			on = "rail[shape=north_south]"
		case "air":
			y = 64
		}
		b.place(0, 64, -8, 0, 64, 8, on)
		e := b.load(t, "furnace_minecart", geom.Vec3{X: 0.5, Y: y, Z: 0.5}, "Fuel", x.fuel, "PushX", x.x, "PushZ", x.z, "NoGravity", switched(x.on == floats),
			"Motion", doubles(geom.Vec3{Z: x.v}))
		b.pass(x.ticks)
		c := e.Logic.(*Cart)
		if math.Abs(e.Body.Vel.Z-x.fast) > 2e-4 || math.Abs(c.Push.Z-x.pushes) > 2e-4 || c.Fuel != x.left {
			t.Errorf("%+v: speed %v, push %v, fuel %d", x, e.Body.Vel.Z, c.Push.Z, c.Fuel)
		}
	}
}

// TestCargoWithoutDrops breaks a cart where entities drop nothing, which spares what it carries since 26.4.
func TestCargoWithoutDrops(t *testing.T) {
	for _, version := range versions {
		for _, drops := range []bool{true, false} {
			b := newPackLab(t, version, &testSky{})
			b.rules.off = map[key.Key]bool{"minecraft:entity_drops": !drops}
			stone := nbt.NewCompound().Put("Slot", int8(0)).Put("id", "minecraft:stone").Put("count", int32(3))
			e := b.load(t, "chest_minecart", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Items", nbt.NewList(nbt.CompoundKind, stone))
			b.Hurt(e, b.Damage("minecraft:generic_kill"), 1e9)
			equal(t, version+": gone", alive(e), false)
			want := int32(3)
			if !drops && version == "26.4.1" {
				want = 0
			}
			equal(t, version+": stones", b.dropped()["minecraft:stone"], want)
		}
	}
}
