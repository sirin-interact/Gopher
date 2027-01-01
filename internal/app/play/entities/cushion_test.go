package entities

import (
	"fmt"
	"math"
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
			put := func(on geom.BlockPos, high float32) bool {
				return b.UseOn(p, false, on, geom.Up, [3]float32{0.5, high, 0.5})
			}
			equal(t, "on grass", put(geom.BlockPos{Y: 63}, 1), true)
			equal(t, "twice in a place", put(geom.BlockPos{Y: 63}, 1), false)
			b.blocks.Put(2, 64, 0, "oak_slab[type=bottom]")
			equal(t, "on a slab", put(geom.BlockPos{X: 2, Y: 64}, 0.5), true)
			equal(t, "on its side", b.UseOn(p, false, geom.BlockPos{X: 2, Y: 64}, geom.West, [3]float32{0, 0.25, 0.5}), false)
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
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 2.5}}) // away from the fire that comes
			c := &curator{forbids: true}
			b.env.Listener = c
			equal(t, "hits one that a plugin protects from harm", b.Attack(q, low) && !alive(low), false)
			c.heard(t, "hurt")
			equal(t, "breaks for a piston that a plugin stops", b.Dislodge(low) && !alive(low), false)
			c.heard(t, "unhang 3")
			b.blocks.Put(0, 64, 0, "fire")
			b.pass(cushionBurns)
			equal(t, "burns although a plugin does not want it", !alive(low), false)
			c.heard(t, "unhang 4")
			b.blocks.Put(0, 64, 0, "air")
			c.forbids = false
			equal(t, "hits", b.Attack(q, low), true)
			c.heard(t, "hurt", "unhang 0")
			equal(t, "cushions on the ground", b.dropped()["minecraft:red_cushion"], int32(1))

			b.blocks.Put(2, 64, 0, "air")
			b.pass(101)
			equal(t, "the other one without its slab", alive(high), false)
			c.heard(t, "unhang 3")
		})
	}
}

// TestWhereCushionsGo has what clicks on top of blocks did on the official server.
func TestWhereCushionsGo(t *testing.T) {
	for _, version := range []string{"26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
			p, _ := b.join("Anna", -0.65, 65, 0.5)
			b.hold(p, "red_cushion", 64)
			for _, x := range []struct {
				block   string
				x, high float32
				want    float64 // 0 for no cushion
			}{
				{"oak_stairs[facing=east]", 0.25, 0.5, 0.5}, {"oak_stairs[facing=east]", 0.75, 1, 1}, {"oak_stairs[facing=east]", 0.25, 0.75, 0.75}, {"oak_stairs[facing=east]", 0.25, 0.3, 0},
				{"oak_slab", 0.5, 0.5, 0.5}, {"oak_slab", 0.5, 0.49, 0.49}, {"oak_slab", 0.5, 0.48, 0}, {"oak_slab", 0.5, 0.6, 0}, {"stone", 0.5, 1, 1}, {"stone", 0.5, 0.97, 0}, {"chest", 0.5, 0.875, 0.875},
				{"white_carpet", 0.5, 0.0625, 0.0625}, {"snow[layers=4]", 0.5, 0.5, 0.5}, {"snow[layers=4]", 0.5, 0.4, 0.4}, {"snow[layers=4]", 0.5, 0.3, 0}, {"soul_sand", 0.5, 1, 1}, {"soul_sand", 0.5, 0.875, 0.875},
				{"oak_fence", 0.5, 1, 1}, {"oak_fence", 0.5, 0.9, 0.9}, {"short_grass", 0.5, 0.3, 0.3}, {"short_grass", 0.5, 0.82, 0.82}, {"short_grass", 0.5, 0.9, 0},
				{"hopper", 0.5, 0.6875, 0.6875}, {"hopper", 0.06, 1, 1}, {"composter[level=5]", 0.5, 0.6875, 0.6875},
			} {
				b.place(0, 64, 0, 0, 64, 0, x.block)
				put := b.UseOn(p, false, geom.BlockPos{Y: 64}, geom.Up, [3]float32{x.x, x.high, 0.5})
				if equal(t, x.block+": put there", put, x.want > 0); put {
					e := b.byClass("Cushion")[0]
					near(t, x.block+": height", e.Body.Pos.Y-64, x.want)
					equal(t, x.block+": middle", [2]float64{e.Body.Pos.X, e.Body.Pos.Z}, [2]float64{0.5, 0.5})
					b.pass(230)
					equal(t, x.block+": stays", alive(e), true)
					b.Vanish(e)
				}
			}
		})
	}
}

