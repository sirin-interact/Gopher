package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// dispense uses one of two items with a dispenser at 0 64 0 that looks to the south, and returns how many are left.
func (b *lab) dispense(kind string, st item.Stack) (left int32, ok bool) {
	d := Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: geom.South, Item: st.WithCount(2), How: &registry.Dispense{Power: 1.1, Uncertainty: 6, Scale: 0.7}}
	rest, ok := b.Dispense(kind, d)
	return rest.Count, ok
}

func TestDispensersMakeEntities(t *testing.T) {
	b := newMeadow(t, nil)
	left, ok := b.dispense("shoot_projectile", b.stack("arrow", 1))
	arrows := b.of("arrow")
	if !ok || left != 1 || len(arrows) != 1 {
		t.Fatalf("%v, %d items left, %d arrows", ok, left, len(arrows))
	}
	if v := arrows[0].Body.Vel; v.Z < 0.9 || math.Abs(v.X) > 0.2 || arrows[0].Logic.(*Projectile).Pickup != Anybody {
		t.Errorf("an arrow flies with %+v", v)
	}
	if _, ok := b.dispense("shoot_projectile", b.stack("stone", 1)); ok {
		t.Error("shoots a stone")
	}

	left, ok = b.dispense("spawn_mob", b.stack("cow_spawn_egg", 1))
	if cows := b.of("cow"); !ok || left != 1 || len(cows) != 1 || cows[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 64, Z: 1.5}) {
		t.Errorf("%v, %d eggs left, the cows are %+v", ok, left, cows)
	}

	if _, ok := b.dispense("place_boat", b.stack("oak_boat", 1)); ok {
		t.Error("a boat on the ground")
	}
	b.blocks.Put(0, 63, 1, "water")
	left, ok = b.dispense("place_boat", b.stack("oak_boat", 1))
	if boats := b.of("oak_boat"); !ok || left != 1 || len(boats) != 1 || boats[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 64, Z: 1.75}) {
		t.Errorf("%v, %d boats left, those in the water are %+v", ok, left, boats)
	}

	if _, ok := b.dispense("place_minecart", b.stack("minecart", 1)); ok {
		t.Error("a minecart without rails")
	}
	b.blocks.Put(0, 64, 1, "rail[shape=east_west]")
	left, ok = b.dispense("place_minecart", b.stack("minecart", 1))
	if carts := b.of("minecart"); !ok || left != 1 || len(carts) != 1 || carts[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 64.0625, Z: 1.5}) {
		t.Errorf("%v, %d minecarts left, those on the rails are %+v", ok, left, carts)
	}
}

func TestDispensersReachEntities(t *testing.T) {
	b := newMeadow(t, nil)
	plate := b.stack("iron_chestplate", 1)
	if _, ok := b.dispense("equip", plate); ok {
		t.Error("nobody wears a chestplate")
	}
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	left, ok := b.dispense("equip", plate)
	if !ok || left != 1 || p.Inventory.Get(inventorySlots[Chest]) != plate {
		t.Errorf("%v, %d left, Anna wears %+v", ok, left, p.Inventory.Get(inventorySlots[Chest]))
	}
	if _, ok := b.dispense("equip", plate); ok {
		t.Error("a second chestplate for Anna")
	}
	_, z := b.put("zombie", 0.5, 64, 1.5)
	if _, ok := b.dispense("equip", plate); !ok || z.Gear[Chest] != plate || !z.Stays {
		t.Errorf("a zombie wears %+v", z.Gear[Chest])
	}

	shears := b.stack("shears", 1)
	if _, ok := b.dispense("shear", shears); ok {
		t.Error("a zombie is shorn")
	}
	_, s := b.put("sheep", 0.5, 64, 1.5)
	if _, ok := b.dispense("shear", shears); !ok || !s.Nature.(*Sheep).Sheared {
		t.Error("a sheep keeps its wool")
	}
	equal(t, "wear of the shears", b.used(), 1)
	if _, ok := b.dispense("shear", shears); ok {
		t.Error("a sheep is shorn twice")
	}
	if _, ok := b.dispense("unheard_of", shears); ok {
		t.Error("something unknown happens")
	}
}
