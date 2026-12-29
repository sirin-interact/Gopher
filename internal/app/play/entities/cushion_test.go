package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestCushions(t *testing.T) {
	for _, version := range []string{"26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			b.hold(p, "red_cushion", 3)
			put := func(on geom.BlockPos, side geom.Face) bool {
				return b.UseOn(p, false, on, side, [3]float32{0.5, 1, 0.5})
			}
			equal(t, "on grass", put(geom.BlockPos{Y: 63}, geom.Up), true)
			equal(t, "twice in a place", put(geom.BlockPos{Y: 63}, geom.Up), false)
			b.blocks.Put(2, 64, 0, "oak_slab[type=bottom]")
			equal(t, "on a slab", put(geom.BlockPos{X: 2, Y: 64}, geom.Up), true)
			b.blocks.Fill(4, 60, 0, 4, 63, 0, "air")
			equal(t, "in the air", put(geom.BlockPos{X: 5, Y: 63}, geom.West), false)
			equal(t, "cushions that are left", p.Inventory.Get(p.Held).Count, 1)
			list := b.byClass("Cushion")
			if len(list) != 2 {
				t.Fatalf("%d cushions", len(list))
			}
			low, high := list[0], list[1]
			if low.Body.Pos.Y > high.Body.Pos.Y {
				low, high = high, low
			}
			equal(t, "places", [2]geom.Vec3{low.Body.Pos, high.Body.Pos}, [2]geom.Vec3{{X: 0.5, Y: 64, Z: 0.5}, {X: 2.5, Y: 64.5, Z: 0.5}})
			saved := b.Save(low)
			if color, _ := saved.String("color"); color != "red" {
				t.Errorf("saved as %s", nbt.Format(saved))
			}

			equal(t, "sits", b.Interact(p, low, Touch{}), true)
			b.pass(3)
			near(t, "height of whoever sits", p.Body.Pos.Y, 64.25-0.6+0.0)
			q, _ := b.join("Bela", 0.5, 64, -1.5)
			equal(t, "a second one sits", b.Interact(q, low, Touch{}), false)
			equal(t, "gets up", b.Dismount(p.Entity), true)
			equal(t, "hits", b.Attack(q, low), true)
			equal(t, "cushions on the ground", b.dropped()["minecraft:red_cushion"], int32(1))

			b.blocks.Put(2, 64, 0, "air")
			b.pass(101)
			equal(t, "the other one without its slab", alive(high), false)
		})
	}
}
