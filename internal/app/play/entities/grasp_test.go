package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestWhatRidersPickUp has rows of items, a quarter of a block apart, and how many of them stayed in the air on the official servers from
// 1.21.11 to 26.4.1: of 24 sideways, 12 downwards and 20 upwards.
func TestWhatRidersPickUp(t *testing.T) {
	for _, version := range []string{versions[0], versions[len(versions)-1]} {
		t.Run(version, func(t *testing.T) {
			for name, want := range map[string][3]int{
				"": {20, 10, 16}, "horse": {18, 12, 15}, "pig": {19, 12, 17}, "minecart": {19, 10, 20}, "oak_boat": {18, 10, 20},
				"happy_ghast": {13, 12, 5}, "camel": {18, 12, 13}, "strider": {19, 12, 14}, "item_display": {20, 9, 20},
			} {
				b := newPackLab(t, version, &testSky{})
				p, _ := b.join("Anna", 0.5, 80, 0.5)
				if p.Still = true; name != "" {
					e := b.load(t, name, p.Body.Pos, "NoAI", int8(1), "NoGravity", int8(1), "Tame", int8(1))
					equal(t, "gets on a "+name, b.Mount(p.Entity, e), true)
				}
				b.pass(1)
				left, rows := [3]int{}, [3][]*entity.Entity{}
				lay := func(row int, x, y float64) {
					stone := nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)).Put("components", nbt.NewCompound().Put("minecraft:max_stack_size", int32(1)))
					rows[row] = append(rows[row], b.load(t, "item", geom.Vec3{X: 0.5 + x, Y: 80 + y, Z: 0.5}, "NoGravity", int8(1), "PickupDelay", int16(0), "Item", stone))
				}
				for i := range 24 {
					lay(0, 0.5+0.25*float64(i), 0.1)
				}
				for i := range 12 {
					lay(1, 0, -0.25-0.25*float64(i))
				}
				for i := range 20 {
					lay(2, 0, 1.5+0.25*float64(i))
				}
				b.pass(3)
				for i, row := range rows {
					for _, e := range row {
						if alive(e) {
							left[i]++
						}
					}
				}
				equal(t, "left around a player on a "+name, left, want)
			}
		})
	}
}
