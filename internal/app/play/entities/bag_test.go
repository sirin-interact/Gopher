package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestBags(t *testing.T) {
	for _, version := range []string{versions[0], versions[len(versions)-1]} {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			b.env.Stores = &testStores{b: b}
			stone := func(n int32) *nbt.Compound { return nbt.NewCompound().Put("id", "minecraft:stone").Put("count", n) }
			for _, x := range []struct {
				name, saved string
				slots       int
				data        *nbt.Compound
			}{
				{"villager", "Inventory", 8, nbt.NewCompound().Put("Inventory", nbt.NewList(nbt.CompoundKind, stone(2), stone(3)))},
				{"allay", "Inventory", 1, nbt.NewCompound()},
				{"donkey", "Items", 15, nbt.NewCompound().PutBool("ChestedHorse", true).Put("Items", nbt.NewList(nbt.CompoundKind, stone(4).Put("Slot", int8(9))))},
				{"llama", "Items", 6, nbt.NewCompound().PutBool("ChestedHorse", true).Put("Strength", int32(2))},
				{"donkey", "", 0, nbt.NewCompound()},
				{"cow", "", 0, nbt.NewCompound()},
			} {
				e, err := b.Load(x.data.Clone().Put("id", string(key.MC(x.name))).Put("Pos", doubles(geom.Vec3{X: 1, Y: 64, Z: 1})))
				if err != nil {
					t.Fatal(err)
				}
				untouched := b.Save(e)
				v := b.Bag(e)
				if x.slots == 0 {
					if v != nil {
						t.Errorf("a %s has %d slots", x.name, v.Len())
					}
					continue
				}
				equal(t, "slots of a "+x.name, v.Len(), x.slots)
				if !nbt.Equal(b.Save(e), untouched) {
					t.Errorf("a look changes a %s: %s, %s", x.name, nbt.Format(untouched), nbt.Format(b.Save(e)))
				}
				v.Set(x.slots-1, item.Stack{Item: b.data.ID(itemTypes, "minecraft:dirt"), Count: 7})
				if err := b.Rewrite(e, b.Save(e).PutBool("Silent", true)); err != nil {
					t.Fatal(err)
				}
				equal(t, "the same bag", b.Bag(e), v)
				again, err := b.Load(b.Save(e).Clone())
				if err != nil {
					t.Fatal(err)
				}
				dirt := int32(0)
				for i, other := 0, b.Bag(again); i < other.Len(); i++ {
					if other.Get(i).Item == b.data.ID(itemTypes, "minecraft:dirt") {
						dirt += other.Get(i).Count
					}
				}
				equal(t, "dirt of a "+x.name, dirt, 7)
			}
		})
	}
}