// TestCushionsIgnoreWrongClicks has clicks that no real client sends. Some of these heights are in no chunk.
func TestCushionsIgnoreWrongClicks(t *testing.T) {
	for _, block := range []string{"stone", "short_grass", "cauldron"} {
		for _, at := range [][3]float32{{0.5, 1e6, 0.5}, {0.5, -500, 0.5}, {0.5, 1e30, 0.5}, {0.5, float32(math.NaN()), 0.5}, {float32(math.Inf(1)), 1, 0.5}, {0.5, 1, -9}} {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.place(0, 64, 0, 0, 64, 0, block)
			p, _ := b.join("Anna", -0.65, 65, 0.5)
			b.hold(p, "red_cushion", 1)
			equal(t, "put there", b.UseOn(p, false, geom.BlockPos{Y: 64}, geom.Up, at), false)
			equal(t, "cushions", len(b.byClass("Cushion")), 0)
			equal(t, "cushions that are left", p.Inventory.Get(p.Held).Count, 1)
		}
	}
}

// TestCushionsGoWhereOneLooks clicks on the floor of a cauldron over the top of a stone, from high enough and from too low.
func TestCushionsGoWhereOneLooks(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
	b.place(-1, 64, 0, -1, 64, 0, "stone")
	b.place(0, 64, 0, 0, 64, 0, "cauldron")
	p, _ := b.join("Anna", -0.35, 64, 0.5)
	b.hold(p, "red_cushion", 64)
	for _, x := range []struct{ feet, at, high, want float64 }{{64, 0.8, 0.25, 0.25}, {64, 0.5, 0.25, 1}, {63.65, 0.8, 0.25, 0}, {63.65, 0.5, 0.25, 0}} {
		b.setPlace(p.Entity, geom.Vec3{X: -0.35, Y: x.feet, Z: 0.5}, geom.Rot{})
		put := b.UseOn(p, false, geom.BlockPos{Y: 64}, geom.Up, [3]float32{float32(x.at), float32(x.high), 0.5})
		if equal(t, "put there", put, x.want > 0); put {
			near(t, "height", b.byClass("Cushion")[0].Body.Pos.Y-64, x.want)
			b.Vanish(b.byClass("Cushion")[0])
		}
	}
}

// TestWhereCushionsStay has which of those that a command had put somewhere were there after 230 ticks.
func TestWhereCushionsStay(t *testing.T) {
	for _, version := range []string{"26.3", "26.4.1"} {
		b := newPackLab(t, version, &testSky{})
		b.blocks.Fill(-3, 62, -3, 3, 63, 3, "stone")
		for _, x := range []struct {
			block        string
			stays, falls []float64
		}{
			{"oak_stairs[facing=east]", []float64{0, 0.25, 0.5, 0.55, 0.75, 1}, []float64{1.05}},
			{"oak_slab", []float64{0.25, 0.45, 0.5}, []float64{0.55, 0.6, 1}},
			{"stone", []float64{0.755, 0.95, 1}, []float64{0, 0.5, 0.75, 1.05}},
			{"cauldron", []float64{0.25, 0.5, 1}, nil},
			{"hopper", []float64{0.5, 0.6875, 1}, nil},
			{"composter", []float64{0.125, 0.5, 1}, nil},
			{"chest", []float64{0.5, 0.875}, nil},
			{"oak_fence", []float64{0.5, 1}, []float64{1.5}},
			{"soul_sand", []float64{0.8, 0.875, 0.9, 1}, []float64{0, 0.5, 0.7}},
			{"dirt_path", []float64{0.9375}, []float64{0.5, 0.75, 1}},
			{"glass", []float64{0.5, 1}, nil},
			{"snow[layers=8]", []float64{0.5, 0.875, 1}, nil},
			{"oak_trapdoor[open=true]", []float64{0, 0.5, 1}, nil},
			{"air", []float64{0}, []float64{0.05, 0.5}},
			{"water", []float64{0}, []float64{0.5, 0.9}},
		} {
			b.place(0, 64, 0, 0, 64, 0, x.block)
			for i, high := range append(x.stays, x.falls...) {
				e := b.load(t, "cushion", geom.Vec3{X: 0.5, Y: 64 + high, Z: 0.5})
				b.pass(110)
				if stays := alive(e); stays != (i < len(x.stays)) {
					t.Errorf("%s: a cushion at %v of %s stays: %t", version, high, x.block, stays)
				}
				b.Dismiss(e)
			}
		}
		for _, x := range []struct {
			block, above string
			high         float64
			stays        bool
		}{{"snow[layers=7]", "stone", 0.875, true}, {"oak_fence", "stone", 0.9, true}, {"oak_fence", "stone", 1, false}, {"stone", "stone", 0.9, false}, {"stone", "air", 0.9, true}} {
			b.place(0, 64, 0, 0, 64, 0, x.block)
			b.place(0, 65, 0, 0, 65, 0, x.above)
			e := b.load(t, "cushion", geom.Vec3{X: 0.5, Y: 64 + x.high, Z: 0.5})
			b.pass(110)
			equal(t, fmt.Sprintf("%s: a cushion at %v of %s below %s stays", version, x.high, x.block, x.above), alive(e), x.stays)
			b.Dismiss(e)
		}
	}
}
